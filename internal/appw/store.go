package appw

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const maxDownload = 256 << 20

// Record is one installed app in the registry (installed.json).
type Record struct {
	ID          string          `json:"id"`
	Version     string          `json:"version"`
	Name        LocalizedString `json:"name"`
	Permissions []string        `json:"permissions"`
	Source      string          `json:"source,omitempty"`
	SHA256      string          `json:"sha256"`
	Signed      bool            `json:"signed"`
	InstalledAt time.Time       `json:"installedAt"`
	// Seq is the install order, shown as the "atomic number" in the launcher.
	Seq int `json:"seq"`
}

// Store manages installed apps below Root:
//
//	Root/installed.json   registry
//	Root/apps/<id>/       extracted app files (read-only for the app)
//	Root/profiles/<id>/   browser profile = the app's private data
//	Root/staging/         downloads and half-installed apps
type Store struct {
	Root       string
	DesktopDir string // where .desktop launchers are written; empty disables
	mu         sync.Mutex
}

func NewStore(root, desktopDir string) *Store { return &Store{Root: root, DesktopDir: desktopDir} }

// DefaultRoot is $XDG_DATA_HOME/webonium (usually ~/.local/share/webonium).
func DefaultRoot() string {
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "webonium")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "webonium")
}

// DefaultDesktopDir is where the user's .desktop launchers live.
func DefaultDesktopDir() string {
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "applications")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "applications")
}

func (s *Store) AppDir(id string) string     { return filepath.Join(s.Root, "apps", id) }
func (s *Store) ProfileDir(id string) string { return filepath.Join(s.Root, "profiles", id) }
func (s *Store) registry() string            { return filepath.Join(s.Root, "installed.json") }
func (s *Store) desktopFile(id string) string {
	return filepath.Join(s.DesktopDir, "webonium-"+id+".desktop")
}

func (s *Store) load() ([]Record, error) {
	data, err := os.ReadFile(s.registry())
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var recs []Record
	if err := json.Unmarshal(data, &recs); err != nil {
		return nil, fmt.Errorf("corrupt registry %s: %w", s.registry(), err)
	}
	return recs, nil
}

func (s *Store) save(recs []Record) error {
	sort.Slice(recs, func(i, j int) bool { return recs[i].Seq < recs[j].Seq })
	data, _ := json.MarshalIndent(recs, "", "  ")
	if err := os.MkdirAll(s.Root, 0o755); err != nil {
		return err
	}
	tmp := s.registry() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.registry())
}

// List returns installed apps in install order.
func (s *Store) List() ([]Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	recs, err := s.load()
	sort.Slice(recs, func(i, j int) bool { return recs[i].Seq < recs[j].Seq })
	return recs, err
}

// Get returns one installed app or ErrNotFound.
func (s *Store) Get(id string) (*Record, error) {
	recs, err := s.List()
	if err != nil {
		return nil, err
	}
	for i := range recs {
		if recs[i].ID == id {
			return &recs[i], nil
		}
	}
	return nil, ErrNotFound
}

// Manifest reads the manifest of an installed app.
func (s *Store) Manifest(id string) (*Manifest, error) {
	if !ValidID(id) {
		return nil, ErrNotFound
	}
	data, err := os.ReadFile(filepath.Join(s.AppDir(id), "manifest.json"))
	if err != nil {
		return nil, ErrNotFound
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	if err := m.Validate(); err != nil {
		return nil, err
	}
	return &m, nil
}

func hashFile(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// urlAllowed enforces https, except plain http to the local machine.
func urlAllowed(u *url.URL) error {
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		h := u.Hostname()
		if h == "localhost" || h == "127.0.0.1" || h == "::1" {
			return nil
		}
	}
	return fmt.Errorf("%w: only https:// addresses are allowed", ErrDownload)
}

// Fetch downloads a .appw into the staging area and returns its path. If
// wantSHA is not empty the download must match it. The caller removes the file.
func (s *Store) Fetch(ctx context.Context, rawURL, wantSHA string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("%w: invalid address", ErrDownload)
	}
	if err := urlAllowed(u); err != nil {
		return "", err
	}
	client := &http.Client{
		Timeout: 10 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 5 {
				return errors.New("too many redirects")
			}
			return urlAllowed(req.URL)
		},
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	req.Header.Set("User-Agent", "WeboniumOS-appw/1")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrDownload, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%w: server answered %s", ErrDownload, resp.Status)
	}
	if err := os.MkdirAll(filepath.Join(s.Root, "staging"), 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(filepath.Join(s.Root, "staging"), "dl-*.appw")
	if err != nil {
		return "", err
	}
	n, err := io.Copy(tmp, io.LimitReader(resp.Body, maxDownload+1))
	tmp.Close()
	if err != nil || n > maxDownload {
		os.Remove(tmp.Name())
		if err == nil {
			err = errors.New("file is larger than 256 MiB")
		}
		return "", fmt.Errorf("%w: %v", ErrDownload, err)
	}
	if wantSHA != "" {
		got, _ := hashFile(tmp.Name())
		if !strings.EqualFold(got, wantSHA) {
			os.Remove(tmp.Name())
			return "", fmt.Errorf("%w: expected %s, got %s", ErrChecksum, wantSHA, got)
		}
	}
	return tmp.Name(), nil
}

