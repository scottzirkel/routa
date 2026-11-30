package cutover

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/scottzirkel/routa/internal/paths"
)

func TestAllAppliedRequiresEveryMarker(t *testing.T) {
	tests := []struct {
		name                    string
		resolv, perLink, sysctl bool
		want                    bool
	}{
		{name: "all applied", resolv: true, perLink: true, sysctl: true, want: true},
		{name: "missing resolver", perLink: true, sysctl: true},
		{name: "missing per-link routing", resolv: true, sysctl: true},
		{name: "missing sysctl", resolv: true, perLink: true},
		{name: "none applied"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := allApplied(tt.resolv, tt.perLink, tt.sysctl); got != tt.want {
				t.Fatalf("allApplied() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAnyAppliedDetectsAnyMarker(t *testing.T) {
	tests := []struct {
		name                    string
		resolv, perLink, sysctl bool
		want                    bool
	}{
		{name: "resolver still applied", resolv: true, want: true},
		{name: "per-link still applied", perLink: true, want: true},
		{name: "sysctl still applied", sysctl: true, want: true},
		{name: "all reverted"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := anyApplied(tt.resolv, tt.perLink, tt.sysctl); got != tt.want {
				t.Fatalf("anyApplied() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestHasSitesExplainsHowToAddOne(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	c := hasSites()
	if c.OK || !strings.Contains(c.Detail, "routa link") || !strings.Contains(c.Detail, "routa track") {
		t.Fatalf("with no sites: %+v", c)
	}
	if err := os.MkdirAll(paths.SitesDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.SitesDir(), "shop.caddy"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if c := hasSites(); !c.OK || c.Detail != "1" {
		t.Fatalf("with one site: %+v", c)
	}
}
