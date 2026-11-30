package paths

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// StableBinary is a path to bin that keeps working after a Homebrew
// upgrade. Homebrew installs each version in its own Cellar folder and
// removes the old one, so a path into the Cellar becomes Homebrew's link in
// its bin folder. Other paths come back unchanged.
func StableBinary(bin string) string {
	prefix, _, ok := strings.Cut(bin, "/Cellar/")
	if !ok {
		return bin
	}
	link := filepath.Join(prefix, "bin", filepath.Base(bin))
	if _, err := os.Stat(link); err != nil {
		return bin
	}
	return link
}

// MaxSocketPath is the longest Unix socket path the system accepts: the
// size of sockaddr_un's path, less its closing NUL.
func MaxSocketPath() int {
	if runtime.GOOS == "darwin" {
		return 103
	}
	return 107
}
