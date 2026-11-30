package services

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/scottzirkel/routa/internal/supervisor"
)

// TestMain runs these tests against the systemd layout on every system,
// since they write and read unit files under XDG_CONFIG_HOME/systemd/user.
// The launchd manager has its own tests in internal/supervisor.
func TestMain(m *testing.M) {
	supervisor.Use(supervisor.Systemd{})
	useRealTempDir()
	os.Exit(m.Run())
}

// useRealTempDir points t.TempDir at the temp folder's real path. On macOS
// it sits behind a symlink (/var is /private/var), and git and
// filepath.EvalSymlinks report the real path, so tests would compare two
// spellings of one folder.
func useRealTempDir() {
	if dir, err := filepath.EvalSymlinks(os.TempDir()); err == nil {
		os.Setenv("TMPDIR", dir)
	}
}
