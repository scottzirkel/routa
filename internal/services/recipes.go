package services

import (
	"fmt"

	"github.com/scottzirkel/routa/internal/recipe"
	"github.com/scottzirkel/routa/internal/supervisor"
)

// recipeSpec is how the supervisor runs inst of the built-in recipe name.
func recipeSpec(name string, inst recipe.Instance) (supervisor.Spec, error) {
	return recipe.MustBuiltin(name).Spec(inst, preStartHook)
}

// recipeFile is the content of the built-in recipe name's file with id.
func recipeFile(name, id string, inst recipe.Instance) (string, error) {
	return recipe.MustBuiltin(name).RenderFile(id, inst)
}

// preStartHook runs the routa hooks recipes name under run.pre_start.
func preStartHook(hook string, r *recipe.Recipe, inst recipe.Instance) ([][]string, error) {
	switch hook {
	case "db-repair":
		return databaseRepairCommands(r.Name, inst.Version, inst.Name), nil
	}
	return nil, fmt.Errorf("%s names an unknown pre_start hook %q", r.Name, hook)
}
