package api

import (
	"context"
	"strings"
	"testing"

	"weboniumos/internal/system"
)

type recRunner struct{ calls []string }

func (r *recRunner) Run(_ context.Context, _ string, name string, args ...string) (string, error) {
	cmd := name + " " + strings.Join(args, " ")
	r.calls = append(r.calls, cmd)
	if strings.HasPrefix(cmd, "wpctl get-volume") {
		return "Volume: 0.30\n", nil
	}
	return "", nil
}

func TestSystemPermissions(t *testing.T) {
	e := newEnv(t)
	rr := &recRunner{}
	e.s.Sys = &system.System{Run: rr, SysFS: t.TempDir(), Notes: system.NewNotifications()}
	e.s.Store.InstallFile(buildApp(t, "com.test.player", "1.0.0", `"audio","notifications"`), "", "")
	e.s.Store.InstallFile(buildApp(t, "com.test.plain", "1.0.0", ``), "", "")

	if code, body := e.do("GET", "/v1/audio", "app:com.test.player", ""); code != 200 || body["volume"] != 0.3 {
		t.Fatalf("audio read: %d %v", code, body)
	}
	if code, _ := e.do("POST", "/v1/audio", "app:com.test.player", `{"volume":0.8}`); code != 200 {
		t.Fatal("audio write")
	}
	for _, c := range []struct{ method, path, body string }{
		{"GET", "/v1/audio", ""}, {"POST", "/v1/power/poweroff", ""}, {"GET", "/v1/network", ""},
		{"POST", "/v1/display", `{"brightness":50}`}, {"POST", "/v1/notifications", `{"title":"x"}`},
	} {
		if code, _ := e.do(c.method, c.path, "app:com.test.plain", c.body); code != 403 {
			t.Errorf("%s %s without permission must be 403, got %d", c.method, c.path, code)
		}
	}
	// the player has audio but not power
	if code, _ := e.do("POST", "/v1/power/poweroff", "app:com.test.player", ""); code != 403 {
		t.Fatal("power needs its own permission")
	}
	for _, call := range rr.calls {
		if strings.Contains(call, "systemctl") {
			t.Fatalf("a refused request must not run anything: %v", rr.calls)
		}
	}
	if code, _ := e.do("POST", "/v1/power/poweroff", "shell", ""); code != 202 {
		t.Fatal("shell may shut down")
	}
	if rr.calls[len(rr.calls)-1] != "systemctl poweroff" {
		t.Fatalf("%v", rr.calls)
	}
	if code, _ := e.do("POST", "/v1/power/format-disk", "shell", ""); code != 400 {
		t.Fatalf("unknown power action must be 400, got %d", code)
	}
}

func TestNotificationsAreForTheShell(t *testing.T) {
	e := newEnv(t)
	e.s.Sys = &system.System{Run: &recRunner{}, SysFS: t.TempDir(), Notes: system.NewNotifications()}
	e.s.Store.InstallFile(buildApp(t, "com.test.chat", "1.0.0", `"notifications"`), "", "")
	ch, cancel := e.s.Events.Subscribe()
	defer cancel()
	if code, _ := e.do("POST", "/v1/notifications", "app:com.test.chat", `{"title":"Oi","body":"Nova mensagem"}`); code != 201 {
		t.Fatal("send notification")
	}
	if ev := <-ch; ev.Name != "notification" {
		t.Fatalf("event %v", ev)
	}
	if code, _ := e.do("GET", "/v1/notifications", "app:com.test.chat", ""); code != 403 {
		t.Fatal("apps must not read the user's notifications")
	}
	if len(e.s.Sys.Notes.List()) != 1 {
		t.Fatal("not stored")
	}
	if code, _ := e.do("POST", "/v1/notifications", "app:com.test.chat", `{"title":""}`); code != 400 {
		t.Fatal("empty title must be 400")
	}
}

func TestSystemNotConfigured(t *testing.T) {
	e := newEnv(t)
	if code, _ := e.do("GET", "/v1/audio", "shell", ""); code != 501 {
		t.Fatalf("expected 501, got %d", code)
	}
}
