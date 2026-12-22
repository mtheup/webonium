package api

import (
	"errors"
	"net/http"

	"weboniumos/internal/system"
)

func failSys(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, system.ErrInvalid):
		writeErr(w, 400, "bad_request", err.Error())
	case errors.Is(err, system.ErrUnavailable):
		writeErr(w, 503, "unavailable", err.Error())
	default:
		writeErr(w, 500, "system_error", err.Error())
	}
}

// sys wraps a handler so it only runs when hardware access is configured.
func (s *Server) sys(h handler) handler {
	return func(w http.ResponseWriter, r *http.Request, c *caller) {
		if s.Sys == nil {
			writeErr(w, 501, "unavailable", "system access is not configured")
			return
		}
		h(w, r, c)
	}
}

func (s *Server) systemRoutes(mux *http.ServeMux) {
	// Permissions: audio, display, power, network.manage, notifications (see docs/appw.md).
	mux.HandleFunc("GET /v1/audio", s.route("audio", s.sys(s.getAudio)))
	mux.HandleFunc("POST /v1/audio", s.route("audio", s.sys(s.setAudio)))
	mux.HandleFunc("GET /v1/display", s.route("display", s.sys(s.getDisplay)))
	mux.HandleFunc("POST /v1/display", s.route("display", s.sys(s.setDisplay)))
	mux.HandleFunc("GET /v1/power", s.route("power", s.sys(s.getPower)))
	mux.HandleFunc("POST /v1/power/{action}", s.route("power", s.sys(s.powerAction)))
	mux.HandleFunc("GET /v1/network", s.route("network.manage", s.sys(s.getNetwork)))
	mux.HandleFunc("GET /v1/network/wifi", s.route("network.manage", s.sys(s.wifiList)))
	mux.HandleFunc("POST /v1/network/wifi/connect", s.route("network.manage", s.sys(s.wifiConnect)))
	mux.HandleFunc("POST /v1/network/wifi/radio", s.route("network.manage", s.sys(s.wifiRadio)))

	mux.HandleFunc("POST /v1/notifications", s.route("notifications", s.sys(s.notify)))
	// Reading and dismissing notifications is for the shell only: they are the user's.
	mux.HandleFunc("GET /v1/notifications", s.route("", s.sys(s.shellOnly(s.listNotes))))
	mux.HandleFunc("DELETE /v1/notifications", s.route("", s.sys(s.shellOnly(s.dismissNote))))
	mux.HandleFunc("DELETE /v1/notifications/{id}", s.route("", s.sys(s.shellOnly(s.dismissNote))))
}

func (s *Server) shellOnly(h handler) handler {
	return func(w http.ResponseWriter, r *http.Request, c *caller) {
		if !c.all {
			writeErr(w, 403, "permission_denied", "only the shell can do this")
			return
		}
		h(w, r, c)
	}
}

func (s *Server) getAudio(w http.ResponseWriter, r *http.Request, c *caller) {
	a, err := s.Sys.Audio(r.Context())
	if err != nil {
		failSys(w, err)
		return
	}
	writeJSON(w, 200, a)
}

func (s *Server) setAudio(w http.ResponseWriter, r *http.Request, c *caller) {
	var b struct {
		Volume *float64 `json:"volume"`
		Muted  *bool    `json:"muted"`
	}
	if err := decode(r, &b); err != nil || (b.Volume == nil && b.Muted == nil) {
		writeErr(w, 400, "bad_request", "send volume (0 to 1) and/or muted")
		return
	}
	a, err := s.Sys.SetAudio(r.Context(), b.Volume, b.Muted)
	if err != nil {
		failSys(w, err)
		return
	}
	writeJSON(w, 200, a)
}

func (s *Server) getDisplay(w http.ResponseWriter, r *http.Request, c *caller) {
	writeJSON(w, 200, s.Sys.Display(r.Context()))
}

func (s *Server) setDisplay(w http.ResponseWriter, r *http.Request, c *caller) {
	var b struct {
		Brightness *int `json:"brightness"`
	}
	if err := decode(r, &b); err != nil || b.Brightness == nil {
		writeErr(w, 400, "bad_request", "send brightness (1 to 100)")
		return
	}
	d, err := s.Sys.SetBrightness(r.Context(), *b.Brightness)
	if err != nil {
		failSys(w, err)
		return
	}
	writeJSON(w, 200, d)
}

func (s *Server) getPower(w http.ResponseWriter, r *http.Request, c *caller) {
	writeJSON(w, 200, map[string]any{"battery": s.Sys.Battery()})
}

func (s *Server) powerAction(w http.ResponseWriter, r *http.Request, c *caller) {
	if err := s.Sys.PowerAction(r.Context(), r.PathValue("action")); err != nil {
		failSys(w, err)
		return
	}
	writeJSON(w, 202, map[string]string{"status": "ok"})
}

func (s *Server) getNetwork(w http.ResponseWriter, r *http.Request, c *caller) {
	n, err := s.Sys.Network(r.Context())
	if err != nil {
		failSys(w, err)
		return
	}
	writeJSON(w, 200, n)
}

func (s *Server) wifiList(w http.ResponseWriter, r *http.Request, c *caller) {
	l, err := s.Sys.WifiList(r.Context())
	if err != nil {
		failSys(w, err)
		return
	}
	writeJSON(w, 200, l)
}

func (s *Server) wifiConnect(w http.ResponseWriter, r *http.Request, c *caller) {
	var b struct {
		SSID     string `json:"ssid"`
		Password string `json:"password"`
	}
	if err := decode(r, &b); err != nil {
		writeErr(w, 400, "bad_request", "send ssid and, if needed, password")
		return
	}
	if err := s.Sys.WifiConnect(r.Context(), b.SSID, b.Password); err != nil {
		failSys(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": "connected"})
}

func (s *Server) wifiRadio(w http.ResponseWriter, r *http.Request, c *caller) {
	var b struct {
		Enabled *bool `json:"enabled"`
	}
	if err := decode(r, &b); err != nil || b.Enabled == nil {
		writeErr(w, 400, "bad_request", "send enabled (true or false)")
		return
	}
	if err := s.Sys.WifiRadio(r.Context(), *b.Enabled); err != nil {
		failSys(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"enabled": *b.Enabled})
}

func (s *Server) notify(w http.ResponseWriter, r *http.Request, c *caller) {
	var b struct {
		Title string `json:"title"`
		Body  string `json:"body"`
	}
	if err := decode(r, &b); err != nil {
		writeErr(w, 400, "bad_request", "send title and body")
		return
	}
	n, err := s.Sys.Notes.Add(c.Subject, b.Title, b.Body)
	if err != nil {
		failSys(w, err)
		return
	}
	s.Events.Publish(Event{Name: "notification", Data: n})
	writeJSON(w, 201, n)
}

func (s *Server) listNotes(w http.ResponseWriter, r *http.Request, c *caller) {
	writeJSON(w, 200, s.Sys.Notes.List())
}

func (s *Server) dismissNote(w http.ResponseWriter, r *http.Request, c *caller) {
	s.Sys.Notes.Dismiss(r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}
