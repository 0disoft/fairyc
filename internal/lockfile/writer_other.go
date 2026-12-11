//go:build !linux

package lockfile

import (
	"os"
	"path/filepath"
)

func acquireWriter(directory string) (func() error, error) {
	name := filepath.Join(directory, ".fairy-lock-writer")
	if err := os.Mkdir(name, 0700); err != nil {
		return nil, err
	}
	return func() error { return os.Remove(name) }, nil
}
