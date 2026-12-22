package system

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// Display is the screen backlight. Available is false when there is none (desktop, VM).
type Display struct {
	Available  bool `json:"available"`
	Brightness int  `json:"brightness"` // percent
}

// parseBrightness reads `brightnessctl -m`: "intel_backlight,backlight,4800,50%,9600".
func parseBrightness(out string) (int, error) {
	f := strings.Split(strings.TrimSpace(out), ",")
	if len(f) < 4 {
		return 0, fmt.Errorf("unexpected brightnessctl output %q", strings.TrimSpace(out))
	}
	return strconv.Atoi(strings.TrimSuffix(f[3], "%"))
}

func (s *System) Display(ctx context.Context) Display {
	out, err := s.Run.Run(ctx, "", "brightnessctl", "-m")
	if err != nil {
		return Display{}
	}
	p, err := parseBrightness(out)
	if err != nil {
		return Display{}
	}
	return Display{Available: true, Brightness: p}
}

// SetBrightness sets the backlight in percent. The minimum is 1 so the screen cannot go black.
func (s *System) SetBrightness(ctx context.Context, percent int) (Display, error) {
	if percent < 1 || percent > 100 {
		return Display{}, fmt.Errorf("%w: brightness must be between 1 and 100", ErrInvalid)
	}
	if _, err := s.Run.Run(ctx, "", "brightnessctl", "set", fmt.Sprintf("%d%%", percent)); err != nil {
		return Display{}, err
	}
	return s.Display(ctx), nil
}
