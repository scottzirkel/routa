// Package stack describes the programs every routa install runs: the DNS
// responder for *.test and Caddy.
package stack

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"

	"github.com/scottzirkel/routa/internal/caddyconf"
	"github.com/scottzirkel/routa/internal/paths"
	"github.com/scottzirkel/routa/internal/supervisor"
)

const (
	DNSUnit   = "routa-dns.service"
	CaddyUnit = "routa-caddy.service"
)

// caddyBin is where Caddy is installed: the system package on Linux, or
// wherever Homebrew put it on macOS.
func caddyBin() string {
	if runtime.GOOS != "darwin" {
		return "/usr/bin/caddy"
	}
	if bin, err := exec.LookPath("caddy"); err == nil {
		return paths.StableBinary(bin)
	}
	return "/opt/homebrew/bin/caddy"
}

// Specs are the DNS responder on dnsPort and Caddy, with routaBin as the
// routa binary that serves DNS.
func Specs(dnsPort int, routaBin string) []supervisor.Spec {
	caddyfile := caddyconf.Path()
	caddyBin := caddyBin()
	return []supervisor.Spec{
		{
			Name:        DNSUnit,
			Description: "routa DNS responder for *.test",
			Exec:        []string{routaBin, "serve-dns", "--addr", "127.0.0.1:" + strconv.Itoa(dnsPort)},
		},
		{
			Name:           CaddyUnit,
			Description:    "routa Caddy reverse proxy",
			After:          []string{DNSUnit},
			Type:           supervisor.TypeNotify,
			Exec:           []string{caddyBin, "run", "--config", caddyfile, "--adapter", "caddyfile"},
			ReloadExec:     []string{caddyBin, "reload", "--config", caddyfile, "--adapter", "caddyfile", "--force"},
			StopTimeoutSec: 5,
			FileLimit:      1048576,
		},
	}
}

// Write saves the DNS and Caddy definitions for the running routa binary.
func Write(dnsPort int) error {
	bin, err := os.Executable()
	if err != nil {
		return err
	}
	if resolved, err := filepath.EvalSymlinks(bin); err == nil {
		bin = paths.StableBinary(resolved)
	}
	if err := supervisor.Write(Specs(dnsPort, bin)...); err != nil {
		return err
	}
	return supervisor.DaemonReload()
}
