// Package forward relays TCP connections from one local address to another.
//
// macOS lets a user process bind ports below 1024 only on all interfaces,
// and routa keeps Caddy on 127.0.0.1. So on a Mac a small root launch daemon
// runs this relay: it binds 127.0.0.1:80 and :443, gives up root, and passes
// each connection to Caddy on 8080 and 8443.
package forward

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"sync"
	"time"
)

// Route relays connections to Listen on to Target.
type Route struct {
	Listen string
	Target string
}

// Listen binds every route's address, or none: if one fails, the ones
// already bound are closed, so a retry starts clean.
func Listen(routes []Route) ([]net.Listener, error) {
	listeners := make([]net.Listener, 0, len(routes))
	for _, r := range routes {
		l, err := net.Listen("tcp", r.Listen)
		if err != nil {
			for _, open := range listeners {
				open.Close()
			}
			return nil, err
		}
		listeners = append(listeners, l)
	}
	return listeners, nil
}

// ListenWhenFree keeps trying Listen every interval until it succeeds or ctx
// ends. Another program (Docker, Herd, Valet) may hold a port for a while;
// logf hears each new reason it is waiting.
func ListenWhenFree(ctx context.Context, routes []Route, interval time.Duration, logf func(string, ...any)) ([]net.Listener, error) {
	last := ""
	for {
		listeners, err := Listen(routes)
		if err == nil {
			return listeners, nil
		}
		if msg := err.Error(); msg != last {
			logf("waiting for the port to be free: %v", err)
			last = msg
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(interval):
		}
	}
}

// Serve relays connections on each listener to its route's target until ctx
// ends, then closes the listeners. listeners[i] belongs to routes[i].
func Serve(ctx context.Context, listeners []net.Listener, routes []Route) error {
	if len(listeners) != len(routes) {
		return fmt.Errorf("%d listeners for %d routes", len(listeners), len(routes))
	}
	errs := make(chan error, len(listeners))
	var wg sync.WaitGroup
	for i, l := range listeners {
		wg.Add(1)
		go func(l net.Listener, target string) {
			defer wg.Done()
			errs <- accept(l, target)
		}(l, routes[i].Target)
	}
	var err error
	select {
	case <-ctx.Done():
	case err = <-errs:
	}
	for _, l := range listeners {
		l.Close()
	}
	wg.Wait()
	return err
}

func accept(l net.Listener, target string) error {
	for {
		conn, err := l.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			return fmt.Errorf("accept on %s: %w", l.Addr(), err)
		}
		go relay(conn, target)
	}
}

// relay copies bytes both ways between client and target. When one side
// finishes sending, the other is told so (a half close) and may still answer.
func relay(client net.Conn, target string) {
	defer client.Close()
	server, err := net.DialTimeout("tcp", target, 5*time.Second)
	if err != nil {
		log.Printf("connect to %s: %v", target, err)
		return
	}
	defer server.Close()
	done := make(chan struct{}, 2)
	pipe := func(dst, src net.Conn) {
		if _, err := io.Copy(dst, src); err != nil {
			// A reset or broken pipe ends the whole connection.
			client.Close()
			server.Close()
		} else {
			closeWrite(dst)
		}
		done <- struct{}{}
	}
	go pipe(server, client)
	go pipe(client, server)
	<-done
	<-done
}

func closeWrite(c net.Conn) {
	if tc, ok := c.(*net.TCPConn); ok {
		tc.CloseWrite()
		return
	}
	c.Close()
}
