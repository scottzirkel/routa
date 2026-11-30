package cmd

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/scottzirkel/routa/internal/caddyconf"
	"github.com/scottzirkel/routa/internal/forward"
)

// forwardCmd is what routa's macOS launch daemon runs (see package macsys).
var forwardCmd = &cobra.Command{
	Use:    "forward",
	Short:  "Relay 127.0.0.1 ports 80 and 443 to routa's Caddy (run by routa's macOS launch daemon)",
	Hidden: true,
	Args:   cobra.NoArgs,
	RunE:   runForward,
}

func init() {
	rootCmd.AddCommand(forwardCmd)
}

func runForward(_ *cobra.Command, _ []string) error {
	log.SetPrefix("routa forward: ")
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()

	routes := forwardRoutes(ipv6Loopback())
	listeners, err := forward.ListenWhenFree(ctx, routes, 2*time.Second, log.Printf)
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	// Root was needed only to bind the ports.
	if err := forward.DropPrivileges(); err != nil {
		for _, l := range listeners {
			l.Close()
		}
		return err
	}
	var desc []string
	for _, r := range routes {
		desc = append(desc, r.Listen+" → "+r.Target)
	}
	log.Printf("relaying %s", strings.Join(desc, ", "))
	return forward.Serve(ctx, listeners, routes)
}

// forwardRoutes relays the standard ports on loopback to Caddy's own. routa's
// DNS answers both 127.0.0.1 and ::1, so browsers may try either.
func forwardRoutes(ipv6 bool) []forward.Route {
	cfg := caddyconf.PhaseOne()
	http := fmt.Sprintf("127.0.0.1:%d", cfg.HTTPPort)
	https := fmt.Sprintf("127.0.0.1:%d", cfg.HTTPSPort)
	routes := []forward.Route{
		{Listen: "127.0.0.1:80", Target: http},
		{Listen: "127.0.0.1:443", Target: https},
	}
	if ipv6 {
		routes = append(routes,
			forward.Route{Listen: "[::1]:80", Target: http},
			forward.Route{Listen: "[::1]:443", Target: https},
		)
	}
	return routes
}

// ipv6Loopback reports whether ::1 can be bound at all.
func ipv6Loopback() bool {
	l, err := net.Listen("tcp", "[::1]:0")
	if err != nil {
		return false
	}
	l.Close()
	return true
}
