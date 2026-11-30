// Package supervisor is the one place routa starts, stops, and inspects the
// background programs it runs: Caddy, DNS, PHP-FPM, optional services, and
// workspace actions. Callers describe a program with a Spec and drive it by
// name; the backend turns that into systemd user units on Linux.
//
// Names are systemd-style unit names such as "routa-redis.service". Other
// backends derive their own labels from them.
package supervisor

import (
	"fmt"
	"strconv"
	"strings"
)

// Type says when a program counts as started.
type Type string

const (
	// TypeSimple counts the program as started as soon as it runs.
	TypeSimple Type = "simple"
	// TypeNotify waits for the program to report that it is ready.
	TypeNotify Type = "notify"
)

// DefaultRestartSec is how long a crashed program waits before it restarts.
const DefaultRestartSec = 2

// Spec describes a long-running program. Every program restarts after a
// crash; StartLimit stops one that keeps crashing.
type Spec struct {
	// Name is the unit name, such as "routa-redis.service". A name ending
	// in "@.service" is a template: "%i" in its text is the instance.
	Name        string
	Description string
	// After lists units that must start first.
	After []string
	Type  Type
	// EnvFile is a file of KEY=value lines for the program's environment.
	EnvFile string
	// PreStart runs before the program. A failure does not stop the start.
	PreStart [][]string
	Exec     []string
	// ReloadExec runs to make the program reread its config.
	ReloadExec []string
	// ReloadSignal, such as "USR2", is sent to make the program reread its
	// config. Use it or ReloadExec, not both.
	ReloadSignal string
	// LogFile receives the program's output. Empty keeps the backend's own
	// log.
	LogFile string
	// RestartSec is the wait before a restart; 0 means DefaultRestartSec.
	RestartSec int
	StartLimit *StartLimit
	// StopSignal is the signal that stops the program, such as "SIGQUIT".
	StopSignal string
	// StopTimeoutSec is how long the program gets to stop before it is
	// killed; 0 keeps the backend's default.
	StopTimeoutSec int
	// FileLimit raises the open-file limit; 0 keeps the default.
	FileLimit int
}

// StartLimit stops a program that crashes Burst times within IntervalSec,
// so it shows as failed instead of restarting forever.
type StartLimit struct {
	IntervalSec int
	Burst       int
}

// DatabaseStartLimit is the start limit routa's databases use.
var DatabaseStartLimit = &StartLimit{IntervalSec: 60, Burst: 5}

// Transient is a command started once, such as a workspace action, with no
// definition file of its own.
type Transient struct {
	Name        string
	Description string
	Dir         string
	// Env are KEY=value pairs the command gets.
	Env        []string
	Command    []string
	RestartSec int
}

// State says how a program is doing.
type State struct {
	Unit             string
	LoadState        string
	ActiveState      string
	SubState         string
	Result           string
	ExecMainStatus   int
	NRestarts        int
	WorkingDirectory string
}

// Running reports whether the program is up, or on its way up after a crash.
func (s State) Running() bool {
	switch s.ActiveState {
	case "active", "activating", "reloading", "refreshing":
		return true
	}
	return false
}

// Label says how the program is doing in a word or two.
func (s State) Label() string {
	switch {
	case s.ActiveState == "active":
		return "running"
	case s.ActiveState == "activating" && s.SubState == "auto-restart":
		return "restarting"
	case s.Running():
		return "starting"
	case s.ActiveState == "deactivating":
		return "stopping"
	case s.ActiveState == "failed" && s.Result == "signal":
		return "failed (killed by a signal)"
	case s.ActiveState == "failed" && s.ExecMainStatus != 0:
		// A command that kept crashing ends with Result=start-limit-hit;
		// its last exit code says more.
		return fmt.Sprintf("failed (exit %d)", s.ExecMainStatus)
	case s.ActiveState == "failed":
		return "failed (" + s.Result + ")"
	}
	return "stopped"
}

// stateProperties are the systemd properties State holds.
const stateProperties = "Id,LoadState,ActiveState,SubState,Result,ExecMainStatus,NRestarts,WorkingDirectory"

// parseStates reads `systemctl show` output for several units, which
// separates each unit's properties with a blank line.
func parseStates(out string) []State {
	var states []State
	var cur *State
	flush := func() {
		if cur != nil && cur.Unit != "" {
			states = append(states, *cur)
		}
		cur = nil
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		if cur == nil {
			cur = &State{}
		}
		key, value, _ := strings.Cut(line, "=")
		switch key {
		case "Id":
			cur.Unit = value
		case "LoadState":
			cur.LoadState = value
		case "ActiveState":
			cur.ActiveState = value
		case "SubState":
			cur.SubState = value
		case "Result":
			cur.Result = value
		case "ExecMainStatus":
			cur.ExecMainStatus, _ = strconv.Atoi(value)
		case "NRestarts":
			cur.NRestarts, _ = strconv.Atoi(value)
		case "WorkingDirectory":
			cur.WorkingDirectory = value
		}
	}
	flush()
	return states
}
