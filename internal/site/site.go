// Package site holds routa's site model: parked directories, explicit links,
// state persistence (JSON in $XDG_CONFIG_HOME/routa/state.json), Caddy
// fragment rendering, and a reload trigger.
package site

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"text/template"

	"github.com/scottzirkel/routa/internal/paths"
	"github.com/scottzirkel/routa/internal/supervisor"
)

type Kind string

const (
	KindStatic Kind = "static"
	KindPHP    Kind = "php"
	KindProxy  Kind = "proxy"
)

type Link struct {
	Name   string `json:"name"`
	Path   string `json:"path,omitempty"`   // for static/php; empty for proxy
	Root   string `json:"root,omitempty"`   // optional docroot override (rel to Path or absolute)
	Target string `json:"target,omitempty"` // for proxy: "host:port"
	PHP    string `json:"php,omitempty"`    // pinned version; empty = use default
	Secure bool   `json:"secure"`
}

type Alias struct {
	Name   string `json:"name"`
	Target string `json:"target"`
}

const CurrentStateVersion = 4

type State struct {
	Version     int               `json:"version"`
	Parked      []string          `json:"parked"`
	ParkedRoots map[string]string `json:"parked_roots,omitempty"`
	Ignored     []string          `json:"ignored,omitempty"`
	Links       []Link            `json:"links"`
	Aliases     []Alias           `json:"aliases,omitempty"`
	DefaultPHP  string            `json:"default_php,omitempty"`
}

type Resolved struct {
	Name          string
	Path          string
	Docroot       string
	Target        string // for proxy
	Kind          Kind
	PHP           string // resolved version (Link.PHP or DefaultPHP)
	Secure        bool
	AliasOf       string
	WorktreeOf    string // parent site when this is a git worktree of it
	EnvFile       string
	Driver        string
	ServerEnvFile string
}

