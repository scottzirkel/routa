// Package services manages optional routa user-space services such as Redis.
package services

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"text/template"

	"github.com/scottzirkel/routa/internal/paths"
	"github.com/scottzirkel/routa/internal/supervisor"
)

type Definition struct {
	Name        string
	UnitName    string
	BinaryName  string
	ConfigPath  string
	DataDir     string
	RenderUnit  func(binary string) (string, error)
	WriteConfig func() error
}

func Ensure(def Definition) error {
	bin, err := exec.LookPath(def.BinaryName)
	if err != nil {
		return fmt.Errorf("missing required command %q. Install it with your system package manager", def.BinaryName)
	}
	if err := WriteFiles(def, bin); err != nil {
		return err
	}
	return supervisor.DaemonReload()
}

func WriteFiles(def Definition, bin string) error {
	if def.WriteConfig != nil {
		if err := def.WriteConfig(); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(paths.SystemdUserDir(), 0o755); err != nil {
		return err
	}
	content, err := def.RenderUnit(bin)
	if err != nil {
		return err
	}
	if err := writeUserUnit(def.UnitName, content); err != nil {
		return err
	}
	return nil
}

func writeUserUnit(unitName, content string) error {
	return os.WriteFile(filepath.Join(paths.SystemdUserDir(), unitName), []byte(content), 0o644)
}

func ensureDir(path string) error {
	return os.MkdirAll(path, 0o755)
}

func managedBinaryDir(engine, version string) string {
	return filepath.Join(paths.BinariesDir(), engine, version)
}

func managedBinaryPath(engine, version, binary string) string {
	return filepath.Join(managedBinaryDir(engine, version), "bin", binary)
}

func validateVersionLabel(kind, version string) error {
	if version == "" {
		return fmt.Errorf("%s version cannot be empty", kind)
	}
	if !isVersionLabelEdge(version[0]) || !isVersionLabelEdge(version[len(version)-1]) {
		return fmt.Errorf("invalid %s version %q", kind, version)
	}
	for i := 0; i < len(version); i++ {
		if isVersionLabelEdge(version[i]) || version[i] == '.' || version[i] == '-' || version[i] == '_' {
			continue
		}
		return fmt.Errorf("invalid %s version %q: use letters, numbers, dots, dashes, or underscores", kind, version)
	}
	if strings.Contains(version, "..") {
		return fmt.Errorf("invalid %s version %q", kind, version)
	}
	return nil
}

func isVersionLabelEdge(b byte) bool {
	return ('a' <= b && b <= 'z') || ('A' <= b && b <= 'Z') || ('0' <= b && b <= '9')
}

func majorVersionLabel(version string) string {
	major, _, _ := strings.Cut(version, ".")
	return major
}

func ValidateTCPPort(label, port string) error {
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("%s port must be 1-65535", label)
	}
	return nil
}

func readDatabaseConfiguredPort(configPath, label string) (string, bool, error) {
	data, err := os.ReadFile(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, err
	}
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, ";") {
			continue
		}
		key, value, ok := strings.Cut(trimmed, "=")
		if !ok || strings.TrimSpace(key) != "port" {
			continue
		}
		fields := strings.Fields(strings.TrimSpace(value))
		if len(fields) == 0 {
			return "", false, fmt.Errorf("invalid %s port line in %s: %q", label, configPath, line)
		}
		port := fields[0]
		if err := ValidateTCPPort(label, port); err != nil {
			return "", false, err
		}
		return port, true, nil
	}
	return "", false, nil
}

func databaseConfiguredPort(configPath, label, defaultPort string) (string, error) {
	port, ok, err := readDatabaseConfiguredPort(configPath, label)
	if err != nil {
		return "", err
	}
	if !ok {
		return defaultPort, nil
	}
	return port, nil
}

func requiredDatabaseConfiguredPort(configPath, label string) (string, error) {
	port, ok, err := readDatabaseConfiguredPort(configPath, label)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("%s port not found in %s", strings.ToLower(label), configPath)
	}
	return port, nil
}

func validateInstanceLabel(kind, instance string) error {
	if instance == "" {
		return nil
	}
	return validateVersionLabel(kind+" instance", instance)
}

func databaseInstanceToken(version, instance string) string {
	if instance == "" {
		return version
	}
	return version + "_" + instance
}

