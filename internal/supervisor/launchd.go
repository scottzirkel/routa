package supervisor

import (
	"bufio"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// RenderLaunchd turns a Spec into a launch agent plist. The Launchd manager
// loads these with launchctl on macOS.

// LaunchdLabel is the launch agent label for a unit name, such as
// "dev.routa.redis" for "routa-redis.service".
func LaunchdLabel(name string) string {
	base := strings.TrimSuffix(name, ".service")
	base = strings.TrimPrefix(base, "routa-")
	return "dev.routa." + base
}

// LaunchdGaps lists what spec asks for that a launch agent cannot do by
// itself. The Launchd manager covers PreStart with `routa supervise` and
// Reload by sending the signal or running the command itself; the rest go
// without.
func LaunchdGaps(spec Spec) []string {
	var gaps []string
	if len(spec.PreStart) > 0 {
		gaps = append(gaps, "PreStart: launchd has no pre-start command")
	}
	if spec.StartLimit != nil {
		gaps = append(gaps, "StartLimit: launchd retries forever, throttled")
	}
	if len(spec.After) > 0 {
		gaps = append(gaps, "After: launchd has no start order")
	}
	if spec.StopSignal != "" {
		gaps = append(gaps, "StopSignal: launchd always stops with SIGTERM")
	}
	if spec.Type == TypeNotify {
		gaps = append(gaps, "Type notify: launchd does not wait for readiness")
	}
	if len(spec.ReloadExec) > 0 || spec.ReloadSignal != "" {
		gaps = append(gaps, "Reload: launchd has none; routa must send the signal or run the command")
	}
	return gaps
}

// RenderLaunchd is the launch agent plist for spec. A template spec (name
// ending in "@.service") needs instance, which replaces "%i". logDir is
// where output goes when the spec names no log file, since launchd has no
// journal. EnvFile is read now, as launchd cannot read one at start.
func RenderLaunchd(spec Spec, instance, logDir string) (string, error) {
	name := spec.Name
	if strings.HasSuffix(name, "@.service") {
		if instance == "" {
			return "", fmt.Errorf("%s is a template and needs an instance", name)
		}
		expand := func(s string) string { return strings.ReplaceAll(s, "%i", instance) }
		name = strings.TrimSuffix(name, ".service") + instance + ".service"
		spec.Description = expand(spec.Description)
		spec.Exec = mapStrings(spec.Exec, expand)
		spec.LogFile = expand(spec.LogFile)
		spec.EnvFile = expand(spec.EnvFile)
	}
	if len(spec.Exec) == 0 || spec.Exec[0] == "" {
		return "", fmt.Errorf("%s has no command", spec.Name)
	}
	label := LaunchdLabel(name)
	logFile := spec.LogFile
	if logFile == "" {
		logFile = defaultLaunchdLog(logDir, label)
	}
	env, err := readEnvFile(spec.EnvFile)
	if err != nil {
		return "", err
	}
	return renderPlist(plistJob{
		Label:       label,
		Description: spec.Description,
		Args:        spec.Exec,
		Env:         env,
		RestartSec:  spec.RestartSec,
		ExitTimeout: spec.StopTimeoutSec,
		FileLimit:   spec.FileLimit,
		LogFile:     logFile,
	}), nil
}

// RenderLaunchdDaemon renders a plist for a root launch daemon that runs
// args at startup and again if it stops with an error.
func RenderLaunchdDaemon(label, description string, args []string, logFile string) string {
	return renderPlist(plistJob{Label: label, Description: description, Args: args, LogFile: logFile})
}

// defaultLaunchdLog is where a job's output goes when its spec names no
// log file, since launchd has no journal.
func defaultLaunchdLog(logDir, label string) string {
	return filepath.Join(logDir, strings.TrimPrefix(label, "dev.routa.")+".log")
}

// plistJob is what a launch agent plist holds.
type plistJob struct {
	Label       string
	Description string
	Args        []string
	Env         map[string]string
	// Dir is the working directory; empty keeps launchd's default.
	Dir         string
	RestartSec  int
	ExitTimeout int
	FileLimit   int
	LogFile     string
}

func renderPlist(job plistJob) string {
	throttle := job.RestartSec
	if throttle == 0 {
		throttle = DefaultRestartSec
	}

	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
`)
	key := func(k string) { b.WriteString("\t<key>" + k + "</key>\n") }
	str := func(k, v string) {
		key(k)
		b.WriteString("\t<string>" + xmlEscape(v) + "</string>\n")
	}
	num := func(k string, v int) {
		key(k)
		b.WriteString("\t<integer>" + strconv.Itoa(v) + "</integer>\n")
	}

	str("Label", job.Label)
	if job.Description != "" {
		// launchd ignores unknown keys; this one keeps the plist readable.
		str("ServiceDescription", job.Description)
	}
	key("ProgramArguments")
	b.WriteString("\t<array>\n")
	for _, arg := range job.Args {
		b.WriteString("\t\t<string>" + xmlEscape(arg) + "</string>\n")
	}
	b.WriteString("\t</array>\n")
	if len(job.Env) > 0 {
		key("EnvironmentVariables")
		b.WriteString("\t<dict>\n")
		keys := make([]string, 0, len(job.Env))
		for k := range job.Env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			b.WriteString("\t\t<key>" + xmlEscape(k) + "</key>\n")
			b.WriteString("\t\t<string>" + xmlEscape(job.Env[k]) + "</string>\n")
		}
		b.WriteString("\t</dict>\n")
	}
	if job.Dir != "" {
		str("WorkingDirectory", job.Dir)
	}
	key("RunAtLoad")
	b.WriteString("\t<true/>\n")
	// Restart after a crash, like systemd's Restart=on-failure.
	key("KeepAlive")
	b.WriteString("\t<dict>\n\t\t<key>SuccessfulExit</key>\n\t\t<false/>\n\t</dict>\n")
	num("ThrottleInterval", throttle)
	if job.ExitTimeout > 0 {
		num("ExitTimeOut", job.ExitTimeout)
	}
	if job.FileLimit > 0 {
		for _, k := range []string{"SoftResourceLimits", "HardResourceLimits"} {
			key(k)
			b.WriteString("\t<dict>\n\t\t<key>NumberOfFiles</key>\n\t\t<integer>" + strconv.Itoa(job.FileLimit) + "</integer>\n\t</dict>\n")
		}
	}
	str("StandardOutPath", job.LogFile)
	str("StandardErrorPath", job.LogFile)
	b.WriteString("</dict>\n</plist>\n")
	return b.String()
}

// readEnvFile reads KEY=value lines, skipping blanks and comments.
func readEnvFile(path string) (map[string]string, error) {
	if path == "" {
		return nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	env := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		env[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
	}
	return env, sc.Err()
}

func xmlEscape(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func mapStrings(in []string, f func(string) string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = f(s)
	}
	return out
}
