package supervisor

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// TestLiveTransient starts, inspects, logs, and stops a real one-off unit,
// the way workspace actions do. It talks to the user's service manager, so
// it runs only when ROUTA_LIVE_SUPERVISOR=1.
func TestLiveTransient(t *testing.T) {
	if os.Getenv("ROUTA_LIVE_SUPERVISOR") != "1" {
		t.Skip("set ROUTA_LIVE_SUPERVISOR=1 to run against the real service manager")
	}
	name := fmt.Sprintf("routa-livetest-%d.service", os.Getpid())
	t.Cleanup(func() {
		_ = Stop(name)
		_ = ResetFailed(name)
	})

	err := RunTransient(Transient{
		Name:        name,
		Description: "routa supervisor live test",
		Dir:         t.TempDir(),
		Env:         []string{"ROUTA_LIVE_MARK=hello-from-routa"},
		Command:     []string{"/bin/sh", "-c", `echo "$ROUTA_LIVE_MARK"; exec sleep 30`},
		RestartSec:  1,
	})
	if err != nil {
		t.Fatal(err)
	}

	waitFor(t, "running", func() bool { return IsActive(name) })
	states, err := StateMap(name)
	if err != nil {
		t.Fatal(err)
	}
	if s := states[name]; !s.Running() || s.Label() != "running" || s.LoadState != "loaded" {
		t.Fatalf("state = %#v (%s)", s, s.Label())
	}
	loaded, err := Loaded("routa-livetest-*.service")
	if err != nil {
		t.Fatal(err)
	}
	if !contains(loaded, name) {
		t.Fatalf("loaded = %v, missing %s", loaded, name)
	}
	waitFor(t, "log line", func() bool {
		out, _ := LogsCmd([]string{name}, 20, false).CombinedOutput()
		return strings.Contains(string(out), "hello-from-routa")
	})

	if err := Stop(name); err != nil {
		t.Fatal(err)
	}
	_ = ResetFailed(name)
	waitFor(t, "stopped", func() bool { return !IsActive(name) })
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}
