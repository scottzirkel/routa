package services

import (
	"fmt"

	"github.com/scottzirkel/routa/internal/recipe"
	"github.com/scottzirkel/routa/internal/supervisor"
)

const (
	MinIODefaultPort        = "9000"
	MinIODefaultConsolePort = "9001"
)

type MinIOInstance struct {
	Version string
	Unit    string
	DataDir string
}

func ValidateMinIOVersion(version string) error {
	return validateVersionLabel("MinIO", version)
}

func minIORecipe() *recipe.Recipe { return recipe.MustBuiltin("minio") }

func MinIOUnitName(version string) string {
	return minIORecipe().Unit(recipe.Instance{Version: version})
}

func MinIODataDir(version string) string {
	return minIORecipe().DataDir(recipe.Instance{Version: version})
}

func MinIOConfigPath(version string) string {
	path, _ := minIORecipe().FilePath("env", recipe.Instance{Version: version})
	return path
}

func MinIOLogPath(version string) string {
	return minIORecipe().LogFile(recipe.Instance{Version: version})
}

func RenderMinIOUnit(version, binary string) (string, error) {
	return RenderMinIOUnitWithPorts(version, binary, MinIODefaultPort, MinIODefaultConsolePort)
}

func RenderMinIOUnitWithPorts(version, binary, port, consolePort string) (string, error) {
	return renderSpec(MinIOUnitSpecWithPorts(version, binary, port, consolePort))
}

func MinIOUnitSpecWithPorts(version, binary, port, consolePort string) (supervisor.Spec, error) {
	if err := ValidateMinIOVersion(version); err != nil {
		return supervisor.Spec{}, err
	}
	if err := ValidateTCPPort("MinIO", port); err != nil {
		return supervisor.Spec{}, err
	}
	if err := ValidateTCPPort("MinIO console", consolePort); err != nil {
		return supervisor.Spec{}, err
	}
	if binary == "" {
		return supervisor.Spec{}, fmt.Errorf("minio binary path cannot be empty")
	}
	return recipeSpec("minio", recipe.Instance{Version: version, Binary: binary, Ports: map[string]string{"api": port, "console": consolePort}})
}

func RenderMinIOConfig() (string, error) {
	return recipeFile("minio", "env", recipe.Instance{})
}

func EnsureMinIOWithPorts(version, port, consolePort string) error {
	return EnsureInstance(minIORecipe(), recipe.Instance{Version: version, Ports: map[string]string{"api": port, "console": consolePort}})
}

func InstalledMinIOInstances() ([]MinIOInstance, error) {
	instances, err := InstalledInstances(minIORecipe())
	if err != nil {
		return nil, err
	}
	out := make([]MinIOInstance, 0, len(instances))
	for _, instance := range instances {
		out = append(out, MinIOInstance{
			Version: instance.Version,
			Unit:    MinIOUnitName(instance.Version),
			DataDir: MinIODataDir(instance.Version),
		})
	}
	return out, nil
}
