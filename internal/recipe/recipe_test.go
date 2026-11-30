package recipe

import (
	"strings"
	"testing"
)

func TestEveryBuiltinRecipeLoads(t *testing.T) {
	names := BuiltinNames()
	want := []string{"mailpit", "mariadb", "meilisearch", "minio", "mysql", "postgres", "redis", "typesense"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("builtins = %v, want %v", names, want)
	}
	for _, name := range names {
		if _, err := Builtin(name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := Builtin("nope"); err == nil {
		t.Fatal("loaded a recipe that does not exist")
	}
}

const minimal = `
name = "demo"
title = "Demo"
group = "search"
instances = "version"

[ports.api]
default = 7000
flag = "--port"

[program]
name = "demo-server"
candidates = ["demo-{version}", "/opt/demo/{version}/demo"]

[run]
args = ["--port", "{port.api}", "--data", "{data_dir}"]
`

func TestParseRefusesMistakes(t *testing.T) {
	if _, err := Parse([]byte(minimal)); err != nil {
		t.Fatalf("minimal recipe: %v", err)
	}
	for name, bad := range map[string]string{
		"unknown key":         minimal + "\n[run2]\nargs = []\n",
		"unknown placeholder": strings.Replace(minimal, "{data_dir}", "{datadir}", 1),
		"bad instances":       strings.Replace(minimal, `"version"`, `"many"`, 1),
		"bad port":            strings.Replace(minimal, "7000", "70000", 1),
		"bad name":            strings.Replace(minimal, `"demo"`, `"Demo!"`, 1),
		"flag and config key": strings.Replace(minimal, `flag = "--port"`, "flag = \"--port\"\nconfig_key = \"port\"", 1),
		"bad mode":            minimal + "\n[[files]]\nid = \"conf\"\npath = \"{config_dir}/x\"\nmode = \"rw\"\n",
		"duplicate file":      minimal + "\n[[files]]\nid = \"conf\"\npath = \"/a\"\n[[files]]\nid = \"conf\"\npath = \"/b\"\n",
	} {
		if _, err := Parse([]byte(bad)); err == nil {
			t.Errorf("%s: parsed", name)
		}
	}
}

func TestInstanceNamesAndPaths(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", "/d")
	t.Setenv("XDG_CONFIG_HOME", "/c")
	t.Setenv("XDG_STATE_HOME", "/s")

	mysql := MustBuiltin("mysql")
	shop := Instance{Version: "8.0", Name: "shop"}
	for got, want := range map[string]string{
		mysql.Unit(shop):                     "routa-mysql@8.0_shop.service",
		mysql.Unit(Instance{Version: "8.0"}): "routa-mysql@8.0.service",
		mysql.DataDir(shop):                  "/d/routa/services/mysql/8.0/instances/shop",
		mysql.ConfigDir(shop):                "/c/routa/services/mysql/8.0/instances/shop",
		mysql.LogFile(shop):                  "/s/routa/log/mysql-8.0_shop.log",
		mysql.Socket(shop):                   "/s/routa/run/mysql-8.0_shop.sock",
		mysql.Description(shop):              "routa MySQL 8.0",
		mysql.Port(shop, "main"):             "3306",
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}

	redis := MustBuiltin("redis")
	if got := redis.Unit(Instance{}); got != "routa-redis.service" {
		t.Errorf("redis unit = %s", got)
	}
	if got := redis.PIDFile(Instance{}); got != "/s/routa/run/redis.pid" {
		t.Errorf("redis pid = %s", got)
	}
	if got, err := redis.FilePath("config", Instance{}); err != nil || got != "/c/routa/services/redis/redis.conf" {
		t.Errorf("redis config = %s, %v", got, err)
	}
}

func TestExpandKeepsDoubledBraces(t *testing.T) {
	r, err := Parse([]byte(minimal))
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.Expand(`{{"port": {port.api}}}`, Instance{Version: "1", Ports: map[string]string{"api": "7001"}})
	if err != nil || got != `{"port": 7001}` {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := r.Expand("{nope}", Instance{}); err == nil {
		t.Fatal("expanded an unknown placeholder")
	}
}

func TestCandidatesTryVersionThenMajorThenName(t *testing.T) {
	r, err := Parse([]byte(minimal))
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(r.Candidates("1.12"), " ")
	want := "demo-1.12 /opt/demo/1.12/demo demo-1 /opt/demo/1/demo demo-server"
	if got != want {
		t.Fatalf("candidates = %s\nwant %s", got, want)
	}
}

func TestSpecRunsPreStartHooks(t *testing.T) {
	r := MustBuiltin("postgres")
	inst := Instance{Version: "16", Binary: "/usr/bin/postgres"}
	if _, err := r.Spec(inst, nil); err == nil {
		t.Fatal("built a spec without the db-repair hook")
	}
	spec, err := r.Spec(inst, func(hook string, _ *Recipe, got Instance) ([][]string, error) {
		if hook != "db-repair" || got.Version != "16" {
			t.Fatalf("hook %s for %#v", hook, got)
		}
		return [][]string{{"/usr/bin/routa", "db", "repair", "postgres", "16"}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.PreStart) != 1 || spec.StartLimit == nil || spec.LogFile == "" || spec.StopTimeoutSec != 30 {
		t.Fatalf("spec = %#v", spec)
	}
	if _, err := r.Spec(Instance{Version: "16"}, nil); err == nil {
		t.Fatal("built a spec with no binary")
	}
}

func TestInstanceFromUnitReadsUnitNamesBack(t *testing.T) {
	mysql := MustBuiltin("mysql")
	for unit, want := range map[string]Instance{
		"routa-mysql@8.0.service":      {Version: "8.0"},
		"routa-mysql@8.0_shop.service": {Version: "8.0", Name: "shop"},
	} {
		got, ok := mysql.InstanceFromUnit(unit)
		if !ok || got.Version != want.Version || got.Name != want.Name {
			t.Errorf("%s = %#v, %v", unit, got, ok)
		}
		if back := mysql.Unit(got); back != unit {
			t.Errorf("%s round-trips to %s", unit, back)
		}
	}
	for _, unit := range []string{"routa-mariadb@8.0.service", "routa-mysql@.service", "routa-mysql@8.0.timer", "routa-mysql.service"} {
		if _, ok := mysql.InstanceFromUnit(unit); ok {
			t.Errorf("read %s as a MySQL unit", unit)
		}
	}

	// A plain version keeps its underscores.
	meili := MustBuiltin("meilisearch")
	if got, ok := meili.InstanceFromUnit("routa-meilisearch@1.12_rc.service"); !ok || got.Version != "1.12_rc" || got.Name != "" {
		t.Errorf("meilisearch = %#v, %v", got, ok)
	}

	redis := MustBuiltin("redis")
	if _, ok := redis.InstanceFromUnit("routa-redis.service"); !ok {
		t.Error("did not read routa-redis.service")
	}
	if _, ok := redis.InstanceFromUnit("routa-redis@7.service"); ok {
		t.Error("read a versioned unit for single-copy Redis")
	}
}

func TestPortsKeepTheirOrderAndNames(t *testing.T) {
	mailpit := MustBuiltin("mailpit")
	if got := strings.Join(mailpit.PortLabels(), " "); got != "web smtp" {
		t.Fatalf("mailpit ports = %s", got)
	}
	minio := MustBuiltin("minio")
	if got := strings.Join(minio.PortLabels(), " "); got != "api console" {
		t.Fatalf("minio ports = %s", got)
	}
	for got, want := range map[string]string{
		mailpit.PortName("web"):                  "Mailpit web",
		mailpit.PortName("smtp"):                 "Mailpit SMTP",
		minio.PortName("api"):                    "MinIO",
		minio.PortName("console"):                "MinIO console",
		MustBuiltin("postgres").PortName("main"): "Postgres",
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}

	if _, err := Parse([]byte(strings.Replace(minimal, `flag = "--port"`, `config_key = "port"`, 1))); err == nil {
		t.Error("parsed a config_key with no file")
	}
	withFile := strings.Replace(minimal, `flag = "--port"`, "config_key = \"port\"\nfile = \"conf\"", 1)
	if _, err := Parse([]byte(withFile)); err == nil {
		t.Error("parsed a port that reads a file the recipe does not write")
	}
	if _, err := Parse([]byte(withFile + "\n[[files]]\nid = \"conf\"\npath = \"{config_dir}/demo.conf\"\n")); err != nil {
		t.Errorf("config port with its file: %v", err)
	}
}
