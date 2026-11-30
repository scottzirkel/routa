package forward

import (
	"fmt"
	"os"
	"os/user"
	"runtime"
	"strconv"
	"syscall"
)

// DropPrivileges switches a root process to the unprivileged "nobody" user.
// The relay needs root only to bind its ports; it keeps them after this.
// It does nothing when the process is not root.
func DropPrivileges() error {
	if os.Geteuid() != 0 {
		return nil
	}
	uid, gid, err := nobody()
	if err != nil {
		return err
	}
	if err := syscall.Setgroups([]int{}); err != nil {
		return fmt.Errorf("clear groups: %w", err)
	}
	if err := syscall.Setgid(gid); err != nil {
		return fmt.Errorf("switch to group %d: %w", gid, err)
	}
	if err := syscall.Setuid(uid); err != nil {
		return fmt.Errorf("switch to user %d: %w", uid, err)
	}
	if os.Geteuid() == 0 {
		return fmt.Errorf("still root after switching to user %d", uid)
	}
	return nil
}

// nobody is the "nobody" user's ids. On macOS it is always -2, which is
// also what /etc/passwd says there.
func nobody() (uid, gid int, err error) {
	u, err := user.Lookup("nobody")
	if err != nil {
		if runtime.GOOS == "darwin" {
			return -2, -2, nil
		}
		return 0, 0, fmt.Errorf("look up user nobody: %w", err)
	}
	if uid, err = strconv.Atoi(u.Uid); err != nil {
		return 0, 0, fmt.Errorf("user nobody has uid %q: %w", u.Uid, err)
	}
	if gid, err = strconv.Atoi(u.Gid); err != nil {
		return 0, 0, fmt.Errorf("user nobody has gid %q: %w", u.Gid, err)
	}
	return uid, gid, nil
}
