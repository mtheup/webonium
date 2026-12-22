// Package system gives the Webonium API access to the machine: power, sound,
// network, screen brightness and notifications. Hardware is reached through the
// standard Debian tools (wpctl, nmcli, brightnessctl, systemctl) via a Runner,
// so everything can be tested without real hardware.
package system

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

var (
	// ErrInvalid means the caller sent a value that is not acceptable.
	ErrInvalid = errors.New("invalid value")
	// ErrUnavailable means this machine cannot do it (no tool, no device).
	ErrUnavailable = errors.New("not available on this device")
)

// Runner runs an external command and returns its standard output.
type Runner interface {
	Run(ctx context.Context, stdin, name string, args ...string) (string, error)
}

// ExecRunner is the real Runner. Commands are started without a shell.
type ExecRunner struct{ Timeout time.Duration }

func (e ExecRunner) Run(ctx context.Context, stdin, name string, args ...string) (string, error) {
	to := e.Timeout
	if to == 0 {
		to = 15 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, to)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = err.Error()
		}
		if errors.Is(err, exec.ErrNotFound) {
			return "", fmt.Errorf("%w: %s is not installed", ErrUnavailable, name)
		}
		return "", fmt.Errorf("%s: %s", name, msg)
	}
	return out.String(), nil
}

// System is the entry point to all modules.
type System struct {
	Run   Runner
	SysFS string // normally /sys; changed in tests
	Notes *Notifications
}

func New() *System {
	return &System{Run: ExecRunner{}, SysFS: "/sys", Notes: NewNotifications()}
}
