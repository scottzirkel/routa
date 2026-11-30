package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/scottzirkel/routa/internal/paths"
	"github.com/scottzirkel/routa/internal/recipe"
)

func TestRecipesListByGroupThenName(t *testing.T) {
	var names []string
	for _, r := range Recipes() {
		if groupRank(r.Group) == len(groupOrder) {
			t.Errorf("%s has unknown group %q", r.Name, r.Group)
		}
		names = append(names, r.Name)
	}
	want := "redis mailpit mariadb mysql postgres meilisearch typesense minio"
	if got := strings.Join(names, " "); got != want {
		t.Fatalf("recipes = %s\nwant %s", got, want)
	}
}

func touch(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestServiceUnitsForUninstallFindsDefinedUnits(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	units := paths.SystemdUserDir()
	for _, name := range []string{
		"routa-mysql@8.0.service",
		"routa-mysql@8.0_shop.service",
		"routa-mysql@bad..version.service",
		"routa-typesense@27.1.service",
	} {
		touch(t, filepath.Join(units, name))
	}
	touch(t, filepath.Join(units, "default.target.wants", "routa-minio@2025.service"))

	got := strings.Join(ServiceUnitsForUninstall(), " ")
	want := "routa-redis.service routa-mailpit.service routa-mysql@8.0.service routa-mysql@8.0_shop.service routa-typesense@27.1.service routa-minio@2025.service"
	if got != want {
		t.Fatalf("units = %s\nwant %s", got, want)
	}
	if got := DefinedUnits(redisRecipe()); len(got) != 0 {
		t.Fatalf("redis has no unit, got %v", got)
	}
}

func TestInstalledInstancesReadFoldersAndUnits(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())

	pg := postgresRecipe()
	// The main copy of 16 has data; 15 has only a named copy's config.
	touch(t, filepath.Join(pg.DataDir(recipe.Instance{Version: "16"}), "PG_VERSION"))
	touch(t, filepath.Join(pg.ConfigDir(recipe.Instance{Version: "15", Name: "shop"}), "postgresql.conf"))
	touch(t, filepath.Join(paths.SystemdUserDir(), pg.Unit(recipe.Instance{Version: "17", Name: "api"})))

	got, err := InstalledInstances(pg)
	if err != nil {
		t.Fatal(err)
	}
	var tokens []string
	for _, inst := range got {
		tokens = append(tokens, pg.Token(inst))
	}
	if want := "15_shop 16 17_api"; strings.Join(tokens, " ") != want {
		t.Fatalf("postgres instances = %v, want %s", tokens, want)
	}

	// Typesense writes no config, so only its data folders count.
	ts := typesenseRecipe()
	if err := os.MkdirAll(ts.DataDir(recipe.Instance{Version: "27.1"}), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(ts.ConfigDir(recipe.Instance{Version: "26.0"}), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err = InstalledInstances(ts)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Version != "27.1" {
		t.Fatalf("typesense instances = %#v", got)
	}
}
