package diag

import (
	"github.com/scottzirkel/routa/internal/supervisor"

	"os"
	"os/exec"
	"runtime"
	"strings"
)

type Status string

const (
	OK     Status = "ok"
	Warn   Status = "warn"
	Fail   Status = "fail"
	Absent Status = "absent"
)

type Check struct {
	Name   string
	Status Status
	Detail string
	Hint   string
}

func Run() []Check {
	if runtime.GOOS == "darwin" {
		return runMac()
	}
	return []Check{
		checkResolvConf(),
		checkLegacyLocalDevStack(),
		checkSystemdResolved(),
		checkSystemdUser(),
		checkRequiredBinary("caddy", "Required as the reverse proxy. Install Caddy with your system package manager."),
		checkOptionalBinary("dnsmasq", "Optional fallback. Already present is fine."),
		checkRequiredBinary("trust", "Required to install routa's local CA into the system trust store. Usually provided by p11-kit."),
	}
}

func checkResolvConf() Check {
	c := Check{Name: "/etc/resolv.conf"}
	target, err := os.Readlink("/etc/resolv.conf")
	if err != nil {
		st, statErr := os.Stat("/etc/resolv.conf")
		if statErr != nil {
			c.Status = Fail
			c.Detail = statErr.Error()
			return c
		}
		c.Status = Warn
		c.Detail = "regular file, mode " + st.Mode().String() + " (not a symlink)"
		c.Hint = "Cutover will replace this with a symlink to /run/systemd/resolve/stub-resolv.conf"
		return c
	}
	c.Detail = "symlink → " + target
	switch {
	case strings.Contains(target, "valet-linux"):
		c.Status = Warn
		c.Hint = "Another local dev resolver owns your resolver. `routa install` uses alt ports. `routa cutover` will atomically swap once you've verified."
	case strings.Contains(target, "systemd"):
		c.Status = OK
	default:
		c.Status = Warn
		c.Hint = "Unfamiliar resolver target. Cutover expects to symlink to /run/systemd/resolve/stub-resolv.conf"
	}
	return c
}

func checkLegacyLocalDevStack() Check {
	c := Check{Name: "legacy local dev stack"}
	if _, err := os.Stat("/opt/valet-linux"); err == nil {
		c.Status = Warn
		c.Detail = "existing local dev stack detected"
		c.Hint = "OK during install — routa uses alt ports. Cutover will stop legacy services and reclaim 80/443/53."
		return c
	}
	c.Status = OK
	c.Detail = "not detected"
	return c
}

func checkSystemdResolved() Check {
	c := Check{Name: "systemd-resolved"}
	out, _ := exec.Command("systemctl", "is-active", "systemd-resolved.service").CombinedOutput()
	state := strings.TrimSpace(string(out))
	c.Detail = state
	switch state {
	case "active":
		c.Status = OK
	case "inactive", "dead":
		c.Status = Warn
		c.Hint = "Cutover will enable systemd-resolved and add a route sending *.test to routa's DNS. `install` doesn't touch this."
	default:
		c.Status = Warn
		c.Hint = "Unexpected state — check `systemctl status systemd-resolved`."
	}
	return c
}

func checkSystemdUser() Check {
	c := Check{Name: "systemd --user"}
	state, err := supervisor.SessionState()
	if err != nil && state == "" {
		c.Status = Fail
		c.Detail = err.Error()
		return c
	}
	c.Status = OK
	c.Detail = state
	return c
}

func checkRequiredBinary(name, hint string) Check {
	c := checkBinary(name, hint)
	if c.Status == Absent {
		c.Status = Fail
	}
	return c
}

func checkOptionalBinary(name, hint string) Check {
	return checkBinary(name, hint)
}

func checkBinary(name, hint string) Check {
	c := Check{Name: name}
	path, err := exec.LookPath(name)
	if err != nil {
		c.Status = Absent
		c.Hint = hint
		return c
	}
	c.Status = OK
	c.Detail = path
	return c
}
