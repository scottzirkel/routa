// Package cutover orchestrates the swap to routa-on-standard-ports.
// The destructive system mutations are
// emitted as a single shell block for the user to run with sudo;
// the user-side parts (Caddyfile swap, routa-caddy restart) we do.
package cutover

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/scottzirkel/routa/internal/caddyconf"
	"github.com/scottzirkel/routa/internal/paths"
	"github.com/scottzirkel/routa/internal/stack"
	"github.com/scottzirkel/routa/internal/supervisor"
)

type Phase int

const (
	PhaseOne     Phase = 1 // running routa on alt ports
	PhaseTwo     Phase = 2 // routa owns 80/443 and *.test resolution
	PhasePartial Phase = -1
)

func Detect() Phase {
	if runtime.GOOS == "darwin" {
		return detectMac()
	}
	resolvOK := resolvIsSystemdStub()
	perLink := perLinkDropinExists()
	caddyOnStd := portBound("127.0.0.1:443") || portBound(":443")
	caddyOnAlt := portBound("127.0.0.1:8443")
	return detectPhase(resolvOK, perLink, caddyOnStd, caddyOnAlt)
}

func detectPhase(resolvOK, perLink, caddyOnStd, caddyOnAlt bool) Phase {
	if !perLink && !caddyOnStd && caddyOnAlt {
		return PhaseOne
	}
	if resolvOK && perLink && caddyOnStd {
		return PhaseTwo
	}
	return PhasePartial
}

func perLinkDropinExists() bool {
	matches, _ := filepath.Glob("/etc/systemd/network/*.network.d/routa.conf")
	return len(matches) > 0
}

