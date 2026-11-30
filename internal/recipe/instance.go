package recipe

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/scottzirkel/routa/internal/paths"
	"github.com/scottzirkel/routa/internal/supervisor"
)

// Instance is one running copy of a service.
type Instance struct {
	// Version is empty for a Single service.
	Version string
	// Name names one of several copies of a version, for a
	// PerVersionAndName service. Empty is the version's main copy.
	Name string
	// Ports are the instance's ports by label. A missing label uses the
	// recipe's default.
	Ports map[string]string
	// Binary is the program found for this instance.
	Binary string
}

// Token is how the instance appears in unit and file names: the version,
// or version_name for a named copy.
func (r *Recipe) Token(inst Instance) string {
	if inst.Name == "" {
		return inst.Version
	}
	return inst.Version + "_" + inst.Name
}

// Unit is the instance's unit name, such as "routa-redis.service" or
// "routa-mysql@8.0_shop.service".
func (r *Recipe) Unit(inst Instance) string {
	if r.Instances == Single {
		return "routa-" + r.Name + ".service"
	}
	return "routa-" + r.Name + "@" + r.Token(inst) + ".service"
}

// InstanceFromUnit reads the version and name back from one of r's unit
// names. It reports false for a unit that is not r's.
func (r *Recipe) InstanceFromUnit(unit string) (Instance, bool) {
	if r.Instances == Single {
		return Instance{}, unit == r.Unit(Instance{})
	}
	token, ok := strings.CutPrefix(unit, "routa-"+r.Name+"@")
	if !ok {
		return Instance{}, false
	}
	token, ok = strings.CutSuffix(token, ".service")
	if !ok || token == "" {
		return Instance{}, false
	}
	if r.Instances == PerVersion {
		return Instance{Version: token}, true
	}
	version, name, _ := strings.Cut(token, "_")
	return Instance{Version: version, Name: name}, true
}

// Description is the instance's one-line description.
func (r *Recipe) Description(inst Instance) string {
	if r.Instances == Single {
		return "routa " + r.Title
	}
	return "routa " + r.Title + " " + inst.Version
}

// DataDir is where the instance keeps its data.
func (r *Recipe) DataDir(inst Instance) string { return r.instanceDir(paths.DataDir(), inst) }

// ConfigDir is where the instance's config files go.
func (r *Recipe) ConfigDir(inst Instance) string { return r.instanceDir(paths.ConfigDir(), inst) }

func (r *Recipe) instanceDir(root string, inst Instance) string {
	dir := filepath.Join(root, "services", r.Name)
	if r.Instances == Single {
		return dir
	}
	dir = filepath.Join(dir, inst.Version)
	if inst.Name != "" {
		dir = filepath.Join(dir, "instances", inst.Name)
	}
	return dir
}

// runtimeName is the instance's base name for log, pid, and socket files.
func (r *Recipe) runtimeName(inst Instance) string {
	if r.Instances == Single {
		return r.Name
	}
	return r.Name + "-" + r.Token(inst)
}

// LogFile is where the instance's output goes.
func (r *Recipe) LogFile(inst Instance) string {
	return filepath.Join(paths.LogDir(), r.runtimeName(inst)+".log")
}

// PIDFile is where the instance writes its process id.
func (r *Recipe) PIDFile(inst Instance) string {
	return filepath.Join(paths.RunDir(), r.runtimeName(inst)+".pid")
}

// Socket is the instance's Unix socket.
func (r *Recipe) Socket(inst Instance) string {
	return filepath.Join(paths.RunDir(), r.runtimeName(inst)+".sock")
}

// Port is the instance's port with label.
func (r *Recipe) Port(inst Instance, label string) string {
	if p := inst.Ports[label]; p != "" {
		return p
	}
	return strconv.Itoa(r.Ports[label].Default)
}

// FilePath is where the instance's file with id goes.
func (r *Recipe) FilePath(id string, inst Instance) (string, error) {
	f, ok := r.File(id)
	if !ok {
		return "", fmt.Errorf("%s has no file %q", r.Name, id)
	}
	return expand(f.Path, r.baseVars(inst))
}

// RenderFile is the content of the instance's file with id.
func (r *Recipe) RenderFile(id string, inst Instance) (string, error) {
	f, ok := r.File(id)
	if !ok {
		return "", fmt.Errorf("%s has no file %q", r.Name, id)
	}
	return r.Expand(f.Template, inst)
}

