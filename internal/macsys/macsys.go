// Package macsys makes the macOS changes that need root, so that
// https://<site>.test works with no port:
//
//   - /etc/resolver/test sends *.test to routa's DNS on port 1053.
//   - A root launch daemon runs `routa forward`, which relays 127.0.0.1
//     ports 80 and 443 to routa's Caddy on 8080 and 8443. macOS lets a user
//     process bind those ports only on all interfaces, and routa keeps Caddy
//     on 127.0.0.1.
//
// routa install runs Apply through sudo; routa uninstall runs Remove.
package macsys

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/scottzirkel/routa/internal/supervisor"
)

const (
	// ResolverFile is the resolver file for *.test.
	ResolverFile = "/etc/resolver/test"
	// ResolverBackup keeps a resolver file another tool wrote, such as
	// Valet's or Herd's, so Remove can put it back.
	ResolverBackup = "/etc/resolver/test.routa-backup"

	// Helper is a root-owned copy of routa that the daemon runs, so the
	// daemon never runs a file a user can change.
	Helper      = "/Library/PrivilegedHelperTools/dev.routa.forward"
	DaemonLabel = "dev.routa.forward"
	DaemonPlist = "/Library/LaunchDaemons/dev.routa.forward.plist"
	DaemonLog   = "/Library/Logs/dev.routa.forward.log"

	// routa v1.17.0 forwarded the ports with pf instead, which macOS skips
	// on loopback when another tool has turned pf on. Apply and Remove
	// clear it.
	oldPFRules  = "/etc/pf.anchors/dev.routa"
	oldPFDaemon = "/Library/LaunchDaemons/dev.routa.pf.plist"
	oldPFLabel  = "dev.routa.pf"
	oldPFAnchor = "com.apple/routa"
)

const resolverContent = "nameserver 127.0.0.1\nport 1053\n"

// ResolverIsRouta reports whether a resolver file's content sends queries
// to routa's DNS on port 1053.
func ResolverIsRouta(content string) bool {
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

// ResolverOwner says who wrote /etc/resolver/test: "" when it is absent,
// "routa" when it is routa's, or "other" (such as Valet or Herd).
func ResolverOwner() string {
	data, err := os.ReadFile(ResolverFile)
	switch {
	case err != nil:
		return ""
	case ResolverIsRouta(string(data)):
		return "routa"
	default:
		return "other"
	}
}

// ForwardInstalled reports whether the port relay's daemon is installed.
func ForwardInstalled() bool {
	return exists(DaemonPlist) && exists(Helper)
}

// Applied reports whether every root change is in place.
func Applied() bool { return ResolverOwner() == "routa" && ForwardInstalled() }

// AnyApplied reports whether any root change is in place, old ones included.
func AnyApplied() bool {
	return ResolverOwner() == "routa" || exists(ResolverBackup) || exists(DaemonPlist) || exists(Helper) ||
		exists(oldPFRules) || exists(oldPFDaemon)
}

// System makes the changes. Root prefixes every path, so tests can use a
// temporary directory; Run runs a system command.
type System struct {
	Root string
	Run  func(name string, args ...string) error
}

// Live is the real system.
func Live() System {
	return System{Run: func(name string, args ...string) error {
		out, err := exec.Command(name, args...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, bytes.TrimSpace(out))
		}
		return nil
	}}
}

func (s System) path(p string) string { return filepath.Join(s.Root, p) }

// Apply points *.test at routa and installs the port relay, which runs a
// root-owned copy of exe (routa itself).
func (s System) Apply(exe string) error {
	if err := s.writeResolver(); err != nil {
		return err
	}
	s.removeOldPF()
	if err := s.installHelper(exe); err != nil {
		return err
	}
	if err := s.writeDaemon(); err != nil {
		return err
	}
	if err := s.startDaemon(); err != nil {
		return err
	}
	s.flushDNS()
	return nil
}

