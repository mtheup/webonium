package runtime

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"weboniumos/internal/appw"
)

const appsSuffix = ".apps.localhost"

// AppServer serves every installed app on its own origin,
// http://<app-id>.apps.localhost:<port>/, so apps cannot read each other's data.
type AppServer struct {
	Store     *appw.Store
	Auth      *Auth
	APIOrigin string // e.g. http://127.0.0.1:7071
	SDKFile   string // path of webonium-sdk.js
	Language  string // default UI language, e.g. pt-BR
}

// AppURL returns the address an app is served from.
func AppURL(id, appsAddr string) string {
	_, port, err := net.SplitHostPort(appsAddr)
	if err != nil {
		port = "7070"
	}
	return fmt.Sprintf("http://%s%s:%s/", id, appsSuffix, port)
}

// AppIDFromHost extracts the app id from a Host header value.
func AppIDFromHost(host string) (string, bool) {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if !strings.HasSuffix(host, appsSuffix) {
		return "", false
	}
	id := strings.TrimSuffix(host, appsSuffix)
	return id, appw.ValidID(id)
}

func (s *AppServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id, ok := AppIDFromHost(r.Host)
	if !ok {
		http.Error(w, "unknown app origin", http.StatusMisdirectedRequest)
		return
	}
	rec, err := s.Store.Get(id)
	if err != nil {
		http.Error(w, "app not installed", http.StatusNotFound)
		return
	}
	man, err := s.Store.Manifest(id)
	if err != nil {
		http.Error(w, "broken app", http.StatusInternalServerError)
		return
	}
	hasNet := false
	for _, p := range rec.Permissions {
		if p == "network" {
			hasNet = true
		}
	}
	csp := "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self' " + s.APIOrigin
	if hasNet {
		csp = strings.Replace(csp, "img-src 'self'", "img-src 'self' https:", 1)
		csp += " https: wss:"
	}
	h := w.Header()
	h.Set("Content-Security-Policy", csp)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")

	p := path.Clean("/" + r.URL.Path)
	switch p {
	case "/__webonium/config.js":
		cfg, _ := json.Marshal(map[string]any{
			"appId": id, "api": s.APIOrigin, "token": s.Auth.Issue("app:" + id),
			"permissions": rec.Permissions, "apiVersion": appw.APIVersion, "language": s.Language,
		})
		h.Set("Content-Type", "text/javascript; charset=utf-8")
		h.Set("Cache-Control", "no-store")
		fmt.Fprintf(w, "window.__WEBONIUM__=%s;\n", cfg)
		return
	case "/__webonium/sdk.js":
		h.Set("Content-Type", "text/javascript; charset=utf-8")
		http.ServeFile(w, r, s.SDKFile)
		return
	case "/__webonium/icon":
		if man.Icon == "" {
			http.NotFound(w, r)
			return
		}
		h.Set("Access-Control-Allow-Origin", "*") // lets the shell show icons
		s.serve(w, r, s.Store.AppDir(id), "/"+man.Icon)
		return
	case "/":
		p = "/" + man.Entry
	}
	if strings.HasPrefix(p, "/__webonium/") {
		http.NotFound(w, r)
		return
	}
	h.Set("Cache-Control", "no-cache")
	s.serve(w, r, s.Store.AppDir(id), p)
}

func (s *AppServer) serve(w http.ResponseWriter, r *http.Request, root, p string) {
	full := filepath.Join(root, filepath.FromSlash(p))
	st, err := os.Stat(full)
	if err == nil && st.IsDir() {
		full = filepath.Join(full, "index.html")
		st, err = os.Stat(full)
	}
	if err != nil || st.IsDir() {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(full)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	http.ServeContent(w, r, st.Name(), st.ModTime(), f)
}
