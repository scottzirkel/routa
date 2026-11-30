package macsys

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolverIsRouta(t *testing.T) {
	for _, tt := range []struct {
		content string
		want    bool
	}{
		{"nameserver 127.0.0.1\nport 1053\n", true},
		{"port 1053\nnameserver 127.0.0.1", true},
		{"nameserver 127.0.0.1\n", false},
		{"nameserver 127.0.0.1\nport 53\n", false},
		{"", false},
	} {
		if got := ResolverIsRouta(tt.content); got != tt.want {
			t.Errorf("ResolverIsRouta(%q) = %v, want %v", tt.content, got, tt.want)
		}
	}
}

// testSystem is a System rooted in a temporary directory that records the
// commands it would run. exe stands in for the routa binary.
func testSystem(t *testing.T) (s System, ran *[]string, exe string) {
	t.Helper()
	root := t.TempDir()
	exe = filepath.Join(t.TempDir(), "routa")
	if err := os.WriteFile(exe, []byte("routa binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	var cmds []string
	s = System{Root: root, Run: func(name string, args ...string) error {
		cmds = append(cmds, strings.Join(append([]string{name}, args...), " "))
		return nil
	}}
	return s, &cmds, exe
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func ranCommand(cmds []string, want string) bool {
	for _, c := range cmds {
		if c == want {
			return true
		}
	}
	return false
}

func TestApplyThenRemoveOnAFreshMac(t *testing.T) {
	s, ran, exe := testSystem(t)
	if err := s.Apply(exe); err != nil {
		t.Fatal(err)
	}

	if got := read(t, s.path(ResolverFile)); got != resolverContent {
		t.Fatalf("resolver file = %q", got)
	}
	if got := read(t, s.path(Helper)); got != "routa binary" {
		t.Fatalf("helper = %q, want a copy of routa", got)
	}
	if info, _ := os.Stat(s.path(Helper)); info.Mode().Perm() != 0o755 {
		t.Fatalf("helper mode = %v, want 0755", info.Mode().Perm())
	}
	plist := read(t, s.path(DaemonPlist))
	for _, want := range []string{
		"<string>" + DaemonLabel + "</string>",
		"<string>" + Helper + "</string>\n\t\t<string>forward</string>",
		"<key>RunAtLoad</key>",
		"<string>" + DaemonLog + "</string>",
	} {
		if !strings.Contains(plist, want) {
			t.Errorf("daemon plist lacks %q:\n%s", want, plist)
		}
	}
	if !ranCommand(*ran, "launchctl bootstrap system "+s.path(DaemonPlist)) {
		t.Fatalf("did not load the daemon; ran %q", *ran)
	}
	if ranCommand(*ran, "pfctl -a "+oldPFAnchor+" -F all") {
		t.Fatalf("touched pf on a Mac that never had routa's pf forward")
	}

	if err := s.Remove(); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{ResolverFile, ResolverBackup, Helper, DaemonPlist} {
		if exists(s.path(p)) {
			t.Errorf("%s left after Remove", p)
		}
	}
}

func TestApplySetsAsideAnotherToolsResolverAndRemovePutsItBack(t *testing.T) {
	s, _, exe := testSystem(t)
	herd := "nameserver 127.0.0.1\n"
	os.MkdirAll(s.path("/etc/resolver"), 0o755)
	os.WriteFile(s.path(ResolverFile), []byte(herd), 0o644)

	if err := s.Apply(exe); err != nil {
		t.Fatal(err)
	}
	// A second run must not set routa's own file aside over the other one.
	if err := s.Apply(exe); err != nil {
		t.Fatal(err)
	}
	if got := read(t, s.path(ResolverBackup)); got != herd {
		t.Fatalf("backup = %q, want the other tool's file", got)
	}
	if !ResolverIsRouta(read(t, s.path(ResolverFile))) {
		t.Fatal("resolver file is not routa's")
	}

	if err := s.Remove(); err != nil {
		t.Fatal(err)
	}
	if got := read(t, s.path(ResolverFile)); got != herd {
		t.Fatalf("resolver file after Remove = %q, want the other tool's back", got)
	}
	if exists(s.path(ResolverBackup)) {
		t.Fatal("backup left after Remove")
	}
}

func TestApplyClearsTheOldPFForward(t *testing.T) {
	s, ran, exe := testSystem(t)
	for _, p := range []string{oldPFRules, oldPFDaemon} {
		os.MkdirAll(filepath.Dir(s.path(p)), 0o755)
		os.WriteFile(s.path(p), []byte("old"), 0o644)
	}

	if err := s.Apply(exe); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{oldPFRules, oldPFDaemon} {
		if exists(s.path(p)) {
			t.Errorf("%s left after Apply", p)
		}
	}
	for _, want := range []string{"launchctl bootout system/" + oldPFLabel, "pfctl -a " + oldPFAnchor + " -F all"} {
		if !ranCommand(*ran, want) {
			t.Errorf("did not run %q; ran %q", want, *ran)
		}
	}
}

func TestApplyReplacesTheHelperRatherThanWritingIntoIt(t *testing.T) {
	s, _, exe := testSystem(t)
	os.MkdirAll(filepath.Dir(s.path(Helper)), 0o755)
	os.WriteFile(s.path(Helper), []byte("old routa"), 0o755)
	old, err := os.Stat(s.path(Helper))
	if err != nil {
		t.Fatal(err)
	}

	if err := s.Apply(exe); err != nil {
		t.Fatal(err)
	}
	now, err := os.Stat(s.path(Helper))
	if err != nil {
		t.Fatal(err)
	}
	if os.SameFile(old, now) {
		t.Fatal("helper was rewritten in place; macOS kills a running binary changed that way")
	}
	leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(s.path(Helper)), ".dev.routa.forward-*"))
	if len(leftovers) > 0 {
		t.Fatalf("temporary files left: %v", leftovers)
	}
}

func TestCheckPorts(t *testing.T) {
	caddy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "Caddy")
		http.Redirect(w, r, "https://"+r.Host+r.URL.RequestURI(), http.StatusPermanentRedirect)
	}))
	defer caddy.Close()
	if err := checkPorts(caddy.Listener.Addr().String(), 0); err != nil {
		t.Fatalf("routa's Caddy: %v", err)
	}

	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "nginx")
		w.Write([]byte("hello"))
	}))
	defer other.Close()
	if err := checkPorts(other.Listener.Addr().String(), 0); err == nil || !strings.Contains(err.Error(), "nginx") {
		t.Fatalf("another server: %v, want it named", err)
	}

	if err := checkPorts(other.Listener.Addr().String(), 0); !strings.Contains(PortAdvice(err), "sail down") {
		t.Fatalf("advice for another server: %q", PortAdvice(err))
	}

	l, _ := net.Listen("tcp", "127.0.0.1:0")
	closed := l.Addr().String()
	l.Close()
	if err := checkPorts(closed, 0); !errors.Is(err, ErrRelayDown) {
		t.Fatalf("closed port: %v, want ErrRelayDown", err)
	}

	// A relay with Caddy down takes the connection and closes it.
	relay, _ := net.Listen("tcp", "127.0.0.1:0")
	defer relay.Close()
	go func() {
		for {
			c, err := relay.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	if err := checkPorts(relay.Addr().String(), 0); !errors.Is(err, ErrCaddyDown) {
		t.Fatalf("relay with Caddy down: %v, want ErrCaddyDown", err)
	}
}
