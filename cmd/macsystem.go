package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/spf13/cobra"

	"github.com/scottzirkel/routa/internal/macsys"
)

// macSystemCmd makes routa's root changes on macOS. install and uninstall
// run it through sudo, so a person types their password once and never
// copies a root script.
var macSystemCmd = &cobra.Command{
	Use:    "mac-system",
	Short:  "Make or undo routa's root changes on macOS (run by install and uninstall)",
	Hidden: true,
}

func init() {
	macSystemCmd.AddCommand(&cobra.Command{
		Use:   "apply",
		Short: "Send *.test and ports 80 and 443 to routa",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			if err := requireMacRoot(); err != nil {
				return err
			}
			exe, err := routaExecutable()
			if err != nil {
				return err
			}
			return macsys.Live().Apply(exe)
		},
	})
	macSystemCmd.AddCommand(&cobra.Command{
		Use:   "remove",
		Short: "Undo apply and put back another tool's .test resolver file",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			if err := requireMacRoot(); err != nil {
				return err
			}
			return macsys.Live().Remove()
		},
	})
	rootCmd.AddCommand(macSystemCmd)
}

func requireMacRoot() error {
	if runtime.GOOS != "darwin" {
		return fmt.Errorf("mac-system is for macOS only")
	}
	if os.Geteuid() != 0 {
		return fmt.Errorf("mac-system must run as root; routa install runs it with sudo")
	}
	return nil
}

func routaExecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

// runMacSystem runs `routa mac-system <action>` with sudo, which asks for
// the password if sudo has not already.
func runMacSystem(action string) error {
	exe, err := routaExecutable()
	if err != nil {
		return err
	}
	cmd := exec.Command("sudo", exe, "mac-system", action)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