func resolvIsSystemdStub() bool {
	target, err := os.Readlink("/etc/resolv.conf")
	if err != nil {
		return false
	}
	return strings.Contains(target, "systemd/resolve")
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

func portBound(addr string) bool {
	c, err := net.DialTimeout("tcp", addr, 200*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

type Check struct {
	Name   string
	OK     bool
	Detail string
}

func Preflight() []Check {
	if runtime.GOOS == "darwin" {
		return macPreflight()
	}
	checks := []Check{
		unitActive("routa-dns.service", "user"),
		unitActive("routa-caddy.service", "user"),
		hasSites(),
	}
	checks = append(checks, unitState("valet-dns.service", "legacy DNS service (will be disabled)"))
	checks = append(checks, unitState("nginx.service", "nginx (will be disabled)"))
	return checks
}

func unitActive(unit, scope string) Check {
	var state string
	if scope == "user" {
		state, _ = supervisor.ActiveState(unit)
	} else {
		out, _ := exec.Command("systemctl", "is-active", unit).Output()
		state = strings.TrimSpace(string(out))
	}
	return Check{
		Name:   unit,
		OK:     state == "active",
		Detail: state,
	}
}

func unitState(unit, label string) Check {
	out, _ := exec.Command("systemctl", "is-active", unit).Output()
	state := strings.TrimSpace(string(out))
	// "active" is OK for our purposes (means there's something to stop).
	return Check{
		Name:   label,
		OK:     true,
		Detail: state,
	}
}

// hasSites requires at least one site, since Caddy serves HTTPS only for
// sites and cutover checks that HTTPS answers on the standard port.
func hasSites() Check {
	entries, _ := os.ReadDir(paths.SitesDir())
	c := Check{
		Name:   "configured sites",
		OK:     len(entries) > 0,
		Detail: fmt.Sprintf("%d", len(entries)),
	}
	if !c.OK {
		c.Detail = "none yet; link a project with `routa link` or track a folder with `routa track <dir>`, then run routa cutover again"
	}
	return c
}

// systemd-resolved's *global* Domains= only adds a search/routing domain
// to the global server pool — it does NOT pin queries to a specific server.
// For per-domain server selection we need PER-LINK config, which means a
// drop-in in /etc/systemd/network/<file>.d/ for each existing .network file.
const sudoBlock = `# === routa cutover — run as root, single block ===
set -e

# 1) Refuse to continue if there are no systemd-networkd .network files to patch.
found_network=0
for nf in /etc/systemd/network/*.network; do
    [ -f "$nf" ] || continue
    found_network=1
    break
done
if [ "$found_network" -eq 0 ]; then
    echo "routa cutover needs at least one /etc/systemd/network/*.network file for per-link ~test routing." >&2
    exit 1
fi

# 2) Allow user processes (routa-caddy under systemd --user) to bind low ports.
echo 'net.ipv4.ip_unprivileged_port_start=80' > /etc/sysctl.d/50-routa.conf
sysctl --system >/dev/null

# 3) Stop and disable legacy local-dev services + dnsmasq.
systemctl disable --now valet-dns.service nginx.service dnsmasq.service 2>/dev/null || true

# 4) Restore /etc/resolv.conf to systemd-resolved's stub.
rm -f /etc/resolv.conf
ln -sf /run/systemd/resolve/stub-resolv.conf /etc/resolv.conf

# 5) Make sure systemd-resolved is up.
systemctl enable --now systemd-resolved.service

# 6) Per-link routing: each managed interface gets *.test → 127.0.0.1:1053.
for nf in /etc/systemd/network/*.network; do
    [ -f "$nf" ] || continue
    base=$(basename "$nf" .network)
    mkdir -p "/etc/systemd/network/${base}.network.d"
    cat > "/etc/systemd/network/${base}.network.d/routa.conf" <<'CONF'
[Network]
DNS=127.0.0.1:1053
Domains=~test
CONF
done

# 7) Reload networkd + restart resolved to apply.
networkctl reload
systemctl restart systemd-resolved.service
`

const sudoRollbackBlock = `# === routa cutover rollback — run as root ===
set -e

# 1) Re-enable legacy local-dev services.
systemctl enable --now valet-dns.service nginx.service dnsmasq.service 2>/dev/null || true

# 2) Remove per-link routing drop-ins.
for d in /etc/systemd/network/*.network.d; do
    rm -f "$d/routa.conf"
    rmdir --ignore-fail-on-non-empty "$d" 2>/dev/null || true
done
networkctl reload 2>/dev/null || true

# 3) Remove any stale global drop-in (from earlier routa versions).
rm -f /etc/systemd/resolved.conf.d/routa.conf
systemctl restart systemd-resolved.service 2>/dev/null || true

# 4) Restore a working resolver target.
rm -f /etc/resolv.conf
if [ -f /opt/valet-linux/resolv.conf ]; then
    ln -sf /opt/valet-linux/resolv.conf /etc/resolv.conf
else
    ln -sf /run/systemd/resolve/stub-resolv.conf /etc/resolv.conf
fi

# 5) Restore default unprivileged port range.
rm -f /etc/sysctl.d/50-routa.conf
sysctl --system >/dev/null
`

// SudoBlock is the shell block the user runs as root to cut over.
func SudoBlock() string {
	if runtime.GOOS == "darwin" {
		return macSudoBlock
	}
	return sudoBlock
}

// SudoRollbackBlock is the shell block that undoes SudoBlock.
func SudoRollbackBlock() string {
	if runtime.GOOS == "darwin" {
		return macSudoRollbackBlock
	}
	return sudoRollbackBlock
}

// SystemSideApplied reports whether the root-side changes are all in place.
func SystemSideApplied() bool {
	if runtime.GOOS == "darwin" {
		return MacResolverApplied() && MacPortForwardApplied()
	}
	return allApplied(resolvIsSystemdStub(), perLinkDropinExists(), fileExists("/etc/sysctl.d/50-routa.conf"))
}

// SystemSideStillApplied reports whether any root-side change is left.
func SystemSideStillApplied() bool {
	if runtime.GOOS == "darwin" {
		return MacResolverApplied() || fileExists(MacResolverBackup) || fileExists(MacPFRules) || fileExists(MacPFDaemon)
	}
	return anyApplied(resolvIsSystemdStub(), perLinkDropinExists(), fileExists("/etc/sysctl.d/50-routa.conf"))
}

// allApplied is true when every root-side change is in place, so cutover can
// finish. anyApplied is true while any is left, so rollback still needs root.
func allApplied(resolv, perLink, sysctl bool) bool { return resolv && perLink && sysctl }
func anyApplied(resolv, perLink, sysctl bool) bool { return resolv || perLink || sysctl }

// SwapToPhaseTwo restarts routa-caddy on standard ports.
func SwapToPhaseTwo() error {
	if err := supervisor.Stop(stack.CaddyUnit); err != nil {
		return fmt.Errorf("stop routa-caddy: %w", err)
	}
	if err := caddyconf.Write(caddyconf.PhaseTwo()); err != nil {
		return fmt.Errorf("write Caddyfile (Phase 2): %w", err)
	}
	if err := supervisor.EnableNow(stack.CaddyUnit); err != nil {
		return fmt.Errorf("start routa-caddy: %w", err)
	}
	// Wait for it to actually bind.
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if portBound("127.0.0.1:443") || portBound(":443") {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	if runtime.GOOS == "darwin" {
		return fmt.Errorf("routa-caddy is not reachable on :443 within 10s — check `routa doctor`, and that the port forward is loaded: `sudo pfctl -a %s -s nat`", macPFAnchor)
	}
	return fmt.Errorf("routa-caddy didn't bind :443 within 10s — check `systemctl --user status routa-caddy`")
}

// SwapToPhaseOne restarts routa-caddy on the alt ports.
func SwapToPhaseOne() error {
	if err := supervisor.Stop(stack.CaddyUnit); err != nil {
		return fmt.Errorf("stop routa-caddy: %w", err)
	}
	if err := caddyconf.Write(caddyconf.PhaseOne()); err != nil {
		return fmt.Errorf("write Caddyfile (Phase 1): %w", err)
	}
	if err := supervisor.EnableNow(stack.CaddyUnit); err != nil {
		return fmt.Errorf("start routa-caddy: %w", err)
	}
	return nil
}
