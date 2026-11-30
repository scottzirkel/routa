package supervisor

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/scottzirkel/routa/internal/paths"
)

// Launchd runs routa's programs as launch agents in the user's login
// session on macOS.
//
// Each spec is saved as JSON in ConfigDir/launchd, with its plist beside it.
// A program is enabled, so it starts at login, when a copy of its plist is
// in ~/Library/LaunchAgents, the way systemd keeps an enabled link. A
// template such as routa-php@.service is saved once; each instance's plist
// is made from it when the instance is enabled or started.
//
// launchd cannot do everything systemd does. routa covers the gaps this
// way:
//   - Pre-start steps: the plist runs `routa supervise <unit>`, which runs
//     them and then becomes the program.
//   - Restart: launchd keeps the plist it loaded, so a restart unloads the
//     program and loads its current plist.
//   - Reload: routa sends the signal or runs the reload command itself.
//   - Start limits, start order, a stop signal other than SIGTERM, and
//     readiness notification are not available.
type Launchd struct {
	// Run runs launchctl with args and returns its combined output. Nil
	// runs the real launchctl.
	Run func(args ...string) ([]byte, error)
	// Executable is the routa binary plists run for pre-start steps. Empty
	// uses the running binary.
	Executable string
}

var _ Manager = Launchd{}

func (l Launchd) launchctl(args ...string) ([]byte, error) {
	if l.Run != nil {
		return l.Run(args...)
	}
	return exec.Command("launchctl", args...).CombinedOutput()
}

func launchdDomain() string { return "gui/" + strconv.Itoa(os.Getuid()) }

func launchdTarget(name string) string { return launchdDomain() + "/" + LaunchdLabel(name) }

// launchdDir holds each saved spec and its plist.
func launchdDir() string { return filepath.Join(paths.ConfigDir(), "launchd") }

// launchAgentsDir holds the plists launchd loads at login.
func launchAgentsDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents")
}

// launchdTransientDir holds one-off programs, which are not loaded at login.
func launchdTransientDir() string { return filepath.Join(paths.StateDir(), "launchd") }

func specFile(name string) string { return filepath.Join(launchdDir(), name+".json") }

func definitionPlist(name string) string {
	return filepath.Join(launchdDir(), LaunchdLabel(name)+".plist")
}

func agentPlist(name string) string {
	return filepath.Join(launchAgentsDir(), LaunchdLabel(name)+".plist")
}

func transientPlist(name string) string {
	return filepath.Join(launchdTransientDir(), LaunchdLabel(name)+".plist")
}

func transientFile(name string) string {
	return filepath.Join(launchdTransientDir(), name+".json")
}

// unitOfLabel is the unit name a launch agent label stands for.
func unitOfLabel(label string) string {
	return "routa-" + strings.TrimPrefix(label, "dev.routa.") + ".service"
}

// templateOf splits a template instance's name, such as
// routa-php@8.4.service, into its template and instance.
func templateOf(name string) (template, instance string, ok bool) {
	base, rest, found := strings.Cut(strings.TrimSuffix(name, ".service"), "@")
	if !found || rest == "" {
		return "", "", false
	}
	return base + "@.service", rest, true
}

func isTemplate(name string) bool { return strings.HasSuffix(name, "@.service") }

