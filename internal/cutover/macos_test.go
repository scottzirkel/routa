package cutover

import (
	"encoding/xml"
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

// runMacBlock runs a macOS root block with its system folders moved under
// dir (resolver/, pf.anchors/, LaunchDaemons/) and its system commands
// stubbed out.
func runMacBlock(t *testing.T, block, dir string) {
	t.Helper()
	bin := t.TempDir()
	for _, name := range []string{"dscacheutil", "killall", "chown", "launchctl", "pfctl"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, sub := range []string{"pf.anchors", "LaunchDaemons"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	script := strings.NewReplacer(
		"/etc/resolver", filepath.Join(dir, "resolver"),
		"/etc/pf.anchors", filepath.Join(dir, "pf.anchors"),
		"/Library/LaunchDaemons", filepath.Join(dir, "LaunchDaemons"),
	).Replace(block)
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
	root := t.TempDir()
	dir := filepath.Join(root, "resolver")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	valet := "nameserver 127.0.0.1\n"
	if err := os.WriteFile(filepath.Join(dir, "test"), []byte(valet), 0o644); err != nil {
		t.Fatal(err)
	}

	runMacBlock(t, macSudoBlock, root)
	if got := readOr(t, filepath.Join(dir, "test")); !macResolverIsRouta(got) {
		t.Fatalf("after cutover, resolver = %q, want routa's", got)
	}
	if got := readOr(t, filepath.Join(dir, "test.routa-backup")); got != valet {
		t.Fatalf("backup = %q, want Valet's file", got)
	}

	// Running cutover again must not overwrite the backup with routa's file.
	runMacBlock(t, macSudoBlock, root)
	if got := readOr(t, filepath.Join(dir, "test.routa-backup")); got != valet {
		t.Fatalf("backup after second run = %q, want Valet's file", got)
	}

	runMacBlock(t, macSudoRollbackBlock, root)
	if got := readOr(t, filepath.Join(dir, "test")); got != valet {
		t.Fatalf("after rollback, resolver = %q, want Valet's file", got)
	}
	if got := readOr(t, filepath.Join(dir, "test.routa-backup")); got != "<absent>" {
		t.Fatalf("backup should be gone after rollback, got %q", got)
	}
}

func TestMacBlocksWithoutAnotherTool(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "resolver")

	runMacBlock(t, macSudoBlock, root)
	if got := readOr(t, filepath.Join(dir, "test")); got != "nameserver 127.0.0.1\nport 1053\n" {
		t.Fatalf("after cutover, resolver = %q", got)
	}

	rules := readOr(t, filepath.Join(root, "pf.anchors", "dev.routa"))
	for _, want := range []string{
		"rdr pass on lo0 inet proto tcp from any to 127.0.0.1 port 80 -> 127.0.0.1 port 8080\n",
		"rdr pass on lo0 inet proto tcp from any to 127.0.0.1 port 443 -> 127.0.0.1 port 8443\n",
	} {
		if !strings.Contains(rules, want) {
			t.Fatalf("pf rules missing %q:\n%s", want, rules)
		}
	}
	plist := readOr(t, filepath.Join(root, "LaunchDaemons", "dev.routa.pf.plist"))
	var doc struct {
		XMLName xml.Name `xml:"plist"`
		Dict    struct {
			Strings []string `xml:"string"`
			Array   struct {
				Strings []string `xml:"string"`
			} `xml:"array"`
		} `xml:"dict"`
	}
	if err := xml.Unmarshal([]byte(plist), &doc); err != nil {
		t.Fatalf("daemon plist is not valid XML: %v\n%s", err, plist)
	}
	if len(doc.Dict.Strings) == 0 || doc.Dict.Strings[0] != "dev.routa.pf" {
		t.Fatalf("daemon label = %v", doc.Dict.Strings)
	}
	args := doc.Dict.Array.Strings
	if len(args) != 3 || !strings.Contains(args[2], "pfctl -a "+macPFAnchor+" -f ") || !strings.HasSuffix(args[2], "/pf.anchors/dev.routa && /sbin/pfctl -E") {
		t.Fatalf("daemon program = %q", args)
	}

	runMacBlock(t, macSudoRollbackBlock, root)
	if got := readOr(t, filepath.Join(dir, "test")); got != "<absent>" {
		t.Fatalf("after rollback, resolver = %q, want it removed", got)
	}
	for _, f := range []string{filepath.Join(root, "pf.anchors", "dev.routa"), filepath.Join(root, "LaunchDaemons", "dev.routa.pf.plist")} {
		if got := readOr(t, f); got != "<absent>" {
			t.Fatalf("%s should be gone after rollback", f)
		}
	}
}
