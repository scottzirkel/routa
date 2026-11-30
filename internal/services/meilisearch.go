package services

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/scottzirkel/routa/internal/paths"
	"github.com/scottzirkel/routa/internal/supervisor"
)

const (
	MeilisearchBinaryName  = "meilisearch"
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

func MeilisearchUnitName(version string) string {
	return "routa-meilisearch@" + version + ".service"
}

func MeilisearchDataDir(version string) string {
	return filepath.Join(paths.DataDir(), "services", "meilisearch", version)
}

func MeilisearchLogPath(version string) string {
	return filepath.Join(paths.LogDir(), "meilisearch-"+version+".log")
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
	return supervisor.Spec{
		Name:           MeilisearchUnitName(version),
		Description:    "routa Meilisearch " + version,
		Exec:           []string{binary, "--env", "development", "--http-addr", "127.0.0.1:" + port, "--db-path", MeilisearchDataDir(version)},
		LogFile:        MeilisearchLogPath(version),
		StopTimeoutSec: 30,
	}, nil
}

func WriteMeilisearchFiles(version, binary string) error {
	return WriteMeilisearchFilesWithPort(version, binary, MeilisearchDefaultPort)
}

func WriteMeilisearchFilesWithPort(version, binary, port string) error {
	if err := ValidateMeilisearchVersion(version); err != nil {
		return err
	}
	if err := ValidateTCPPort("Meilisearch", port); err != nil {
		return err
	}
	for _, dir := range []string{
		MeilisearchDataDir(version),
		paths.LogDir(),
	} {
		if err := ensureDir(dir); err != nil {
			return err
		}
	}
	spec, err := MeilisearchUnitSpecWithPort(version, binary, port)
	if err != nil {
		return err
	}
	return supervisor.Write(spec)
}

func EnsureMeilisearch(version string) error {
	return EnsureMeilisearchWithPort(version, MeilisearchDefaultPort)
}

func EnsureMeilisearchWithPort(version, port string) error {
	bin, err := FindMeilisearchBinary(version)
	if err != nil {
		return err
	}
	if err := WriteMeilisearchFilesWithPort(version, bin, port); err != nil {
		return err
	}
	return supervisor.DaemonReload()
}

func FindMeilisearchBinary(version string) (string, error) {
	return findMeilisearchBinaryWith(version, exec.LookPath, commandOutput)
}

func findMeilisearchBinaryWith(version string, lookPath lookPathFunc, output commandOutputFunc) (string, error) {
	if err := ValidateMeilisearchVersion(version); err != nil {
		return "", err
	}
	return versionedCommand("Meilisearch binary", version, meilisearchBinaryCandidates(version), []string{"--version"}, lookPath, output)
}

func meilisearchBinaryCandidates(version string) []string {
	major := majorVersionLabel(version)
	return []string{
		"meilisearch-" + version,
		"meilisearch" + version,
		filepath.Join("/usr/local/meilisearch", version, "meilisearch"),
		filepath.Join("/opt/meilisearch", version, "meilisearch"),
		"meilisearch-" + major,
		"meilisearch" + major,
		filepath.Join("/usr/local/meilisearch", major, "meilisearch"),
		filepath.Join("/opt/meilisearch", major, "meilisearch"),
		MeilisearchBinaryName,
	}
}

func InstalledMeilisearchInstances() ([]MeilisearchInstance, error) {
	versions := map[string]bool{}
	for _, root := range []string{
		filepath.Join(paths.DataDir(), "services", "meilisearch"),
	} {
		entries, err := readVersionDirs(root, ValidateMeilisearchVersion)
		if err != nil {
			return nil, err
		}
		for _, version := range entries {
			versions[version] = true
		}
	}
	for _, unit := range MeilisearchUnitNamesForUninstall() {
		version := strings.TrimSuffix(strings.TrimPrefix(unit, "routa-meilisearch@"), ".service")
		versions[version] = true
	}

	out := make([]MeilisearchInstance, 0, len(versions))
	for version := range versions {
		out = append(out, MeilisearchInstance{
			Version: version,
			Unit:    MeilisearchUnitName(version),
			DataDir: MeilisearchDataDir(version),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return out, nil
}

func MeilisearchUnitNamesForUninstall() []string {
	return versionedUnitNamesForUninstall("routa-meilisearch@", ValidateMeilisearchVersion)
}