// Remove undoes Apply, the v1.17.0 pf forward included, and puts back a
// resolver file another tool wrote.
func (s System) Remove() error {
	_ = s.Run("launchctl", "bootout", "system/"+DaemonLabel)
	for _, p := range []string{DaemonPlist, Helper} {
		if err := os.Remove(s.path(p)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	s.removeOldPF()
	if data, err := os.ReadFile(s.path(ResolverFile)); err == nil && ResolverIsRouta(string(data)) {
		if err := os.Remove(s.path(ResolverFile)); err != nil {
			return err
		}
	}
	if exists(s.path(ResolverBackup)) {
		if err := os.Rename(s.path(ResolverBackup), s.path(ResolverFile)); err != nil {
			return err
		}
	}
	s.flushDNS()
	return nil
}

func (s System) writeResolver() error {
	if err := os.MkdirAll(s.path("/etc/resolver"), 0o755); err != nil {
		return err
	}
	data, err := os.ReadFile(s.path(ResolverFile))
	if err == nil && !ResolverIsRouta(string(data)) {
		if err := os.Rename(s.path(ResolverFile), s.path(ResolverBackup)); err != nil {
			return fmt.Errorf("set aside the .test resolver file another tool wrote: %w", err)
		}
	}
	return writeFile(s.path(ResolverFile), []byte(resolverContent), 0o644)
}

func (s System) removeOldPF() {
	had := exists(s.path(oldPFRules)) || exists(s.path(oldPFDaemon))
	_ = s.Run("launchctl", "bootout", "system/"+oldPFLabel)
	os.Remove(s.path(oldPFDaemon))
	os.Remove(s.path(oldPFRules))
	if had {
		// pf itself stays on: macOS or another tool may have turned it on.
		_ = s.Run("pfctl", "-a", oldPFAnchor, "-F", "all")
	}
}

func (s System) installHelper(exe string) error {
	src, err := os.Open(exe)
	if err != nil {
		return err
	}
	defer src.Close()
	dir := s.path(filepath.Dir(Helper))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// Write a new file and rename it into place: macOS kills a process
	// whose signed binary is changed in place.
	tmp, err := os.CreateTemp(dir, ".dev.routa.forward-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, src); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o755); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.path(Helper))
}

func (s System) writeDaemon() error {
	plist := supervisor.RenderLaunchdDaemon(DaemonLabel, "relays 127.0.0.1 ports 80 and 443 to routa's Caddy",
		[]string{Helper, "forward"}, DaemonLog)
	return writeFile(s.path(DaemonPlist), []byte(plist), 0o644)
}

// startDaemon (re)loads the daemon so it runs the helper just installed.
// launchd can take a moment to finish unloading, so loading is retried.
func (s System) startDaemon() error {
	_ = s.Run("launchctl", "bootout", "system/"+DaemonLabel)
	var err error
	for range 10 {
		if err = s.Run("launchctl", "bootstrap", "system", s.path(DaemonPlist)); err == nil {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("start the port relay: %w", err)
}

func (s System) flushDNS() {
	_ = s.Run("dscacheutil", "-flushcache")
	_ = s.Run("killall", "-HUP", "mDNSResponder")
}

func writeFile(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, data, mode); err != nil {
		return err
	}
	return os.Chmod(path, mode)
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// Why CheckPorts can fail, besides another program answering.
var (
	// ErrRelayDown: nothing listens on the port, so routa's relay is not
	// running.
	ErrRelayDown = errors.New("nothing answers")
	// ErrCaddyDown: the relay took the connection, but Caddy did not answer.
	ErrCaddyDown = errors.New("no answer from routa's Caddy")
)

// CheckPorts reports whether port 80 on 127.0.0.1 reaches routa's Caddy,
// which answers any plain-HTTP request with a redirect to HTTPS on the same
// host. The relay binds 443 together with 80, so this covers both. It waits
// up to wait for the relay to come up.
func CheckPorts(wait time.Duration) error {
	return checkPorts("127.0.0.1:80", wait)
}

// PortAdvice says what to do about an error from CheckPorts.
func PortAdvice(err error) string {
	switch {
	case errors.Is(err, ErrRelayDown):
		return "routa's port relay is not running. Run `routa install` again; the relay's log is " + DaemonLog + "."
	case errors.Is(err, ErrCaddyDown):
		return "Caddy is not answering. Run `routa restart caddy`, then check `routa logs`."
	}
	return "Another program holds ports 80 and 443: Docker (stop Sail with `sail down`), Herd or Valet. Quit it, and routa takes the ports over within a few seconds."
}

func checkPorts(addr string, wait time.Duration) error {
	const host = "routa-check.test"
	client := &http.Client{
		Timeout:       2 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	deadline := time.Now().Add(wait)
	for {
		err := probe(client, addr, host)
		if err == nil || time.Now().After(deadline) {
			return err
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func probe(client *http.Client, addr, host string) error {
	req, err := http.NewRequest(http.MethodGet, "http://"+addr+"/", nil)
	if err != nil {
		return err
	}
	req.Host = host
	resp, err := client.Do(req)
	if err != nil {
		var opErr *net.OpError
		if errors.As(err, &opErr) && opErr.Op == "dial" {
			return fmt.Errorf("%w on %s", ErrRelayDown, addr)
		}
		return fmt.Errorf("%w through %s", ErrCaddyDown, addr)
	}
	resp.Body.Close()
	if resp.Header.Get("Location") == "https://"+host+"/" {
		return nil
	}
	server := resp.Header.Get("Server")
	if server == "" {
		server = "another program"
	}
	return fmt.Errorf("%s answers on %s instead of routa", server, addr)
}
