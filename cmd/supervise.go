package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/scottzirkel/routa/internal/supervisor"
)

// superviseCmd is what a macOS launch agent runs for a program with
// pre-start steps, since launchd has none: it runs the steps, then becomes
// the program, keeping the process launchd watches.
var superviseCmd = &cobra.Command{
	Use:    "supervise <unit>",
	Short:  "Run a unit's pre-start steps, then its program (invoked by launchd)",
	Hidden: true,
	Args:   cobra.ExactArgs(1),
	RunE: func(_ *cobra.Command, args []string) error {
		spec, err := supervisor.Launchd{}.LoadSpec(args[0])
		if err != nil {
			return fmt.Errorf("load %s: %w", args[0], err)
		}
		if len(spec.Exec) == 0 {
			return fmt.Errorf("%s has no command", args[0])
		}
		runPreStart(spec.PreStart)
		return syscall.Exec(spec.Exec[0], spec.Exec, os.Environ())
	},
}

// runPreStart runs each step with its output in the program's log. A step
// that fails does not stop the start, as with systemd's "-" prefix.
func runPreStart(steps [][]string) {
	for _, step := range steps {
		if len(step) == 0 {
			continue
		}
		c := exec.Command(step[0], step[1:]...)
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		if err := c.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "routa supervise: %s: %v (continuing)\n", step[0], err)
		}
	}
}

func init() {
	rootCmd.AddCommand(superviseCmd)
}
