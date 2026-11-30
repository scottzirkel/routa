package ca

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTrustCommandErrorIncludesActionCertAndHint(t *testing.T) {
	err := trustCommandError("store", "/tmp/root.crt", errors.New("exit status 1"))
	if err == nil {
		t.Fatal("expected error")
	}

	for _, want := range []string{
		"trust anchor --store failed",
		"/tmp/root.crt",
		"p11-kit",
		"system trust store",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error missing %q: %v", want, err)
		}
	}
}

func TestMacRootPathUsesApplicationSupport(t *testing.T) {
	got := macRootPath("/Users/me")
	want := "/Users/me/Library/Application Support/Caddy/pki/authorities/local/root.crt"
	if got != want {
		t.Fatalf("macRootPath() = %q, want %q", got, want)
	}
}

func TestMacTrustArgsTrustRootInSystemKeychain(t *testing.T) {
	got := strings.Join(macTrustArgs("/tmp/root.crt"), " ")
	want := "security add-trusted-cert -d -r trustRoot -k /Library/Keychains/System.keychain /tmp/root.crt"
	if got != want {
		t.Fatalf("macTrustArgs() = %q, want %q", got, want)
	}
}

func TestCertSHA1MatchesDERFingerprint(t *testing.T) {
	der := []byte("not really DER, but sha1 only hashes bytes")
	path := filepath.Join(t.TempDir(), "root.crt")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := certSHA1(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha1.Sum(der)
	if want := strings.ToUpper(hex.EncodeToString(sum[:])); got != want {
		t.Fatalf("certSHA1() = %q, want %q", got, want)
	}
}

func TestCertSHA1RejectsNonPEM(t *testing.T) {
	path := filepath.Join(t.TempDir(), "root.crt")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := certSHA1(path); err == nil {
		t.Fatal("expected an error for a file that is not PEM")
	}
}
