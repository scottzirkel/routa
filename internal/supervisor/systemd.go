package supervisor

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/scottzirkel/routa/internal/paths"
)

// Systemd runs routa's programs as systemd user units.
type Systemd struct{}

var _ Manager = Systemd{}

func (Systemd) Write(specs ...Spec) error {
	dir := paths.SystemdUserDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, spec := range specs {
		content, err := RenderSystemd(spec)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, spec.Name), []byte(content), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func (Systemd) DaemonReload() error {
	return systemctlQuiet("daemon-reload")
}

func (Systemd) Remove(names ...string) error {
	for _, name := range names {
		if err := os.Remove(filepath.Join(paths.SystemdUserDir(), name)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func (Systemd) DefinitionPaths(name string) []string {
	dir := paths.SystemdUserDir()
	return []string{
		filepath.Join(dir, name),
		filepath.Join(dir, "default.target.wants", name),
	}
}

func (Systemd) Defined(pattern string) []string {
	dir := paths.SystemdUserDir()
	seen := map[string]bool{}
	for _, glob := range []string{
		filepath.Join(dir, pattern),
		filepath.Join(dir, "default.target.wants", pattern),
	} {
		matches, _ := filepath.Glob(glob)
		for _, match := range matches {
			seen[filepath.Base(match)] = true
		}
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (s Systemd) ExecArgs(name string) ([]string, error) {
	var content string
	found := false
	for _, path := range s.DefinitionPaths(name) {
		data, err := os.ReadFile(path)
		if err == nil {
			content = string(data)
			found = true
			break
		}
		if !os.IsNotExist(err) {
			return nil, err
		}
	}
	if !found {
		return nil, os.ErrNotExist
	}
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, "ExecStart="); ok {
			return strings.Fields(rest), nil
		}
	}
	return nil, nil
}

func (Systemd) EnableNow(name string) error  { return systemctlLoud("enable", "--now", name) }
func (Systemd) DisableNow(name string) error { return systemctlLoud("disable", "--now", name) }

func (Systemd) Start(names ...string) error {
	return systemctlQuiet(append([]string{"start"}, names...)...)
}
func (Systemd) Stop(names ...string) error {
	return systemctlQuiet(append([]string{"stop"}, names...)...)
}
func (Systemd) Restart(names ...string) error {
	return systemctlQuiet(append([]string{"restart"}, names...)...)
}
func (Systemd) Reload(name string) error { return systemctlQuiet("reload", name) }

func (Systemd) ResetFailed(names ...string) error {
	return systemctlQuiet(append([]string{"reset-failed"}, names...)...)
}

func (Systemd) Status(name string) error { return systemctlLoud("status", name) }

func (Systemd) ActiveState(name string) (string, error) {
	out, err := exec.Command("systemctl", "--user", "is-active", name).CombinedOutput()
	return firstWord(out, err)
}

func (Systemd) States(names ...string) ([]State, error) {
	if len(names) == 0 {
		return nil, nil
	}
	args := append([]string{"--user", "show", "--property=" + stateProperties}, names...)
	b, err := exec.Command("systemctl", args...).Output()
	if err != nil {
		return nil, fmt.Errorf("read the state of %s: %w", strings.Join(names, " "), err)
	}
	return parseStates(string(b)), nil
}

func (Systemd) Loaded(pattern string) ([]string, error) {
	b, err := exec.Command("systemctl", "--user", "list-units", "--all", "--plain", "--no-legend", "--type=service", pattern).Output()
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", pattern, err)
	}
	var out []string
	for _, line := range strings.Split(string(b), "\n") {
		if fields := strings.Fields(line); len(fields) > 0 {
			out = append(out, fields[0])
		}
	}
	return out, nil
}

func (Systemd) SessionState() (string, error) {
	out, err := exec.Command("systemctl", "--user", "is-system-running").CombinedOutput()
	return firstWord(out, err)
}

func (Systemd) RunTransient(t Transient) error {
	if _, err := exec.LookPath("systemd-run"); err != nil {
		return fmt.Errorf("systemd-run not found; workspace actions run as systemd user units")
	}
	b, err := exec.Command("systemd-run", SystemdRunArgs(t)...).CombinedOutput()
	if err != nil {
		return outputError(b, err)
	}
	return nil
}

func (Systemd) LogsCmd(names []string, lines int, follow bool) *exec.Cmd {
	args := []string{"--user"}
	for _, name := range names {
		args = append(args, "-u", name)
	}
	args = append(args, "-n", strconv.Itoa(lines), "--no-pager")
	if follow {
		args = append(args, "-f")
	}
	return exec.Command("journalctl", args...)
}

// SystemdRunArgs are the systemd-run arguments that start t. A command that
// crashes is restarted after RestartSec; one that keeps crashing hits
// systemd's start limit and stays failed, so its logs explain why. Stopping
// the unit sends SIGTERM to every process it started.
func SystemdRunArgs(t Transient) []string {
	restart := t.RestartSec
	if restart == 0 {
		restart = DefaultRestartSec
	}
	args := []string{
		"--user",
		"--quiet",
		"--unit=" + t.Name,
		"--description=" + t.Description,
		"--working-directory=" + t.Dir,
		"--property=Restart=on-failure",
		"--property=RestartSec=" + strconv.Itoa(restart),
	}
	for _, kv := range t.Env {
		args = append(args, "--setenv="+kv)
	}
	args = append(args, "--")
	return append(args, t.Command...)
}

// RenderSystemd is the unit file for spec.
func RenderSystemd(spec Spec) (string, error) {
	if spec.Name == "" || !strings.HasSuffix(spec.Name, ".service") {
		return "", fmt.Errorf("unit name %q must end in .service", spec.Name)
	}
	if len(spec.Exec) == 0 || spec.Exec[0] == "" {
		return "", fmt.Errorf("%s has no command", spec.Name)
	}
	if len(spec.ReloadExec) > 0 && spec.ReloadSignal != "" {
		return "", fmt.Errorf("%s reloads by both a command and a signal", spec.Name)
	}
	var b strings.Builder
	line := func(key, value string) {
		b.WriteString(key)
		b.WriteByte('=')
		b.WriteString(value)
		b.WriteByte('\n')
	}

	b.WriteString("[Unit]\n")
	line("Description", spec.Description)
	line("After", strings.Join(append([]string{"network.target"}, spec.After...), " "))
	if spec.StartLimit != nil {
		line("StartLimitIntervalSec", strconv.Itoa(spec.StartLimit.IntervalSec))
		line("StartLimitBurst", strconv.Itoa(spec.StartLimit.Burst))
	}

	b.WriteString("\n[Service]\n")
	typ := spec.Type
	if typ == "" {
		typ = TypeSimple
	}
	line("Type", string(typ))
	if spec.EnvFile != "" {
		line("EnvironmentFile", spec.EnvFile)
	}
	for _, pre := range spec.PreStart {
		line("ExecStartPre", "-"+commandLine(pre))
	}
	line("ExecStart", commandLine(spec.Exec))
	switch {
	case len(spec.ReloadExec) > 0:
		line("ExecReload", commandLine(spec.ReloadExec))
	case spec.ReloadSignal != "":
		line("ExecReload", "/bin/kill -"+spec.ReloadSignal+" $MAINPID")
	}
	if spec.LogFile != "" {
		line("StandardOutput", "append:"+spec.LogFile)
		line("StandardError", "append:"+spec.LogFile)
	}
	line("Restart", "on-failure")
	restart := spec.RestartSec
	if restart == 0 {
		restart = DefaultRestartSec
	}
	line("RestartSec", strconv.Itoa(restart))
	if spec.StopSignal != "" {
		line("KillSignal", spec.StopSignal)
	}
	if spec.StopTimeoutSec > 0 {
		line("TimeoutStopSec", strconv.Itoa(spec.StopTimeoutSec))
	}
	if spec.FileLimit > 0 {
		line("LimitNOFILE", strconv.Itoa(spec.FileLimit))
	}

	b.WriteString("\n[Install]\n")
	line("WantedBy", "default.target")
	return b.String(), nil
}

// commandLine joins args for an Exec line, quoting any that systemd would
// otherwise split.
func commandLine(args []string) string {
	out := make([]string, len(args))
	for i, arg := range args {
		if arg == "" || strings.ContainsAny(arg, " \t\"'\\") {
			arg = strconv.Quote(arg)
		}
		out[i] = arg
	}
	return strings.Join(out, " ")
}

// systemctlLoud runs a systemctl --user command with its output on the
// terminal, for commands whose output the user should see.
func systemctlLoud(args ...string) error {
	cmd := exec.Command("systemctl", append([]string{"--user"}, args...)...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// systemctlQuiet runs a systemctl --user command and returns its output as
// the error when it fails.
func systemctlQuiet(args ...string) error {
	b, err := exec.Command("systemctl", append([]string{"--user"}, args...)...).CombinedOutput()
	if err != nil {
		return outputError(b, err)
	}
	return nil
}

func outputError(out []byte, err error) error {
	if msg := strings.TrimSpace(string(out)); msg != "" {
		return errors.New(msg)
	}
	return err
}

// firstWord is a one-word answer from systemctl, or the error when there is
// no answer.
func firstWord(out []byte, err error) (string, error) {
	if s := strings.TrimSpace(string(out)); s != "" {
		return s, nil
	}
	return "", err
}

func anyExists(paths []string) bool {
	for _, path := range paths {
		if _, err := os.Lstat(path); err == nil {
			return true
		}
	}
	return false
}
