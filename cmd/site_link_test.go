package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/scottzirkel/routa/internal/site"
)

func TestTrackInsteadAsksInATerminal(t *testing.T) {
	projects := []string{"blog", "shop", "api", "docs"}
	for _, tt := range []struct {
		answer string
		want   bool
	}{
		{"\n", true},
		{"y\n", true},
		{"YES\n", true},
		{"n\n", false},
		{"no\n", false},
	} {
		var out strings.Builder
		got := trackInstead(strings.NewReader(tt.answer), &out, "/srv/code", "code", projects, true)
		if got != tt.want {
			t.Errorf("answer %q: track = %v, want %v", tt.answer, got, tt.want)
		}
		text := out.String()
		for _, want := range []string{"holds 4 projects (blog, shop, api, …)", "as code.test", "such as blog.test", "Track /srv/code instead? [Y/n]"} {
			if !strings.Contains(text, want) {
				t.Errorf("message lacks %q:\n%s", want, text)
			}
		}
	}
}

func TestTrackInsteadLinksOutsideATerminal(t *testing.T) {
	var out strings.Builder
	if trackInstead(strings.NewReader("y\n"), &out, "/srv/code", "code", []string{"blog", "shop"}, false) {
		t.Fatal("tracked without asking")
	}
	if !strings.Contains(out.String(), "routa unlink code && routa track /srv/code") {
		t.Fatalf("no way forward given:\n%s", out.String())
	}
}

func TestProjectsInsideAFolderOfProjects(t *testing.T) {
	code := t.TempDir()
	for _, p := range []string{"blog/.git", "shop/public", "notes", ".hidden/.git"} {
		if err := os.MkdirAll(filepath.Join(code, p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(code, "api-composer.json"), nil, 0o644)
	if got := site.ProjectsInside(code); strings.Join(got, ",") != "blog,shop" {
		t.Fatalf("ProjectsInside = %v, want [blog shop]", got)
	}
	// A project with projects inside it is still a project.
	os.WriteFile(filepath.Join(code, "composer.json"), []byte("{}"), 0o644)
	if got := site.ProjectsInside(code); got != nil {
		t.Fatalf("ProjectsInside of a project = %v, want none", got)
	}
}
