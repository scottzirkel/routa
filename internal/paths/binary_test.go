package paths

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStableBinaryUsesHomebrewsLink(t *testing.T) {
	prefix := t.TempDir()
	cellar := filepath.Join(prefix, "Cellar", "routa", "1.17.0", "bin", "routa")
	link := filepath.Join(prefix, "bin", "routa")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := StableBinary(cellar); got != cellar {
		t.Fatalf("without a link: %s", got)
	}
	if err := os.WriteFile(link, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := StableBinary(cellar); got != link {
		t.Fatalf("got %s, want %s", got, link)
	}
	if got := StableBinary("/usr/bin/routa"); got != "/usr/bin/routa" {
		t.Fatalf("plain path changed: %s", got)
	}
}
