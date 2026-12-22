package system

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Battery describes the main battery. Present is false on desktops and most VMs.
type Battery struct {
	Present  bool   `json:"present"`
	Percent  int    `json:"percent"`
	Status   string `json:"status"` // Charging, Discharging, Full, ...
	Charging bool   `json:"charging"`
}

func readTrim(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// Battery reads /sys/class/power_supply.
func (s *System) Battery() Battery {
	base := filepath.Join(s.SysFS, "class", "power_supply")
	entries, _ := os.ReadDir(base)
	for _, e := range entries {
		d := filepath.Join(base, e.Name())
		if readTrim(filepath.Join(d, "type")) != "Battery" || readTrim(filepath.Join(d, "scope")) == "Device" {
			continue // skip mains adapters and peripherals (mouse, headset)
		}
		pct, err := strconv.Atoi(readTrim(filepath.Join(d, "capacity")))
		if err != nil {
			continue
		}
		st := readTrim(filepath.Join(d, "status"))
		return Battery{Present: true, Percent: pct, Status: st, Charging: st == "Charging"}
	}
	return Battery{}
}

var powerActions = map[string]string{"poweroff": "poweroff", "reboot": "reboot", "suspend": "suspend"}

// PowerAction shuts down, restarts or suspends the machine through systemd.
func (s *System) PowerAction(ctx context.Context, action string) error {
	verb, ok := powerActions[action]
	if !ok {
		return fmt.Errorf("%w: action must be poweroff, reboot or suspend", ErrInvalid)
	}
	_, err := s.Run.Run(ctx, "", "systemctl", verb)
	return err
}
