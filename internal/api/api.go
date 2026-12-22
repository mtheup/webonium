// Package api is the Webonium system API: the bridge between web apps
// (the shell and .appw apps) and the operating system.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"weboniumos/internal/appw"
	"weboniumos/internal/runtime"
	"weboniumos/internal/system"
)

type Server struct {
	Store        *appw.Store
	Auth         *runtime.Auth
	Events       *Broker
	Sys          *system.System // hardware access; nil means "not available"
	APIOrigin    string         // http://127.0.0.1:7071
	AppsAddr     string         // 127.0.0.1:7070
	ShellDir     string         // static files of the shell UI
	AllowedHosts []string       // Host headers accepted (DNS-rebinding guard); empty = any
	Version      string
	Language     string
	installs     installs
}

// caller is the authenticated owner of a request.
type caller struct {
	Subject string
	perms   map[string]bool
	all     bool // the shell and the CLI may do everything
}

func (c *caller) has(p string) bool { return c.all || c.perms[p] }
func (c *caller) appID() string     { return strings.TrimPrefix(c.Subject, "app:") }
func (c *caller) isApp() bool       { return strings.HasPrefix(c.Subject, "app:") }

type handler func(w http.ResponseWriter, r *http.Request, c *caller)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"error": code, "message": msg})
}

func fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, appw.ErrNotFound):
		writeErr(w, 404, "not_found", err.Error())
	case errors.Is(err, appw.ErrInvalidPackage), errors.Is(err, appw.ErrChecksum):
		writeErr(w, 422, "invalid_package", err.Error())
	case errors.Is(err, appw.ErrDowngrade):
		writeErr(w, 409, "downgrade", err.Error())
	case errors.Is(err, appw.ErrDownload):
		writeErr(w, 502, "download_failed", err.Error())
	default:
		writeErr(w, 500, "internal", err.Error())
	}
}

func decode(r *http.Request, v any) error {
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(v)
}

// route authenticates a request and checks that the caller holds perm
// ("" means any authenticated caller).
func (s *Server) route(perm string, h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if tok == "" && r.URL.Path == "/v1/events" { // EventSource cannot set headers
			tok = r.URL.Query().Get("token")
		}
		subject, ok := s.Auth.Verify(tok)
		if !ok {
			writeErr(w, 401, "unauthorized", "missing or invalid token")
			return
		}
		c := &caller{Subject: subject}
		switch {
		case subject == "shell" || subject == "cli":
			c.all = true
		case strings.HasPrefix(subject, "app:"):
			rec, err := s.Store.Get(c.appID())
			if err != nil {
				writeErr(w, 401, "unauthorized", "app is no longer installed")
				return
			}
			c.perms = map[string]bool{}
			for _, p := range rec.Permissions {
				c.perms[p] = true
			}
			// An app token is only valid from that app's own origin.
			if o := r.Header.Get("Origin"); o != "" {
				if u, err := url.Parse(o); err != nil || !originOfApp(u, c.appID()) {
					writeErr(w, 403, "forbidden", "token used from a different origin")
					return
				}
			}
		default:
			writeErr(w, 401, "unauthorized", "unknown token owner")
			return
		}
		if perm != "" && !c.has(perm) {
			writeErr(w, 403, "permission_denied", "this app did not declare the permission "+perm)
			return
		}
		h(w, r, c)
	}
}

func originOfApp(u *url.URL, id string) bool {
	got, ok := runtime.AppIDFromHost(u.Host)
	return ok && got == id
}

func (s *Server) corsAllowed(origin string) bool {
	if origin == s.APIOrigin {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	_, ok := runtime.AppIDFromHost(u.Host)
	_, aport, _ := net.SplitHostPort(s.AppsAddr)
	return ok && u.Scheme == "http" && u.Port() == aport
}

// Handler returns the HTTP handler of the whole API plus the shell UI.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/system/info", s.route("", s.info))
	mux.HandleFunc("GET /v1/me", s.route("", s.me))
	mux.HandleFunc("GET /v1/events", s.route("", s.events))

	mux.HandleFunc("GET /v1/apps", s.route("apps.list", s.listApps))
	mux.HandleFunc("GET /v1/apps/{id}", s.route("apps.list", s.getApp))
	mux.HandleFunc("POST /v1/apps/install", s.route("apps.manage", s.installApp))
	mux.HandleFunc("POST /v1/apps/{id}/update", s.route("apps.manage", s.updateApp))
	mux.HandleFunc("POST /v1/apps/{id}/launch", s.route("apps.manage", s.launchApp))
	mux.HandleFunc("DELETE /v1/apps/{id}", s.route("apps.manage", s.removeApp))

	// Install requests: any app may ask; the user decides in the shell.
	mux.HandleFunc("POST /v1/installs", s.route("", s.requestInstall))
	mux.HandleFunc("GET /v1/installs", s.route("", s.listInstalls))
	mux.HandleFunc("GET /v1/installs/{rid}", s.route("", s.getInstall))
	mux.HandleFunc("POST /v1/installs/{rid}/approve", s.route("", s.decideInstall(true)))
	mux.HandleFunc("POST /v1/installs/{rid}/deny", s.route("", s.decideInstall(false)))

	s.systemRoutes(mux)

	mux.HandleFunc("/shell/", s.shell)
	mux.HandleFunc("/{$}", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/shell/", http.StatusFound) })

	return s.guard(mux)
}

// guard rejects unexpected Host headers (DNS rebinding) and handles CORS.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(s.AllowedHosts) > 0 {
			ok := false
			for _, h := range s.AllowedHosts {
				ok = ok || h == r.Host
			}
			if !ok {
				http.Error(w, "unexpected host", http.StatusMisdirectedRequest)
				return
			}
		}
		if o := r.Header.Get("Origin"); o != "" && s.corsAllowed(o) {
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", o)
			h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			h.Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
			h.Add("Vary", "Origin")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) shell(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/shell/config.js" {
		cfg, _ := json.Marshal(map[string]any{
			"api": "", "token": s.Auth.Issue("shell"), "apiVersion": appw.APIVersion,
			"language": s.Language, "appsAddr": s.AppsAddr,
		})
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprintf(w, "window.__WEBONIUM__=%s;\n", cfg)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.StripPrefix("/shell/", http.FileServer(http.Dir(s.ShellDir))).ServeHTTP(w, r)
}

func (s *Server) info(w http.ResponseWriter, r *http.Request, c *caller) {
	host, _ := os.Hostname()
	writeJSON(w, 200, map[string]any{
		"name": "WeboniumOS", "version": s.Version, "apiVersion": appw.APIVersion,
		"hostname": host, "language": s.Language,
	})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request, c *caller) {
	perms := []string{}
	if c.all {
		perms = append(perms, "*")
	}
	for p := range c.perms {
		perms = append(perms, p)
	}
	sort.Strings(perms)
	writeJSON(w, 200, map[string]any{"subject": c.Subject, "permissions": perms})
}

func (s *Server) events(w http.ResponseWriter, r *http.Request, c *caller) {
	fl, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, 500, "internal", "streaming unsupported")
		return
	}
	ch, cancel := s.Events.Subscribe()
	defer cancel()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprint(w, ": connected\n\n")
	fl.Flush()
	tick := time.NewTicker(25 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
			fmt.Fprint(w, ": keepalive\n\n")
			fl.Flush()
		case e := <-ch:
			// Install prompts are for the shell only; apps hear about app changes.
			if !c.all && !(e.Name == "apps.changed" && c.has("apps.list")) {
				continue
			}
			data, _ := json.Marshal(e.Data)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e.Name, data)
			fl.Flush()
		}
	}
}
