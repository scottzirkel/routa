package cutover

import (
	"os"

	"github.com/scottzirkel/routa/internal/caddyconf"
	"github.com/scottzirkel/routa/internal/macsys"
)

// On macOS there is no separate cutover: routa install makes the root
// changes (see package macsys) and writes the Caddyfile for them. Detect
// still reports how far that got, for routa doctor.
func detectMac() Phase {
	resolver := macsys.ResolverOwner() == "routa"
	relay := macsys.ForwardInstalled()
	switch {
	case !resolver && !relay:
		return PhaseOne
	case resolver && relay && routaCaddyfileIsForwarded():
		return PhaseTwo
	}
	return PhasePartial
}

// routaCaddyfileIsForwarded reports whether routa's Caddyfile expects ports
// 80 and 443 to be forwarded to it.
func routaCaddyfileIsForwarded() bool {
	data, err := os.ReadFile(caddyconf.Path())
	return err == nil && caddyconf.IsPhaseTwo(data)
}
