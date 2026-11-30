// Package services manages optional routa user-space services such as Redis.
package services

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/scottzirkel/routa/internal/paths"
	"github.com/scottzirkel/routa/internal/supervisor"
)

type Definition struct {
	Name        string
	UnitName    string
	BinaryName  string
	ConfigPath  string
	DataDir     string
	Spec        func(binary string) (supervisor.Spec, error)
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
	spec, err := def.Spec(bin)
	if err != nil {
		return err
	}
	return supervisor.Write(spec)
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

// renderSpec is spec's systemd unit text.
func renderSpec(spec supervisor.Spec, err error) (string, error) {
	if err != nil {
		return "", err
	}
	return supervisor.RenderSystemd(spec)
}