// InstallFile installs (or updates) an app from a local .appw file.
// source is remembered in the registry (usually the download URL).
func (s *Store) InstallFile(file, source, wantSHA string) (*Record, error) {
	m, err := Inspect(file)
	if err != nil {
		return nil, err
	}
	sum, err := hashFile(file)
	if err != nil {
		return nil, err
	}
	if wantSHA != "" && !strings.EqualFold(sum, wantSHA) {
		return nil, fmt.Errorf("%w: expected %s, got %s", ErrChecksum, wantSHA, sum)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	recs, err := s.load()
	if err != nil {
		return nil, err
	}
	idx, maxSeq := -1, 0
	for i, r := range recs {
		if r.ID == m.ID {
			idx = i
		}
		if r.Seq > maxSeq {
			maxSeq = r.Seq
		}
	}
	if idx >= 0 && CompareVersions(m.Version, recs[idx].Version) < 0 {
		return nil, fmt.Errorf("%w (%s)", ErrDowngrade, recs[idx].Version)
	}

	if err := os.MkdirAll(filepath.Join(s.Root, "staging"), 0o755); err != nil {
		return nil, err
	}
	stage, err := os.MkdirTemp(filepath.Join(s.Root, "staging"), "app-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stage)
	if err := Extract(file, stage); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(s.Root, "apps"), 0o755); err != nil {
		return nil, err
	}
	final, old := s.AppDir(m.ID), s.AppDir(m.ID)+".old"
	if _, err := os.Stat(final); err == nil {
		os.RemoveAll(old)
		if err := os.Rename(final, old); err != nil {
			return nil, err
		}
	}
	if err := os.Rename(stage, final); err != nil {
		if _, e := os.Stat(old); e == nil {
			os.Rename(old, final)
		}
		return nil, err
	}
	os.RemoveAll(old)
	os.Chmod(final, 0o755)

	rec := Record{
		ID: m.ID, Version: m.Version, Name: m.Name, Permissions: m.Permissions,
		Source: source, SHA256: sum, Signed: false, InstalledAt: time.Now().UTC(), Seq: maxSeq + 1,
	}
	if idx >= 0 {
		rec.Seq = recs[idx].Seq
		recs[idx] = rec
	} else {
		recs = append(recs, rec)
	}
	if err := s.save(recs); err != nil {
		return nil, err
	}
	s.writeDesktop(m)
	return &rec, nil
}

// InstallURL downloads and installs an app, like a Windows installer.
func (s *Store) InstallURL(ctx context.Context, rawURL, wantSHA string) (*Record, error) {
	f, err := s.Fetch(ctx, rawURL, wantSHA)
	if err != nil {
		return nil, err
	}
	defer os.Remove(f)
	return s.InstallFile(f, rawURL, "")
}

// Uninstall removes an app. Its private data is kept only if keepData is set.
func (s *Store) Uninstall(id string, keepData bool) error {
	if !ValidID(id) {
		return ErrNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	recs, err := s.load()
	if err != nil {
		return err
	}
	out := recs[:0]
	found := false
	for _, r := range recs {
		if r.ID == id {
			found = true
			continue
		}
		out = append(out, r)
	}
	if !found {
		return ErrNotFound
	}
	if err := s.save(out); err != nil {
		return err
	}
	os.RemoveAll(s.AppDir(id))
	if !keepData {
		os.RemoveAll(s.ProfileDir(id))
	}
	if s.DesktopDir != "" {
		os.Remove(s.desktopFile(id))
	}
	return nil
}

func (s *Store) writeDesktop(m *Manifest) {
	if s.DesktopDir == "" {
		return
	}
	var b strings.Builder
	b.WriteString("[Desktop Entry]\nType=Application\n")
	b.WriteString("Name=" + m.Name.Get("en") + "\n")
	langs := make([]string, 0, len(m.Name))
	for k := range m.Name {
		langs = append(langs, k)
	}
	sort.Strings(langs)
	for _, k := range langs {
		if k != "en" {
			b.WriteString("Name[" + strings.ReplaceAll(k, "-", "_") + "]=" + m.Name[k] + "\n")
		}
	}
	if d := m.Description.Get("en"); d != "" {
		b.WriteString("Comment=" + d + "\n")
	}
	b.WriteString("Exec=webonium app launch " + m.ID + "\n")
	if m.Icon != "" {
		b.WriteString("Icon=" + filepath.Join(s.AppDir(m.ID), filepath.FromSlash(m.Icon)) + "\n")
	}
	if len(m.Categories) > 0 {
		b.WriteString("Categories=" + strings.Join(m.Categories, ";") + ";\n")
	}
	b.WriteString("X-Webonium-App=" + m.ID + "\n")
	if err := os.MkdirAll(s.DesktopDir, 0o755); err == nil {
		os.WriteFile(s.desktopFile(m.ID), []byte(b.String()), 0o644)
	}
}
