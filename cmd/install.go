package cmd

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/scottzirkel/routa/internal/ca"
	"github.com/scottzirkel/routa/internal/caddyconf"
	"github.com/scottzirkel/routa/internal/paths"
	"github.com/scottzirkel/routa/internal/stack"
	"github.com/scottzirkel/routa/internal/supervisor"
)

const phaseOneDNSPort = 1053

var installCmd = &cobra.Command{
	Use:   "install",
	Short: "Provision routa on alternate ports (DNS :1053, Caddy :8080/:8443)",
	Long: `install is non-destructive and idempotent. It:
  - creates routa's XDG directories
  - generates Caddyfile and systemd user units
  - installs Caddy's local root CA into the system trust store (sudo)
  - starts routa-dns and routa-caddy on alternate ports

Sites can be added with track/link. Verify with:
  dig @127.0.0.1 -p 1053 example.test
  curl -k https://example.test:8443

When you're satisfied, run "routa cutover" to swap to standard ports and DNS.`,
	RunE: runInstall,
}

func init() {
	rootCmd.AddCommand(installCmd)
}

func runInstall(_ *cobra.Command, _ []string) error {
	steps := []struct {
		name string
		fn   func() error
	}{
		{"check dependencies", checkInstallDependencies},
		{"create directories", ensureDirs},
		{"render Caddyfile", func() error { return caddyconf.Write(caddyconf.PhaseOne()) }},
		{unitsStepName(), func() error { return stack.Write(phaseOneDNSPort) }},
		{"enable routa-caddy", func() error { return supervisor.EnableNow(stack.CaddyUnit) }},
		{"wait for Caddy admin API", waitForCaddyAdmin},
		{"trust Caddy local CA (will sudo)", ca.Install},
		{"enable routa-dns", func() error { return supervisor.EnableNow(stack.DNSUnit) }},
	}
	for _, s := range steps {
		fmt.Printf("→ %s\n", s.name)
		if err := s.fn(); err != nil {
			return fmt.Errorf("%s: %w", s.name, err)
		}
	}
	fmt.Println()
	fmt.Println("Done. Verify:")
	fmt.Println("  dig @127.0.0.1 -p 1053 example.test")
	if runtime.GOOS == "darwin" {
		fmt.Println("  routa doctor")
	} else {
		fmt.Println("  systemctl --user status routa-dns routa-caddy")
	}
	fmt.Println()
	fmt.Println("Note: system-wide *.test routing does not change until cutover. To test routa's DNS")
	fmt.Println("specifically, query 127.0.0.1:1053 directly. Cutover swaps the system resolver.")
	return nil
}

func waitForCaddyAdmin() error {
	deadline := time.Now().Add(8 * time.Second)
	client := &http.Client{Timeout: 500 * time.Millisecond}
	for time.Now().Before(deadline) {
		resp, err := client.Get("http://127.0.0.1:2019/config/")
		if err == nil {
			resp.Body.Close()
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	if runtime.GOOS == "darwin" {
		return fmt.Errorf("Caddy admin API at 127.0.0.1:2019 didn't come up within 8s — check `routa logs`")
	}
	return fmt.Errorf("Caddy admin API at 127.0.0.1:2019 didn't come up within 8s — check `systemctl --user status routa-caddy`")
}

// unitsStepName names the step that writes routa's services for the
// service manager in use.
func unitsStepName() string {
	if runtime.GOOS == "darwin" {
		return "write launch agents"
	}
	return "write systemd user units"
}

func checkInstallDependencies() error {
	missing := missingInstallDependencies(runtime.GOOS, exec.LookPath)
	if len(missing) == 0 {
		return nil
	}
	return installDependencyError(runtime.GOOS, missing)
}

func installDependencyError(goos string, missing []string) error {
	if goos == "darwin" {
		return fmt.Errorf("missing required command(s): %s. Install it with Homebrew: brew install caddy", strings.Join(missing, ", "))
	}
	return fmt.Errorf("missing required command(s): %s. Install dependencies with your system package manager (Arch example: sudo pacman -S caddy p11-kit systemd)", strings.Join(missing, ", "))
}

// missingInstallDependencies lists the commands install needs that are not
// on PATH. macOS has its own trust store and service manager, so it needs
// only Caddy.
func missingInstallDependencies(goos string, lookPath func(string) (string, error)) []string {
	required := []string{"caddy", "trust", "systemctl"}
	if goos == "darwin" {
		required = []string{"caddy"}
	}
	var missing []string
	for _, name := range required {
		if _, err := lookPath(name); err != nil {
			missing = append(missing, name)
		}
	}
	return missing
}

func ensureDirs() error {
	for _, d := range []string{
		paths.DataDir(), paths.StateDir(), paths.ConfigDir(),
		paths.RunDir(), paths.LogDir(), paths.PHPDir(),
		paths.CADir(), paths.SitesDir(),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	return nil
}
