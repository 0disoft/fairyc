package desktopapp

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

func lockPortablePublication(root *os.Root) (*os.File, error) {
	build, err := openDesktopDirectory(root, "build")
	if err != nil {
		return nil, err
	}
	defer build.Close()
	const name = ".fairyc-package.lock"
	lock, err := build.OpenFile(name, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	info, err := build.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.Join(errors.New("desktop package lock must be a regular file"), err, lock.Close())
	}
	opened, err := lock.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, errors.Join(errors.New("desktop package lock changed during open"), err, lock.Close())
	}
	err = windows.LockFileEx(windows.Handle(lock.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{})
	if err != nil {
		return nil, errors.Join(fmt.Errorf("lock desktop package publication: %w", err), lock.Close())
	}
	return lock, nil
}

func verifyPortableResources(image, icon []byte, metadata desktopMetadata) error {
	snapshot, err := os.CreateTemp("", "fairyc-resource-*.exe")
	if err != nil {
		return err
	}
	defer os.Remove(snapshot.Name())
	_, err = snapshot.Write(image)
	if err := errors.Join(err, snapshot.Close()); err != nil {
		return err
	}
	// Map the exact packaged bytes as data, without resolving dependencies or
	// running the application.
	module, err := windows.LoadLibraryEx(snapshot.Name(), 0, windows.LOAD_LIBRARY_AS_IMAGE_RESOURCE|windows.LOAD_LIBRARY_AS_DATAFILE_EXCLUSIVE)
	if err != nil {
		return fmt.Errorf("map desktop image resources: %w", err)
	}
	defer windows.FreeLibrary(module)
	var title [128]uint16
	length, _, _ := loadString.Call(uintptr(module), 101, uintptr(unsafe.Pointer(&title[0])), uintptr(len(title)))
	if length == 0 || windows.UTF16ToString(title[:]) != metadata.Product {
		return errors.New("window title resource differs from app.toml")
	}
	manifest, err := portableResource(module, windows.RT_MANIFEST, 1)
	if err != nil {
		return err
	}
	if err := verifyPortableManifest(manifest, metadata); err != nil {
		return err
	}
	if err := verifyPortableIcons(module, icon); err != nil {
		return err
	}
	return verifyPortableVersion(snapshot.Name(), metadata)
}

var (
	user32      = windows.NewLazySystemDLL("user32.dll")
	loadString  = user32.NewProc("LoadStringW")
	loadImage   = user32.NewProc("LoadImageW")
	destroyIcon = user32.NewProc("DestroyIcon")
)

func portableResource(module windows.Handle, kind, id windows.ResourceID) ([]byte, error) {
	handle, err := windows.FindResource(module, id, kind)
	if err != nil {
		return nil, fmt.Errorf("read desktop resource %d/%d: %w", kind, id, err)
	}
	size, err := windows.SizeofResource(module, handle)
	if err != nil || size == 0 || size > maxPackageBytes {
		return nil, fmt.Errorf("invalid size for desktop resource %d/%d", kind, id)
	}
	return windows.LoadResourceData(module, handle)
}

func verifyPortableManifest(manifest []byte, metadata desktopMetadata) error {
	type identity struct {
		Name         string `xml:"name,attr"`
		Version      string `xml:"version,attr"`
		Architecture string `xml:"processorArchitecture,attr"`
	}
	var assembly struct {
		XMLName      xml.Name   `xml:"urn:schemas-microsoft-com:asm.v1 assembly"`
		Identity     identity   `xml:"assemblyIdentity"`
		Dependencies []identity `xml:"dependency>dependentAssembly>assemblyIdentity"`
	}
	if err := xml.Unmarshal(bytes.TrimRight(manifest, "\x00"), &assembly); err != nil {
		return fmt.Errorf("read desktop manifest: %w", err)
	}
	if assembly.Identity != (identity{metadata.Assembly, metadata.version + ".0", "amd64"}) {
		return errors.New("embedded assembly identity differs from project settings")
	}
	for _, dependency := range assembly.Dependencies {
		if dependency == (identity{"Microsoft.Windows.Common-Controls", "6.0.0.0", "amd64"}) {
			return nil
		}
	}
	return errors.New("embedded manifest lacks the Common Controls dependency")
}

