package cmd

import (
	"fmt"
	"io"
	"os"
	"runtime"

	"github.com/spf13/cobra"

	"github.com/scottzirkel/routa/internal/cutover"
	"github.com/scottzirkel/routa/internal/macsys"
)

var (
	cutoverPlanOnly bool
	cutoverRollback bool
)

var cutoverCmd = &cobra.Command{
	Use:   "cutover",
	Short: "Swap routa onto :80/:443 and route *.test through it",
	Long: `cutover atomically swaps routa onto standard HTTP/TLS ports and
system-wide .test routing. The destructive system changes (resolv.conf swap,
systemd-resolved drop-in, port range, legacy service shutdown) are emitted as a single
sudo-able shell block — copy and run it. Then re-run "routa cutover" and it
will detect the changed state and finish the user-side swap (Caddy → :80/:443).

  routa cutover                # show plan + sudo block, or finalize if sudo done
  routa cutover --plan         # only show the plan, never finalize
  routa cutover --rollback     # show the reverse sudo block + revert Caddy
`,
	RunE: runCutover,
}

func init() {
	if runtime.GOOS == "darwin" {
		cutoverCmd.Short = "Not needed on macOS: routa install does it"
		cutoverCmd.Long = `On macOS there is no separate cutover. routa install sends *.test and
ports 80 and 443 to routa, and routa uninstall undoes it.`
	}
	cutoverCmd.Flags().BoolVar(&cutoverPlanOnly, "plan", false, "only show the plan; do not finalize")
	cutoverCmd.Flags().BoolVar(&cutoverRollback, "rollback", false, "reverse a previous cutover")
	rootCmd.AddCommand(cutoverCmd)
}

func runCutover(_ *cobra.Command, _ []string) error {
	if runtime.GOOS == "darwin" {
		macCutover(os.Stdout, cutoverRollback, macsys.Applied())
		return nil
	}
	if cutoverRollback {
		return runRollback()
	}

	phase := cutover.Detect()
	switch phase {
	case cutover.PhaseTwo:
		fmt.Println("Already in Phase 2 (routa on :80/:443). Nothing to do.")
		fmt.Println("To revert, run: routa cutover --rollback")
		return nil
	case cutover.PhasePartial:
		// Root changes in place with Caddy not yet moved is the normal state
		// between running the root block and finishing, not a problem.
		if !cutover.SystemSideApplied() {
			fmt.Println("⚠  System is in a partial state (DNS swapped but Caddy still on :8443, or vice versa).")
			fmt.Println("   Continuing will attempt to complete the cutover.")
		}
	}

	checks := cutover.Preflight()
	fmt.Println("Pre-flight:")
	failed := 0
	for _, c := range checks {
		mark := "✓"
		if !c.OK {
			mark = "✗"
			failed++
		}
		fmt.Printf("  %s %s — %s\n", mark, c.Name, c.Detail)
	}
	if failed > 0 {
		return fmt.Errorf("%d preflight check(s) failed", failed)
	}

	// Detect what's already done so we know whether the user still needs the sudo block.
	sudoDone := cutover.SystemSideApplied()

	fmt.Println()
	if !sudoDone {
		fmt.Println("Step 1 — run this as root (single block):")
		fmt.Println(divider)
		fmt.Println(cutover.SudoBlock())
		fmt.Println(divider)
		fmt.Println()
		if cutoverPlanOnly {
			fmt.Println("(plan only — re-run `routa cutover` after the sudo block to finalize)")
			return nil
		}
		fmt.Println("After the block runs, re-invoke: routa cutover")
		return nil
	}

	if cutoverPlanOnly {
		fmt.Println("Sudo step already applied. Re-run without --plan to finalize the user side.")
		return nil
	}

	fmt.Println("Sudo step detected as applied. Finalizing user side:")
	fmt.Println("→ stop routa-caddy, swap to Phase 2 Caddyfile (ports 80/443), restart")
	if err := cutover.SwapToPhaseTwo(); err != nil {
		return err
	}
	fmt.Println("✓ routa-caddy bound :443")
	fmt.Println()
	fmt.Println("Cutover complete. Verify in a browser at https://<any>.test (no port).")
	fmt.Println("Rollback: routa cutover --rollback")
	return nil
}

func runRollback() error {
	systemSideStillApplied := cutover.SystemSideStillApplied()

	if systemSideStillApplied {
		fmt.Println("Step 1 — run this as root to revert the system changes:")
		fmt.Println(divider)
		fmt.Println(cutover.SudoRollbackBlock())
		fmt.Println(divider)
		fmt.Println()
		fmt.Println("After the block runs, re-invoke: routa cutover --rollback")
		return nil
	}

	fmt.Println("System changes already reverted. Swapping routa-caddy back to alt ports.")
	if err := cutover.SwapToPhaseOne(); err != nil {
		return err
	}
	fmt.Println("✓ routa-caddy back on :8080/:8443. Legacy services can own the standard ports again.")
	return nil
}

// macCutover explains that a Mac has no separate cutover: routa install
// does it, and routa uninstall undoes it.
func macCutover(w io.Writer, rollback, applied bool) {
	switch {
	case rollback:
		fmt.Fprintln(w, "On macOS there is no cutover to roll back. To remove routa, including its")
		fmt.Fprintln(w, "*.test routing and ports 80 and 443, run: routa uninstall")
	case applied:
		fmt.Fprintln(w, "Nothing to do: on macOS, routa install already sends *.test and ports 80 and 443 to routa.")
	default:
		fmt.Fprintln(w, "On macOS there is no separate cutover. Run routa install: it sends *.test and")
		fmt.Fprintln(w, "ports 80 and 443 to routa, asking for your password once.")
	}
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

const divider = "─────────────────────────────────────────────────────────────"
