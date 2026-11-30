package services

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/scottzirkel/routa/internal/recipe"
)

func TestWriteInstanceFilesUsesRecipeModes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())

	r := minIORecipe()
	inst := recipe.Instance{Version: "2025", Binary: "/usr/bin/minio", Ports: map[string]string{"api": "9002"}}
	if err := WriteInstanceFiles(r, inst); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(MinIOConfigPath("2025"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("MinIO env mode = %v, want 0600", info.Mode().Perm())
	}
	if _, err := os.Stat(MinIODataDir("2025")); err != nil {
		t.Fatal(err)
	}

	inst.Ports["console"] = "99999"
	if err := WriteInstanceFiles(r, inst); err == nil || !strings.Contains(err.Error(), "MinIO console port") {
		t.Fatalf("bad console port: %v", err)
	}
	if err := WriteInstanceFiles(r, recipe.Instance{Version: "../x", Binary: "/usr/bin/minio"}); err == nil {
		t.Fatal("wrote files for a bad version")
	}
}

func TestFindBinaryForSingleServiceNamesTheCommand(t *testing.T) {
	missing := func(string) (string, error) { return "", errors.New("not found") }
	_, err := findBinaryWith(redisRecipe(), "", missing, nil)
	if err == nil || !strings.Contains(err.Error(), `missing required command "redis-server"`) {
		t.Fatalf("err = %v", err)
	}
}
