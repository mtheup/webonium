package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"weboniumos/internal/appw"
	"weboniumos/internal/runtime"
)

func buildApp(t *testing.T, id, version, perms string) string {
	t.Helper()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(`{"id":"`+id+`","name":"App","version":"`+version+`","permissions":[`+perms+`]}`), 0o644)
	os.WriteFile(filepath.Join(dir, "index.html"), []byte("<p>ok</p>"), 0o644)
	out := filepath.Join(t.TempDir(), "a.appw")
	if _, err := appw.Pack(dir, out); err != nil {
		t.Fatal(err)
	}
	return out
}

type env struct {
	t   *testing.T
	api *httptest.Server
	s   *Server
}

func newEnv(t *testing.T) *env {
	s := &Server{
		Store: appw.NewStore(t.TempDir(), ""), Auth: runtime.NewAuth(), Events: NewBroker(),
		AppsAddr: "127.0.0.1:7070", ShellDir: t.TempDir(), Version: "test",
	}
	ts := httptest.NewServer(s.Handler())
	s.APIOrigin = ts.URL
	t.Cleanup(ts.Close)
	return &env{t, ts, s}
}

func (e *env) do(method, path, subject string, body string) (int, map[string]any) {
	req, _ := http.NewRequest(method, e.api.URL+path, strings.NewReader(body))
	if subject != "" {
		req.Header.Set("Authorization", "Bearer "+e.s.Auth.Issue(subject))
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	var out map[string]any
	json.Unmarshal(data, &out)
	return resp.StatusCode, out
}

func serveFile(t *testing.T, f string) *httptest.Server {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, f) }))
	t.Cleanup(ts.Close)
	return ts
}

func TestAuthAndPermissions(t *testing.T) {
	e := newEnv(t)
	if code, _ := e.do("GET", "/v1/me", "", ""); code != 401 {
		t.Fatalf("no token must be 401, got %d", code)
	}
	if code, _ := e.do("GET", "/v1/me", "shell", ""); code != 200 {
		t.Fatalf("shell: %d", code)
	}
	// forged token
	req, _ := http.NewRequest("GET", e.api.URL+"/v1/me", nil)
	req.Header.Set("Authorization", "Bearer c2hlbGw.00")
	if resp, _ := http.DefaultClient.Do(req); resp.StatusCode != 401 {
		t.Fatal("forged token accepted")
	}
}

func TestInstallFlowWithApproval(t *testing.T) {
	e := newEnv(t)
	// A "store" app with no apps.manage permission asks to install another app.
	if _, err := e.s.Store.InstallFile(buildApp(t, "com.test.store", "1.0.0", `"network"`), "", ""); err != nil {
		t.Fatal(err)
	}
	pkg := serveFile(t, buildApp(t, "com.test.game", "1.0.0", `"storage"`))

	if code, _ := e.do("POST", "/v1/apps/install", "app:com.test.store", `{"url":"`+pkg.URL+`"}`); code != 403 {
		t.Fatalf("direct install without apps.manage must be 403, got %d", code)
	}
	code, req := e.do("POST", "/v1/installs", "app:com.test.store", `{"url":"`+pkg.URL+`"}`)
	if code != 202 || req["status"] != "pending" {
		t.Fatalf("request: %d %v", code, req)
	}
	rid := req["id"].(string)
	if _, err := e.s.Store.Get("com.test.game"); err == nil {
		t.Fatal("installed before the user approved")
	}
	if code, _ := e.do("POST", "/v1/installs/"+rid+"/approve", "app:com.test.store", ""); code != 403 {
		t.Fatalf("an app must not approve its own request, got %d", code)
	}
	if code, _ := e.do("GET", "/v1/installs/"+rid, "app:com.test.store", ""); code != 200 {
		t.Fatal("requester must see its request")
	}
	if code, _ := e.do("POST", "/v1/installs/"+rid+"/approve", "shell", ""); code != 200 {
		t.Fatal("shell approve failed")
	}
	if _, err := e.s.Store.Get("com.test.game"); err != nil {
		t.Fatal("not installed after approval")
	}
	_, got := e.do("GET", "/v1/installs/"+rid, "app:com.test.store", "")
	if got["status"] != "installed" {
		t.Fatalf("status %v", got["status"])
	}
}

func TestDenyDeletesDownload(t *testing.T) {
	e := newEnv(t)
	pkg := serveFile(t, buildApp(t, "com.test.game", "1.0.0", ""))
	_, req := e.do("POST", "/v1/installs", "shell", `{"url":"`+pkg.URL+`"}`)
	rid := req["id"].(string)
	e.do("POST", "/v1/installs/"+rid+"/deny", "shell", "")
	if _, err := e.s.Store.Get("com.test.game"); err == nil {
		t.Fatal("installed after deny")
	}
	if code, _ := e.do("POST", "/v1/installs/"+rid+"/approve", "shell", ""); code != 404 {
		t.Fatalf("approve after deny must fail, got %d", code)
	}
}

func TestDirectInstallUpdateRemove(t *testing.T) {
	e := newEnv(t)
	v1 := serveFile(t, buildApp(t, "com.test.a", "1.0.0", ""))
	if code, _ := e.do("POST", "/v1/apps/install", "cli", `{"url":"`+v1.URL+`"}`); code != 201 {
		t.Fatal("install failed")
	}
	other := serveFile(t, buildApp(t, "com.test.b", "1.0.0", ""))
	if code, _ := e.do("POST", "/v1/apps/com.test.a/update", "cli", `{"url":"`+other.URL+`"}`); code != 422 {
		t.Fatalf("updating with another app's package must fail, got %d", code)
	}
	if code, _ := e.do("DELETE", "/v1/apps/com.test.a", "cli", ""); code != 204 {
		t.Fatal("remove failed")
	}
	if code, _ := e.do("GET", "/v1/apps/com.test.a", "cli", ""); code != 404 {
		t.Fatal("still there")
	}
}

func TestAppOriginServing(t *testing.T) {
	e := newEnv(t)
	e.s.Store.InstallFile(buildApp(t, "com.test.a", "1.0.0", `"storage"`), "", "")
	as := &runtime.AppServer{Store: e.s.Store, Auth: e.s.Auth, APIOrigin: e.api.URL}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/", nil)
	req.Host = "com.test.a.apps.localhost:7070"
	as.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "ok") {
		t.Fatalf("index: %d %s", rec.Code, rec.Body.String())
	}
	if csp := rec.Header().Get("Content-Security-Policy"); strings.Contains(csp, "https:") {
		t.Fatalf("app without network permission must not reach the internet: %s", csp)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest("GET", "/../../manifest.json", nil)
	req.Host = "com.test.nope.apps.localhost:7070"
	as.ServeHTTP(rec, req)
	if rec.Code != 404 {
		t.Fatalf("unknown app: %d", rec.Code)
	}
}
