//go:build !linux && !windows

package cli

import (
	"fmt"
	"os"
)

func renameReviewWorkspace(*os.File, string, string) error {
	return fmt.Errorf("reviewed workspace output requires a supported native host")
}
