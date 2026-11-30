// Package recipe reads service recipes: TOML files that describe a service
// routa can run, such as Redis or Postgres. A recipe says which program to
// run, how to find it, its ports, its config files, and its command line.
// routa turns a recipe and an instance (a version, a name, ports) into a
// supervisor.Spec and the files the service reads.
//
// Recipes describe what to run. They hold no scripts. Where a service needs
// something only code can do, such as clearing a database's stale lock
// files, the recipe names a routa hook instead.
package recipe

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/BurntSushi/toml"
)

// Instances says how many copies of a service can run.
type Instances string

const (
	// Single is one copy, such as routa's one Redis.
	Single Instances = "single"
	// PerVersion is one copy per version, such as Meilisearch 1.12.
	PerVersion Instances = "version"
	// PerVersionAndName is one copy per version, plus named copies of a
	// version, such as MySQL 8.0 and MySQL 8.0 "shop".
	PerVersionAndName Instances = "version+name"
)

// Recipe describes a service.
type Recipe struct {
	// Name is the service's id, such as "redis". It names its unit, data
	// folder, and log file.
	Name string `toml:"name"`
	// Title is how routa writes the service's name, such as "Redis".
	Title string `toml:"title"`
	// Group is the routa command the service belongs to: redis, mail, db,
	// search, or storage.
	Group     string    `toml:"group"`
	Instances Instances `toml:"instances"`
	// Ports are the service's ports by label, such as "api" or "smtp".
	Ports   map[string]Port `toml:"ports"`
	Program Program         `toml:"program"`
	Run     Run             `toml:"run"`
	Files   []File          `toml:"files"`
	// Vars are fixed values the recipe refers to as {var.<key>}.
	Vars map[string]string `toml:"vars"`

	// portOrder is Ports' labels in the order the recipe lists them.
	portOrder []string
}

// Port is one of a service's ports.
type Port struct {
	Default int `toml:"default"`
	// Title is how messages name the port after the service's title, such
	// as "SMTP" in "Mailpit SMTP". Leave it empty for the main port.
	Title string `toml:"title"`
	// Flag is the command-line flag whose value holds the port, so routa
	// can read it back from the saved command line.
	Flag string `toml:"flag"`
	// ConfigKey is the key that holds the port in the file with id File,
	// for services that keep it in a config file instead.
	ConfigKey string `toml:"config_key"`
	File      string `toml:"file"`
}

// Program is the program a service runs and where to look for it.
type Program struct {
	// Name is the program's command name, such as "redis-server". It is
	// the last place routa looks.
	Name string `toml:"name"`
	// Candidates are commands or absolute paths to try first. Each is
	// tried with {version} as the full version, then again as the major
	// version.
	Candidates []string `toml:"candidates"`
	// Fallbacks are commands to try after Name, such as "mysqld" for
	// MariaDB.
	Fallbacks []string `toml:"fallbacks"`
}

// Run is how the program is started.
type Run struct {
	// Args follow the program on its command line.
	Args []string `toml:"args"`
	// Log sends the program's output to {log_file}.
	Log bool `toml:"log"`
	// EnvFile is a file of KEY=value lines for the program's environment.
	EnvFile string `toml:"env_file"`
	// StopTimeout is how many seconds the program gets to stop.
	StopTimeout int `toml:"stop_timeout"`
	// StartLimit stops a service that keeps crashing, so it shows as
	// failed instead of restarting forever.
	StartLimit bool `toml:"start_limit"`
	// PreStart names routa hooks to run before each start, such as
	// "db-repair".
	PreStart []string `toml:"pre_start"`
}

// File is a file routa writes for the service, such as its config.
type File struct {
	// ID names the file for {file.<id>}.
	ID   string `toml:"id"`
	Path string `toml:"path"`
	// Mode is the file's octal permission, such as "0600". The default is
	// "0644".
	Mode     string `toml:"mode"`
	Template string `toml:"template"`
}

//go:embed builtin/*.toml
var builtinFS embed.FS

var (
	builtinMu    sync.Mutex
	builtinCache = map[string]*Recipe{}
)

// Builtin is the recipe routa ships for name. Each is parsed once and
// shared, so callers must not change it.
func Builtin(name string) (*Recipe, error) {
	builtinMu.Lock()
	defer builtinMu.Unlock()
	if r, ok := builtinCache[name]; ok {
		return r, nil
	}
	r, err := parseBuiltin(name)
	if err != nil {
		return nil, err
	}
	builtinCache[name] = r
	return r, nil
}

func parseBuiltin(name string) (*Recipe, error) {
	data, err := builtinFS.ReadFile(path.Join("builtin", name+".toml"))
	if err != nil {
		return nil, fmt.Errorf("no built-in recipe for %q", name)
	}
	r, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("built-in recipe %s: %w", name, err)
	}
	if r.Name != name {
		return nil, fmt.Errorf("built-in recipe %s.toml names itself %q", name, r.Name)
	}
	return r, nil
}

// MustBuiltin is Builtin for recipes routa cannot run without. Tests prove
// every built-in recipe loads.
func MustBuiltin(name string) *Recipe {
	r, err := Builtin(name)
	if err != nil {
		panic(err)
	}
	return r
}

