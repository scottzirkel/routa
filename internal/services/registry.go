package services

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/scottzirkel/routa/internal/paths"
	"github.com/scottzirkel/routa/internal/recipe"
	"github.com/scottzirkel/routa/internal/supervisor"
)

// groupOrder is the order routa lists its service groups in.
var groupOrder = []string{"redis", "mail", "db", "search", "storage"}

// Recipes are the services routa can run, listed by group and then by name.
func Recipes() []*recipe.Recipe {
	var out []*recipe.Recipe
	for _, name := range recipe.BuiltinNames() {
		out = append(out, recipe.MustBuiltin(name))
	}
	sort.SliceStable(out, func(i, j int) bool {
		gi, gj := groupRank(out[i].Group), groupRank(out[j].Group)
		if gi != gj {
			return gi < gj
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func groupRank(group string) int {
	for i, g := range groupOrder {
		if g == group {
			return i
		}
	}
	return len(groupOrder)
}

// validateInstance checks inst's version and name are safe to use in unit
// names and paths.
func validateInstance(r *recipe.Recipe, inst recipe.Instance) error {
	if err := validateVersionLabel(r.Title, inst.Version); err != nil {
		return err
	}
	return validateInstanceLabel(r.Title, inst.Name)
}

// DefinedUnits are the units of r's instances that have a definition, such
// as routa-mysql@8.0.service.
func DefinedUnits(r *recipe.Recipe) []string {
	if r.Instances == recipe.Single {
		if unit := r.Unit(recipe.Instance{}); supervisor.Exists(unit) {
			return []string{unit}
		}
		return nil
	}
	var units []string
	for _, unit := range supervisor.Defined("routa-" + r.Name + "@*.service") {
		inst, ok := r.InstanceFromUnit(unit)
		if ok && validateInstance(r, inst) == nil {
			units = append(units, unit)
		}
	}
	return units
}

// ServiceUnitsForUninstall lists the units uninstall removes: each
// single-copy service's unit, defined or not, and every defined unit of the
// others.
func ServiceUnitsForUninstall() []string {
	var units []string
	for _, r := range Recipes() {
		if r.Instances == recipe.Single {
			units = append(units, r.Unit(recipe.Instance{}))
			continue
		}
		units = append(units, DefinedUnits(r)...)
	}
	return units
}

// InstalledInstances are r's instances that have data, config, or a unit,
// sorted by version and then name.
func InstalledInstances(r *recipe.Recipe) ([]recipe.Instance, error) {
	if r.Instances == recipe.Single {
		if singleInstalled(r) {
			return []recipe.Instance{{}}, nil
		}
		return nil, nil
	}

	type key struct{ version, name string }
	found := map[key]bool{}
	roots := []string{filepath.Join(paths.DataDir(), "services", r.Name)}
	if len(r.Files) > 0 {
		roots = append(roots, filepath.Join(paths.ConfigDir(), "services", r.Name))
	}
	validVersion := func(v string) error { return validateVersionLabel(r.Title, v) }
	validName := func(n string) error { return validateInstanceLabel(r.Title, n) }
	for _, root := range roots {
		versions, err := readVersionDirs(root, validVersion)
		if err != nil {
			return nil, err
		}
		for _, version := range versions {
			if r.Instances == recipe.PerVersion {
				found[key{version, ""}] = true
				continue
			}
			if hasDefaultInstance(filepath.Join(root, version)) {
				found[key{version, ""}] = true
			}
			names, err := readVersionDirs(filepath.Join(root, version, "instances"), validName)
			if err != nil {
				return nil, err
			}
			for _, name := range names {
				found[key{version, name}] = true
			}
		}
	}
	for _, unit := range DefinedUnits(r) {
		inst, _ := r.InstanceFromUnit(unit)
		found[key{inst.Version, inst.Name}] = true
	}

	out := make([]recipe.Instance, 0, len(found))
	for k := range found {
		out = append(out, recipe.Instance{Version: k.version, Name: k.name})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Version == out[j].Version {
			return out[i].Name < out[j].Name
		}
		return out[i].Version < out[j].Version
	})
	return out, nil
}

// singleInstalled reports whether a single-copy service has a unit, a data
// folder, or any of its files.
func singleInstalled(r *recipe.Recipe) bool {
	if len(DefinedUnits(r)) > 0 {
		return true
	}
	check := []string{r.DataDir(recipe.Instance{})}
	for _, f := range r.Files {
		if path, err := r.FilePath(f.ID, recipe.Instance{}); err == nil {
			check = append(check, path)
		}
	}
	for _, path := range check {
		if _, err := os.Stat(path); err == nil {
			return true
		}
	}
	return false
}

// hasDefaultInstance reports whether a version folder holds anything besides
// its named copies, so the version's main copy exists too.
func hasDefaultInstance(versionDir string) bool {
	entries, err := os.ReadDir(versionDir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if entry.Name() != "instances" {
			return true
		}
	}
	return false
}

// RecipeForUnit is the recipe and instance a unit name belongs to.
func RecipeForUnit(unit string) (*recipe.Recipe, recipe.Instance, bool) {
	for _, r := range Recipes() {
		if inst, ok := r.InstanceFromUnit(unit); ok {
			return r, inst, true
		}
	}
	return nil, recipe.Instance{}, false
}

// PortSetting is one of an instance's ports as it is set up.
type PortSetting struct {
	// Label is the recipe's label for the port, such as "smtp".
	Label string
	// Name is how messages name the port, such as "Mailpit SMTP".
	Name string
	// Port is the port read back from the instance's saved unit or config
	// file. It is the recipe's default when it could not be read.
	Port string
	// Err says why a port kept in a config file could not be read.
	Err error
}

// ConfiguredPorts are inst's ports in recipe order, read back from its
// saved unit for ports set by a flag, or from its config file. The ports
// are not checked; callers that use them do that.
func ConfiguredPorts(r *recipe.Recipe, inst recipe.Instance) []PortSetting {
	var execArgs []string
	readArgs := false
	var out []PortSetting
	for _, label := range r.PortLabels() {
		p := r.Ports[label]
		setting := PortSetting{Label: label, Name: r.PortName(label), Port: r.Port(recipe.Instance{}, label)}
		switch {
		case p.Flag != "":
			if !readArgs {
				execArgs, _ = supervisor.ExecArgs(r.Unit(inst))
				readArgs = true
			}
			setting.Port = flagPort(execArgs, p.Flag, setting.Port)
		case p.ConfigKey != "":
			path, err := r.FilePath(p.File, inst)
			if err == nil {
				var port string
				port, err = configValue(path, p.ConfigKey)
				if err == nil {
					setting.Port = port
				}
			}
			setting.Err = err
		}
		out = append(out, setting)
	}
	return out
}

// flagPort is the port in the value after flag in a saved command line, or
// fallback when the flag is not there.
func flagPort(args []string, flag, fallback string) string {
	for i := 0; i < len(args)-1; i++ {
		if args[i] == flag {
			return portFromAddr(args[i+1], fallback)
		}
	}
	return fallback
}

// portFromAddr is the port in addr, which may be "host:port", ":port", or
// a bare port.
func portFromAddr(addr, fallback string) string {
	addr = strings.Trim(addr, `"'`)
	if addr == "" {
		return fallback
	}
	if _, port, err := net.SplitHostPort(addr); err == nil {
		return port
	}
	if i := strings.LastIndex(addr, ":"); i >= 0 && i < len(addr)-1 {
		return addr[i+1:]
	}
	return addr
}

// configValue is the value of key in a config file written as "key = value"
// or "key value" lines.
func configValue(path, key string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, value, ok := strings.Cut(line, "=")
		if !ok {
			fields := strings.Fields(line)
			if len(fields) == 2 && fields[0] == key {
				return strings.Trim(fields[1], `"'`), nil
			}
			continue
		}
		if strings.TrimSpace(k) == key {
			return strings.Trim(strings.TrimSpace(value), `"'`), nil
		}
	}
	return "", fmt.Errorf("%s not found in %s", key, path)
}

// FindRecipe is the recipe for the service called name.
func FindRecipe(name string) (*recipe.Recipe, bool) {
	for _, r := range Recipes() {
		if r.Name == name {
			return r, true
		}
	}
	return nil, false
}

// GroupRecipes are the recipes in a group, such as "search", by name.
func GroupRecipes(group string) []*recipe.Recipe {
	var out []*recipe.Recipe
	for _, r := range Recipes() {
		if r.Group == group {
			out = append(out, r)
		}
	}
	return out
}

// ValidateInstance checks inst's version and name are safe to use in unit
// names and paths. Error messages name the service by its title.
func ValidateInstance(r *recipe.Recipe, inst recipe.Instance) error {
	return validateInstance(r, inst)
}

// ConfiguredPort is inst's port with label, as ConfiguredPorts reads it.
func ConfiguredPort(r *recipe.Recipe, inst recipe.Instance, label string) string {
	for _, p := range ConfiguredPorts(r, inst) {
		if p.Label == label {
			return p.Port
		}
	}
	return r.Port(inst, label)
}
