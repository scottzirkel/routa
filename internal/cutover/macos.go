package cutover

import (
	"os"
	"strings"

	"github.com/scottzirkel/routa/internal/caddyconf"
)

// On macOS, cutover sends *.test to routa's DNS with a file in
// /etc/resolver, which the system resolver reads for that one domain. macOS
// lets a user bind ports below 1024 only on all interfaces, and routa keeps
// Caddy on 127.0.0.1, so pf (the packet filter) forwards 127.0.0.1:80 and
// :443 to Caddy's 8080 and 8443. A root launch daemon reloads that forward
// at startup. Caddy stays a user process.

// MacResolverFile is the resolver file for *.test.
const MacResolverFile = "/etc/resolver/test"

// macResolverIsRouta reports whether a resolver file's content sends
// queries to routa's DNS on port 1053.
func macResolverIsRouta(content string) bool {
	var nameserver, port bool
	for _, line := range strings.Split(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		switch {
		case fields[0] == "nameserver" && fields[1] == "127.0.0.1":
			nameserver = true
		case fields[0] == "port" && fields[1] == "1053":
			port = true
		}
	}
	return nameserver && port
}

// MacResolverApplied reports whether /etc/resolver/test is routa's.
func MacResolverApplied() bool {
	data, err := os.ReadFile(MacResolverFile)
	return err == nil && macResolverIsRouta(string(data))
}

// MacResolverOwner says who wrote /etc/resolver/test: "" when it is absent,
// "routa" when it is routa's, or "other" (such as Valet or Herd).
func MacResolverOwner() string {
	data, err := os.ReadFile(MacResolverFile)
	switch {
	case err != nil:
		return ""
	case macResolverIsRouta(string(data)):
		return "routa"
	default:
		return "other"
	}
}

// The pf forward: its rules, the anchor they load into, and the launch
// daemon that loads them at startup. macOS's /etc/pf.conf already evaluates
// every anchor under com.apple/, so pf.conf itself is left alone.
const (
	MacPFRules  = "/etc/pf.anchors/dev.routa"
	MacPFDaemon = "/Library/LaunchDaemons/dev.routa.pf.plist"
	macPFAnchor = "com.apple/routa"
)

// MacPortForwardApplied reports whether the pf forward is installed.
func MacPortForwardApplied() bool {
	return fileExists(MacPFRules) && fileExists(MacPFDaemon)
}

// MacResolverBackup is where the sudo block keeps a resolver file another
// tool wrote, such as Valet's or Herd's, so rollback can put it back.
const MacResolverBackup = "/etc/resolver/test.routa-backup"

const macSudoBlock = `# === routa cutover (macOS) — run as root, single block ===
set -e

# 1) Keep a .test resolver file another tool (Valet, Herd) wrote, so
#    "routa cutover --rollback" can put it back.
mkdir -p /etc/resolver
if [ -f /etc/resolver/test ] && ! grep -q '^port 1053$' /etc/resolver/test; then
    mv /etc/resolver/test /etc/resolver/test.routa-backup
fi

# 2) Send *.test to routa's DNS.
printf 'nameserver 127.0.0.1\nport 1053\n' > /etc/resolver/test

# 3) Forward ports 80 and 443 on 127.0.0.1 to routa's Caddy on 8080 and
#    8443. macOS lets a user bind those ports only on all interfaces, and
#    routa keeps Caddy on 127.0.0.1.
cat > /etc/pf.anchors/dev.routa <<'RULES'
rdr pass on lo0 inet proto tcp from any to 127.0.0.1 port 80 -> 127.0.0.1 port 8080
rdr pass on lo0 inet proto tcp from any to 127.0.0.1 port 443 -> 127.0.0.1 port 8443
RULES

# 4) Load the forward now and at every startup. The daemon loads macOS's own
#    pf.conf only if nothing has, since that is what evaluates com.apple/*.
cat > /Library/LaunchDaemons/dev.routa.pf.plist <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>dev.routa.pf</string>
	<key>ProgramArguments</key>
	<array>
		<string>/bin/sh</string>
		<string>-c</string>
		<string>/sbin/pfctl -s nat 2>/dev/null | grep -q 'com.apple/' || /sbin/pfctl -f /etc/pf.conf; /sbin/pfctl -a com.apple/routa -f /etc/pf.anchors/dev.routa &amp;&amp; /sbin/pfctl -E</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
</dict>
</plist>
PLIST
chown root:wheel /Library/LaunchDaemons/dev.routa.pf.plist
chmod 644 /Library/LaunchDaemons/dev.routa.pf.plist
launchctl bootout system/dev.routa.pf 2>/dev/null || true
launchctl bootstrap system /Library/LaunchDaemons/dev.routa.pf.plist

# 5) Drop cached answers so the change takes effect now.
dscacheutil -flushcache
killall -HUP mDNSResponder 2>/dev/null || true
`

