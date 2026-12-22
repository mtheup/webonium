package system

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Network is the overall connection state.
type Network struct {
	Online      bool   `json:"online"`
	Type        string `json:"type,omitempty"`       // wifi, ethernet
	Connection  string `json:"connection,omitempty"` // network name
	WifiEnabled bool   `json:"wifiEnabled"`
}

// WifiNetwork is one visible Wi-Fi network.
type WifiNetwork struct {
	SSID     string `json:"ssid"`
	Signal   int    `json:"signal"` // 0..100
	Security string `json:"security"`
	Secured  bool   `json:"secured"`
	InUse    bool   `json:"inUse"`
}

// splitTerse splits one line of `nmcli -t` output. Colons and backslashes
// inside values are escaped by nmcli as \: and \\.
func splitTerse(line string) []string {
	var out []string
	var cur strings.Builder
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case c == '\\' && i+1 < len(line):
			i++
			cur.WriteByte(line[i])
		case c == ':':
			out = append(out, cur.String())
			cur.Reset()
		default:
			cur.WriteByte(c)
		}
	}
	return append(out, cur.String())
}

func (s *System) Network(ctx context.Context) (Network, error) {
	out, err := s.Run.Run(ctx, "", "nmcli", "-t", "-f", "TYPE,STATE,CONNECTION", "device", "status")
	if err != nil {
		return Network{}, err
	}
	var n Network
	for _, line := range strings.Split(out, "\n") {
		f := splitTerse(strings.TrimSpace(line))
		if len(f) < 3 || f[0] == "loopback" || !strings.HasPrefix(f[1], "connected") {
			continue
		}
		if !n.Online || f[0] == "ethernet" { // prefer showing the wired link
			n.Online, n.Type, n.Connection = true, f[0], f[2]
		}
	}
	if r, err := s.Run.Run(ctx, "", "nmcli", "radio", "wifi"); err == nil {
		n.WifiEnabled = strings.TrimSpace(r) == "enabled"
	}
	return n, nil
}

// WifiList lists visible networks, strongest first, one entry per name.
func (s *System) WifiList(ctx context.Context) ([]WifiNetwork, error) {
	out, err := s.Run.Run(ctx, "", "nmcli", "-t", "-f", "IN-USE,SSID,SIGNAL,SECURITY", "device", "wifi", "list")
	if err != nil {
		return nil, err
	}
	best := map[string]WifiNetwork{}
	for _, line := range strings.Split(out, "\n") {
		f := splitTerse(strings.TrimSpace(line))
		if len(f) < 4 || f[1] == "" {
			continue
		}
		sig, _ := strconv.Atoi(f[2])
		w := WifiNetwork{SSID: f[1], Signal: sig, Security: f[3], Secured: f[3] != "" && f[3] != "--", InUse: f[0] == "*"}
		if old, ok := best[w.SSID]; !ok || w.InUse || (!old.InUse && w.Signal > old.Signal) {
			best[w.SSID] = w
		}
	}
	list := make([]WifiNetwork, 0, len(best))
	for _, w := range best {
		list = append(list, w)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].InUse != list[j].InUse {
			return list[i].InUse
		}
		if list[i].Signal != list[j].Signal {
			return list[i].Signal > list[j].Signal
		}
		return list[i].SSID < list[j].SSID
	})
	return list, nil
}

// WifiConnect joins a network. password may be empty for open or already saved networks.
// Note: nmcli only accepts the password as an argument, so it is briefly visible
// to other processes on this machine; WeboniumOS is a single-user system.
func (s *System) WifiConnect(ctx context.Context, ssid, password string) error {
	if ssid == "" || len(ssid) > 32 || strings.HasPrefix(ssid, "-") || strings.ContainsAny(ssid, "\x00\n\r") {
		return fmt.Errorf("%w: invalid network name", ErrInvalid)
	}
	if len(password) > 63 || strings.ContainsAny(password, "\x00\n\r") {
		return fmt.Errorf("%w: invalid password", ErrInvalid)
	}
	args := []string{"device", "wifi", "connect", ssid}
	if password != "" {
		args = append(args, "password", password)
	}
	_, err := s.Run.Run(ctx, "", "nmcli", args...)
	return err
}

// WifiRadio turns the Wi-Fi radio on or off.
func (s *System) WifiRadio(ctx context.Context, on bool) error {
	v := "off"
	if on {
		v = "on"
	}
	_, err := s.Run.Run(ctx, "", "nmcli", "radio", "wifi", v)
	return err
}
