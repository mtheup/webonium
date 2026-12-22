package system

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

const sink = "@DEFAULT_AUDIO_SINK@"

// Audio is the state of the default output device. Volume is 0..1.
type Audio struct {
	Volume float64 `json:"volume"`
	Muted  bool    `json:"muted"`
}

// parseVolume reads wpctl output such as "Volume: 0.45" or "Volume: 0.45 [MUTED]".
func parseVolume(out string) (Audio, error) {
	f := strings.Fields(out)
	if len(f) < 2 || f[0] != "Volume:" {
		return Audio{}, fmt.Errorf("unexpected wpctl output %q", strings.TrimSpace(out))
	}
	v, err := strconv.ParseFloat(f[1], 64)
	if err != nil {
		return Audio{}, fmt.Errorf("unexpected wpctl output %q", strings.TrimSpace(out))
	}
	return Audio{Volume: v, Muted: strings.Contains(out, "[MUTED]")}, nil
}

func (s *System) Audio(ctx context.Context) (Audio, error) {
	out, err := s.Run.Run(ctx, "", "wpctl", "get-volume", sink)
	if err != nil {
		return Audio{}, err
	}
	return parseVolume(out)
}

// SetAudio changes volume (0..1) and/or mute. Nil means "leave as is".
func (s *System) SetAudio(ctx context.Context, volume *float64, muted *bool) (Audio, error) {
	if volume != nil {
		if *volume < 0 || *volume > 1 {
			return Audio{}, fmt.Errorf("%w: volume must be between 0 and 1", ErrInvalid)
		}
		if _, err := s.Run.Run(ctx, "", "wpctl", "set-volume", sink, strconv.FormatFloat(*volume, 'f', 2, 64)); err != nil {
			return Audio{}, err
		}
	}
	if muted != nil {
		v := "0"
		if *muted {
			v = "1"
		}
		if _, err := s.Run.Run(ctx, "", "wpctl", "set-mute", sink, v); err != nil {
			return Audio{}, err
		}
	}
	return s.Audio(ctx)
}
