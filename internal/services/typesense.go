package services

import (
	"fmt"
	"os/exec"

	"github.com/scottzirkel/routa/internal/paths"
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

func WriteTypesenseFiles(version, binary string) error {
	return WriteTypesenseFilesWithPort(version, binary, TypesenseDefaultPort)
}

func WriteTypesenseFilesWithPort(version, binary, port string) error {
	if err := ValidateTypesenseVersion(version); err != nil {
		return err
	}
	if err := ValidateTCPPort("Typesense", port); err != nil {
		return err
	}
	for _, dir := range []string{
		TypesenseDataDir(version),
		paths.LogDir(),
	} {
		if err := ensureDir(dir); err != nil {
			return err
		}
	}
	spec, err := TypesenseUnitSpecWithPort(version, binary, port)
	if err != nil {
		return err
	}
	return supervisor.Write(spec)
}

func EnsureTypesense(version string) error {
	return EnsureTypesenseWithPort(version, TypesenseDefaultPort)
}

func EnsureTypesenseWithPort(version, port string) error {
	bin, err := FindTypesenseBinary(version)
	if err != nil {
		return err
	}
	if err := WriteTypesenseFilesWithPort(version, bin, port); err != nil {
		return err
	}
	return supervisor.DaemonReload()
}

func FindTypesenseBinary(version string) (string, error) {
	return findTypesenseBinaryWith(version, exec.LookPath, commandOutput)
}

func findTypesenseBinaryWith(version string, lookPath lookPathFunc, output commandOutputFunc) (string, error) {
	if err := ValidateTypesenseVersion(version); err != nil {
		return "", err
	}
	return versionedCommand("Typesense binary", version, typesenseBinaryCandidates(version), []string{"--version"}, lookPath, output)
}

func typesenseBinaryCandidates(version string) []string {
	return typesenseRecipe().Candidates(version)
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
