package services

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/scottzirkel/routa/internal/paths"
	"github.com/scottzirkel/routa/internal/recipe"
	"github.com/scottzirkel/routa/internal/supervisor"
)

// EnsureInstance gets an instance of a service ready to start: it finds the
// program, writes the instance's files and unit from the recipe, and has the
// service manager reread its units. It does not start the instance.
//
// Services with setup only code can do, such as a database's first run,
// have their own Ensure instead.
func EnsureInstance(r *recipe.Recipe, inst recipe.Instance) error {
	if r.Instances != recipe.Single {
		if err := validateInstance(r, inst); err != nil {
			return err
		}
	}
	bin, err := findBinaryWith(r, inst.Version, exec.LookPath, commandOutput)
	if err != nil {
		return err
	}
	inst.Binary = bin
	if err := WriteInstanceFiles(r, inst); err != nil {
		return err
	}
	return supervisor.DaemonReload()
}

// findBinaryWith finds the program for a version of r: the program name
// for a single-copy service, or a candidate whose --version output matches
// for the others.
func findBinaryWith(r *recipe.Recipe, version string, lookPath lookPathFunc, output commandOutputFunc) (string, error) {
	if r.Instances == recipe.Single {
		bin, err := lookPath(r.Program.Name)
		if err != nil {
			return "", fmt.Errorf("missing required command %q. Install it with your system package manager", r.Program.Name)
		}
		return bin, nil
	}
	if err := validateVersionLabel(r.Title, version); err != nil {
		return "", err
	}
	return versionedCommand(r.Title+" binary", version, r.Candidates(version), []string{"--version"}, lookPath, output)
}

// WriteInstanceFiles writes inst's folders, files, and unit. inst.Binary
// must be set.
func WriteInstanceFiles(r *recipe.Recipe, inst recipe.Instance) error {
	if r.Instances != recipe.Single {
		if err := validateInstance(r, inst); err != nil {
			return err
		}
	}
	for _, label := range r.PortLabels() {
		if err := ValidateTCPPort(r.PortName(label), r.Port(inst, label)); err != nil {
			return err
		}
	}
	dirs := []string{r.DataDir(inst), paths.LogDir(), paths.RunDir()}
	for _, f := range r.Files {
		path, err := r.FilePath(f.ID, inst)
		if err != nil {
			return err
		}
		dirs = append(dirs, filepath.Dir(path))
	}
	for _, dir := range dirs {
		if err := ensureDir(dir); err != nil {
			return err
		}
	}
	for _, f := range r.Files {
		path, err := r.FilePath(f.ID, inst)
		if err != nil {
			return err
		}
		content, err := r.RenderFile(f.ID, inst)
		if err != nil {
			return err
		}
		mode, err := f.FileMode()
		if err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(content), mode); err != nil {
			return err
		}
	}
	spec, err := r.Spec(inst, preStartHook)
	if err != nil {
		return err
	}
	return supervisor.Write(spec)
}
