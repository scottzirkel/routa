package supervisor

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// fakeLaunchctl stands in for launchctl, tracking which labels are loaded.
type fakeLaunchctl struct {
	loaded map[string]bool
	// print is what `launchctl print` says for a loaded label; the default
	// is a running program.
	print map[string]string
	calls []string
}

func newFakeLaunchctl() *fakeLaunchctl {
	return &fakeLaunchctl{loaded: map[string]bool{}, print: map[string]string{}}
}

func (f *fakeLaunchctl) run(args ...string) ([]byte, error) {
	f.calls = append(f.calls, strings.Join(args, " "))
	label := func(target string) string { return target[strings.LastIndex(target, "/")+1:] }
	switch args[0] {
	case "print":
		l := label(args[1])
		if !f.loaded[l] {
			return []byte("Could not find service"), errors.New("exit status 113")
		}
		if out, ok := f.print[l]; ok {
			return []byte(out), nil
		}
		return []byte("gui/501/" + l + " = {\n\tstate = running\n\truns = 1\n}\n"), nil
	case "bootstrap":
		f.loaded[strings.TrimSuffix(filepath.Base(args[2]), ".plist")] = true
	case "bootout":
		f.loaded[label(args[1])] = false
	case "list":
		var b strings.Builder
		b.WriteString("PID\tStatus\tLabel\n")
		for l, on := range f.loaded {
			if on {
				b.WriteString("123\t0\t" + l + "\n")
			}
		}
		b.WriteString("-\t0\tcom.apple.something\n")
		return []byte(b.String()), nil
	}
	return nil, nil
}

func (f *fakeLaunchctl) called(prefix string) bool {
	for _, c := range f.calls {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

func launchdTestEnv(t *testing.T) (Launchd, *fakeLaunchctl) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	f := newFakeLaunchctl()
	return Launchd{Run: f.run, Executable: "/usr/local/bin/routa"}, f
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestLaunchdWriteEnableDisable(t *testing.T) {
	l, f := launchdTestEnv(t)
	spec := Spec{Name: "routa-redis.service", Description: "routa Redis", Exec: []string{"/opt/homebrew/bin/redis-server", "/c/redis.conf"}}
	if err := l.Write(spec); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readFile(t, definitionPlist(spec.Name)), "<string>/opt/homebrew/bin/redis-server</string>") {
		t.Fatal("definition plist missing the program")
	}
	if got := l.Defined("routa-redis*.service"); !reflect.DeepEqual(got, []string{"routa-redis.service"}) {
		t.Fatalf("defined = %v", got)
	}
	if args, err := l.ExecArgs(spec.Name); err != nil || !reflect.DeepEqual(args, spec.Exec) {
		t.Fatalf("exec args = %v, %v", args, err)
	}

	if err := l.EnableNow(spec.Name); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(agentPlist(spec.Name)); err != nil {
		t.Fatal("not enabled: ", err)
	}
	if !f.called("bootstrap gui/") || !f.loaded["dev.routa.redis"] {
		t.Fatalf("not loaded: %v", f.calls)
	}
	if state, _ := l.ActiveState(spec.Name); state != "active" {
		t.Fatalf("state = %s", state)
	}

	// Enabling a loaded program starts it if needed, without reloading.
	f.calls = nil
	if err := l.EnableNow(spec.Name); err != nil {
		t.Fatal(err)
	}
	if !f.called("kickstart gui/") || f.called("bootstrap") {
		t.Fatalf("calls = %v", f.calls)
	}

	if err := l.DisableNow(spec.Name); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(agentPlist(spec.Name)); !os.IsNotExist(err) {
		t.Fatal("still enabled")
	}
	if f.loaded["dev.routa.redis"] {
		t.Fatal("still loaded")
	}
	if state, _ := l.ActiveState(spec.Name); state != "inactive" {
		t.Fatalf("state after disable = %s", state)
	}
}

func TestLaunchdRestartLoadsTheCurrentPlist(t *testing.T) {
	l, f := launchdTestEnv(t)
	spec := Spec{Name: "routa-mailpit.service", Exec: []string{"/opt/homebrew/bin/mailpit", "--listen", "127.0.0.1:8025"}}
	if err := l.Write(spec); err != nil {
		t.Fatal(err)
	}
	if err := l.EnableNow(spec.Name); err != nil {
		t.Fatal(err)
	}
	spec.Exec[2] = "127.0.0.1:8026"
	if err := l.Write(spec); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readFile(t, agentPlist(spec.Name)), "127.0.0.1:8026") {
		t.Fatal("enabled plist not refreshed")
	}
	f.calls = nil
	if err := l.Restart(spec.Name); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) < 3 || !strings.HasPrefix(f.calls[1], "bootout") || !strings.HasPrefix(f.calls[len(f.calls)-1], "bootstrap") {
		t.Fatalf("restart calls = %v", f.calls)
	}
}

