package packagesource

import (
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/packagecontent"
	"github.com/0disoft/fairyc/internal/packagegraph"
	"github.com/0disoft/fairyc/internal/projectmanifest"
)

func readFetchLock(root *os.Root, manifest projectmanifest.Manifest) (lockfile.Document, error) {
	lock, _, err := readFetchLockBytes(root, manifest)
	return lock, err
}

func readFetchLockBytes(root *os.Root, manifest projectmanifest.Manifest) (lockfile.Document, []byte, error) {
	data, err := readRegular(root, lockfile.FileName, lockfile.MaxBytes)
	if err != nil {
		return lockfile.Document{}, nil, fmt.Errorf("locked fetch requires a valid %s: %w", lockfile.FileName, err)
	}
	lock, err := lockfile.Parse(data)
	if err != nil {
		return lockfile.Document{}, nil, fmt.Errorf("locked fetch requires a valid %s: %w", lockfile.FileName, err)
	}
	for _, record := range lock.Packages {
		if record.ID == lock.Root && record.PackageUID == manifest.Package.UID &&
			record.Version == manifest.Package.Version && lock.Language == manifest.Package.Language {
			return lock, data, nil
		}
	}
	return lockfile.Document{}, nil, fmt.Errorf("%s root package identity differs from %s", lockfile.FileName, projectmanifest.FileName)
}

func verifyLockedSource(lock lockfile.Document, pin Pin, b bundle) error {
	var files []packagecontent.File
	for name, contents := range b.files {
		relative, found := strings.CutPrefix(name, b.sourceRoot+"/")
		if found && path.Ext(relative) == ".fy" {
			files = append(files, packagecontent.File{Path: relative, Bytes: contents})
		}
	}
	digest, err := packagecontent.Compute(files)
	if err != nil {
		return err
	}
	digestText := digest.String()
	matched := false
	for _, record := range lock.Packages {
		if record.Role != packagegraph.RoleDependency || record.LocalPath != pin.Path {
			continue
		}
		if record.PackageUID != pin.PackageUID || record.Version != pin.Version || record.SourceDigest != digestText {
			return fmt.Errorf("package identity or source digest differs from %s", lockfile.FileName)
		}
		matched = true
	}
	if !matched {
		return fmt.Errorf("package is absent from %s", lockfile.FileName)
	}
	return nil
}
