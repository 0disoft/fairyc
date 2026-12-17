package main

import (
	"encoding/binary"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
)

func init() { junction = mount }
func mount(path, target string) {
	if _, e := os.Lstat(path); e == nil {
		var data windows.Win32finddata
		p, e := windows.UTF16PtrFromString(path)
		check(e)
		h, e := windows.FindFirstFile(p, &data)
		check(e)
		defer windows.FindClose(h)
		actual, e := filepath.EvalSymlinks(path)
		check(e)
		must(data.Reserved0 == windows.IO_REPARSE_TAG_MOUNT_POINT && actual == target, "conflicting existing junction")
		return
	}
	check(os.Mkdir(path, 0755))
	p, e := windows.UTF16PtrFromString(path)
	check(e)
	h, e := windows.CreateFile(p, windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	check(e)
	defer windows.CloseHandle(h)
	sub, e := windows.UTF16FromString(`\??\` + target)
	check(e)
	name, e := windows.UTF16FromString(target)
	check(e)
	a, b := len(sub)*2, len(name)*2
	must(a+b+16 <= 16384, "junction buffer too long")
	raw := binary.LittleEndian.AppendUint32(nil, windows.IO_REPARSE_TAG_MOUNT_POINT)
	for _, v := range []int{8 + a + b, 0, 0, a - 2, a, b - 2} {
		raw = binary.LittleEndian.AppendUint16(raw, uint16(v))
	}
	for _, v := range append(sub, name...) {
		raw = binary.LittleEndian.AppendUint16(raw, v)
	}
	var count uint32
	check(windows.DeviceIoControl(h, windows.FSCTL_SET_REPARSE_POINT, &raw[0], uint32(len(raw)), nil, 0, &count, nil))
}
