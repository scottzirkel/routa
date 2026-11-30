package services

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/scottzirkel/routa/internal/paths"
	"github.com/scottzirkel/routa/internal/recipe"
	"github.com/scottzirkel/routa/internal/supervisor"
)

const (
	MinIODefaultPort        = "9000"
	MinIODefaultConsolePort = "9001"
	minIOEnvFileMode        = 0o600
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

func WriteMinIOFiles(version, binary string) error {
	return WriteMinIOFilesWithPorts(version, binary, MinIODefaultPort, MinIODefaultConsolePort)
}

func WriteMinIOFilesWithPorts(version, binary, port, consolePort string) error {
	if err := ValidateMinIOVersion(version); err != nil {
		return err
	}
	if err := ValidateTCPPort("MinIO", port); err != nil {
		return err
	}
	if err := ValidateTCPPort("MinIO console", consolePort); err != nil {
		return err
	}
	for _, dir := range []string{
		MinIODataDir(version),
		filepath.Dir(MinIOConfigPath(version)),
		paths.LogDir(),
	} {
		if err := ensureDir(dir); err != nil {
			return err
		}
	}
	config, err := RenderMinIOConfig()
	if err != nil {
		return err
	}
	if err := os.WriteFile(MinIOConfigPath(version), []byte(config), minIOEnvFileMode); err != nil {
		return err
	}
	spec, err := MinIOUnitSpecWithPorts(version, binary, port, consolePort)
	if err != nil {
		return err
	}
	return supervisor.Write(spec)
}

func EnsureMinIO(version string) error {
	return EnsureMinIOWithPorts(version, MinIODefaultPort, MinIODefaultConsolePort)
}

func EnsureMinIOWithPorts(version, port, consolePort string) error {
	bin, err := FindMinIOBinary(version)
	if err != nil {
		return err
	}
	if err := WriteMinIOFilesWithPorts(version, bin, port, consolePort); err != nil {
		return err
	}
	return supervisor.DaemonReload()
}

func FindMinIOBinary(version string) (string, error) {
	return findMinIOBinaryWith(version, exec.LookPath, commandOutput)
}

func findMinIOBinaryWith(version string, lookPath lookPathFunc, output commandOutputFunc) (string, error) {
	if err := ValidateMinIOVersion(version); err != nil {
		return "", err
	}
	return versionedCommand("MinIO binary", version, minIOBinaryCandidates(version), []string{"--version"}, lookPath, output)
}

func minIOBinaryCandidates(version string) []string {
	return minIORecipe().Candidates(version)
}

func InstalledMinIOInstances() ([]MinIOInstance, error) {
	versions := map[string]bool{}
	for _, root := range []string{
		filepath.Join(paths.DataDir(), "services", "minio"),
		filepath.Join(paths.ConfigDir(), "services", "minio"),
	} {
		entries, err := readVersionDirs(root, ValidateMinIOVersion)
		if err != nil {
			return nil, err
		}
		for _, version := range entries {
			versions[version] = true
		}
	}
	for _, unit := range MinIOUnitNamesForUninstall() {
		version := strings.TrimSuffix(strings.TrimPrefix(unit, "routa-minio@"), ".service")
		versions[version] = true
	}

	out := make([]MinIOInstance, 0, len(versions))
	for version := range versions {
		out = append(out, MinIOInstance{
			Version: version,
			Unit:    MinIOUnitName(version),
			DataDir: MinIODataDir(version),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return out, nil
}

func MinIOUnitNamesForUninstall() []string {
	return versionedUnitNamesForUninstall("routa-minio@", ValidateMinIOVersion)
}
