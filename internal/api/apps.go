package api

import (
	"net/http"
	"os"

	"weboniumos/internal/appw"
	"weboniumos/internal/runtime"
)

// AppInfo is how an installed app is shown through the API.
type AppInfo struct {
	appw.Record
	URL     string `json:"url"`
	IconURL string `json:"iconUrl,omitempty"`
}

func (s *Server) info1(rec appw.Record) AppInfo {
	ai := AppInfo{Record: rec, URL: runtime.AppURL(rec.ID, s.AppsAddr)}
	if m, err := s.Store.Manifest(rec.ID); err == nil && m.Icon != "" {
		ai.IconURL = ai.URL + "__webonium/icon"
	}
	return ai
}

func (s *Server) listApps(w http.ResponseWriter, r *http.Request, c *caller) {
	recs, err := s.Store.List()
	if err != nil {
		fail(w, err)
		return
	}
	out := make([]AppInfo, 0, len(recs))
	for _, rec := range recs {
		out = append(out, s.info1(rec))
	}
	writeJSON(w, 200, out)
}

func (s *Server) getApp(w http.ResponseWriter, r *http.Request, c *caller) {
	rec, err := s.Store.Get(r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, s.info1(*rec))
}

type installBody struct {
	URL    string `json:"url"`
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// installFrom downloads (or opens) a package and installs it. If wantID is set
// the package must be that app (used for updates).
func (s *Server) installFrom(r *http.Request, c *caller, b installBody, wantID string) (*appw.Record, error) {
	file, source := b.Path, b.Path
	if b.Path != "" {
		if !c.all { // only the shell may read local files
			return nil, appw.ErrInvalidPackage
		}
	} else {
		f, err := s.Store.Fetch(r.Context(), b.URL, b.SHA256)
		if err != nil {
			return nil, err
		}
		defer os.Remove(f)
		file, source = f, b.URL
	}
	if wantID != "" {
		m, err := appw.Inspect(file)
		if err != nil {
			return nil, err
		}
		if m.ID != wantID {
			return nil, appw.ErrInvalidPackage
		}
	}
	rec, err := s.Store.InstallFile(file, source, b.SHA256)
	if err == nil {
		s.Events.Publish(Event{Name: "apps.changed", Data: map[string]string{"id": rec.ID, "change": "installed"}})
	}
	return rec, err
}

func (s *Server) installApp(w http.ResponseWriter, r *http.Request, c *caller) {
	var b installBody
	if err := decode(r, &b); err != nil || (b.URL == "") == (b.Path == "") {
		writeErr(w, 400, "bad_request", "send either url or path")
		return
	}
	rec, err := s.installFrom(r, c, b, "")
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 201, s.info1(*rec))
}

func (s *Server) updateApp(w http.ResponseWriter, r *http.Request, c *caller) {
	id := r.PathValue("id")
	if _, err := s.Store.Get(id); err != nil {
		fail(w, err)
		return
	}
	var b installBody
	if err := decode(r, &b); err != nil || (b.URL == "") == (b.Path == "") {
		writeErr(w, 400, "bad_request", "send either url or path")
		return
	}
	rec, err := s.installFrom(r, c, b, id)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, s.info1(*rec))
}

func (s *Server) launchApp(w http.ResponseWriter, r *http.Request, c *caller) {
	id := r.PathValue("id")
	if _, err := s.Store.Get(id); err != nil {
		fail(w, err)
		return
	}
	if err := runtime.Launch(s.Store, id, s.AppsAddr); err != nil {
		writeErr(w, 500, "launch_failed", err.Error())
		return
	}
	writeJSON(w, 202, map[string]string{"status": "launching"})
}

func (s *Server) removeApp(w http.ResponseWriter, r *http.Request, c *caller) {
	id := r.PathValue("id")
	if err := s.Store.Uninstall(id, r.URL.Query().Get("keepData") == "1"); err != nil {
		fail(w, err)
		return
	}
	s.Events.Publish(Event{Name: "apps.changed", Data: map[string]string{"id": id, "change": "removed"}})
	w.WriteHeader(http.StatusNoContent)
}
