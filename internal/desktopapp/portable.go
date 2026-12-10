package desktopapp

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"debug/pe"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/0disoft/fairyc/internal/durablefile"
	"github.com/0disoft/fairyc/internal/nativeinput"
)

const maxPackageBytes = 32 << 20

// PackagingConfigError identifies preflight failures that retain exit status 7.
type PackagingConfigError struct{ Err error }

func (e *PackagingConfigError) Error() string { return e.Err.Error() }
func (e *PackagingConfigError) Unwrap() error { return e.Err }

type Packager struct {
	root   string
	python *Python
}

// SelectPackager preserves project-owned helpers unless the project explicitly
// selects the built-in tools. A malformed selection never runs a helper.
func SelectPackager(root string) (Packager, error) {
	workspace, err := os.OpenRoot(root)
	if err != nil {
		return Packager{}, &PackagingConfigError{err}
	}
	defer workspace.Close()
	builtin, err := builtinTools(workspace)
	if err != nil {
		return Packager{}, &PackagingConfigError{err}
	}
	if builtin {
		return Packager{root: root}, nil
	}
	if _, err := Helper(root, "package_release.py"); err != nil {
		return Packager{}, &PackagingConfigError{errors.New("package_release.py is missing or outside the project")}
	}
	python, err := FindPython()
	if err != nil {
		return Packager{}, err
	}
	return Packager{root: root, python: &python}, nil
}

// Package accepts the workspace-relative image returned by the release build.
func (p Packager) Package(executable string) (Report, error) {
	if p.python == nil {
		return packageBuiltin(p.root, executable)
	}
	root, err := filepath.Abs(p.root)
	if err != nil {
		return Report{}, err
	}
	data, err := RunHelper(*p.python, root, "package_release.py", "--exe", filepath.Join(root, executable), "--output", filepath.Join(root, "dist"))
	if err != nil {
		return Report{}, err
	}
	return ParseReport(data, root)
}

func packageBuiltin(rootPath, executable string) (Report, error) {
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return Report{}, err
	}
	defer root.Close()
	metadata, err := readMetadata(root)
	if err != nil {
		return Report{}, err
	}
	image, err := readDesktopFile(root, executable, maxPackageBytes)
	if err != nil {
		return Report{}, err
	}
	if err := verifyPortablePE(image); err != nil {
		return Report{}, err
	}
	icon, err := readDesktopFile(root, metadata.Icon, maxPackageBytes)
	if err != nil {
		return Report{}, err
	}
	if err := verifyPortableResources(image, icon, metadata); err != nil {
		return Report{}, err
	}
	guide, err := nativeinput.Read(root, "distribution/README.ko.txt", 1<<20, nativeinput.LoadOptions{}.WithDefaults())
	if err != nil {
		return Report{}, err
	}
	license, err := readDesktopFile(root, "LICENSE", 1<<20)
	if err != nil {
		return Report{}, err
	}
	guideText := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(string(guide))
	guide = []byte("\ufeff" + strings.NewReplacer("@PRODUCT@", metadata.Product, "@VERSION@", metadata.version, "@EXECUTABLE@", metadata.Executable).Replace(guideText))
	archive, err := buildPortableZIP(metadata.Executable, image, guide, license)
	if err != nil {
		return Report{}, err
	}
	name := metadata.Package + "-" + metadata.version + "-windows-x64.zip"
	if len(name)+len(".sha256") > 255 {
		return Report{}, errors.New("desktop archive name exceeds the Windows filename limit")
	}
	lock, err := lockPortablePublication(root)
	if err != nil {
		return Report{}, err
	}
	defer lock.Close()
	if err := root.Mkdir("dist", 0o755); err != nil && !os.IsExist(err) {
		return Report{}, err
	}
	directory, err := openDesktopDirectory(root, "dist")
	if err != nil {
		return Report{}, err
	}
	defer directory.Close()
	if err := publishPortableZIP(directory, name, archive); err != nil {
		return Report{}, err
	}
	return Report{Schema: packageReportSchema, Archive: "dist/" + name, SHA256: shaString(archive), ExeBytes: int64(len(image)), ZipBytes: int64(len(archive))}, nil
}

type portableEntry struct {
	name string
	data []byte
}

