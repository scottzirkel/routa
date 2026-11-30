package forward

import (
	"context"
	"io"
	"net"
	"os"
	"strings"
	"testing"
	"time"
)

// echoServer answers each connection with "echo:" and what it read, once
// the client has finished sending.
func echoServer(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				data, _ := io.ReadAll(c)
				c.Write(append([]byte("echo:"), data...))
			}(c)
		}
	}()
	return l.Addr().String()
}

func startRelay(t *testing.T, target string) string {
	t.Helper()
	routes := []Route{{Listen: "127.0.0.1:0", Target: target}}
	listeners, err := Listen(routes)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, listeners, routes) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("Serve: %v", err)
		}
	})
	return listeners[0].Addr().String()
}

func TestRelayPassesBytesBothWaysAndHalfCloses(t *testing.T) {
	relay := startRelay(t, echoServer(t))

	c, err := net.Dial("tcp", relay)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	// The server answers only after it sees the end of the request, so this
	// passes only if the relay hands on the half close.
	c.(*net.TCPConn).CloseWrite()
	got, err := io.ReadAll(c)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "echo:hello" {
		t.Fatalf("got %q, want %q", got, "echo:hello")
	}
}

func TestRelayClosesTheClientWhenTheTargetIsDown(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	down := l.Addr().String()
	l.Close()
	relay := startRelay(t, down)

	c, err := net.Dial("tcp", relay)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.ReadAll(c); err != nil && !strings.Contains(err.Error(), "reset") {
		t.Fatalf("read from a relay with no target: %v", err)
	}
}

func TestListenBindsAllOrNone(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	freeAddr := free.Addr().String()
	free.Close()

	_, err = Listen([]Route{
		{Listen: freeAddr, Target: "127.0.0.1:1"},
		{Listen: taken.Addr().String(), Target: "127.0.0.1:1"},
	})
	if err == nil {
		t.Fatal("Listen succeeded with a port in use")
	}
	// The first port must have been let go.
	again, err := net.Listen("tcp", freeAddr)
	if err != nil {
		t.Fatalf("first port still held after a failed Listen: %v", err)
	}
	again.Close()
}

func TestListenWhenFreeWaitsForThePort(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := taken.Addr().String()
	var logged []string
	logf := func(format string, args ...any) { logged = append(logged, format) }
	time.AfterFunc(100*time.Millisecond, func() { taken.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	listeners, err := ListenWhenFree(ctx, []Route{{Listen: addr, Target: "127.0.0.1:1"}}, 20*time.Millisecond, logf)
	if err != nil {
		t.Fatal(err)
	}
	listeners[0].Close()
	if len(logged) != 1 {
		t.Fatalf("logged %d waits, want 1 (the same reason is logged once)", len(logged))
	}
}

func TestDropPrivilegesIsANoOpWithoutRoot(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root; this would drop the test's own privileges")
	}
	if err := DropPrivileges(); err != nil {
		t.Fatal(err)
	}
}
