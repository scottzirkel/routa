package diag

import (
	"os/exec"

	"github.com/scottzirkel/routa/internal/cutover"
)

// runMac is the macOS set of checks: there is no resolv.conf to swap and no
// systemd, so it looks at the .test resolver file, ports 80 and 443, launchd,
// and Caddy from Homebrew.
func runMac() []Check {
	return []Check{
		checkMacResolver(cutover.MacResolverOwner()),
		checkMacOtherStack(),
		checkLaunchd(),
		checkRequiredBinary("caddy", "Required as the reverse proxy. Install it with Homebrew: brew install caddy"),
	}
}

func checkMacResolver(owner string) Check {
	c := Check{Name: cutover.MacResolverFile}
	switch owner {
	case "routa":
		c.Status = OK
		c.Detail = "sends *.test to routa's DNS"
	case "other":
		c.Status = Warn
		c.Detail = "written by another tool"
		c.Hint = "Another local dev tool (Valet or Herd) answers *.test. `routa install` uses alt ports; `routa cutover` sets this file aside and rollback puts it back."
	default:
		c.Status = OK
		c.Detail = "not present"
		c.Hint = "`routa cutover` writes it to send *.test to routa's DNS."
	}
	return c
}

// checkMacOtherStack warns when Valet or Herd is installed, since either
// holds ports 80 and 443 while it runs.
func checkMacOtherStack() Check {
	c := Check{Name: "other local dev stack", Status: OK, Detail: "not detected"}
	for _, name := range []string{"valet", "herd"} {
		if _, err := exec.LookPath(name); err == nil {
			c.Status = Warn
			c.Detail = name + " installed"
			c.Hint = "OK during install — routa uses alt ports. Stop it (valet stop, or quit Herd) before `routa cutover`."
			return c
		}
	}
	return c
}

func checkLaunchd() Check {
	c := checkSystemdUser()
	c.Name = "launchd"
	return c
}
