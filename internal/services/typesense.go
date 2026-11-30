package services

import (
	"fmt"

	"github.com/scottzirkel/routa/internal/recipe"
	"github.com/scottzirkel/routa/internal/supervisor"
)

const (
	TypesenseDefaultPort = "8108"
)

type TypesenseInstance struct {
	Version string
	Unit    string
	DataDir string
}

func ValidateTypesenseVersion(version string) error {
	return validateVersionLabel("Typesense", version)
}

func typesenseRecipe() *recipe.Recipe { return recipe.MustBuiltin("typesense") }

func TypesenseUnitName(version string) string {
	return typesenseRecipe().Unit(recipe.Instance{Version: version})
}

func TypesenseDataDir(version string) string {
	return typesenseRecipe().DataDir(recipe.Instance{Version: version})
}

func TypesenseLogPath(version string) string {
	return typesenseRecipe().LogFile(recipe.Instance{Version: version})
}

func RenderTypesenseUnit(version, binary string) (string, error) {
	return RenderTypesenseUnitWithPort(version, binary, TypesenseDefaultPort)
}

func RenderTypesenseUnitWithPort(version, binary, port string) (string, error) {
	return renderSpec(TypesenseUnitSpecWithPort(version, binary, port))
}

func TypesenseUnitSpecWithPort(version, binary, port string) (supervisor.Spec, error) {
	if err := ValidateTypesenseVersion(version); err != nil {
		return supervisor.Spec{}, err
	}
	if err := ValidateTCPPort("Typesense", port); err != nil {
		return supervisor.Spec{}, err
	}
	if binary == "" {
		return supervisor.Spec{}, fmt.Errorf("typesense binary path cannot be empty")
	}
	return recipeSpec("typesense", recipe.Instance{Version: version, Binary: binary, Ports: map[string]string{"api": port}})
}

func EnsureTypesenseWithPort(version, port string) error {
	return EnsureInstance(typesenseRecipe(), recipe.Instance{Version: version, Ports: map[string]string{"api": port}})
}

func InstalledTypesenseInstances() ([]TypesenseInstance, error) {
	instances, err := InstalledInstances(typesenseRecipe())
	if err != nil {
		return nil, err
	}
	out := make([]TypesenseInstance, 0, len(instances))
	for _, instance := range instances {
		out = append(out, TypesenseInstance{
			Version: instance.Version,
			Unit:    TypesenseUnitName(instance.Version),
			DataDir: TypesenseDataDir(instance.Version),
		})
	}
	return out, nil
}