const macSudoRollbackBlock = `# === routa cutover rollback (macOS) — run as root ===
set -e

# 1) Remove routa's .test resolver file.
if [ -f /etc/resolver/test ] && grep -q '^port 1053$' /etc/resolver/test; then
    rm -f /etc/resolver/test
fi

# 2) Put back the file routa set aside, such as Valet's or Herd's.
if [ -f /etc/resolver/test.routa-backup ]; then
    mv /etc/resolver/test.routa-backup /etc/resolver/test
fi

# 3) Remove the port forward. pf itself stays on: other tools may use it,
#    and with routa's rules gone it changes nothing.
launchctl bootout system/dev.routa.pf 2>/dev/null || true
rm -f /Library/LaunchDaemons/dev.routa.pf.plist /etc/pf.anchors/dev.routa
pfctl -a com.apple/routa -F all 2>/dev/null || true

dscacheutil -flushcache
killall -HUP mDNSResponder 2>/dev/null || true
`

func detectMac() Phase {
	system := MacResolverApplied() && MacPortForwardApplied()
	anySystem := MacResolverApplied() || MacPortForwardApplied()
	cutoverConfig := routaCaddyfileIsPhaseTwo()
	caddyUp := portBound("127.0.0.1:8443")
	switch {
	// Before cutover, whether Caddy answers on 8443 depends on there being
	// sites; preflight checks that, so it does not make this phase partial.
	case !anySystem && !cutoverConfig:
		return PhaseOne
	case system && cutoverConfig && caddyUp && portBound("127.0.0.1:443"):
		return PhaseTwo
	}
	return PhasePartial
}

// routaCaddyfileIsPhaseTwo reports whether routa's Caddyfile is the
// post-cutover one.
func routaCaddyfileIsPhaseTwo() bool {
	data, err := os.ReadFile(caddyconf.Path())
	return err == nil && caddyconf.IsPhaseTwo(data)
}

func macPreflight() []Check {
	checks := []Check{
		unitActive("routa-dns.service", "user"),
		unitActive("routa-caddy.service", "user"),
		hasSites(),
	}
	// Once the forward is in, a connection to 80 or 443 reaches routa's Caddy.
	ours := MacPortForwardApplied()
	for _, port := range []string{"80", "443"} {
		c := Check{Name: "port " + port, OK: true, Detail: "free"}
		if portBound("127.0.0.1:"+port) && !ours {
			c.OK = false
			c.Detail = "in use by another program; stop Valet (valet stop) or quit Herd, then run routa cutover again"
		}
		checks = append(checks, c)
	}
	resolver := Check{Name: MacResolverFile, OK: true, Detail: "not present"}
	if data, err := os.ReadFile(MacResolverFile); err == nil {
		if macResolverIsRouta(string(data)) {
			resolver.Detail = "already routa's"
		} else {
			resolver.Detail = "written by another tool; it is set aside and put back by rollback"
		}
	}
	return append(checks, resolver)
}
