package main

import "syscall"

func reparse(p string) bool {
	attr, e := syscall.UTF16PtrFromString(p)
	if e != nil {
		return true
	}
	flags, e := syscall.GetFileAttributes(attr)
	return e != nil || flags&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
}
