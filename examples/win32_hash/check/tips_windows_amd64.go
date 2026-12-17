package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
)

// A TOOLINFOW pointer passed to the common control must be valid in the
// owned GUI process. Only registration data is exchanged, never callback code.
func (g *gui) track(control uintptr, want string, clipped bool) {
	var popup uintptr
	for _, h := range enumerate(0) {
		if pid(h) == g.pid && kind(h) == "tooltips_class32" {
			require(popup == 0, "duplicate tooltip")
			popup = h
		}
	}
	g.thread(popup)
	g.thread(control)
	type tool struct {
		size, flags                    uint32
		window, id                     uintptr
		area                           rect
		instance, text, data, reserved uintptr
	}
	info := tool{window: g.main, id: control}
	size := unsafe.Sizeof(info)
	info.size = uint32(size)
	process, e := windows.OpenProcess(windows.PROCESS_VM_OPERATION|windows.PROCESS_VM_WRITE|windows.PROCESS_VM_READ, false, g.pid)
	check(e)
	defer windows.CloseHandle(process)
	remote := api(kernel, "VirtualAllocEx", uintptr(process), 0, size, windows.MEM_COMMIT|windows.MEM_RESERVE, windows.PAGE_READWRITE)
	require(remote != 0, "owned tooltip data")
	defer api(kernel, "VirtualFreeEx", uintptr(process), remote, 0, windows.MEM_RELEASE)
	var count uintptr
	store := func(t tool) {
		check(windows.WriteProcessMemory(process, remote, (*byte)(unsafe.Pointer(&t)), size, &count))
		require(count == size, "TOOLINFO transfer")
	}
	store(info)
	require(message(popup, 0x400+53, 0, remote) != 0, "unregistered tooltip")
	check(windows.ReadProcessMemory(process, remote, (*byte)(unsafe.Pointer(&info)), size, &count))
	require(count == size && info.flags&0x11 == 0x11 && info.window == g.main && info.id == control && info.text == ^uintptr(0), "tooltip registration")
	original := info
	defer func() {
		message(popup, 0x400+17, 0, remote)
		store(original)
		message(popup, 0x400+54, 0, remote)
		message(popup, 0x400+28)
	}()
	message(popup, 0x400+28)
	info.flags |= 0x20
	store(info)
	message(popup, 0x400+54, 0, remote)
	message(popup, 0x400+17, 1, remote)
	if clipped {
		g.wait("tooltip callback", func() bool { return visible(popup) && text(popup) == want })
	} else {
		require(!visible(popup), "unexpected tooltip")
	}
}
func (g *gui) shotName(suffix string) string {
	p := g.options.shot
	return strings.TrimSuffix(p, filepath.Ext(p)) + suffix + ".png"
}
func (g *gui) tooltip(id uintptr, want string, clipped bool) {
	control := g.c(id)
	if !g.options.hover {
		g.track(control, want, clipped)
	} else {
		top := ^uintptr(1)
		if call("GetWindowLongW", g.main, ^uintptr(19))&8 != 0 {
			top = ^uintptr(0)
		}
		require(call("SetWindowPos", g.main, ^uintptr(0), 0, 0, 0, 0, 0x13) != 0, "expose tooltip")
		defer call("SetWindowPos", g.main, top, 0, 0, 0, 0, 0x13)
		g.activate(g.main)
		area := box(g.c(207), false)
		away := point{area.left + 3, area.top + 3}
		leave := func() {
			require(away.move(), "cursor move")
			time.Sleep(150 * time.Millisecond)
			g.wait("tooltip leave", func() bool { return len(g.windows("tooltips_class32")) == 0 }, 3)
		}
		leave()
		defer leave()
		r := box(control, false)
		p := point{(r.left + r.right) / 2, (r.top + r.bottom) / 2}
		g.wait("owned hover target", func() bool { return p.root() == g.main }, 3)
		require(p.move(), "native hover move")
		if !clipped {
			time.Sleep(800 * time.Millisecond)
			require(len(g.windows("tooltips_class32")) == 0, "unexpected tooltip")
			return
		}
		var popup uintptr
		g.wait("visible tooltip", func() bool {
			tips := g.windows("tooltips_class32")
			if len(tips) != 1 {
				return false
			}
			popup = tips[0]
			return text(popup) == want
		}, 5)
		if g.options.shot != "" {
			capture(popup, g.shotName(fmt.Sprintf("-tooltip-%d", id)), true)
		}
	}
	if clipped {
		g.tips = append(g.tips, obj{"control": id, "characters": utf8.RuneCountInString(want), "matchesFullText": true})
	}
}
