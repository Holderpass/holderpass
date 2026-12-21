//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package desk

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// lock takes an exclusive flock without waiting. flock belongs to the open
// file, so a second open of the same file is refused even in this process.
func lock(f *os.File) error {
	err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) {
		return errLockHeld
	}
	return err
}
