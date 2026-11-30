package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

// TestMain points t.TempDir at the temp folder's real path. On macOS it
// sits behind a symlink (/var is /private/var), and git reports the real
// path, so tests would compare two spellings of one folder.
func TestMain(m *testing.M) {
	if dir, err := filepath.EvalSymlinks(os.TempDir()); err == nil {
		os.Setenv("TMPDIR", dir)
	}
	os.Exit(m.Run())
}