func splitDatabaseInstanceToken(token string) (string, string) {
	version, instance, _ := strings.Cut(token, "_")
	return version, instance
}

func databaseInstanceDir(root, engine, version, instance string) string {
	if instance == "" {
		return filepath.Join(root, "services", engine, version)
	}
	return filepath.Join(root, "services", engine, version, "instances", instance)
}

type databaseInstanceKey struct {
	Version  string
	Instance string
}

func discoverDatabaseInstances(engine, unitPrefix, defaultConfigFile string, validateVersion, validateInstance func(string) error) (map[databaseInstanceKey]bool, error) {
	out := map[databaseInstanceKey]bool{}
	for _, root := range []string{
		filepath.Join(paths.DataDir(), "services", engine),
		filepath.Join(paths.ConfigDir(), "services", engine),
	} {
		entries, err := os.ReadDir(root)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			version := entry.Name()
			if err := validateVersion(version); err != nil {
				continue
			}
			if databaseDefaultInstanceExists(root, version, defaultConfigFile) {
				out[databaseInstanceKey{Version: version}] = true
			}
			instanceRoot := filepath.Join(root, version, "instances")
			instances, err := readVersionDirs(instanceRoot, validateInstance)
			if err != nil {
				return nil, err
			}
			for _, instance := range instances {
				out[databaseInstanceKey{Version: version, Instance: instance}] = true
			}
		}
	}

	for _, unit := range databaseUnitNamesForUninstall(unitPrefix, validateVersion, validateInstance) {
		token := strings.TrimSuffix(strings.TrimPrefix(unit, unitPrefix), ".service")
		version, instance := splitDatabaseInstanceToken(token)
		out[databaseInstanceKey{Version: version, Instance: instance}] = true
	}
	return out, nil
}

func databaseDefaultInstanceExists(root, version, defaultConfigFile string) bool {
	if defaultConfigFile != "" {
		if info, err := os.Stat(filepath.Join(root, version, defaultConfigFile)); err == nil && !info.IsDir() {
			return true
		}
	}
	entries, err := os.ReadDir(filepath.Join(root, version))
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

func databaseUnitNamesForUninstall(prefix string, validateVersion, validateInstance func(string) error) []string {
	seen := map[string]bool{}
	for _, pattern := range []string{
		filepath.Join(paths.SystemdUserDir(), prefix+"*.service"),
		filepath.Join(paths.SystemdUserDir(), "default.target.wants", prefix+"*.service"),
	} {
		matches, _ := filepath.Glob(pattern)
		for _, match := range matches {
			unit := filepath.Base(match)
			token := strings.TrimSuffix(strings.TrimPrefix(unit, prefix), ".service")
			version, instance := splitDatabaseInstanceToken(token)
			if err := validateVersion(version); err != nil {
				continue
			}
			if err := validateInstance(instance); err != nil {
				continue
			}
			seen[unit] = true
		}
	}
	units := make([]string, 0, len(seen))
	for unit := range seen {
		units = append(units, unit)
	}
	sort.Strings(units)
	return units
}

func readVersionDirs(root string, validate func(string) error) ([]string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if err := validate(entry.Name()); err == nil {
			out = append(out, entry.Name())
		}
	}
	return out, nil
}

func versionedUnitNamesForUninstall(prefix string, validate func(string) error) []string {
	seen := map[string]bool{}
	for _, pattern := range []string{
		filepath.Join(paths.SystemdUserDir(), prefix+"*.service"),
		filepath.Join(paths.SystemdUserDir(), "default.target.wants", prefix+"*.service"),
	} {
		matches, _ := filepath.Glob(pattern)
		for _, match := range matches {
			unit := filepath.Base(match)
			version := strings.TrimSuffix(strings.TrimPrefix(unit, prefix), ".service")
			if err := validate(version); err == nil {
				seen[unit] = true
			}
		}
	}
	units := make([]string, 0, len(seen))
	for unit := range seen {
		units = append(units, unit)
	}
	sort.Strings(units)
	return units
}

func render(name, tmpl string, data any) (string, error) {
	t, err := template.New(name).Parse(tmpl)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if err := t.Execute(&b, data); err != nil {
		return "", fmt.Errorf("render %s: %w", name, err)
	}
	return b.String(), nil
}
