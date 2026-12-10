//go:build !windows

package desktopapp

import (
	"errors"
	"os"
)

func verifyPortableResources(_, _ []byte, _ desktopMetadata) error {
	return errors.New("portable desktop resources require Windows")
}

func lockPortablePublication(_ *os.Root) (*os.File, error) {
	return nil, errors.New("portable desktop packages require Windows")
}
