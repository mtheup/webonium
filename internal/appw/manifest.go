// Package appw implements the .appw application package format of WeboniumOS:
// reading, validating, packing, downloading and installing apps.
package appw

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// APIVersion is the Webonium system API version implemented by this build.
const APIVersion = 1

var (
	idRe  = regexp.MustCompile(`^[a-z0-9]+(\.[a-z0-9][a-z0-9-]*)+$`)
	verRe = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)(-[0-9A-Za-z.-]+)?$`)
)

// Errors returned by this package. Use errors.Is to classify them.
var (
	ErrInvalidPackage = errors.New("invalid package")
	ErrChecksum       = errors.New("checksum mismatch")
	ErrDowngrade      = errors.New("a newer version is already installed")
	ErrNotFound       = errors.New("app not installed")
	ErrDownload       = errors.New("download failed")
)

// Permissions lists every permission an app may declare, with a description.
var Permissions = map[string]string{
	"storage":        "Keep its own data on this device",
	"notifications":  "Show notifications",
	"files.read":     "Read files you choose",
	"files.write":    "Save files you choose",
	"network":        "Connect to the internet",
	"network.manage": "Change Wi-Fi and network settings",
	"audio":          "Change volume and audio devices",
	"display":        "Change brightness and display settings",
	"power":          "Shut down, restart and suspend",
	"bluetooth":      "Manage Bluetooth devices",
	"clipboard":      "Read and write the clipboard",
	"apps.list":      "See which apps are installed",
	"apps.manage":    "Install, update, remove and launch apps without asking",
}

// LocalizedString is either a plain string or a language -> string map in JSON.
type LocalizedString map[string]string

func (l *LocalizedString) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		*l = LocalizedString{"en": s}
		return nil
	}
	var m map[string]string
	if err := json.Unmarshal(b, &m); err != nil {
		return errors.New("must be a string or an object of language -> text")
	}
	*l = m
	return nil
}

func baseLang(s string) string {
	s = strings.ToLower(strings.ReplaceAll(s, "_", "-"))
	return strings.SplitN(s, "-", 2)[0]
}

// Get returns the text for lang (e.g. "pt-BR"), falling back to the same base
// language, then English, then any available text.
func (l LocalizedString) Get(lang string) string {
	if v := l[lang]; v != "" {
		return v
	}
	keys := make([]string, 0, len(l))
	for k := range l {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if lang != "" {
		for _, k := range keys {
			if baseLang(k) == baseLang(lang) && l[k] != "" {
				return l[k]
			}
		}
	}
	if v := l["en"]; v != "" {
		return v
	}
	for _, k := range keys {
		if l[k] != "" {
			return l[k]
		}
	}
	return ""
}

// Window describes the default window of an app.
type Window struct {
	Width     int  `json:"width,omitempty"`
	Height    int  `json:"height,omitempty"`
	Resizable bool `json:"resizable,omitempty"`
}

// Manifest is the content of manifest.json inside a .appw.
type Manifest struct {
	ID            string          `json:"id"`
	Name          LocalizedString `json:"name"`
	Description   LocalizedString `json:"description,omitempty"`
	Version       string          `json:"version"`
	Publisher     string          `json:"publisher,omitempty"`
	Entry         string          `json:"entry"`
	Icon          string          `json:"icon,omitempty"`
	Window        *Window         `json:"window,omitempty"`
	Permissions   []string        `json:"permissions"`
	Categories    []string        `json:"categories,omitempty"`
	MinAPIVersion string          `json:"minApiVersion,omitempty"`
}

func safeRel(p string) (string, bool) {
	if p == "" || strings.ContainsAny(p, "\\\x00") || path.IsAbs(p) {
		return "", false
	}
	c := path.Clean(p)
	if c == "." || c == ".." || strings.HasPrefix(c, "../") {
		return "", false
	}
	return c, true
}

// ValidID reports whether id is a valid app id (reverse-DNS style, lowercase).
func ValidID(id string) bool { return len(id) <= 100 && idRe.MatchString(id) }

// Validate checks the manifest and fills in defaults.
func (m *Manifest) Validate() error {
	bad := func(format string, a ...any) error {
		return fmt.Errorf("%w: manifest: %s", ErrInvalidPackage, fmt.Sprintf(format, a...))
	}
	if !ValidID(m.ID) {
		return bad("id %q must look like com.example.app (lowercase, dot separated)", m.ID)
	}
	if m.Name.Get("en") == "" {
		return bad("name is required")
	}
	if !verRe.MatchString(m.Version) {
		return bad("version %q must look like 1.2.3", m.Version)
	}
	if m.Entry == "" {
		m.Entry = "index.html"
	}
	e, ok := safeRel(m.Entry)
	if !ok {
		return bad("entry %q is not a safe relative path", m.Entry)
	}
	m.Entry = e
	if m.Icon != "" {
		i, ok := safeRel(m.Icon)
		if !ok {
			return bad("icon %q is not a safe relative path", m.Icon)
		}
		m.Icon = i
	}
	seen := map[string]bool{}
	for _, p := range m.Permissions {
		if _, ok := Permissions[p]; !ok {
			return bad("unknown permission %q", p)
		}
		if seen[p] {
			return bad("duplicate permission %q", p)
		}
		seen[p] = true
	}
	if m.Permissions == nil {
		m.Permissions = []string{}
	}
	if m.MinAPIVersion != "" {
		n, err := strconv.Atoi(m.MinAPIVersion)
		if err != nil || n < 1 {
			return bad("minApiVersion %q must be a positive integer", m.MinAPIVersion)
		}
		if n > APIVersion {
			return bad("requires API version %d, this system provides %d", n, APIVersion)
		}
	}
	if w := m.Window; w != nil && (w.Width < 0 || w.Height < 0) {
		return bad("window size cannot be negative")
	}
	return nil
}

// CompareVersions compares x.y.z versions (pre-release tags are ignored).
func CompareVersions(a, b string) int {
	pa, pb := verRe.FindStringSubmatch(a), verRe.FindStringSubmatch(b)
	if pa == nil || pb == nil {
		return strings.Compare(a, b)
	}
	for i := 1; i <= 3; i++ {
		x, _ := strconv.Atoi(pa[i])
		y, _ := strconv.Atoi(pb[i])
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}
