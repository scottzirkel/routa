package services

import (
	"os"
	"os/exec"
	"path/filepath"

	"github.com/scottzirkel/routa/internal/paths"
)

// databaseRepairCommands is the command a database runs before it starts to
// clear stale runtime files, so a restart recovers on its own instead of
// failing against a lock its own crashed process left behind. Databases also
// get supervisor.DatabaseStartLimit, so one that still cannot start stops
// after a few quick failures and shows as failed in `routa doctor` instead
// of restarting forever. It is empty when routa's binary path cannot be
// resolved to an absolute path, since a service manager needs one.
func databaseRepairCommands(engine, version, instance string) [][]string {
	bin := routaBinaryPath()
	if bin == "" {
		return nil
	}
	args := []string{bin, "db", "repair", engine, version}
	if instance != "" {
		args = append(args, instance)
	}
	return [][]string{args}
}

// routaExecutable is swapped in tests.
var routaExecutable = os.Executable

func routaBinaryPath() string {
	bin, err := routaExecutable()
	if err != nil || bin == "" {
		bin, err = exec.LookPath("routa")
		if err != nil {
			return ""
		}
	}
	if resolved, err := filepath.EvalSymlinks(bin); err == nil {
		bin = paths.StableBinary(resolved)
	}
	if !filepath.IsAbs(bin) {
		return ""
	}
	return bin
}
