package cutover

import (
	"os"
	"strings"

	"github.com/scottzirkel/routa/internal/caddyconf"
)

// On macOS, cutover sends *.test to routa's DNS with a file in
// /etc/resolver, which the system resolver reads for that one domain. Caddy
// binds ports 80 and 443 as the user, which macOS allows, so nothing else
// changes as root.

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

# 3) Drop cached answers so the change takes effect now.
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

dscacheutil -flushcache
killall -HUP mDNSResponder 2>/dev/null || true
`

func detectMac() Phase {
	resolver := MacResolverApplied()
	caddyOnStd := routaCaddyOnStandardPorts() && (portBound("127.0.0.1:443") || portBound(":443"))
	caddyOnAlt := portBound("127.0.0.1:8443")
	if !resolver && !caddyOnStd && caddyOnAlt {
		return PhaseOne
	}
	if resolver && caddyOnStd {
		return PhaseTwo
	}
	return PhasePartial
}

// routaCaddyOnStandardPorts reports whether routa's Caddyfile already
// listens on 80 and 443, so a listener there is routa's own.
func routaCaddyOnStandardPorts() bool {
	data, err := os.ReadFile(caddyconf.Path())
	return err == nil && strings.Contains(string(data), "https_port 443\n")
}

func macPreflight() []Check {
	checks := []Check{
		unitActive("routa-dns.service", "user"),
		unitActive("routa-caddy.service", "user"),
		hasSites(),
	}
	ours := routaCaddyOnStandardPorts()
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
