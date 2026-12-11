package cdriver

import (
	"bytes"
	"debug/elf"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/pecoff"
	"github.com/0disoft/fairyc/internal/target"
)

// CABIArchiveName is the bundle member name for a target's static archive.
func CABIArchiveName(id target.ID, stem string) (string, bool) {
	switch id {
	case target.X8664WindowsMSVC:
		return stem + ".lib", true
	case target.X8664LinuxGNU, target.AArch64LinuxGNU, target.AArch64AppleDarwin:
		return "lib" + stem + ".a", true
	default:
		return "", false
	}
}

// BuildCABIArchive creates the static library for one native C ABI translation
// unit. The caller owns publication of the archive and matching header.
func BuildCABIArchive(id target.ID, compiler string, profile Profile, library cbackend.CABILibrary) (string, []byte, error) {
	return NativeBuildControl{}.BuildCABIArchive(id, compiler, profile, library, "")
}

// BuildVerifiedCABIArchive compiles the report's assertions against the public
// header before any implementation declarations, then verifies the final index.
func BuildVerifiedCABIArchive(id target.ID, compiler string, profile Profile, library cbackend.CABILibrary, assertions string) (string, []byte, error) {
	if assertions == "" {
		return "", nil, fmt.Errorf("verified C library requires interface assertions")
	}
	return NativeBuildControl{}.BuildCABIArchive(id, compiler, profile, library, assertions)
}

// BuildCABIArchive applies the caller's native build control. Nonempty
// assertions request the same index checks as BuildVerifiedCABIArchive.
func (control NativeBuildControl) BuildCABIArchive(id target.ID, compiler string, profile Profile, library cbackend.CABILibrary, assertions string) (string, []byte, error) {
	if err := control.validate(); err != nil {
		return "", nil, err
	}
	if profile != LowProfile && profile != OptimizedProfile {
		return "", nil, fmt.Errorf("unsupported C library profile %q", profile.Name)
	}
	toolchain, err := ResolveNativeToolchain(id, compiler)
	if err != nil {
		return "", nil, err
	}
	directory, err := os.MkdirTemp("", "fairyc-c-library-")
	if err != nil {
		return "", nil, err
	}
	defer os.RemoveAll(directory)
	if err := writeCABILibraryInputs(directory, library, assertions); err != nil {
		return "", nil, err
	}

	name, supported := CABIArchiveName(id, library.ArchiveStem())
	if !supported {
		return "", nil, fmt.Errorf("unsupported C library target %q", id)
	}
	switch tc := toolchain.(type) {
	case appleSiliconToolchain:
		archive, err := tc.archive(profile, library, directory, name)
		if err != nil {
			return "", nil, err
		}
		return name, archive, nil
	case linuxNativeToolchain:
		arName := "ar"
		if id == target.AArch64LinuxGNU && runtime.GOARCH == "amd64" {
			arName = "aarch64-linux-gnu-ar"
		}
		ar, err := exec.LookPath(arName)
		if err != nil {
			return "", nil, fmt.Errorf("resolve Linux static librarian %s: %w", arName, err)
		}
		if err := runNativeBuildStep(control, "compile", tc.toolchain.Path, directory, "exports.c",
			"-std=c11", "-Wall", "-Wextra", "-Werror", profile.optimizationFlag, "-c", "exports.c", "-o", "exports.o"); err != nil {
			return "", nil, fmt.Errorf("compile C library: %w", err)
		}
		object, err := readArtifact(filepath.Join(directory, "exports.o"))
		if err != nil {
			return "", nil, err
		}
		if err := inspectLinuxTargetELF(id, object, elf.ET_REL); err != nil {
			return "", nil, err
		}
		if err := runNativeBuildStep(control, "archive", ar, directory, name, "rcsD", name, "exports.o"); err != nil {
			return "", nil, fmt.Errorf("archive C library: %w", err)
		}
		archive, err := readArtifact(filepath.Join(directory, name))
		if err != nil {
			return "", nil, err
		}
		if !bytes.HasPrefix(archive, []byte("!<arch>\n")) {
			return "", nil, fmt.Errorf("invalid Linux static library")
		}
		if assertions != "" {
			if err := verifyLinuxCABIArchive(id, archive, object, library.ExportedSymbols); err != nil {
				return "", nil, err
			}
		}
		return name, archive, nil

	case windowsNativeToolchain:
		msvc := tc.toolchain
		args := append(msvcCompileArguments(profile, msvcC11Standard), "/c", "exports.c", "/Fo:exports.obj")
		if _, err := runWindowsHostCommand(msvc.Path, msvc.Environment, directory, args...); err != nil {
			return "", nil, fmt.Errorf("compile C library: %w", err)
		}
		object, err := readArtifact(filepath.Join(directory, "exports.obj"))
		if err != nil {
			return "", nil, err
		}
		if _, err := pecoff.InspectObject(object); err != nil {
			return "", nil, err
		}
		lib := filepath.Join(filepath.Dir(msvc.Path), "lib.exe")
		if _, err := runWindowsHostCommand(lib, msvc.Environment, directory, "/NOLOGO", "/OUT:"+name, "exports.obj"); err != nil {
			return "", nil, fmt.Errorf("archive C library: %w", err)
		}
		archive, err := readArtifact(filepath.Join(directory, name))
		if err != nil {
			return "", nil, err
		}
		report, err := pecoff.InspectArchive(archive)
		if err != nil {
			return "", nil, err
		}
		if assertions != "" {
			if err := verifyWindowsCABIArchive(archive, object, report, library.ExportedSymbols); err != nil {
				return "", nil, err
			}
		}
		return name, archive, nil

	default:
		return "", nil, fmt.Errorf("unsupported C library target %q", id)
	}
}

func writeCABILibraryInputs(directory string, library cbackend.CABILibrary, assertions string) error {
	if library.BundleName != "" && !cbackend.ValidCABIBundleName(library.BundleName) {
		return fmt.Errorf("invalid C ABI bundle name %q", library.BundleName)
	}
	if err := os.WriteFile(filepath.Join(directory, library.HeaderName()), []byte(library.Header), 0o600); err != nil {
		return err
	}
	source := library.Source
	if assertions != "" {
		source = fmt.Sprintf("#include %q\n#include <stddef.h>\n%s\n%s", library.HeaderName(), assertions, source)
	}
	return os.WriteFile(filepath.Join(directory, "exports.c"), []byte(source), 0o600)
}
