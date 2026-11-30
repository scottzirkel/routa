package cmd

import (
	"errors"
	"strings"
	"testing"
)

func TestMissingInstallDependenciesReportsAbsentCommands(t *testing.T) {
	missing := missingInstallDependencies("linux", func(name string) (string, error) {
		if name == "trust" {
			return "", errors.New("not found")
		}
		return "/usr/bin/" + name, nil
	})

	if len(missing) != 1 || missing[0] != "trust" {
		t.Fatalf("missing dependencies = %#v, want trust", missing)
	}
}

func TestInstallDependencyErrorIncludesPackages(t *testing.T) {
	missing := missingInstallDependencies("linux", func(string) (string, error) {
		return "", errors.New("not found")
	})
	if strings.Join(missing, ", ") != "caddy, trust, systemctl" {
		t.Fatalf("missing dependencies = %#v", missing)
	}

	err := installDependencyError("linux", missing)
	if err == nil {
		t.Fatal("expected error")
	}
	for _, want := range []string{
		"missing required command(s): caddy, trust, systemctl",
		"Arch example: sudo pacman -S caddy p11-kit systemd",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error missing %q: %v", want, err)
		}
	}
}

func TestMacInstallNeedsOnlyCaddyFromHomebrew(t *testing.T) {
	missing := missingInstallDependencies("darwin", func(string) (string, error) {
		return "", errors.New("not found")
	})
	if strings.Join(missing, ", ") != "caddy" {
		t.Fatalf("missing dependencies = %#v, want caddy", missing)
	}
	if err := installDependencyError("darwin", missing); !strings.Contains(err.Error(), "brew install caddy") {
		t.Fatalf("error should name the Homebrew install: %v", err)
	}
}

func TestMacCutoverPointsToInstallAndUninstall(t *testing.T) {
	for _, tt := range []struct {
		rollback, applied bool
		want              string
	}{
		{rollback: true, want: "routa uninstall"},
		{applied: true, want: "Nothing to do"},
		{want: "Run routa install"},
	} {
		var out strings.Builder
		macCutover(&out, tt.rollback, tt.applied)
		if !strings.Contains(out.String(), tt.want) {
			t.Errorf("macCutover(rollback=%v, applied=%v) = %q, want it to say %q", tt.rollback, tt.applied, out.String(), tt.want)
		}
	}
}

func TestForwardRoutesRelayToCaddysOwnPorts(t *testing.T) {
	got := forwardRoutes(true)
	want := map[string]string{
		"127.0.0.1:80":  "127.0.0.1:8080",
		"127.0.0.1:443": "127.0.0.1:8443",
		"[::1]:80":      "127.0.0.1:8080",
		"[::1]:443":     "127.0.0.1:8443",
	}
	if len(got) != len(want) {
		t.Fatalf("routes = %v", got)
	}
	for _, r := range got {
		if want[r.Listen] != r.Target {
			t.Errorf("%s relays to %s, want %s", r.Listen, r.Target, want[r.Listen])
		}
	}
	if len(forwardRoutes(false)) != 2 {
		t.Fatal("without IPv6 loopback, relay only 127.0.0.1")
	}
}