func verifyPortableIcons(module windows.Handle, icon []byte) error {
	group, err := portableResource(module, windows.RT_GROUP_ICON, 1)
	if err != nil {
		return err
	}
	if len(icon) < 6 || len(group) < 6 || !bytes.Equal(icon[:6], group[:6]) ||
		binary.LittleEndian.Uint32(icon) != 1<<16 {
		return errors.New("embedded icon group differs from configured ICO")
	}
	count := int(binary.LittleEndian.Uint16(icon[4:]))
	if count == 0 || len(icon) < 6+16*count || len(group) != 6+14*count {
		return errors.New("invalid icon directory length")
	}
	var sizes [256]bool
	for index := range count {
		source := icon[6+16*index:][:16]
		entry := group[6+14*index:][:14]
		if !bytes.Equal(source[:12], entry[:12]) || source[0] != source[1] {
			return errors.New("embedded icon directory differs from configured ICO")
		}
		size := uint64(binary.LittleEndian.Uint32(source[8:]))
		offset := uint64(binary.LittleEndian.Uint32(source[12:]))
		if size == 0 || offset < uint64(6+16*count) || offset+size > uint64(len(icon)) {
			return errors.New("invalid configured ICO entry")
		}
		embedded, err := portableResource(module, windows.RT_ICON, windows.ResourceID(binary.LittleEndian.Uint16(entry[12:])))
		if err != nil {
			return err
		}
		if !bytes.Equal(embedded, icon[offset:offset+size]) {
			return errors.New("embedded icon differs from configured ICO")
		}
		sizes[source[0]] = true
	}
	if !sizes[0] || !sizes[16] || !sizes[32] || !sizes[48] {
		return errors.New("configured ICO requires 16, 32, 48 and 256 pixel icons")
	}
	for size, present := range sizes {
		if !present {
			continue
		}
		dimension := uintptr(size)
		if dimension == 0 {
			dimension = 256
		}
		handle, _, err := loadImage.Call(uintptr(module), 1, 1, dimension, dimension, 0) // IMAGE_ICON
		if handle == 0 {
			return fmt.Errorf("Windows could not decode %d pixel icon: %w", dimension, err)
		}
		if ok, _, err := destroyIcon.Call(handle); ok == 0 {
			return fmt.Errorf("release decoded icon: %w", err)
		}
	}
	return nil
}

func verifyPortableVersion(filename string, metadata desktopMetadata) error {
	size, err := windows.GetFileVersionInfoSize(filename, nil)
	if err != nil || size < 52 || size > maxPackageBytes {
		return errors.New("invalid desktop VERSIONINFO size")
	}
	data := make([]byte, size)
	base := unsafe.Pointer(&data[0])
	if err := windows.GetFileVersionInfo(filename, 0, size, base); err != nil {
		return err
	}
	query := func(key string, unit uintptr) ([]byte, error) {
		var pointer unsafe.Pointer
		var length uint32
		if err := windows.VerQueryValue(base, key, unsafe.Pointer(&pointer), &length); err != nil {
			return nil, fmt.Errorf("read desktop version field %s: %w", key, err)
		}
		offset := uintptr(pointer) - uintptr(base)
		if offset > uintptr(size) || uintptr(length) > (uintptr(size)-offset)/unit {
			return nil, fmt.Errorf("invalid desktop version field %s", key)
		}
		return data[offset:][:uintptr(length)*unit], nil
	}
	fixed, err := query("\\", 1)
	if err != nil {
		return err
	}
	high := uint32(metadata.numbers[0])<<16 | uint32(metadata.numbers[1])
	low := uint32(metadata.numbers[2])<<16 | uint32(metadata.numbers[3])
	if len(fixed) < 52 || binary.LittleEndian.Uint32(fixed) != 0xfeef04bd ||
		binary.LittleEndian.Uint32(fixed[8:]) != high || binary.LittleEndian.Uint32(fixed[12:]) != low ||
		binary.LittleEndian.Uint32(fixed[16:]) != high || binary.LittleEndian.Uint32(fixed[20:]) != low {
		return errors.New("embedded numeric version differs from fairy.toml")
	}
	for _, field := range metadata.versionText() {
		value, err := query(`\StringFileInfo\040904b0\`+field.key, 2)
		if err != nil {
			return err
		}
		encoded := make([]uint16, len(value)/2)
		for index := range encoded {
			encoded[index] = binary.LittleEndian.Uint16(value[2*index:])
		}
		if windows.UTF16ToString(encoded) != field.value {
			return fmt.Errorf("embedded desktop version field %s differs from project settings", field.key)
		}
	}
	return nil
}