func buildPortableZIP(executable string, image, guide, license []byte) ([]byte, error) {
	entries := []portableEntry{{executable, image}, {"README.txt", guide}, {"LICENSE.txt", license}}
	var checksums strings.Builder
	for _, entry := range entries {
		fmt.Fprintf(&checksums, "%s  %s\n", shaString(entry.data), entry.name)
	}
	entries = append(entries, portableEntry{"SHA256SUMS.txt", []byte(checksums.String())})
	total := 0
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for index, entry := range entries {
		total += len(entry.data)
		if total > maxPackageBytes {
			return nil, errors.New("portable ZIP contents exceed 32 MiB")
		}
		header := &zip.FileHeader{Name: entry.name, Method: zip.Deflate, ModifiedDate: 33} // 1980-01-01
		if index == 0 {
			header.SetMode(0o755)
		} else {
			header.SetMode(0o644)
		}
		file, err := writer.CreateHeader(header)
		if err != nil {
			return nil, err
		}
		if _, err := file.Write(entry.data); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	archive := buffer.Bytes()
	if len(archive) > maxReportArchiveBytes {
		return nil, errors.New("portable ZIP exceeds 33 MiB")
	}
	return archive, verifyPortableZIP(archive, entries)
}

func verifyPortableZIP(archive []byte, entries []portableEntry) error {
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return err
	}
	if len(reader.File) != len(entries) {
		return errors.New("unexpected portable ZIP member count")
	}
	for index, file := range reader.File {
		entry := entries[index]
		if file.Name != entry.name || !file.Mode().IsRegular() || file.Flags&1 != 0 || file.UncompressedSize64 != uint64(len(entry.data)) {
			return fmt.Errorf("unexpected portable ZIP member %q", file.Name)
		}
		input, err := file.Open()
		if err != nil {
			return err
		}
		hash := sha256.New()
		size, readErr := io.Copy(hash, io.LimitReader(input, int64(len(entry.data))+1))
		if err := errors.Join(readErr, input.Close()); err != nil {
			return err
		}
		if size != int64(len(entry.data)) || hex.EncodeToString(hash.Sum(nil)) != shaString(entry.data) {
			return fmt.Errorf("portable ZIP checksum mismatch for %q", file.Name)
		}
	}
	return nil
}

func verifyPortablePE(image []byte) error {
	file, err := pe.NewFile(bytes.NewReader(image))
	if err != nil {
		return fmt.Errorf("invalid portable PE image: %w", err)
	}
	header, ok := file.OptionalHeader.(*pe.OptionalHeader64)
	if !ok || file.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || header.Subsystem != pe.IMAGE_SUBSYSTEM_WINDOWS_GUI || file.Characteristics&pe.IMAGE_FILE_DLL != 0 {
		return errors.New("expected a Windows AMD64 GUI executable")
	}
	certificate := header.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_SECURITY]
	if certificate.VirtualAddress != 0 || certificate.Size != 0 {
		return errors.New("unsigned portable packages require an unsigned executable")
	}
	return nil
}

func shaString(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func openDesktopDirectory(root *os.Root, name string) (*os.Root, error) {
	before, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !before.IsDir() {
		return nil, fmt.Errorf("%s must be a project directory, not a link", name)
	}
	directory, err := root.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	after, err := directory.Stat(".")
	if err != nil || !os.SameFile(before, after) {
		return nil, errors.Join(err, durablefile.ErrIdentityChanged, directory.Close())
	}
	return directory, nil
}

func readDesktopFile(root *os.Root, name string, limit int) ([]byte, error) {
	file, err := durablefile.OpenRegular(root, filepath.FromSlash(name))
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(file, int64(limit)+1))
	if err := errors.Join(err, file.Close()); err != nil {
		return nil, err
	}
	if len(data) == 0 || len(data) > limit {
		return nil, fmt.Errorf("invalid size for %s", name)
	}
	return data, nil
}

func stageDesktopFile(root *os.Root, data []byte) (string, error) {
	file, name, err := durablefile.CreateTemporary(root, ".")
	if err != nil {
		return "", err
	}
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return "", errors.Join(err, root.Remove(name))
	}
	return name, nil
}

func replaceDesktopFile(root *os.Root, name string, data []byte) error {
	temporary, err := stageDesktopFile(root, data)
	if err != nil {
		return err
	}
	defer root.Remove(temporary)
	return root.Rename(temporary, name)
}

func publishPortableZIP(root *os.Root, name string, data []byte) error {
	checksum := name + ".sha256"
	for _, output := range []string{name, checksum} {
		info, err := root.Lstat(output)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if err == nil && !info.Mode().IsRegular() {
			return fmt.Errorf("desktop output %s must be a regular file", output)
		}
	}
	sidecar, err := stageDesktopFile(root, []byte(shaString(data)+"  "+name+"\n"))
	if err != nil {
		return err
	}
	defer root.Remove(sidecar)
	if err := replaceDesktopFile(root, name, data); err != nil {
		return err
	}
	if err := root.Rename(sidecar, checksum); err != nil {
		return fmt.Errorf("ZIP published but could not replace its checksum: %w", err)
	}
	return durablefile.SyncDirectory(root, ".")
}
