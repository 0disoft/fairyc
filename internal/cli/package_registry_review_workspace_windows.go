package cli

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

func renameReviewWorkspace(directory *os.File, from, to string) error {
	name, err := windows.NewNTUnicodeString(from)
	if err != nil {
		return err
	}
	parent := windows.Handle(directory.Fd())
	attributes := windows.OBJECT_ATTRIBUTES{RootDirectory: parent, ObjectName: name, Attributes: windows.OBJ_CASE_INSENSITIVE}
	attributes.Length = uint32(unsafe.Sizeof(attributes))
	var source windows.Handle
	var ioStatus windows.IO_STATUS_BLOCK
	err = windows.NtCreateFile(&source, windows.DELETE|windows.SYNCHRONIZE, &attributes, &ioStatus, nil, 0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.FILE_OPEN,
		windows.FILE_DIRECTORY_FILE|windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT, 0, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(source)

	// Use the opened parent for the destination lookup as well. A zero
	// ReplaceIfExists flag makes the rename an exclusive publication.
	type renameInformation struct {
		ReplaceIfExists uint32
		RootDirectory   windows.Handle
		FileNameLength  uint32
		FileName        [maxBuildPathBytes + 1]uint16
	}
	written, err := windows.UTF16FromString(to)
	if err != nil {
		return err
	}
	info := renameInformation{RootDirectory: parent, FileNameLength: uint32((len(written) - 1) * 2)}
	if len(written) > len(info.FileName) {
		return windows.ERROR_FILENAME_EXCED_RANGE
	}
	copy(info.FileName[:], written)
	size := uint32(unsafe.Offsetof(info.FileName)) + info.FileNameLength
	err = windows.NtSetInformationFile(source, &ioStatus, (*byte)(unsafe.Pointer(&info)), size, windows.FileRenameInformation)
	if status, ok := err.(windows.NTStatus); ok {
		return status.Errno()
	}
	return err
}
