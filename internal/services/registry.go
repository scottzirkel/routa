package services

import (
	"os"
	"path/filepath"
	"sort"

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
		if len(DefinedUnits(r)) > 0 {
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