var siteNameRE = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)*$`)

func statePath() string { return filepath.Join(paths.ConfigDir(), "state.json") }

func ValidateName(name string) error {
	if name == "" {
		return fmt.Errorf("site name cannot be empty")
	}
	if strings.HasSuffix(name, ".test") {
		return fmt.Errorf("site name should not include .test")
	}
	if len(name) > 253 || !siteNameRE.MatchString(name) {
		return fmt.Errorf("invalid site name %q", name)
	}
	return nil
}

func ValidateProxyTarget(target string) error {
	if strings.TrimSpace(target) != target || target == "" {
		return fmt.Errorf("invalid proxy target %q", target)
	}
	host, port, err := net.SplitHostPort(target)
	if err != nil {
		return fmt.Errorf("invalid proxy target %q: expected host:port", target)
	}
	if host == "" {
		return fmt.Errorf("invalid proxy target %q: host cannot be empty", target)
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("invalid proxy target %q: port must be 1-65535", target)
	}
	return nil
}

func Load() (*State, error) {
	b, err := os.ReadFile(statePath())
	if os.IsNotExist(err) {
		return &State{Version: CurrentStateVersion}, nil
	}
	if err != nil {
		return nil, err
	}
	var s State
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("parse %s: %w", statePath(), err)
	}
	if err := normalizeLoadedState(&s); err != nil {
		return nil, err
	}
	return &s, nil
}

func Save(s *State) error {
	if err := os.MkdirAll(paths.ConfigDir(), 0o755); err != nil {
		return err
	}
	s.Version = CurrentStateVersion
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(statePath(), b, 0o644)
}

func normalizeLoadedState(s *State) error {
	switch {
	case s.Version == 0:
		// Legacy pre-version state files are the v1 shape.
		s.Version = CurrentStateVersion
	case s.Version > CurrentStateVersion:
		return fmt.Errorf("state file %s has unsupported version %d; this routa supports up to version %d", statePath(), s.Version, CurrentStateVersion)
	case s.Version < 0:
		return fmt.Errorf("state file %s has invalid version %d", statePath(), s.Version)
	}
	return nil
}

// Resolve walks parked dirs and merges explicit links. Links override.
// Aliases and git worktrees only fill names nothing else claims.
func (s *State) Resolve() []Resolved {
	sources := s.sources()
	seen := map[string]Resolved{}
	for name, src := range sources {
		seen[name] = build(src.name, src.path, src.root, src.target, src.php, src.secure, s.DefaultPHP)
	}
	s.resolveAliases(seen)
	s.resolveWorktrees(seen, sources)

	out := make([]Resolved, 0, len(seen))
	for _, r := range seen {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// sources lists parked and linked sites by name before detection, with
// links overriding parked entries of the same name.
func (s *State) sources() map[string]siteSource {
	out := map[string]siteSource{}
	for _, dir := range s.Parked {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		root := s.ParkedRoots[dir]
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || isWorkspacesDir(dir, e.Name()) {
				continue
			}
			name := strings.ToLower(e.Name())
			if ValidateName(name) != nil {
				continue
			}
			if s.Ignores(name) {
				continue
			}
			out[name] = siteSource{name: name, path: filepath.Join(dir, e.Name()), root: root, secure: true}
		}
	}
	for _, l := range s.Links {
		src := siteSource{name: l.Name, path: l.Path, root: l.Root, target: l.Target, php: l.PHP, secure: l.Secure}
		if l.Target != "" {
			src.path = ""
		}
		out[l.Name] = src
	}
	return out
}

func (s *State) resolveAliases(seen map[string]Resolved) {
	aliases := map[string]string{}
	for _, a := range s.Aliases {
		if a.Name == "" || a.Target == "" {
			continue
		}
		if _, exists := seen[a.Name]; exists {
			continue
		}
		aliases[a.Name] = a.Target
	}
	var resolveOne func(name string, stack map[string]bool) (Resolved, bool)
	resolveOne = func(name string, stack map[string]bool) (Resolved, bool) {
		if r, ok := seen[name]; ok {
			return r, true
		}
		target, ok := aliases[name]
		if !ok || stack[name] {
			return Resolved{}, false
		}
		stack[name] = true
		r, ok := resolveOne(target, stack)
		delete(stack, name)
		if !ok {
			return Resolved{}, false
		}
		r.Name = name
		r.AliasOf = target
		seen[name] = r
		return r, true
	}
	for name := range aliases {
		_, _ = resolveOne(name, map[string]bool{})
	}
}

func (s *State) ResolvePath(path string) []Resolved {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = filepath.Clean(path)
	}
	var matches []Resolved
	longest := -1
	for _, r := range s.Resolve() {
		if r.Path == "" {
			continue
		}
		sitePath, err := filepath.Abs(r.Path)
		if err != nil {
			sitePath = filepath.Clean(r.Path)
		}
		if !pathContains(sitePath, abs) {
			continue
		}
		if len(sitePath) > longest {
			longest = len(sitePath)
			matches = matches[:0]
		}
		if len(sitePath) == longest {
			matches = append(matches, r)
		}
	}
	sort.Slice(matches, func(i, j int) bool { return matches[i].Name < matches[j].Name })
	return matches
}

func pathContains(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel))
}

func build(name, path, root, target, php string, secure bool, defaultPHP string) Resolved {
	if target != "" {
		return Resolved{
			Name:   name,
			Target: target,
			Kind:   KindProxy,
			Secure: secure,
		}
	}
	var kind Kind
	var docroot string
	var driver string
	if root != "" {
		docroot = root
		if !filepath.IsAbs(docroot) {
			docroot = filepath.Join(path, root)
		}
		// Determine kind from the override docroot's contents.
		switch {
		case exists(filepath.Join(docroot, "index.php")):
			kind = KindPHP
		default:
			kind = KindStatic
		}
	} else {
		kind, docroot = detect(path)
		if hasLocalValetDriver(path) {
			kind = KindPHP
			docroot = path
			driver = "valet"
		} else if kind == KindPHP && hasGlobalValetDrivers() {
			driver = "valet"
		}
	}
	resolvedPHP := php
	if resolvedPHP == "" && kind == KindPHP {
		resolvedPHP = defaultPHP
	}
	envFile := ""
	if kind == KindPHP && exists(filepath.Join(path, ".env")) {
		envFile = filepath.Join(path, ".env")
	}
	serverEnvFile := ""
	if kind == KindPHP {
		serverEnvFile = serverEnvFileForPath(path)
	}
	return Resolved{
		Name:          name,
		Path:          path,
		Docroot:       docroot,
		Kind:          kind,
		PHP:           resolvedPHP,
		Secure:        secure,
		EnvFile:       envFile,
		Driver:        driver,
		ServerEnvFile: serverEnvFile,
	}
}

// detect picks the docroot and kind for a site directory.
// Heuristic order, from most specific to least:
//  1. PHP public front controller: public/index.php → PHP, docroot = public
//  2. Plain PHP at root: index.php → PHP, docroot = root
//  3. Public static output: public/index.html → static, docroot = public
//  4. Built static output: dist/ | out/ | build/ | _site/ with index.html → static
//  5. Static at root: index.html → static, docroot = root
//  6. Fallback: serve the directory itself (file_server may 404 if empty)
func detect(path string) (Kind, string) {
	if exists(filepath.Join(path, "public", "index.php")) {
		return KindPHP, filepath.Join(path, "public")
	}
	if exists(filepath.Join(path, "index.php")) {
		return KindPHP, path
	}
	if exists(filepath.Join(path, "public", "index.html")) {
		return KindStatic, filepath.Join(path, "public")
	}
	for _, sub := range []string{"dist", "out", "build", "_site"} {
		if exists(filepath.Join(path, sub, "index.html")) {
			return KindStatic, filepath.Join(path, sub)
		}
	}
	if exists(filepath.Join(path, "index.html")) {
		return KindStatic, path
	}
	return KindStatic, path
}

// projectMarkers are files and folders that make a folder look like a
// project rather than a folder of projects.
var projectMarkers = []string{".git", "composer.json", "package.json", "artisan", "index.php", "index.html", "public"}

func looksLikeProject(dir string) bool {
	for _, m := range projectMarkers {
		if exists(filepath.Join(dir, m)) {
			return true
		}
	}
	return false
}

// ProjectsInside lists the folders in dir that look like projects, when dir
// itself does not look like one; otherwise it returns nil. It catches
// `routa link` run in a folder of projects, which `routa track` is for.
func ProjectsInside(dir string) []string {
	if looksLikeProject(dir) {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var projects []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && looksLikeProject(filepath.Join(dir, e.Name())) {
			projects = append(projects, e.Name())
		}
	}
	return projects
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func hasLocalValetDriver(path string) bool {
	return exists(filepath.Join(path, "LocalValetDriver.php"))
}

func serverEnvFileForPath(path string) string {
	native := filepath.Join(path, ".routa-env.php")
	if exists(native) {
		return native
	}
	legacy := filepath.Join(path, ".valet-env.php")
	if exists(legacy) {
		return legacy
	}
	return ""
}

func hasGlobalValetDrivers() bool {
	for _, dir := range valetDriverDirs() {
		matches, err := filepath.Glob(filepath.Join(dir, "*ValetDriver.php"))
		if err != nil {
			continue
		}
		for _, match := range matches {
			if filepath.Base(match) != "LocalValetDriver.php" {
				return true
			}
		}
	}
	return false
}

func valetDriverDirs() []string {
	dirs := []string{paths.DriversDir()}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		legacy := filepath.Join(home, ".config", "valet", "Drivers")
		if legacy != paths.DriversDir() {
			dirs = append(dirs, legacy)
		}
	}
	return dirs
}

// --- mutations -----------------------------------------------------------

func AddParked(s *State, dir string, root string) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = dir
	}
	root = strings.TrimSpace(root)
	if root != "" && s.ParkedRoots == nil {
		s.ParkedRoots = map[string]string{}
	}
	for _, p := range s.Parked {
		if p == abs {
			if root == "" {
				delete(s.ParkedRoots, abs)
			} else {
				s.ParkedRoots[abs] = root
			}
			return
		}
	}
	s.Parked = append(s.Parked, abs)
	if root != "" {
		s.ParkedRoots[abs] = root
	}
}

func RemoveParked(s *State, dir string) {
	abs, _ := filepath.Abs(dir)
	out := s.Parked[:0]
	for _, p := range s.Parked {
		if p != abs && p != dir {
			out = append(out, p)
		}
	}
	s.Parked = out
	delete(s.ParkedRoots, abs)
	delete(s.ParkedRoots, dir)
	if len(s.ParkedRoots) == 0 {
		s.ParkedRoots = nil
	}
}

func AddIgnored(s *State, name string) {
	name = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), ".test")
	for _, ignored := range s.Ignored {
		if ignored == name {
			return
		}
	}
	s.Ignored = append(s.Ignored, name)
	sort.Strings(s.Ignored)
}

func RemoveIgnored(s *State, name string) bool {
	name = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), ".test")
	out := s.Ignored[:0]
	removed := false
	for _, ignored := range s.Ignored {
		if ignored == name {
			removed = true
			continue
		}
		out = append(out, ignored)
	}
	s.Ignored = out
	return removed
}

func (s *State) Ignores(name string) bool {
	name = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), ".test")
	for _, ignored := range s.Ignored {
		if ignored == name {
			return true
		}
	}
	return false
}

func AddAlias(s *State, target, name string) {
	out := s.Aliases[:0]
	for _, a := range s.Aliases {
		if a.Name != name {
			out = append(out, a)
		}
	}
	s.Aliases = append(out, Alias{Name: name, Target: target})
	sort.Slice(s.Aliases, func(i, j int) bool { return s.Aliases[i].Name < s.Aliases[j].Name })
}

func RemoveAlias(s *State, name string) bool {
	out := s.Aliases[:0]
	removed := false
	for _, a := range s.Aliases {
		if a.Name == name {
			removed = true
			continue
		}
		out = append(out, a)
	}
	s.Aliases = out
	return removed
}

func AddLink(s *State, l Link) {
	for i, existing := range s.Links {
		if existing.Name == l.Name {
			s.Links[i] = l
			return
		}
	}
	s.Links = append(s.Links, l)
}

func RemoveLink(s *State, name string) bool {
	out := s.Links[:0]
	removed := false
	for _, l := range s.Links {
		if l.Name == name {
			removed = true
			continue
		}
		out = append(out, l)
	}
	s.Links = out
	return removed
}

// --- caddy fragment rendering -------------------------------------------

const fragmentTmpl = `{{.SiteAddress}} {
	bind 127.0.0.1
{{- if .Secure}}
	tls {
		issuer internal {
			lifetime 396d
		}
	}
{{- else}}
	# secure=false: HTTP only
{{- end}}
{{- if eq (printf "%s" .Kind) "proxy"}}
	reverse_proxy {{.TargetCaddy}} {
		header_up Host {host}
		header_up X-Forwarded-Host {host}
		header_up X-Forwarded-Proto {scheme}
	}
{{- else}}
{{- if not .UsesValetDriver}}
	root * {{.DocrootCaddy}}
	encode zstd gzip
{{- end}}
{{- if eq (printf "%s" .Kind) "php"}}
{{- if .PHP}}
{{- if .UsesValetDriver}}
	root * {{.RouterRootCaddy}}
	php_fastcgi {{.SockPathCaddy}} {
		root {{.RouterRootCaddy}}
		env ROUTA_SITE_PATH {{.PathCaddy}}
		env ROUTA_SITE_NAME {{.NameCaddy}}
		env ROUTA_DOCROOT {{.DocrootCaddy}}
		env ROUTA_VALET_DRIVER_DIRS {{.DriverDirsCaddy}}
		env PHP_VALUE {{.PHPValueCaddy}}
		try_files /{{.RouterFile}}
	}
{{- else}}
	php_fastcgi {{.SockPathCaddy}} {
		env ROUTA_SITE_PATH {{.PathCaddy}}
		env ROUTA_SITE_NAME {{.NameCaddy}}
		env ROUTA_DOCROOT {{.DocrootCaddy}}
		env PHP_VALUE {{.PHPValueCaddy}}
	}
{{- end}}
{{- else}}
	respond "routa: {{.Name}} is a PHP site but no PHP version is installed. Run 'routa php install <ver>'." 503
{{- end}}
{{- else}}
	try_files {path} {path}/ /index.html
{{- end}}
{{- if not .UsesValetDriver}}
	file_server
{{- end}}
{{- end}}
	log {
		output file {{.LogFileCaddy}} {
			roll_size 10MiB
			roll_keep 5
			roll_keep_for 720h
		}
	}
}
`

type fragData struct {
	Resolved
	SiteAddress     string
	TargetCaddy     string
	DocrootCaddy    string
	SockPathCaddy   string
	LogFileCaddy    string
	PathCaddy       string
	NameCaddy       string
	RouterRootCaddy string
	DriverDirsCaddy string
	PHPValueCaddy   string
	RouterFile      string
	UsesValetDriver bool
}

func WriteFragments(sites []Resolved) error {
	for _, s := range sites {
		if err := ValidateName(s.Name); err != nil {
			return err
		}
		if s.Kind == KindProxy {
			if err := ValidateProxyTarget(s.Target); err != nil {
				return err
			}
		}
	}
	if err := os.MkdirAll(paths.SitesDir(), 0o755); err != nil {
		return err
	}
	if usesPHP(sites) {
		if err := writeServerEnvPrepender(); err != nil {
			return err
		}
	}
	if usesValetDriver(sites) {
		if err := writeValetRouter(); err != nil {
			return err
		}
	}
	// Wipe stale fragments.
	old, _ := filepath.Glob(filepath.Join(paths.SitesDir(), "*.caddy"))
	keep := map[string]bool{}
	for _, s := range sites {
		keep[fragName(s.Name)] = true
	}
	for _, f := range old {
		if !keep[filepath.Base(f)] {
			_ = os.Remove(f)
		}
	}

	t := template.Must(template.New("frag").Parse(fragmentTmpl))
	for _, s := range sites {
		data := fragData{
			Resolved:        s,
			SiteAddress:     siteAddress(s),
			TargetCaddy:     caddyQuote(s.Target),
			DocrootCaddy:    caddyQuote(s.Docroot),
			SockPathCaddy:   caddyQuote("unix/" + FPMSocketPath(s)),
			LogFileCaddy:    caddyQuote(filepath.Join(paths.LogDir(), s.Name+".log")),
			PathCaddy:       caddyQuote(s.Path),
			NameCaddy:       caddyQuote(s.Name),
			RouterRootCaddy: caddyQuote(paths.DataDir()),
			DriverDirsCaddy: caddyQuote(strings.Join(valetDriverDirs(), string(os.PathListSeparator))),
			PHPValueCaddy:   caddyQuote("auto_prepend_file=" + serverEnvPrependerPath()),
			RouterFile:      valetRouterFileName,
			UsesValetDriver: s.Driver == "valet",
		}
		f, err := os.Create(filepath.Join(paths.SitesDir(), fragName(s.Name)))
		if err != nil {
			return err
		}
		if err := t.Execute(f, data); err != nil {
			f.Close()
			return err
		}
		f.Close()
	}
	return nil
}

func usesPHP(sites []Resolved) bool {
	for _, s := range sites {
		if s.Kind == KindPHP && s.PHP != "" {
			return true
		}
	}
	return false
}

func usesValetDriver(sites []Resolved) bool {
	for _, s := range sites {
		if s.Driver == "valet" {
			return true
		}
	}
	return false
}

func fragName(siteName string) string { return siteName + ".caddy" }

func siteAddress(s Resolved) string {
	if s.Secure {
		return s.Name + ".test, *." + s.Name + ".test"
	}
	return "http://" + s.Name + ".test, http://*." + s.Name + ".test"
}

func FPMSocketPath(s Resolved) string {
	if s.Kind == KindPHP {
		path := filepath.Join(paths.RunDir(), fmt.Sprintf("php-fpm-%s-%s.sock", s.PHP, s.Name))
		if len(path) > paths.MaxSocketPath() {
			// A long site name, such as a workspace's, would pass the
			// system's limit; a short hash of it names the socket instead.
			sum := sha256.Sum256([]byte(s.Name))
			path = filepath.Join(paths.RunDir(), fmt.Sprintf("php-fpm-%s-%x.sock", s.PHP, sum[:6]))
		}
		return path
	}
	return filepath.Join(paths.RunDir(), fmt.Sprintf("php-fpm-%s.sock", s.PHP))
}

func caddyQuote(s string) string {
	return strconv.Quote(s)
}

// ReloadCaddy asks Caddy to pick up regenerated fragments. Reloading the
// unit runs `caddy reload --config <path>`.
func ReloadCaddy() error {
	return supervisor.Reload("routa-caddy.service")
}
