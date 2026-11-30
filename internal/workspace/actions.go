package workspace

import (
	"strings"

	"github.com/scottzirkel/routa/internal/supervisor"
)

// Actions are commands that keep running for a workspace, such as a queue
// worker. Each runs as a transient systemd user unit named
// routa-action-<site>_<action>.service. Site names never contain "_", so the
// unit name always splits back into the two.
const actionUnitPrefix = "routa-action-"

// AllActionUnits matches the unit of every action of every workspace.
const AllActionUnits = actionUnitPrefix + "*.service"

// ActionUnit is the unit that runs action for the workspace served as site.
func ActionUnit(site, action string) string {
	return actionUnitPrefix + site + "_" + action + ".service"
}

// ActionUnits matches the units of every action of the workspace served as site.
func ActionUnits(site string) string {
	return actionUnitPrefix + site + "_*.service"
}

// ActionOfUnit splits an action's unit name into its site and action.
func ActionOfUnit(unit string) (site, action string, ok bool) {
	rest, ok := strings.CutPrefix(unit, actionUnitPrefix)
	if !ok {
		return "", "", false
	}
	rest, ok = strings.CutSuffix(rest, ".service")
	if !ok {
		return "", "", false
	}
	i := strings.LastIndex(rest, "_")
	if i <= 0 || i == len(rest)-1 {
		return "", "", false
	}
	return rest[:i], rest[i+1:], true
}

// actionEnvKeys are the variables an action takes from the shell that starts
// it. The systemd user manager has its own minimal environment, so PATH must
// come along for the action to find node, composer, and routa's PHP.
var actionEnvKeys = []string{"PATH", "PHP_BINARY", "PHPRC"}

// ActionTransient is how action runs: command in dir, as unit, restarted a
// second after a crash. It keeps only the variables actionEnvKeys names.
func ActionTransient(unit, description, dir string, env []string, command string) supervisor.Transient {
	t := supervisor.Transient{
		Name:        unit,
		Description: description,
		Dir:         dir,
		Command:     []string{"/bin/sh", "-c", command},
		RestartSec:  1,
	}
	for _, kv := range env {
		key, _, _ := strings.Cut(kv, "=")
		for _, want := range actionEnvKeys {
			if key == want {
				t.Env = append(t.Env, kv)
			}
		}
	}
	return t
}
