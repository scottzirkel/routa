package cutover

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMacResolverIsRouta(t *testing.T) {
	for _, tt := range []struct {
		content string
		want    bool
	}{
		{"nameserver 127.0.0.1\nport 1053\n", true},
		{"# routa\nport 1053\nnameserver 127.0.0.1", true},
		{"nameserver 127.0.0.1\n", false},
		{"nameserver 127.0.0.1\nport 53\n", false},
		{"", false},
	} {
		if got := macResolverIsRouta(tt.content); got != tt.want {
			t.Fatalf("macResolverIsRouta(%q) = %v, want %v", tt.content, got, tt.want)
		}
	}
}

// runMacBlock runs a macOS root block against dir instead of /etc/resolver,
// with the cache-flush commands stubbed out.
func runMacBlock(t *testing.T, block, dir string) {
	t.Helper()
	bin := t.TempDir()
	for _, name := range []string{"dscacheutil", "killall"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	script := strings.ReplaceAll(block, "/etc/resolver", dir)
	cmd := exec.Command("sh", "-c", script)
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("block failed: %v\n%s", err, out)
	}
}

func readOr(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "<absent>"
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestMacBlocksSetAsideAndRestoreAnotherToolsResolver(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "resolver")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	valet := "nameserver 127.0.0.1\n"
	if err := os.WriteFile(filepath.Join(dir, "test"), []byte(valet), 0o644); err != nil {
		t.Fatal(err)
	}

	runMacBlock(t, macSudoBlock, dir)
	if got := readOr(t, filepath.Join(dir, "test")); !macResolverIsRouta(got) {
		t.Fatalf("after cutover, resolver = %q, want routa's", got)
	}
	if got := readOr(t, filepath.Join(dir, "test.routa-backup")); got != valet {
		t.Fatalf("backup = %q, want Valet's file", got)
	}

	// Running cutover again must not overwrite the backup with routa's file.
	runMacBlock(t, macSudoBlock, dir)
	if got := readOr(t, filepath.Join(dir, "test.routa-backup")); got != valet {
		t.Fatalf("backup after second run = %q, want Valet's file", got)
	}

	runMacBlock(t, macSudoRollbackBlock, dir)
	if got := readOr(t, filepath.Join(dir, "test")); got != valet {
		t.Fatalf("after rollback, resolver = %q, want Valet's file", got)
	}
	if got := readOr(t, filepath.Join(dir, "test.routa-backup")); got != "<absent>" {
		t.Fatalf("backup should be gone after rollback, got %q", got)
	}
}

func TestMacBlocksWithoutAnotherTool(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "resolver")

	runMacBlock(t, macSudoBlock, dir)
	if got := readOr(t, filepath.Join(dir, "test")); got != "nameserver 127.0.0.1\nport 1053\n" {
		t.Fatalf("after cutover, resolver = %q", got)
	}

	runMacBlock(t, macSudoRollbackBlock, dir)
	if got := readOr(t, filepath.Join(dir, "test")); got != "<absent>" {
		t.Fatalf("after rollback, resolver = %q, want it removed", got)
	}
}
