package main

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var ole = windows.NewLazySystemDLL("ole32.dll")

func wide(s string) *uint16 { p, e := windows.UTF16PtrFromString(s); check(e); return p }
func acquireClipboard(owner uintptr) {
	end := time.Now().Add(3 * time.Second)
	for call("OpenClipboard", owner) == 0 {
		require(time.Now().Before(end), "locked clipboard")
		time.Sleep(20 * time.Millisecond)
	}
}
func preserveClipboard(f func()) {
	owner := call("CreateWindowExW", 0, uintptr(unsafe.Pointer(wide("STATIC"))), uintptr(unsafe.Pointer(wide("Clipboard verification owner"))), 0x80000000, 0, 0, 0, 0, 0, 0, 0, 0)
	require(owner != 0, "clipboard owner")
	defer call("DestroyWindow", owner)
	type medium struct {
		kind            uint32
		handle, release uintptr
	}
	type entry struct {
		format uintptr
		data   medium
	}
	var saved []entry
	defer func() {
		for i := range saved {
			if saved[i].data.handle != 0 {
				api(ole, "ReleaseStgMedium", uintptr(unsafe.Pointer(&saved[i].data)))
			}
		}
	}()
	func() {
		acquireClipboard(owner)
		defer call("CloseClipboard")
		enum := user.NewProc("EnumClipboardFormats")
		for format := uintptr(0); ; {
			api(kernel, "SetLastError", 0)
			next, _, e := enum.Call(format)
			if next == 0 {
				require(e == windows.ERROR_SUCCESS, "clipboard enumeration failed")
				break
			}
			format = next
			var name [256]uint16
			call("GetClipboardFormatNameW", format, uintptr(unsafe.Pointer(&name)), 256)
			label := windows.UTF16ToString(name[:])
			if label == "DataObject" || label == "Ole Private Data" {
				continue
			}
			require(format != 128, "cannot preserve owner-display clipboard")
			original := call("GetClipboardData", format)
			if original == 0 {
				continue
			}
			kind := uint32(1)
			switch format {
			case 14, 142:
				kind = 64
			case 3, 131:
				kind = 32
			case 2, 9, 130:
				kind = 16
			}
			var copy uintptr
			if kind == 64 {
				copy = api(gdi, "CopyEnhMetaFileW", original, 0)
			} else {
				id := format
				if format == 130 || format == 131 {
					id -= 128
				}
				copy = api(ole, "OleDuplicateData", original, id, 2)
			}
			require(copy != 0, "clipboard snapshot")
			saved = append(saved, entry{format, medium{kind, copy, 0}})
		}
	}()
	defer func() {
		acquireClipboard(owner)
		defer call("CloseClipboard")
		require(call("EmptyClipboard") != 0, "clipboard restore")
		ok := true
		for i, v := range saved {
			if call("SetClipboardData", v.format, v.data.handle) != 0 {
				saved[i].data.handle = 0
			} else {
				ok = false
			}
		}
		require(ok, "clipboard format restoration")
	}()
	f()
}
func clipboardText() string {
	acquireClipboard(0)
	defer call("CloseClipboard")
	h := call("GetClipboardData", 13)
	ptr := api(kernel, "GlobalLock", h)
	require(ptr != 0, "Unicode clipboard unavailable")
	defer api(kernel, "GlobalUnlock", h)
	n := api(kernel, "GlobalSize", h)
	require(n >= 2 && n <= 1<<24, "clipboard extent")
	b := make([]uint16, n/2)
	api(kernel, "RtlMoveMemory", uintptr(unsafe.Pointer(&b[0])), ptr, n&^1)
	return windows.UTF16ToString(b)
}
func (g *gui) copyDigest(hash string, busy bool) {
	preserveClipboard(func() {
		if busy {
			func() {
				acquireClipboard(0)
				defer call("CloseClipboard")
				message(g.c(208), 0xf5)
				g.wait("clipboard busy", func() bool { return g.status() == "복사 실패: 다시 시도하세요." })
			}()
		}
		message(g.c(208), 0xf5)
		g.wait("clipboard copy", func() bool { return g.status() == "✓ 해시 복사 완료" })
		require(clipboardText() == hash, "clipboard digest")
	})
}
