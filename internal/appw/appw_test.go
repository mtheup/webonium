package appw

import (
	"archive/zip"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func makeApp(t *testing.T, version string) (dir string) {
	t.Helper()
	dir = t.TempDir()
	os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(`{
	  "id":"com.test.notes","name":{"pt-BR":"Notas","en":"Notes"},"version":"`+version+`",
	  "entry":"index.html","icon":"icon.png","permissions":["storage","network"]}`), 0o644)
	os.WriteFile(filepath.Join(dir, "index.html"), []byte("<h1>hi</h1>"), 0o644)
	os.WriteFile(filepath.Join(dir, "icon.png"), []byte("png"), 0o644)
	return dir
}

func pack(t *testing.T, version string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "notes.appw")
	if _, err := Pack(makeApp(t, version), out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestLocalizedGet(t *testing.T) {
	l := LocalizedString{"en": "Notes", "pt-BR": "Notas"}
	if l.Get("pt-BR") != "Notas" || l.Get("pt") != "Notas" || l.Get("fr") != "Notes" {
		t.Fatal("localization fallback broken")
	}
}

func TestValidate(t *testing.T) {
	for _, m := range []Manifest{
		{ID: "Bad", Name: LocalizedString{"en": "x"}, Version: "1.0.0"},
		{ID: "com.a.b", Name: LocalizedString{"en": "x"}, Version: "1"},
		{ID: "com.a.b", Name: LocalizedString{"en": "x"}, Version: "1.0.0", Entry: "../x"},
		{ID: "com.a.b", Name: LocalizedString{"en": "x"}, Version: "1.0.0", Permissions: []string{"root"}},
		{ID: "com.a.b", Name: LocalizedString{"en": "x"}, Version: "1.0.0", MinAPIVersion: "99"},
	} {
		if err := m.Validate(); !errors.Is(err, ErrInvalidPackage) {
			t.Errorf("expected invalid for %+v, got %v", m, err)
		}
	}
}

func TestInstallUpdateUninstall(t *testing.T) {
	s := NewStore(t.TempDir(), t.TempDir())
	rec, err := s.InstallFile(pack(t, "1.0.0"), "", "")
	if err != nil || rec.Seq != 1 {
		t.Fatalf("install: %v %+v", err, rec)
	}
	if _, err := os.Stat(filepath.Join(s.AppDir("com.test.notes"), "index.html")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.desktopFile("com.test.notes")); err != nil {
		t.Fatal("desktop launcher missing")
	}
	if rec, err = s.InstallFile(pack(t, "1.1.0"), "", ""); err != nil || rec.Seq != 1 || rec.Version != "1.1.0" {
		t.Fatalf("update: %v %+v", err, rec)
	}
	if _, err := s.InstallFile(pack(t, "1.0.5"), "", ""); !errors.Is(err, ErrDowngrade) {
		t.Fatalf("expected downgrade error, got %v", err)
	}
	if err := s.Uninstall("com.test.notes", false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get("com.test.notes"); !errors.Is(err, ErrNotFound) {
		t.Fatal("still installed")
	}
	if _, err := os.Stat(s.AppDir("com.test.notes")); !os.IsNotExist(err) {
		t.Fatal("files left behind")
	}
}

func TestChecksum(t *testing.T) {
	s := NewStore(t.TempDir(), "")
	if _, err := s.InstallFile(pack(t, "1.0.0"), "", "deadbeef"); !errors.Is(err, ErrChecksum) {
		t.Fatalf("expected checksum error, got %v", err)
	}
}

func TestZipSlipAndSymlink(t *testing.T) {
	for name, hdr := range map[string]*zip.FileHeader{
		"slip": {Name: "../evil.txt"},
		"abs":  {Name: "/etc/evil"},
		"symlink": func() *zip.FileHeader {
			h := &zip.FileHeader{Name: "link"}
			h.SetMode(os.ModeSymlink | 0o777)
			return h
		}(),
	} {
		f := filepath.Join(t.TempDir(), "x.appw")
		out, _ := os.Create(f)
		zw := zip.NewWriter(out)
		w, _ := zw.CreateHeader(hdr)
		w.Write([]byte("x"))
		zw.Close()
		out.Close()
		if err := Extract(f, t.TempDir()); !errors.Is(err, ErrInvalidPackage) {
			t.Errorf("%s: expected rejection, got %v", name, err)
		}
	}
}

func TestInstallURL(t *testing.T) {
	file := pack(t, "2.0.0")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, file)
	}))
	defer srv.Close()
	s := NewStore(t.TempDir(), "")
	rec, err := s.InstallURL(context.Background(), srv.URL+"/notes.appw", "")
	if err != nil || rec.Version != "2.0.0" || rec.Source == "" {
		t.Fatalf("%v %+v", err, rec)
	}
	if _, err := s.InstallURL(context.Background(), "http://example.com/x.appw", ""); !errors.Is(err, ErrDownload) {
		t.Fatalf("plain http to a remote host must be refused, got %v", err)
	}
}
