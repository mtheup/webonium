package appw

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	maxManifestSize = 1 << 20
	maxFiles        = 10000
	maxFileSize     = 512 << 20
	maxTotalSize    = 1 << 30
)

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidPackage, fmt.Sprintf(format, a...))
}

// Inspect reads and validates the manifest of a .appw file without extracting it.
func Inspect(file string) (*Manifest, error) {
	r, err := zip.OpenReader(file)
	if err != nil {
		return nil, invalid("not a valid .appw (zip) file: %v", err)
	}
	defer r.Close()
	var m *Manifest
	names := map[string]bool{}
	for _, f := range r.File {
		names[strings.TrimSuffix(f.Name, "/")] = true
		if f.Name != "manifest.json" {
			continue
		}
		if f.UncompressedSize64 > maxManifestSize {
			return nil, invalid("manifest.json is too large")
		}
		rc, err := f.Open()
		if err != nil {
			return nil, invalid("cannot read manifest.json: %v", err)
		}
		data, err := io.ReadAll(io.LimitReader(rc, maxManifestSize+1))
		rc.Close()
		if err != nil || len(data) > maxManifestSize {
			return nil, invalid("cannot read manifest.json")
		}
		m = new(Manifest)
		if err := json.Unmarshal(data, m); err != nil {
			return nil, invalid("manifest.json: %v", err)
		}
	}
	if m == nil {
		return nil, invalid("manifest.json is missing")
	}
	if err := m.Validate(); err != nil {
		return nil, err
	}
	if !names[m.Entry] {
		return nil, invalid("entry file %q is not in the package", m.Entry)
	}
	if m.Icon != "" && !names[m.Icon] {
		return nil, invalid("icon file %q is not in the package", m.Icon)
	}
	return m, nil
}

// Pack builds a reproducible .appw from a source directory.
func Pack(srcDir, outFile string) (*Manifest, error) {
	data, err := os.ReadFile(filepath.Join(srcDir, "manifest.json"))
	if err != nil {
		return nil, invalid("manifest.json not found in %s", srcDir)
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, invalid("manifest.json: %v", err)
	}
	if err := m.Validate(); err != nil {
		return nil, err
	}
	absOut, _ := filepath.Abs(outFile)
	var files []string
	err = filepath.WalkDir(srcDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == srcDir {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		if abs, _ := filepath.Abs(p); abs == absOut || strings.HasSuffix(p, ".appw") {
			return nil
		}
		rel, _ := filepath.Rel(srcDir, p)
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	out, err := os.Create(outFile)
	if err != nil {
		return nil, err
	}
	zw := zip.NewWriter(out)
	stamp := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, rel := range files {
		h := &zip.FileHeader{Name: rel, Method: zip.Deflate, Modified: stamp}
		h.SetMode(0o644)
		w, err := zw.CreateHeader(h)
		if err != nil {
			out.Close()
			return nil, err
		}
		in, err := os.Open(filepath.Join(srcDir, filepath.FromSlash(rel)))
		if err != nil {
			out.Close()
			return nil, err
		}
		_, err = io.Copy(w, in)
		in.Close()
		if err != nil {
			out.Close()
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		out.Close()
		return nil, err
	}
	if err := out.Close(); err != nil {
		return nil, err
	}
	if _, err := Inspect(outFile); err != nil {
		os.Remove(outFile)
		return nil, err
	}
	return &m, nil
}

// Extract unpacks a .appw into dest (which must exist). It rejects path
// traversal, symlinks and archives that are suspiciously large.
func Extract(file, dest string) error {
	r, err := zip.OpenReader(file)
	if err != nil {
		return invalid("not a valid .appw (zip) file: %v", err)
	}
	defer r.Close()
	if len(r.File) > maxFiles {
		return invalid("too many files")
	}
	var total int64
	for _, f := range r.File {
		name, ok := safeRel(strings.TrimSuffix(f.Name, "/"))
		if !ok {
			return invalid("unsafe path %q", f.Name)
		}
		mode := f.Mode()
		target := filepath.Join(dest, filepath.FromSlash(name))
		if rel, err := filepath.Rel(dest, target); err != nil || strings.HasPrefix(rel, "..") {
			return invalid("unsafe path %q", f.Name)
		}
		if mode.IsDir() || strings.HasSuffix(f.Name, "/") {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if !mode.IsRegular() {
			return invalid("%q is not a regular file (symlinks are not allowed)", f.Name)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return invalid("cannot read %q: %v", f.Name, err)
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			rc.Close()
			return invalid("duplicate or unwritable entry %q", f.Name)
		}
		n, err := io.Copy(out, io.LimitReader(rc, maxFileSize+1))
		rc.Close()
		out.Close()
		if err != nil {
			return invalid("cannot extract %q: %v", f.Name, err)
		}
		total += n
		if n > maxFileSize || total > maxTotalSize {
			return invalid("package is too large when unpacked")
		}
	}
	return nil
}
