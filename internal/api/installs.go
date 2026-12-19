package api

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"os"
	"sync"
	"time"

	"weboniumos/internal/appw"
	"weboniumos/internal/runtime"
)

// An install request is the "Do you want to install this app?" step. Any app
// (or web page running as an app) may ask to install a .appw; the package is
// downloaded and inspected, the shell shows its name and permissions, and
// nothing is installed until the user approves.

const (
	pendingTTL  = 10 * time.Minute
	maxPending  = 5
	finishedTTL = 5 * time.Minute
)

type installReq struct {
	ID          string     `json:"id"`
	Status      string     `json:"status"` // pending | installed | denied | failed
	Error       string     `json:"error,omitempty"`
	RequestedBy string     `json:"requestedBy"`
	Source      string     `json:"source"`
	App         appSummary `json:"app"`
	Update      bool       `json:"update"`
	Created     time.Time  `json:"created"`
	file        string
}

type appSummary struct {
	ID          string               `json:"id"`
	Name        appw.LocalizedString `json:"name"`
	Description appw.LocalizedString `json:"description,omitempty"`
	Version     string               `json:"version"`
	Publisher   string               `json:"publisher,omitempty"`
	Permissions []string             `json:"permissions"`
}

type installs struct {
	mu   sync.Mutex
	reqs map[string]*installReq
}

func newID() string {
	b := make([]byte, 12)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// gc drops old requests and their downloaded files. Caller holds the lock.
func (in *installs) gc() {
	now := time.Now()
	for id, r := range in.reqs {
		ttl := finishedTTL
		if r.Status == "pending" {
			ttl = pendingTTL
		}
		if now.Sub(r.Created) > ttl {
			if r.file != "" {
				os.Remove(r.file)
			}
			delete(in.reqs, id)
		}
	}
}

func (s *Server) requestInstall(w http.ResponseWriter, r *http.Request, c *caller) {
	var b installBody
	if err := decode(r, &b); err != nil || b.URL == "" || b.Path != "" {
		writeErr(w, 400, "bad_request", "send a url")
		return
	}
	s.installs.mu.Lock()
	s.installs.gc()
	n := 0
	for _, q := range s.installs.reqs {
		if q.Status == "pending" && q.RequestedBy == c.Subject {
			n++
		}
	}
	s.installs.mu.Unlock()
	if n >= maxPending {
		writeErr(w, 429, "too_many", "too many install requests waiting for the user")
		return
	}
	file, err := s.Store.Fetch(r.Context(), b.URL, b.SHA256)
	if err != nil {
		fail(w, err)
		return
	}
	m, err := appw.Inspect(file)
	if err != nil {
		os.Remove(file)
		fail(w, err)
		return
	}
	_, getErr := s.Store.Get(m.ID)
	req := &installReq{
		ID: newID(), Status: "pending", RequestedBy: c.Subject, Source: b.URL,
		Created: time.Now(), file: file, Update: getErr == nil,
		App: appSummary{ID: m.ID, Name: m.Name, Description: m.Description, Version: m.Version,
			Publisher: m.Publisher, Permissions: m.Permissions},
	}
	s.installs.mu.Lock()
	if s.installs.reqs == nil {
		s.installs.reqs = map[string]*installReq{}
	}
	s.installs.reqs[req.ID] = req
	s.installs.mu.Unlock()
	s.Events.Publish(Event{Name: "install.requested", Data: req})
	writeJSON(w, 202, req)
}

func (s *Server) listInstalls(w http.ResponseWriter, r *http.Request, c *caller) {
	if !c.all {
		writeErr(w, 403, "permission_denied", "only the shell can list install requests")
		return
	}
	s.installs.mu.Lock()
	defer s.installs.mu.Unlock()
	s.installs.gc()
	out := []*installReq{}
	for _, q := range s.installs.reqs {
		if q.Status == "pending" {
			out = append(out, q)
		}
	}
	writeJSON(w, 200, out)
}

func (s *Server) getInstall(w http.ResponseWriter, r *http.Request, c *caller) {
	s.installs.mu.Lock()
	defer s.installs.mu.Unlock()
	q := s.installs.reqs[r.PathValue("rid")]
	if q == nil || (!c.all && q.RequestedBy != c.Subject) {
		writeErr(w, 404, "not_found", "no such install request")
		return
	}
	writeJSON(w, 200, q)
}

func (s *Server) decideInstall(approve bool) handler {
	return func(w http.ResponseWriter, r *http.Request, c *caller) {
		if !c.all {
			writeErr(w, 403, "permission_denied", "only the user (through the shell) can decide")
			return
		}
		s.installs.mu.Lock()
		q := s.installs.reqs[r.PathValue("rid")]
		if q == nil || q.Status != "pending" {
			s.installs.mu.Unlock()
			writeErr(w, 404, "not_found", "no pending install request")
			return
		}
		file := q.file
		q.file = ""
		if !approve {
			q.Status = "denied"
			s.installs.mu.Unlock()
			os.Remove(file)
			writeJSON(w, 200, q)
			return
		}
		s.installs.mu.Unlock()

		rec, err := s.Store.InstallFile(file, q.Source, "")
		os.Remove(file)
		s.installs.mu.Lock()
		if err != nil {
			q.Status, q.Error = "failed", err.Error()
		} else {
			q.Status = "installed"
		}
		s.installs.mu.Unlock()
		if err != nil {
			fail(w, err)
			return
		}
		s.Events.Publish(Event{Name: "apps.changed", Data: map[string]string{"id": rec.ID, "change": "installed"}})
		writeJSON(w, 200, map[string]any{"request": q, "app": AppInfo{Record: *rec, URL: runtime.AppURL(rec.ID, s.AppsAddr)}})
	}
}
