// Package bindingreport identifies the inputs behind saved editor locations.
package bindingreport

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/0disoft/fairyc/internal/durablefile"
	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

type Navigation struct {
	Workspace string  `json:"workspaceSHA256"`
	Inputs    []Input `json:"inputs"`
}

type Input struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

func WorkspaceDigest(w workspaceloader.Workspace) (string, error) {
	source, err := lockfile.FromWorkspace(w)
	if err != nil {
		return "", err
	}
	data, err := lockfile.Marshal(source)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(data)), nil
}

func Snapshot(root string, names ...string) ([]Input, error) {
	base, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	dir, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	var inputs []Input
	for _, name := range names {
		path, err := filepath.Abs(name)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(base, path)
		if err != nil || !filepath.IsLocal(rel) {
			return nil, fmt.Errorf("expected workspace-local review input")
		}
		f, err := durablefile.OpenRegular(dir, rel)
		if err != nil {
			return nil, err
		}
		hash := sha256.New()
		const limit = 4 << 20
		n, err := io.Copy(hash, io.LimitReader(f, limit+1))
		f.Close()
		if err != nil {
			return nil, err
		}
		if n > limit {
			return nil, fmt.Errorf("editor review input exceeds 4 MiB")
		}
		inputs = append(inputs, Input{filepath.ToSlash(rel), fmt.Sprintf("%x", hash.Sum(nil))})
	}
	return inputs, nil
}
