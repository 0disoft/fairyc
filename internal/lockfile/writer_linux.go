package lockfile

import (
	"os"

	"golang.org/x/sys/unix"
)

// The directory survives lockfile replacement. Closing the descriptor also
// releases the lease after an interrupted process, without a stale sidecar.
func acquireWriter(directory string) (func() error, error) {
	dir, err := os.Open(directory)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(dir.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		_ = dir.Close()
		return nil, err
	}
	return dir.Close, nil
}
