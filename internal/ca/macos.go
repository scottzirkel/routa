package ca

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// macSystemKeychain is where macOS keeps roots every user trusts. Safari and
// Chrome read it.
const macSystemKeychain = "/Library/Keychains/System.keychain"

// macRootPath is Caddy's root certificate on macOS. Caddy keeps its data in
// ~/Library/Application Support/Caddy there, not ~/.local/share/caddy.
func macRootPath(home string) string {
	return filepath.Join(home, "Library", "Application Support", "Caddy", "pki", "authorities", "local", "root.crt")
}

func installMac(src string) error {
	if err := preAuth("trust the local root CA in the System keychain"); err != nil {
		return err
	}
	if err := runSudo(macTrustArgs(src)...); err != nil {
		return macTrustError("add-trusted-cert", src, err)
	}
	return nil
}

func uninstallMac(src string) error {
	if err := preAuth("remove the local root CA from the System keychain"); err != nil {
		return err
	}
	if err := runSudo("security", "remove-trusted-cert", "-d", src); err != nil {
		return macTrustError("remove-trusted-cert", src, err)
	}
	hash, err := certSHA1(src)
	if err != nil {
		return err
	}
	if err := runSudo("security", "delete-certificate", "-Z", hash, macSystemKeychain); err != nil {
		return macTrustError("delete-certificate", src, err)
	}
	return nil
}

// macTrustArgs adds the root to the System keychain and marks it trusted
// for every user (-d), as a root (-r trustRoot).
func macTrustArgs(src string) []string {
	return []string{"security", "add-trusted-cert", "-d", "-r", "trustRoot", "-k", macSystemKeychain, src}
}

// certSHA1 is the certificate's SHA-1 fingerprint, which `security
// delete-certificate -Z` uses to find it.
func certSHA1(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		return "", fmt.Errorf("%s is not a PEM certificate", path)
	}
	sum := sha1.Sum(block.Bytes)
	return strings.ToUpper(hex.EncodeToString(sum[:])), nil
}

func macTrustError(action, cert string, err error) error {
	return fmt.Errorf("security %s failed for %s: %w. If macOS asked for permission, allow it; otherwise open Keychain Access and check the System keychain", action, cert, err)
}