func (l Launchd) Write(specs ...Spec) error {
	if err := os.MkdirAll(launchdDir(), 0o755); err != nil {
		return err
	}
	for _, spec := range specs {
		if spec.Name == "" || !strings.HasSuffix(spec.Name, ".service") {
			return fmt.Errorf("unit name %q must end in .service", spec.Name)
		}
		if len(spec.Exec) == 0 || spec.Exec[0] == "" {
			return fmt.Errorf("%s has no command", spec.Name)
		}
		data, err := json.MarshalIndent(spec, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(specFile(spec.Name), append(data, '\n'), 0o644); err != nil {
			return err
		}
	}
	// Plists come after every spec is saved, so a template and its
	// instances are written together.
	for _, spec := range specs {
		if isTemplate(spec.Name) {
			// Refresh the instances that have a plist, so a restart
			// picks up the new template.
			for _, inst := range l.instancesOf(spec.Name) {
				if err := l.refreshPlists(inst); err != nil {
					return err
				}
			}
			continue
		}
		if err := l.refreshPlists(spec.Name); err != nil {
			return err
		}
	}
	return nil
}

// instancesOf lists the instances of template that have a plist.
func (Launchd) instancesOf(template string) []string {
	glob := LaunchdLabel(strings.Replace(template, "@.service", "@*.service", 1)) + ".plist"
	seen := map[string]bool{}
	for _, dir := range []string{launchdDir(), launchAgentsDir()} {
		matches, _ := filepath.Glob(filepath.Join(dir, glob))
		for _, m := range matches {
			seen[unitOfLabel(strings.TrimSuffix(filepath.Base(m), ".plist"))] = true
		}
	}
	return sortedKeys(seen)
}

// refreshPlists rewrites name's plist, and its enabled copy if there is one.
func (l Launchd) refreshPlists(name string) error {
	content, err := l.renderUnit(name)
	if err != nil {
		return err
	}
	if err := writeFileIfChanged(definitionPlist(name), content); err != nil {
		return err
	}
	if _, err := os.Stat(agentPlist(name)); err == nil {
		return writeFileIfChanged(agentPlist(name), content)
	}
	return nil
}

func writeFileIfChanged(path, content string) error {
	if old, err := os.ReadFile(path); err == nil && string(old) == content {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

// LoadSpec is the saved spec for name, with a template instance filled in.
func (Launchd) LoadSpec(name string) (Spec, error) {
	data, err := os.ReadFile(specFile(name))
	if err == nil {
		var spec Spec
		if err := json.Unmarshal(data, &spec); err != nil {
			return Spec{}, fmt.Errorf("read %s: %w", specFile(name), err)
		}
		return spec, nil
	}
	if !os.IsNotExist(err) {
		return Spec{}, err
	}
	template, instance, ok := templateOf(name)
	if !ok || isTemplate(name) {
		return Spec{}, os.ErrNotExist
	}
	data, err = os.ReadFile(specFile(template))
	if err != nil {
		return Spec{}, err
	}
	var spec Spec
	if err := json.Unmarshal(data, &spec); err != nil {
		return Spec{}, fmt.Errorf("read %s: %w", specFile(template), err)
	}
	return expandInstance(spec, name, instance), nil
}

// expandInstance fills instance into a template spec's "%i".
func expandInstance(spec Spec, name, instance string) Spec {
	expand := func(s string) string { return strings.ReplaceAll(s, "%i", instance) }
	spec.Name = name
	spec.Description = expand(spec.Description)
	spec.Exec = mapStrings(spec.Exec, expand)
	spec.ReloadExec = mapStrings(spec.ReloadExec, expand)
	spec.LogFile = expand(spec.LogFile)
	spec.EnvFile = expand(spec.EnvFile)
	pre := make([][]string, len(spec.PreStart))
	for i, cmd := range spec.PreStart {
		pre[i] = mapStrings(cmd, expand)
	}
	spec.PreStart = pre
	return spec
}

// renderUnit is the plist launchd loads for name. A spec with pre-start
// steps runs through `routa supervise`.
func (l Launchd) renderUnit(name string) (string, error) {
	spec, err := l.LoadSpec(name)
	if err != nil {
		return "", fmt.Errorf("%s has no saved definition: %w", name, err)
	}
	if len(spec.PreStart) > 0 {
		exe := l.Executable
		if exe == "" {
			if exe, err = os.Executable(); err != nil {
				return "", fmt.Errorf("find routa for %s's pre-start steps: %w", name, err)
			}
			if resolved, err := filepath.EvalSymlinks(exe); err == nil {
				exe = paths.StableBinary(resolved)
			}
		}
		spec.Exec = []string{exe, "supervise", name}
		spec.PreStart = nil
	}
	return RenderLaunchd(spec, "", paths.LogDir())
}

// plistFor is the plist to load for name: its enabled copy, else its
// definition, made from its template if it is an instance.
func (l Launchd) plistFor(name string) (string, error) {
	if _, err := os.Stat(agentPlist(name)); err == nil {
		return agentPlist(name), nil
	}
	if _, err := os.Stat(transientPlist(name)); err == nil {
		return transientPlist(name), nil
	}
	if err := l.refreshPlists(name); err != nil {
		return "", err
	}
	return definitionPlist(name), nil
}

func (Launchd) DaemonReload() error { return nil }

func (Launchd) Remove(names ...string) error {
	for _, name := range names {
		for _, p := range []string{specFile(name), definitionPlist(name), agentPlist(name)} {
			if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	return nil
}

func (Launchd) DefinitionPaths(name string) []string {
	return []string{specFile(name), agentPlist(name)}
}

func (l Launchd) ExecArgs(name string) ([]string, error) {
	spec, err := l.LoadSpec(name)
	if err != nil {
		return nil, err
	}
	return spec.Exec, nil
}

func (Launchd) Defined(pattern string) []string {
	seen := map[string]bool{}
	specs, _ := filepath.Glob(filepath.Join(launchdDir(), pattern+".json"))
	for _, m := range specs {
		seen[strings.TrimSuffix(filepath.Base(m), ".json")] = true
	}
	agents, _ := filepath.Glob(filepath.Join(launchAgentsDir(), LaunchdLabel(pattern)+".plist"))
	for _, m := range agents {
		seen[unitOfLabel(strings.TrimSuffix(filepath.Base(m), ".plist"))] = true
	}
	return sortedKeys(seen)
}

// loaded reports whether launchd has name loaded.
func (l Launchd) loaded(name string) bool {
	_, err := l.launchctl("print", launchdTarget(name))
	return err == nil
}

// bootstrap loads the plist at file. launchd can take a moment to let go of
// a program it just unloaded, so a failed load is retried briefly.
func (l Launchd) bootstrap(file string) error {
	var out []byte
	var err error
	for attempt := 0; attempt < 10; attempt++ {
		if out, err = l.launchctl("bootstrap", launchdDomain(), file); err == nil {
			return nil
		}
		if l.Run != nil {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	return outputError(out, err)
}

func (l Launchd) bootout(name string) error {
	if !l.loaded(name) {
		return nil
	}
	if out, err := l.launchctl("bootout", launchdTarget(name)); err != nil {
		return outputError(out, err)
	}
	return nil
}

func (l Launchd) EnableNow(name string) error {
	content, err := l.renderUnit(name)
	if err != nil {
		return err
	}
	if err := writeFileIfChanged(agentPlist(name), content); err != nil {
		return err
	}
	if l.loaded(name) {
		// Start it if it is not running, like systemctl enable --now.
		if out, err := l.launchctl("kickstart", launchdTarget(name)); err != nil {
			return outputError(out, err)
		}
		return nil
	}
	return l.bootstrap(agentPlist(name))
}

func (l Launchd) DisableNow(name string) error {
	if err := l.bootout(name); err != nil {
		return err
	}
	if err := os.Remove(agentPlist(name)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (l Launchd) Start(names ...string) error {
	for _, name := range names {
		if l.loaded(name) {
			if out, err := l.launchctl("kickstart", launchdTarget(name)); err != nil {
				return outputError(out, err)
			}
			continue
		}
		file, err := l.plistFor(name)
		if err != nil {
			return err
		}
		if err := l.bootstrap(file); err != nil {
			return err
		}
	}
	return nil
}

func (l Launchd) Stop(names ...string) error {
	for _, name := range names {
		if err := l.bootout(name); err != nil {
			return err
		}
		// A one-off program goes away once stopped, as it does under
		// systemd.
		for _, p := range []string{transientPlist(name), transientFile(name)} {
			if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	return nil
}

// Restart unloads each program and loads its current plist, so a changed
// definition takes effect.
func (l Launchd) Restart(names ...string) error {
	for _, name := range names {
		if err := l.bootout(name); err != nil {
			return err
		}
		file, err := l.plistFor(name)
		if err != nil {
			return err
		}
		if err := l.bootstrap(file); err != nil {
			return err
		}
	}
	return nil
}

func (l Launchd) Reload(name string) error {
	spec, err := l.LoadSpec(name)
	if err != nil {
		return err
	}
	switch {
	case len(spec.ReloadExec) > 0:
		out, err := exec.Command(spec.ReloadExec[0], spec.ReloadExec[1:]...).CombinedOutput()
		if err != nil {
			return outputError(out, err)
		}
		return nil
	case spec.ReloadSignal != "":
		sig := spec.ReloadSignal
		if !strings.HasPrefix(sig, "SIG") {
			sig = "SIG" + sig
		}
		if out, err := l.launchctl("kill", sig, launchdTarget(name)); err != nil {
			return outputError(out, err)
		}
		return nil
	}
	return fmt.Errorf("%s cannot reload", name)
}

func (Launchd) ResetFailed(...string) error { return nil }

// Status prints how name is doing and the end of its log.
func (l Launchd) Status(name string) error {
	return l.writeStatus(os.Stdout, name)
}

func (l Launchd) writeStatus(w io.Writer, name string) error {
	states, err := l.States(name)
	if err != nil {
		return err
	}
	s := states[0]
	desc := ""
	if spec, err := l.LoadSpec(name); err == nil && spec.Description != "" {
		desc = " - " + spec.Description
	}
	fmt.Fprintf(w, "● %s (%s)%s\n", name, LaunchdLabel(name), desc)
	line := s.Label()
	if s.LoadState != "loaded" {
		line = "not loaded"
	}
	if s.NRestarts > 0 {
		line += fmt.Sprintf(", restarted %d times", s.NRestarts)
	}
	fmt.Fprintf(w, "     State: %s\n", line)
	for _, p := range []string{agentPlist(name), definitionPlist(name), transientPlist(name)} {
		if _, err := os.Stat(p); err == nil {
			fmt.Fprintf(w, "     Plist: %s\n", p)
			break
		}
	}
	log := l.logFile(name)
	fmt.Fprintf(w, "       Log: %s\n", log)
	if tail := lastLines(log, 10); tail != "" {
		fmt.Fprintf(w, "\n%s", tail)
	}
	return nil
}

func (l Launchd) ActiveState(name string) (string, error) {
	states, err := l.States(name)
	if err != nil {
		return "", err
	}
	return states[0].ActiveState, nil
}

func (l Launchd) States(names ...string) ([]State, error) {
	out := make([]State, 0, len(names))
	for _, name := range names {
		b, err := l.launchctl("print", launchdTarget(name))
		if err != nil {
			out = append(out, State{Unit: name, LoadState: "not-found", ActiveState: "inactive", SubState: "dead"})
			continue
		}
		s := parseLaunchctlPrint(name, string(b))
		if s.WorkingDirectory == "" {
			if t, err := readTransient(name); err == nil {
				s.WorkingDirectory = t.Dir
			}
		}
		out = append(out, s)
	}
	return out, nil
}

// parseLaunchctlPrint reads the top-level fields of `launchctl print`.
func parseLaunchctlPrint(name, out string) State {
	fields := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		// Top-level fields have one tab; nested ones have more.
		if !strings.HasPrefix(line, "\t") || strings.HasPrefix(line, "\t\t") {
			continue
		}
		key, value, ok := strings.Cut(strings.TrimSpace(line), " = ")
		if ok {
			fields[key] = value
		}
	}
	s := State{Unit: name, LoadState: "loaded", WorkingDirectory: fields["working directory"]}
	if runs, err := strconv.Atoi(fields["runs"]); err == nil && runs > 1 {
		s.NRestarts = runs - 1
	}
	exitCode, exited := strconv.Atoi(fields["last exit code"])
	signal := fields["last terminating signal"]
	switch state := fields["state"]; state {
	case "running":
		s.ActiveState, s.SubState, s.Result = "active", "running", "success"
	case "spawn scheduled", "penalty box", "waiting":
		s.ActiveState, s.SubState = "activating", "auto-restart"
	case "not running", "":
		switch {
		case signal != "":
			s.ActiveState, s.SubState, s.Result = "failed", "failed", "signal"
		case exited == nil && exitCode != 0:
			s.ActiveState, s.SubState, s.Result = "failed", "failed", "exit-code"
			s.ExecMainStatus = exitCode
		default:
			s.ActiveState, s.SubState, s.Result = "inactive", "dead", "success"
		}
	default:
		s.ActiveState, s.SubState = "activating", state
	}
	return s
}

func (l Launchd) Loaded(pattern string) ([]string, error) {
	b, err := l.launchctl("list")
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", pattern, outputError(b, err))
	}
	glob := LaunchdLabel(pattern)
	seen := map[string]bool{}
	for _, line := range strings.Split(string(b), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		if ok, _ := path.Match(glob, fields[2]); ok {
			seen[unitOfLabel(fields[2])] = true
		}
	}
	return sortedKeys(seen), nil
}

// SessionState is always "running": launch agents run whenever the user
// is logged in.
func (Launchd) SessionState() (string, error) { return "running", nil }

func (l Launchd) RunTransient(t Transient) error {
	if len(t.Command) == 0 {
		return fmt.Errorf("%s has no command", t.Name)
	}
	env := map[string]string{}
	for _, kv := range t.Env {
		if k, v, ok := strings.Cut(kv, "="); ok {
			env[k] = v
		}
	}
	label := LaunchdLabel(t.Name)
	content := renderPlist(plistJob{
		Label:       label,
		Description: t.Description,
		Args:        t.Command,
		Env:         env,
		Dir:         t.Dir,
		RestartSec:  t.RestartSec,
		LogFile:     defaultLaunchdLog(paths.LogDir(), label),
	})
	if err := os.MkdirAll(paths.LogDir(), 0o755); err != nil {
		return err
	}
	if err := writeFileIfChanged(transientPlist(t.Name), content); err != nil {
		return err
	}
	data, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(transientFile(t.Name), append(data, '\n'), 0o644); err != nil {
		return err
	}
	if err := l.bootout(t.Name); err != nil {
		return err
	}
	return l.bootstrap(transientPlist(t.Name))
}

func readTransient(name string) (Transient, error) {
	var t Transient
	data, err := os.ReadFile(transientFile(name))
	if err != nil {
		return t, err
	}
	err = json.Unmarshal(data, &t)
	return t, err
}

// logFile is where name's output goes.
func (l Launchd) logFile(name string) string {
	if spec, err := l.LoadSpec(name); err == nil && spec.LogFile != "" {
		return spec.LogFile
	}
	return defaultLaunchdLog(paths.LogDir(), LaunchdLabel(name))
}

func (l Launchd) LogsCmd(names []string, lines int, follow bool) *exec.Cmd {
	args := []string{"-n", strconv.Itoa(lines)}
	if follow {
		args = append(args, "-F")
	}
	for _, name := range names {
		args = append(args, l.logFile(name))
	}
	return exec.Command("tail", args...)
}

// lastLines is the end of a file, or "" if it cannot be read.
func lastLines(file string, n int) string {
	data, err := os.ReadFile(file)
	if err != nil || len(data) == 0 {
		return ""
	}
	lines := strings.SplitAfter(strings.TrimRight(string(data), "\n")+"\n", "\n")
	lines = lines[:len(lines)-1]
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "")
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
