package services

import (
	"fmt"

	"github.com/scottzirkel/routa/internal/recipe"
	"github.com/scottzirkel/routa/internal/supervisor"
)

const (
	MeilisearchDefaultPort = "7700"
)

type MeilisearchInstance struct {
	Version string
	Unit    string
	DataDir string
}

func ValidateMeilisearchVersion(version string) error {
	return validateVersionLabel("Meilisearch", version)
}

func meilisearchRecipe() *recipe.Recipe { return recipe.MustBuiltin("meilisearch") }

func MeilisearchUnitName(version string) string {
	return meilisearchRecipe().Unit(recipe.Instance{Version: version})
}

func MeilisearchDataDir(version string) string {
	return meilisearchRecipe().DataDir(recipe.Instance{Version: version})
}

func MeilisearchLogPath(version string) string {
	return meilisearchRecipe().LogFile(recipe.Instance{Version: version})
}

func RenderMeilisearchUnit(version, binary string) (string, error) {
	return RenderMeilisearchUnitWithPort(version, binary, MeilisearchDefaultPort)
}

func RenderMeilisearchUnitWithPort(version, binary, port string) (string, error) {
	return renderSpec(MeilisearchUnitSpecWithPort(version, binary, port))
}

func MeilisearchUnitSpecWithPort(version, binary, port string) (supervisor.Spec, error) {
	if err := ValidateMeilisearchVersion(version); err != nil {
		return supervisor.Spec{}, err
	}
	if err := ValidateTCPPort("Meilisearch", port); err != nil {
		return supervisor.Spec{}, err
	}
	if binary == "" {
		return supervisor.Spec{}, fmt.Errorf("meilisearch binary path cannot be empty")
	}
	return recipeSpec("meilisearch", recipe.Instance{Version: version, Binary: binary, Ports: map[string]string{"api": port}})
}

func EnsureMeilisearchWithPort(version, port string) error {
	return EnsureInstance(meilisearchRecipe(), recipe.Instance{Version: version, Ports: map[string]string{"api": port}})
}

func InstalledMeilisearchInstances() ([]MeilisearchInstance, error) {
	instances, err := InstalledInstances(meilisearchRecipe())
	if err != nil {
		return nil, err
	}
	out := make([]MeilisearchInstance, 0, len(instances))
	for _, instance := range instances {
		out = append(out, MeilisearchInstance{
			Version: instance.Version,
			Unit:    MeilisearchUnitName(instance.Version),
			DataDir: MeilisearchDataDir(instance.Version),
		})
	}
	return out, nil
}
