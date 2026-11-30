package services

import (
	"strconv"
	"testing"

	"github.com/scottzirkel/routa/internal/recipe"
)

// The Go constants other code uses must say what the recipes say.
func TestConstantsMatchRecipes(t *testing.T) {
	port := func(name, label string) string {
		return strconv.Itoa(recipe.MustBuiltin(name).Ports[label].Default)
	}
	for _, c := range []struct{ name, got, want string }{
		{"redis unit", RedisUnitName, redisRecipe().Unit(recipe.Instance{})},
		{"redis port", RedisDefaultPort, port("redis", "main")},
		{"redis databases", strconv.Itoa(RedisDatabases), redisRecipe().Vars["databases"]},
		{"redis program", RedisBinaryName, redisRecipe().Program.Name},
		{"mailpit unit", MailpitUnitName, mailpitRecipe().Unit(recipe.Instance{})},
		{"mailpit web", MailpitWebPort, port("mailpit", "web")},
		{"mailpit smtp", MailpitSMTPPort, port("mailpit", "smtp")},
		{"mariadb port", MariaDBDefaultPort, port("mariadb", "main")},
		{"mariadb program", MariaDBBinaryName, mariadbRecipe().Program.Name},
		{"mysql port", MySQLDefaultPort, port("mysql", "main")},
		{"mysql program", MySQLBinaryName, mysqlRecipe().Program.Name},
		{"postgres port", PostgresDefaultPort, port("postgres", "main")},
		{"postgres program", PostgresBinaryName, postgresRecipe().Program.Name},
		{"meilisearch port", MeilisearchDefaultPort, port("meilisearch", "api")},
		{"typesense port", TypesenseDefaultPort, port("typesense", "api")},
		{"minio api", MinIODefaultPort, port("minio", "api")},
		{"minio console", MinIODefaultConsolePort, port("minio", "console")},
	} {
		if c.got != c.want {
			t.Errorf("%s: Go says %q, recipe says %q", c.name, c.got, c.want)
		}
	}
}
