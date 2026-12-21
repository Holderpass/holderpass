package desk

import (
	"errors"
	"fmt"
	"os"
)

// errLockHeld is what the platform code returns when another process has the
// lock. Any other error means the lock could not be tried at all.
var errLockHeld = errors.New("lock is held")

// fileLock keeps the holders file to one process. Two processes writing the
// same file would each replace the other's changes, so a second one must not
// start. The lock is the operating system's, so it goes away when the process
// does, even after a crash, and nobody has to delete a stale file by hand. The
// lock file itself stays behind; it is empty and harmless.
type fileLock struct {
	f *os.File
}

// lockFile takes the lock for the holders file at path, or says who to ask.
func lockFile(path string) (*fileLock, error) {
	name := path + ".lock"
	f, err := os.OpenFile(name, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("could not create the lock file %s: %w", name, err)
	}
	if err := lock(f); err != nil {
		f.Close()
		if errors.Is(err, errLockHeld) {
			return nil, fmt.Errorf("%s is already in use by another Holderpass. Two at once would lose each other's changes, so stop the other one, or give this one another -data file", path)
		}
		return nil, fmt.Errorf("could not lock %s: %w", name, err)
	}
	return &fileLock{f: f}, nil
}

// release gives the lock up. Closing the file releases it.
func (l *fileLock) release() error {
	return l.f.Close()
}