func TestLaunchdTemplateInstances(t *testing.T) {
	l, _ := launchdTestEnv(t)
	tmpl := Spec{
		Name:         "routa-php@.service",
		Description:  "routa PHP-FPM %i",
		Exec:         []string{"/d/php/%i/bin/php-fpm", "--nodaemonize", "--fpm-config", "/s/run/php-fpm-%i.conf"},
		ReloadSignal: "USR2",
	}
	if err := l.Write(tmpl); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(definitionPlist(tmpl.Name)); !os.IsNotExist(err) {
		t.Fatal("wrote a plist for the template itself")
	}
	if err := l.Start("routa-php@8.4.service"); err != nil {
		t.Fatal(err)
	}
	plist := readFile(t, definitionPlist("routa-php@8.4.service"))
	for _, want := range []string{"<string>dev.routa.php@8.4</string>", "/d/php/8.4/bin/php-fpm", "php-fpm-8.4.conf", "routa PHP-FPM 8.4"} {
		if !strings.Contains(plist, want) {
			t.Fatalf("instance plist missing %q:\n%s", want, plist)
		}
	}
	if err := l.EnableNow("routa-php@8.5.service"); err != nil {
		t.Fatal(err)
	}
	got := l.Defined("routa-php@*.service")
	if want := []string{"routa-php@.service", "routa-php@8.5.service"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("defined = %v, want %v", got, want)
	}

	// A new template reaches the instances already made from it.
	tmpl.Exec[0] = "/d/php/%i/sbin/php-fpm"
	if err := l.Write(tmpl); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{definitionPlist("routa-php@8.4.service"), agentPlist("routa-php@8.5.service")} {
		if !strings.Contains(readFile(t, p), "/sbin/php-fpm") {
			t.Fatalf("%s not refreshed", p)
		}
	}
}

func TestLaunchdReloadSendsTheSignal(t *testing.T) {
	l, f := launchdTestEnv(t)
	if err := l.Write(Spec{Name: "routa-php@.service", Exec: []string{"/php-fpm-%i"}, ReloadSignal: "USR2"}); err != nil {
		t.Fatal(err)
	}
	if err := l.Reload("routa-php@8.4.service"); err != nil {
		t.Fatal(err)
	}
	if !f.called("kill SIGUSR2 gui/") || !strings.HasSuffix(f.calls[len(f.calls)-1], "/dev.routa.php@8.4") {
		t.Fatalf("calls = %v", f.calls)
	}
}

func TestLaunchdPreStartRunsThroughSupervise(t *testing.T) {
	l, _ := launchdTestEnv(t)
	spec := Spec{
		Name:     "routa-mysql@8.4_shop.service",
		Exec:     []string{"/opt/homebrew/opt/mysql@8.4/bin/mysqld", "--defaults-file=/c/my.cnf"},
		PreStart: [][]string{{"/usr/local/bin/routa", "db", "repair", "mysql", "8.4", "shop", "--quiet"}},
	}
	if err := l.Write(spec); err != nil {
		t.Fatal(err)
	}
	plist := readFile(t, definitionPlist(spec.Name))
	want := "<string>/usr/local/bin/routa</string>\n\t\t<string>supervise</string>\n\t\t<string>routa-mysql@8.4_shop.service</string>"
	if !strings.Contains(plist, want) {
		t.Fatalf("plist does not run supervise:\n%s", plist)
	}
	saved, err := l.LoadSpec(spec.Name)
	if err != nil || !reflect.DeepEqual(saved.Exec, spec.Exec) || !reflect.DeepEqual(saved.PreStart, spec.PreStart) {
		t.Fatalf("saved spec = %#v, %v", saved, err)
	}
	if args, _ := l.ExecArgs(spec.Name); args[0] != spec.Exec[0] {
		t.Fatalf("exec args read the wrapper: %v", args)
	}
}

