// Package caddyconf renders the top-level Caddyfile that imports per-site fragments.
package caddyconf

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"text/template"

	"github.com/scottzirkel/routa/internal/paths"
)

const rootTmpl = `{{if .Forwarded}}` + forwardedMarker + `
{{end}}{
	http_port  {{.HTTPPort}}
	https_port {{.HTTPSPort}}
{{- if .Forwarded}}
	auto_https disable_redirects
{{- end}}
	admin      127.0.0.1:{{.AdminPort}}
	on_demand_tls {
		ask http://127.0.0.1:{{.HTTPPort}}` + siteCheckPath + `
	}
	pki {
		ca local {
			intermediate_lifetime {{.IntermediateLifetime}}
		}
	}
	log {
		output file {{.LogFile}} {
			roll_size 10MiB
			roll_keep 5
			roll_keep_for 720h
		}
		level INFO
	}
}

import {{.SitesDir}}/*.caddy

# Caddy asks this before making a certificate for a name with no site of its
# own (below), so it makes them for .test names only.
http://127.0.0.1 {
	bind 127.0.0.1
	@test {
		path ` + siteCheckPath + `
		expression {query.domain}.endsWith('.test')
	}
	respond @test 200
	respond 404
}

# Any other name: say there is no such site and how to add one, rather than
# leave the browser with a broken connection.
https:// {
	bind 127.0.0.1
	tls internal {
		on_demand
	}
	header Content-Type "text/plain; charset=utf-8"
	respond <<TEXT
		routa has no site named {host}.

		To serve a project here, run this in the project's folder:
		  routa link

		To serve every project in a folder (such as ~/code) as <folder>.test:
		  routa track ~/code

		To see the sites routa serves:
		  routa status
		TEXT 404
}
{{- if .Forwarded}}

# Send plain HTTP to HTTPS on the standard port, which routa relays to Caddy.
http:// {
	bind 127.0.0.1
	redir https://{host}{uri} permanent
}
{{- end}}
`

// siteCheckPath is where Caddy asks whether it may make a certificate for a
// name no site claims.
const siteCheckPath = "/routa/site-check"

// forwardedMarker opens a Caddyfile whose standard ports reach Caddy through
// a forward, so routa can tell it is the cutover config. routa v1.17.0 added
// " by pf" to it, which IsPhaseTwo still accepts.
const forwardedMarker = "# routa: ports 80 and 443 are forwarded here"

type RootConfig struct {
	HTTPPort             int
	HTTPSPort            int
	AdminPort            int
	IntermediateLifetime string
	// Forwarded means ports 80 and 443 reach Caddy's own ports through a
	// forward (routa's relay on macOS), so HTTP redirects to HTTPS without a
	// port.
	Forwarded bool
}

// PhaseOne is the alternate-port config.
func PhaseOne() RootConfig {
	return RootConfig{HTTPPort: 8080, HTTPSPort: 8443, AdminPort: 2019, IntermediateLifetime: "730d"}
}

// PhaseTwo is the post-cutover config: standard ports. On macOS a user
// cannot bind ports 80 and 443 on 127.0.0.1, so Caddy keeps the alternate
// ports and routa relays the standard ones to it.
func PhaseTwo() RootConfig {
	if runtime.GOOS == "darwin" {
		cfg := PhaseOne()
		cfg.Forwarded = true
		return cfg
	}
	return RootConfig{HTTPPort: 80, HTTPSPort: 443, AdminPort: 2019, IntermediateLifetime: "730d"}
}

var (
	standardHTTPSPortRE = regexp.MustCompile(`(?m)^\s*https_port\s+443\s*$`)
	forwardedMarkerRE   = regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(forwardedMarker) + `( by pf)?$`)
)

// IsPhaseTwo reports whether Caddyfile content is the post-cutover config.
func IsPhaseTwo(content []byte) bool {
	return standardHTTPSPortRE.Match(content) || forwardedMarkerRE.Match(content)
}

// Path returns the Caddyfile path used by the systemd unit.
func Path() string { return filepath.Join(paths.DataDir(), "Caddyfile") }

func Write(cfg RootConfig) error {
	t, err := template.New("Caddyfile").Parse(rootTmpl)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(paths.DataDir(), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(paths.SitesDir(), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(paths.LogDir(), 0o755); err != nil {
		return err
	}
	f, err := os.Create(Path())
	if err != nil {
		return err
	}
	defer f.Close()
	data := struct {
		RootConfig
		LogFile  string
		SitesDir string
	}{
		RootConfig: cfg,
		LogFile:    quote(filepath.Join(paths.LogDir(), "caddy.log")),
		SitesDir:   paths.SitesDir(),
	}
	if err := t.Execute(f, data); err != nil {
		return fmt.Errorf("render Caddyfile: %w", err)
	}
	return nil
}

func quote(s string) string {
	return fmt.Sprintf("%q", s)
}