// Expand fills in s's placeholders for inst. "{{" and "}}" stand for
// literal braces.
func (r *Recipe) Expand(s string, inst Instance) (string, error) {
	vars := r.baseVars(inst)
	for _, f := range r.Files {
		p, err := expand(f.Path, vars)
		if err != nil {
			return "", fmt.Errorf("file %s path: %w", f.ID, err)
		}
		vars["file."+f.ID] = p
	}
	return expand(s, vars)
}

// baseVars are every placeholder except file paths, which are built from
// them.
func (r *Recipe) baseVars(inst Instance) map[string]string {
	vars := map[string]string{
		"name":       r.Name,
		"version":    inst.Version,
		"major":      MajorVersion(inst.Version),
		"instance":   inst.Name,
		"token":      r.Token(inst),
		"data_dir":   r.DataDir(inst),
		"config_dir": r.ConfigDir(inst),
		"run_dir":    paths.RunDir(),
		"log_dir":    paths.LogDir(),
		"log_file":   r.LogFile(inst),
		"pid_file":   r.PIDFile(inst),
		"socket":     r.Socket(inst),
		"binary":     inst.Binary,
	}
	for label := range r.Ports {
		vars["port."+label] = r.Port(inst, label)
	}
	for k, v := range r.Vars {
		vars["var."+k] = v
	}
	return vars
}

func expand(s string, vars map[string]string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '{' && i+1 < len(s) && s[i+1] == '{':
			b.WriteByte('{')
			i++
		case c == '}' && i+1 < len(s) && s[i+1] == '}':
			b.WriteByte('}')
			i++
		case c == '{':
			end := strings.IndexByte(s[i:], '}')
			if end < 0 {
				return "", fmt.Errorf("unclosed { in %q", s)
			}
			key := s[i+1 : i+end]
			v, ok := vars[key]
			if !ok {
				return "", fmt.Errorf("unknown placeholder {%s}", key)
			}
			b.WriteString(v)
			i += end
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), nil
}

// MajorVersion is the part of version before the first dot.
func MajorVersion(version string) string {
	major, _, _ := strings.Cut(version, ".")
	return major
}

// Candidates are the commands and paths to try for version's program: each
// candidate with the full version, then with the major version, then the
// program name and its fallbacks.
func (r *Recipe) Candidates(version string) []string {
	var out []string
	for _, v := range []string{version, MajorVersion(version)} {
		inst := Instance{Version: v}
		for _, c := range r.Program.Candidates {
			if s, err := r.Expand(c, inst); err == nil {
				out = append(out, s)
			}
		}
	}
	out = append(out, r.Program.Name)
	return append(out, r.Program.Fallbacks...)
}

// PreStartFunc returns the commands routa's hook runs before r's instance
// starts.
type PreStartFunc func(hook string, r *Recipe, inst Instance) ([][]string, error)

// Spec is how the supervisor runs inst.
func (r *Recipe) Spec(inst Instance, preStart PreStartFunc) (supervisor.Spec, error) {
	if inst.Binary == "" {
		return supervisor.Spec{}, fmt.Errorf("%s binary path cannot be empty", r.Name)
	}
	spec := supervisor.Spec{
		Name:           r.Unit(inst),
		Description:    r.Description(inst),
		Exec:           []string{inst.Binary},
		StopTimeoutSec: r.Run.StopTimeout,
	}
	for _, a := range r.Run.Args {
		s, err := r.Expand(a, inst)
		if err != nil {
			return supervisor.Spec{}, err
		}
		spec.Exec = append(spec.Exec, s)
	}
	if r.Run.EnvFile != "" {
		s, err := r.Expand(r.Run.EnvFile, inst)
		if err != nil {
			return supervisor.Spec{}, err
		}
		spec.EnvFile = s
	}
	if r.Run.Log {
		spec.LogFile = r.LogFile(inst)
	}
	if r.Run.StartLimit {
		spec.StartLimit = supervisor.DatabaseStartLimit
	}
	for _, hook := range r.Run.PreStart {
		if preStart == nil {
			return supervisor.Spec{}, fmt.Errorf("%s needs the %s hook", r.Name, hook)
		}
		cmds, err := preStart(hook, r, inst)
		if err != nil {
			return supervisor.Spec{}, err
		}
		spec.PreStart = append(spec.PreStart, cmds...)
	}
	return spec, nil
}
