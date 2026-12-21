//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd || windows)

package desk

import (
	"errors"
	"os"
)

// lock refuses on systems where we have no file lock, rather than run
// without one and lose updates.
func lock(*os.File) error {
	return errors.New("this operating system has no file lock that Holderpass knows how to use")
}
