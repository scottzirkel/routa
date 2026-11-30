// Package unitgolden holds golden copies of every service definition routa
// writes, so moving how they are produced cannot change what they say.
// Run `go test ./internal/unitgolden -update` to rewrite the copies on purpose.
package unitgolden

import (
	"flag"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/scottzirkel/routa/internal/php"
	"github.com/scottzirkel/routa/internal/services"
	"github.com/scottzirkel/routa/internal/stack"
	"github.com/scottzirkel/routa/internal/supervisor"
	"github.com/scottzirkel/routa/internal/workspace"
)

var update = flag.Bool("update", false, "rewrite golden files")

const (
	fakeRoot  = "/ROOT"
	fakeRouta = "/usr/bin/routa"
)

func TestGoldenUnits(t *testing.T) {
	if runtime.GOOS != "linux" {
		// Programs such as Caddy live in different places on other systems.
		// Linux CI checks these copies, plists included.
		t.Skip("golden copies are rendered with Linux program paths")
	}
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))

	got := map[string]string{}
	add := func(name string, content string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got[name] = content
	}

	for _, spec := range stack.Specs(1053, fakeRouta) {
		c, err := supervisor.RenderSystemd(spec)
		add(spec.Name, c, err)
	}

	c, err := supervisor.RenderSystemd(php.FPMSpec())
	add(php.FPMUnitTemplate, c, err)

	const bin = "/usr/bin/server"

	c, err = services.RenderRedisUnit(bin)
	add("redis.service", c, err)
	c, err = services.RenderRedisConfigWithPort("6380")
	add("redis.conf", c, err)

	c, err = services.RenderMailpitUnitWithPorts(bin, "8026", "1026")
	add("mailpit.service", c, err)

	for _, db := range []struct {
		name    string
		version string
		unit    func(version, instance, binary string) (string, error)
		config  func(version, instance, port string) (string, error)
	}{
		{"mariadb", "11.4", services.RenderMariaDBUnitForInstance, services.RenderMariaDBConfigForInstanceWithPort},
		{"mysql", "8.4", services.RenderMySQLUnitForInstance, services.RenderMySQLConfigForInstanceWithPort},
		{"postgres", "16", services.RenderPostgresUnitForInstance, services.RenderPostgresConfigForInstanceWithPort},
	} {
		c, err = db.unit(db.version, "", bin)
		add(db.name+".service", c, err)
		c, err = db.unit(db.version, "shop", bin)
		add(db.name+"-instance.service", c, err)
		c, err = db.config(db.version, "", "3307")
		add(db.name+".conf", c, err)
		c, err = db.config(db.version, "shop", "3308")
		add(db.name+"-instance.conf", c, err)
	}

	c, err = services.RenderMeilisearchUnitWithPort("1.12", bin, "7701")
	add("meilisearch.service", c, err)
	c, err = services.RenderTypesenseUnitWithPort("28", bin, "8109")
	add("typesense.service", c, err)
	c, err = services.RenderMinIOUnitWithPorts("RELEASE.2026-05-01T00-00-00Z", bin, "9002", "9003")
	add("minio.service", c, err)
	c, err = services.RenderMinIOConfig()
	add("minio.env", c, err)

	args := supervisor.SystemdRunArgs(workspace.ActionTransient(
		workspace.ActionUnit("shop-5194", "queue"),
		"routa action queue for shop-5194",
		"/home/u/code/shop-worktrees/5194",
		[]string{"PATH=/usr/bin:/bin", "HOME=/home/u", "PHPRC=/etc/php"},
		"php artisan queue:work",
	))
	got["action.args"] = strings.Join(args, "\n") + "\n"

	// launchd plists, render-only until the macOS port.
	minioVersion := "RELEASE.2026-05-01T00-00-00Z"
	minioEnv, err := services.RenderMinIOConfig()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(services.MinIOConfigPath(minioVersion)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(services.MinIOConfigPath(minioVersion), []byte(minioEnv), 0o600); err != nil {
		t.Fatal(err)
	}
	logDir := filepath.Join(root, "state", "routa", "log")
	must := func(spec supervisor.Spec, err error) supervisor.Spec {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return spec
	}
	plist := func(spec supervisor.Spec, instance string) {
		t.Helper()
		c, err := supervisor.RenderLaunchd(spec, instance, logDir)
		add(supervisor.LaunchdLabel(strings.Replace(spec.Name, "@.service", "@"+instance+".service", 1))+".plist", c, err)
	}
	for _, spec := range stack.Specs(1053, fakeRouta) {
		plist(spec, "")
	}
	plist(php.FPMSpec(), "8.5")
	plist(must(services.RedisUnitSpec(bin)), "")
	plist(must(services.MySQLUnitSpecForInstance("8.4", "shop", bin)), "")
	plist(must(services.MinIOUnitSpecWithPorts(minioVersion, bin, "9002", "9003")), "")

	routaBin := routaBinary(t)
	for name, content := range got {
		content = strings.ReplaceAll(content, root, fakeRoot)
		if routaBin != "" {
			content = strings.ReplaceAll(content, routaBin, fakeRouta)
		}
		got[name] = content
	}

	dir := filepath.Join("testdata", "golden")
	if *update {
		if err := os.RemoveAll(dir); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, content := range got {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read golden files (run with -update to create them): %v", err)
	}
	var want []string
	for _, e := range entries {
		want = append(want, e.Name())
	}
	var have []string
	for name := range got {
		have = append(have, name)
	}
	sort.Strings(want)
	sort.Strings(have)
	if strings.Join(want, ",") != strings.Join(have, ",") {
		t.Fatalf("golden file set changed\nwant: %v\nhave: %v", want, have)
	}
	for _, name := range want {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if got[name] != string(data) {
			t.Errorf("%s changed\n--- want\n%s\n--- got\n%s", name, data, got[name])
		}
	}
}

// routaBinary is the path the database units call for `routa db repair`,
// which in a test is the test binary itself.
func routaBinary(t *testing.T) string {
	t.Helper()
	bin, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(bin); err == nil {
		bin = resolved
	}
	return bin
}