func TestLaunchdTransientActions(t *testing.T) {
	l, f := launchdTestEnv(t)
	name := "routa-action-shop_queue.service"
	err := l.RunTransient(Transient{
		Name:        name,
		Description: "routa action queue for shop.test",
		Dir:         "/Users/me/code/shop",
		Env:         []string{"PATH=/opt/homebrew/bin:/usr/bin"},
		Command:     []string{"/bin/sh", "-c", "php artisan queue:work"},
		RestartSec:  1,
	})
	if err != nil {
		t.Fatal(err)
	}
	plist := readFile(t, transientPlist(name))
	for _, want := range []string{"<key>WorkingDirectory</key>\n\t<string>/Users/me/code/shop</string>", "<key>PATH</key>", "queue:work", "<integer>1</integer>"} {
		if !strings.Contains(plist, want) {
			t.Fatalf("transient plist missing %q:\n%s", want, plist)
		}
	}
	if _, err := os.Stat(agentPlist(name)); !os.IsNotExist(err) {
		t.Fatal("a one-off program must not start at login")
	}
	loaded, err := l.Loaded("routa-action-shop_*.service")
	if err != nil || !reflect.DeepEqual(loaded, []string{name}) {
		t.Fatalf("loaded = %v, %v", loaded, err)
	}
	states, err := l.States(name)
	if err != nil || states[0].WorkingDirectory != "/Users/me/code/shop" || !states[0].Running() {
		t.Fatalf("states = %#v, %v", states, err)
	}
	if got := l.LogsCmd([]string{name}, 20, true).Args; got[len(got)-1] != filepath.Join(os.Getenv("XDG_STATE_HOME"), "routa", "log", "action-shop_queue.log") || got[3] != "-F" {
		t.Fatalf("logs args = %v", got)
	}

	if err := l.Stop(name); err != nil {
		t.Fatal(err)
	}
	if f.loaded["dev.routa.action-shop_queue"] {
		t.Fatal("still loaded")
	}
	if _, err := os.Stat(transientPlist(name)); !os.IsNotExist(err) {
		t.Fatal("stopped action left its plist")
	}
}

func TestParseLaunchctlPrint(t *testing.T) {
	for name, tc := range map[string]struct {
		out   string
		label string
		want  State
	}{
		"running": {
			out:   "gui/501/dev.routa.redis = {\n\tstate = running\n\truns = 4\n\tpid = 99\n\tlast exit code = 1\n\tendpoints = {\n\t\tstate = nested\n\t}\n}\n",
			label: "running",
			want:  State{Unit: "u", LoadState: "loaded", ActiveState: "active", SubState: "running", Result: "success", NRestarts: 3},
		},
		"waiting to restart": {
			out:   "x = {\n\tstate = spawn scheduled\n\truns = 2\n\tlast exit code = 1\n}\n",
			label: "restarting",
			want:  State{Unit: "u", LoadState: "loaded", ActiveState: "activating", SubState: "auto-restart", NRestarts: 1},
		},
		"exited with an error": {
			out:   "x = {\n\tstate = not running\n\truns = 1\n\tlast exit code = 78\n\tworking directory = /w\n}\n",
			label: "failed (exit 78)",
			want:  State{Unit: "u", LoadState: "loaded", ActiveState: "failed", SubState: "failed", Result: "exit-code", ExecMainStatus: 78, WorkingDirectory: "/w"},
		},
		"killed": {
			out:   "x = {\n\tstate = not running\n\tlast terminating signal = Killed: 9\n}\n",
			label: "failed (killed by a signal)",
			want:  State{Unit: "u", LoadState: "loaded", ActiveState: "failed", SubState: "failed", Result: "signal"},
		},
		"never ran": {
			out:   "x = {\n\tstate = not running\n\tlast exit code = (never exited)\n}\n",
			label: "stopped",
			want:  State{Unit: "u", LoadState: "loaded", ActiveState: "inactive", SubState: "dead", Result: "success"},
		},
	} {
		got := parseLaunchctlPrint("u", tc.out)
		if got != tc.want {
			t.Errorf("%s: got %#v\nwant %#v", name, got, tc.want)
		}
		if got.Label() != tc.label {
			t.Errorf("%s: label = %q, want %q", name, got.Label(), tc.label)
		}
	}
}

func TestDefaultManagerFollowsTheOS(t *testing.T) {
	_, launchd := defaultManager().(Launchd)
	if launchd != (runtime.GOOS == "darwin") {
		t.Fatalf("default manager on %s = %T", runtime.GOOS, defaultManager())
	}
}