// BuiltinNames lists the built-in recipes, sorted.
func BuiltinNames() []string {
	entries, _ := fs.ReadDir(builtinFS, "builtin")
	var names []string
	for _, e := range entries {
		if name, ok := strings.CutSuffix(e.Name(), ".toml"); ok {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// Parse reads and checks a recipe. Unknown keys are refused, so a typo
// cannot silently drop a setting.
func Parse(data []byte) (*Recipe, error) {
	var r Recipe
	md, err := toml.NewDecoder(bytes.NewReader(data)).Decode(&r)
	if err != nil {
		return nil, err
	}
	if undecoded := md.Undecoded(); len(undecoded) > 0 {
		keys := make([]string, len(undecoded))
		for i, k := range undecoded {
			keys[i] = k.String()
		}
		return nil, fmt.Errorf("unknown key %s", strings.Join(keys, ", "))
	}
	for _, key := range md.Keys() {
		if len(key) == 2 && key[0] == "ports" {
			r.portOrder = append(r.portOrder, key[1])
		}
	}
	if err := r.validate(); err != nil {
		return nil, err
	}
	return &r, nil
}

// PortLabels are the recipe's port labels in the order it lists them.
func (r *Recipe) PortLabels() []string {
	return append([]string(nil), r.portOrder...)
}

// PortName is how messages name the port with label, such as "Mailpit
// SMTP".
func (r *Recipe) PortName(label string) string {
	if t := r.Ports[label].Title; t != "" {
		return r.Title + " " + t
	}
	return r.Title
}

var (
	nameRE  = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	labelRE = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
)

func (r *Recipe) validate() error {
	if !nameRE.MatchString(r.Name) {
		return fmt.Errorf("name %q must be lowercase letters, digits, and dashes", r.Name)
	}
	if r.Title == "" {
		return fmt.Errorf("%s has no title", r.Name)
	}
	if r.Group == "" {
		return fmt.Errorf("%s has no group", r.Name)
	}
	switch r.Instances {
	case Single, PerVersion, PerVersionAndName:
	default:
		return fmt.Errorf("%s: instances must be %q, %q, or %q", r.Name, Single, PerVersion, PerVersionAndName)
	}
	for label, p := range r.Ports {
		if !labelRE.MatchString(label) {
			return fmt.Errorf("%s: port label %q must be lowercase letters, digits, and underscores", r.Name, label)
		}
		if p.Default < 1 || p.Default > 65535 {
			return fmt.Errorf("%s: port %s default must be 1-65535", r.Name, label)
		}
		if p.Flag != "" && p.ConfigKey != "" {
			return fmt.Errorf("%s: port %s is read from a flag or a config key, not both", r.Name, label)
		}
		if (p.ConfigKey == "") != (p.File == "") {
			return fmt.Errorf("%s: port %s needs both config_key and file, or neither", r.Name, label)
		}
		if _, ok := r.File(p.File); p.File != "" && !ok {
			return fmt.Errorf("%s: port %s reads file %q, which the recipe does not write", r.Name, label, p.File)
		}
	}
	if len(r.portOrder) != len(r.Ports) {
		return fmt.Errorf("%s: could not read the order of its ports", r.Name)
	}
	if r.Program.Name == "" {
		return fmt.Errorf("%s has no program name", r.Name)
	}
	if r.Run.StopTimeout < 0 {
		return fmt.Errorf("%s: stop_timeout cannot be negative", r.Name)
	}
	seen := map[string]bool{}
	for _, f := range r.Files {
		if !labelRE.MatchString(f.ID) {
			return fmt.Errorf("%s: file id %q must be lowercase letters, digits, and underscores", r.Name, f.ID)
		}
		if seen[f.ID] {
			return fmt.Errorf("%s: two files are called %q", r.Name, f.ID)
		}
		seen[f.ID] = true
		if f.Path == "" {
			return fmt.Errorf("%s: file %s has no path", r.Name, f.ID)
		}
		if _, err := f.FileMode(); err != nil {
			return fmt.Errorf("%s: file %s: %w", r.Name, f.ID, err)
		}
	}
	for key := range r.Vars {
		if !labelRE.MatchString(key) {
			return fmt.Errorf("%s: var %q must be lowercase letters, digits, and underscores", r.Name, key)
		}
	}
	// Every placeholder must name something real.
	sample := Instance{Version: "1.0", Name: "sample", Binary: "/bin/sample"}
	if r.Instances != PerVersionAndName {
		sample.Name = ""
	}
	if r.Instances == Single {
		sample.Version = ""
	}
	check := func(what, s string) error {
		if _, err := r.Expand(s, sample); err != nil {
			return fmt.Errorf("%s: %s: %w", r.Name, what, err)
		}
		return nil
	}
	for _, c := range r.Program.Candidates {
		if err := check("program candidate", c); err != nil {
			return err
		}
	}
	for _, a := range r.Run.Args {
		if err := check("run arg", a); err != nil {
			return err
		}
	}
	if err := check("env_file", r.Run.EnvFile); err != nil {
		return err
	}
	for _, f := range r.Files {
		if err := check("file "+f.ID+" path", f.Path); err != nil {
			return err
		}
		if err := check("file "+f.ID+" template", f.Template); err != nil {
			return err
		}
	}
	return nil
}

// FileMode is the file's permission bits.
func (f File) FileMode() (fs.FileMode, error) {
	if f.Mode == "" {
		return 0o644, nil
	}
	n, err := strconv.ParseUint(f.Mode, 8, 32)
	if err != nil || n > 0o777 {
		return 0, fmt.Errorf("mode %q must be octal, such as \"0600\"", f.Mode)
	}
	return fs.FileMode(n), nil
}

// File is the recipe's file with id.
func (r *Recipe) File(id string) (File, bool) {
	for _, f := range r.Files {
		if f.ID == id {
			return f, true
		}
	}
	return File{}, false
}
