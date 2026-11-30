package diag

import (
	"os/exec"

	"github.com/scottzirkel/routa/internal/macsys"
)

// runMac is the macOS set of checks: there is no resolv.conf to swap and no
// systemd, so it looks at the .test resolver file, ports 80 and 443, launchd,
// and Caddy from Homebrew.
func runMac() []Check {
	installed := macsys.ForwardInstalled()
	var portsErr error
	if installed {
		portsErr = macsys.CheckPorts(0)
	}
	return []Check{
		checkMacResolver(macsys.ResolverOwner()),
		checkMacPorts(installed, portsErr),
		checkMacOtherStack(),
		checkLaunchd(),
		checkRequiredBinary("caddy", "Required as the reverse proxy. Install it with Homebrew: brew install caddy"),
	}
}

func checkMacResolver(owner string) Check {
	c := Check{Name: macsys.ResolverFile}
	switch owner {
	case "routa":
		c.Status = OK
		c.Detail = "sends *.test to routa's DNS"
	case "other":
		c.Status = Warn
		c.Detail = "written by another tool"
		c.Hint = "Another local dev tool (Valet or Herd) answers *.test. Run `routa install` to send *.test to routa; `routa uninstall` puts the other file back."
	default:
		c.Status = Warn
		c.Detail = "not present"
		c.Hint = "Run `routa install` to send *.test to routa."
	}
	return c
}

// checkMacPorts reports whether ports 80 and 443 reach routa's Caddy.
func checkMacPorts(installed bool, err error) Check {
	c := Check{Name: "ports 80 and 443"}
	switch {
	case !installed:
		c.Status = Warn
		c.Detail = "not set up"
		c.Hint = "Run `routa install` to send ports 80 and 443 to routa."
	case err != nil:
		c.Status = Fail
		c.Detail = err.Error()
		c.Hint = macsys.PortAdvice(err)
	default:
		c.Status = OK
		c.Detail = "reach routa's Caddy"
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
			c.Hint = "While it runs it holds ports 80 and 443. Stop it (valet stop, or quit Herd) and routa takes them over."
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
