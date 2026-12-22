package system

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeRunner answers commands from a table and records what was run.
type fakeRunner struct {
	out   map[string]string
	err   map[string]error
	calls []string
}

func (f *fakeRunner) Run(_ context.Context, _ string, name string, args ...string) (string, error) {
	cmd := name + " " + strings.Join(args, " ")
	f.calls = append(f.calls, cmd)
	if e, ok := f.err[cmd]; ok {
		return "", e
	}
	return f.out[cmd], nil
}

func newSys(f *fakeRunner) *System {
	return &System{Run: f, SysFS: "/nonexistent", Notes: NewNotifications()}
}

func TestBattery(t *testing.T) {
	root := t.TempDir()
	put := func(dir, file, val string) {
		os.MkdirAll(filepath.Join(root, "class/power_supply", dir), 0o755)
		os.WriteFile(filepath.Join(root, "class/power_supply", dir, file), []byte(val+"\n"), 0o644)
	}
	put("AC", "type", "Mains")
	put("hid-mouse", "type", "Battery")
	put("hid-mouse", "scope", "Device")
	put("hid-mouse", "capacity", "5")
	put("BAT0", "type", "Battery")
	put("BAT0", "capacity", "73")
	put("BAT0", "status", "Charging")
	s := &System{SysFS: root}
	b := s.Battery()
	if !b.Present || b.Percent != 73 || !b.Charging {
		t.Fatalf("%+v", b)
	}
	if (&System{SysFS: t.TempDir()}).Battery().Present {
		t.Fatal("no battery must report present=false")
	}
}

func TestPowerWhitelist(t *testing.T) {
	f := &fakeRunner{}
	s := newSys(f)
	if err := s.PowerAction(context.Background(), "poweroff"); err != nil || f.calls[0] != "systemctl poweroff" {
		t.Fatalf("%v %v", err, f.calls)
	}
	if err := s.PowerAction(context.Background(), "rm -rf /"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected invalid, got %v", err)
	}
	if len(f.calls) != 1 {
		t.Fatal("an invalid action must not run anything")
	}
}

func TestAudio(t *testing.T) {
	f := &fakeRunner{out: map[string]string{"wpctl get-volume @DEFAULT_AUDIO_SINK@": "Volume: 0.45 [MUTED]\n"}}
	s := newSys(f)
	a, err := s.Audio(context.Background())
	if err != nil || a.Volume != 0.45 || !a.Muted {
		t.Fatalf("%v %+v", err, a)
	}
	v, m := 0.5, false
	if _, err := s.SetAudio(context.Background(), &v, &m); err != nil {
		t.Fatal(err)
	}
	want := []string{"wpctl set-volume @DEFAULT_AUDIO_SINK@ 0.50", "wpctl set-mute @DEFAULT_AUDIO_SINK@ 0"}
	if f.calls[1] != want[0] || f.calls[2] != want[1] {
		t.Fatalf("%v", f.calls)
	}
	bad := 1.7
	if _, err := s.SetAudio(context.Background(), &bad, nil); !errors.Is(err, ErrInvalid) {
		t.Fatal("volume above 1 must be refused")
	}
}

func TestDisplay(t *testing.T) {
	f := &fakeRunner{out: map[string]string{"brightnessctl -m": "intel_backlight,backlight,4800,50%,9600\n"}}
	s := newSys(f)
	if d := s.Display(context.Background()); !d.Available || d.Brightness != 50 {
		t.Fatalf("%+v", d)
	}
	if _, err := s.SetBrightness(context.Background(), 0); !errors.Is(err, ErrInvalid) {
		t.Fatal("0% would turn the screen black and must be refused")
	}
	f2 := &fakeRunner{err: map[string]error{"brightnessctl -m": ErrUnavailable}}
	if newSys(f2).Display(context.Background()).Available {
		t.Fatal("no backlight must report available=false")
	}
}

func TestNetworkParsing(t *testing.T) {
	f := &fakeRunner{out: map[string]string{
		"nmcli -t -f TYPE,STATE,CONNECTION device status": "loopback:connected (externally):lo\nwifi:connected:Casa\\:5G\nethernet:unavailable:--\n",
		"nmcli radio wifi": "enabled\n",
		"nmcli -t -f IN-USE,SSID,SIGNAL,SECURITY device wifi list": " :Vizinho:40:WPA2\n*:Casa\\:5G:80:WPA2\n :Casa\\:5G:60:WPA2\n :Cafe:90:\n ::70:WPA2\n",
	}}
	s := newSys(f)
	n, err := s.Network(context.Background())
	if err != nil || !n.Online || n.Type != "wifi" || n.Connection != "Casa:5G" || !n.WifiEnabled {
		t.Fatalf("%v %+v", err, n)
	}
	l, err := s.WifiList(context.Background())
	if err != nil || len(l) != 3 {
		t.Fatalf("%v %+v", err, l)
	}
	if l[0].SSID != "Casa:5G" || !l[0].InUse || l[1].SSID != "Cafe" || l[1].Secured || l[2].SSID != "Vizinho" {
		t.Fatalf("wrong order or content: %+v", l)
	}
}

func TestWifiConnectValidation(t *testing.T) {
	f := &fakeRunner{}
	s := newSys(f)
	for _, ssid := range []string{"", "-evil", strings.Repeat("a", 33), "a\nb"} {
		if err := s.WifiConnect(context.Background(), ssid, ""); !errors.Is(err, ErrInvalid) {
			t.Errorf("ssid %q must be refused", ssid)
		}
	}
	if len(f.calls) != 0 {
		t.Fatal("nothing may run for invalid input")
	}
	if err := s.WifiConnect(context.Background(), "Casa", "segredo123"); err != nil {
		t.Fatal(err)
	}
	if f.calls[0] != "nmcli device wifi connect Casa password segredo123" {
		t.Fatalf("%v", f.calls)
	}
}

func TestNotifications(t *testing.T) {
	n := NewNotifications()
	if _, err := n.Add("a", "", "x"); !errors.Is(err, ErrInvalid) {
		t.Fatal("empty title must be refused")
	}
	for i := 0; i < 60; i++ {
		n.Add("a", "t", "")
	}
	if len(n.List()) != maxNotifications {
		t.Fatal("must keep only the latest 50")
	}
	first := n.List()[0]
	n.Dismiss(first.ID)
	if len(n.List()) != maxNotifications-1 {
		t.Fatal("dismiss failed")
	}
	n.Dismiss("")
	if len(n.List()) != 0 {
		t.Fatal("clear failed")
	}
}
