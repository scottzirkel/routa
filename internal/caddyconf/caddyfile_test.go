package caddyconf

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestWriteRendersRotatingLogs(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())

	if err := Write(PhaseOne()); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(Path())
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	for _, want := range []string{
		"http_port  8080",
		"https_port 8443",
		"intermediate_lifetime 730d",
		"output file " + strconv.Quote(filepath.Join(os.Getenv("XDG_STATE_HOME"), "routa", "log", "caddy.log")) + " {",
		"roll_size 10MiB",
		"roll_keep 5",
		"roll_keep_for 720h",
		"import " + filepath.Join(os.Getenv("XDG_DATA_HOME"), "routa", "sites") + "/*.caddy",
	} {
		if !strings.Contains(content, want) {
			t.Fatalf("rendered Caddyfile missing %q:\n%s", want, content)
		}
	}
}

func TestForwardedConfigRedirectsToHTTPSWithoutAPort(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	cfg := PhaseOne()
	cfg.Forwarded = true
	if err := Write(cfg); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(Path())
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	for _, want := range []string{
		forwardedMarker + "\n{\n",
		"https_port 8443\n\tauto_https disable_redirects\n",
		"http:// {\n\tbind 127.0.0.1\n\tredir https://{host}{uri} permanent\n}\n",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("Caddyfile missing %q:\n%s", want, got)
		}
	}
	if !IsPhaseTwo(data) {
		t.Fatal("a forwarded Caddyfile should count as the cutover config")
	}
	// routa v1.17.0 wrote the marker with " by pf"; that config still counts.
	old := strings.Replace(got, forwardedMarker, forwardedMarker+" by pf", 1)
	if !IsPhaseTwo([]byte(old)) {
		t.Fatal("a v1.17.0 forwarded Caddyfile should count as the cutover config")
	}
}

func TestIsPhaseTwo(t *testing.T) {
	for _, tt := range []struct {
		cfg  RootConfig
		want bool
	}{
		{PhaseOne(), false},
		{RootConfig{HTTPPort: 80, HTTPSPort: 443, AdminPort: 2019, IntermediateLifetime: "730d"}, true},
	} {
		t.Setenv("XDG_DATA_HOME", t.TempDir())
		t.Setenv("XDG_STATE_HOME", t.TempDir())
		if err := Write(tt.cfg); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(Path())
		if err != nil {
			t.Fatal(err)
		}
		if got := IsPhaseTwo(data); got != tt.want {
			t.Fatalf("IsPhaseTwo(%+v) = %v, want %v", tt.cfg, got, tt.want)
		}
	}
}
