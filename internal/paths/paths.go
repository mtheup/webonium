// Package paths holds locations shared by the daemon and the CLI.
package paths

import (
	"fmt"
	"os"
	"path/filepath"
)

// RuntimeDir is where the daemon leaves the CLI token (readable only by the user).
func RuntimeDir() string {
	if d := os.Getenv("XDG_RUNTIME_DIR"); d != "" {
		return filepath.Join(d, "webonium")
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("webonium-%d", os.Getuid()))
}
