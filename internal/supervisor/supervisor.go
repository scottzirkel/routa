package supervisor

import (
	"os/exec"
	"runtime"
	"strings"
)

// Manager runs and inspects routa's programs: Systemd on Linux, Launchd on
// macOS.
type Manager interface {
	// Write saves each spec's definition. Call DaemonReload afterwards so
	// the manager sees the change.
	Write(specs ...Spec) error
	DaemonReload() error
	// Remove deletes the definitions of the named programs. A missing one
	// is not an error.
	Remove(names ...string) error
	// DefinitionPaths are the files whose presence means name is set up:
	// its definition and its enabled link.
	DefinitionPaths(name string) []string
	// ExecArgs reads the command line back from name's saved definition.
	ExecArgs(name string) ([]string, error)
	// Defined lists, sorted, the names matching the glob pattern that have
	// a definition or an enabled link.
	Defined(pattern string) []string

	EnableNow(name string) error
	DisableNow(name string) error
	Start(names ...string) error
	Stop(names ...string) error
	Restart(names ...string) error
	Reload(name string) error
	ResetFailed(names ...string) error
	// Status prints the manager's own report on name to the terminal.
	Status(name string) error

	// ActiveState is the manager's one-word state for name, such as
	// "active" or "failed".
	ActiveState(name string) (string, error)
	// States reads the state of each named program in one call. A program
	// that does not exist comes back as not loaded.
	States(names ...string) ([]State, error)
	// Loaded lists the programs the manager has loaded that match pattern,
	// including failed ones.
	Loaded(pattern string) ([]string, error)
	// SessionState says whether the user's service manager is running.
	SessionState() (string, error)

	// RunTransient starts a one-off program.
	RunTransient(t Transient) error
	// LogsCmd is a command that prints the logs of the named programs.
	LogsCmd(names []string, lines int, follow bool) *exec.Cmd
}

var current = defaultManager()

func defaultManager() Manager {
	if runtime.GOOS == "darwin" {
		return Launchd{}
	}
	return Systemd{}
}

// Default is the manager routa uses.
func Default() Manager { return current }

// Use swaps the manager, for tests. Call the returned func to restore it.
func Use(m Manager) (restore func()) {
	prev := current
	current = m
	return func() { current = prev }
}

func Write(specs ...Spec) error                   { return current.Write(specs...) }
func DaemonReload() error                         { return current.DaemonReload() }
func Remove(names ...string) error                { return current.Remove(names...) }
func DefinitionPaths(name string) []string        { return current.DefinitionPaths(name) }
func ExecArgs(name string) ([]string, error)      { return current.ExecArgs(name) }
func Defined(pattern string) []string             { return current.Defined(pattern) }
func EnableNow(name string) error                 { return current.EnableNow(name) }
func DisableNow(name string) error                { return current.DisableNow(name) }
func Start(names ...string) error                 { return current.Start(names...) }
func Stop(names ...string) error                  { return current.Stop(names...) }
func Restart(names ...string) error               { return current.Restart(names...) }
func Reload(name string) error                    { return current.Reload(name) }
func ResetFailed(names ...string) error           { return current.ResetFailed(names...) }
func Status(name string) error                    { return current.Status(name) }
func ActiveState(name string) (string, error)     { return current.ActiveState(name) }
func States(names ...string) ([]State, error)     { return current.States(names...) }
func Loaded(pattern string) ([]string, error)     { return current.Loaded(pattern) }
func SessionState() (string, error)               { return current.SessionState() }
func RunTransient(t Transient) error              { return current.RunTransient(t) }
func LogsCmd(n []string, l int, f bool) *exec.Cmd { return current.LogsCmd(n, l, f) }

// IsActive reports whether name is running.
func IsActive(name string) bool {
	state, err := current.ActiveState(name)
	return err == nil && state == "active"
}

// StateMap is States keyed by unit name.
func StateMap(names ...string) (map[string]State, error) {
	out := map[string]State{}
	if len(names) == 0 {
		return out, nil
	}
	states, err := current.States(names...)
	if err != nil {
		return nil, err
	}
	for _, s := range states {
		out[s.Unit] = s
	}
	return out, nil
}

// Exists reports whether name has a definition or an enabled link.
func Exists(name string) bool {
	return anyExists(current.DefinitionPaths(name))
}

// ExecProgram is the program name's saved definition runs, without the
// prefixes some managers allow before it.
func ExecProgram(name string) string {
	args, err := current.ExecArgs(name)
	if err != nil || len(args) == 0 {
		return ""
	}
	return strings.TrimLeft(strings.Trim(args[0], `"'`), "-+!@")
}
