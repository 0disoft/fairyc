package main

import (
	"fmt"
	"runtime"
	"slices"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var user = windows.NewLazySystemDLL("user32.dll")
var api = map[string]*windows.LazyProc{}

// All GUI calls run on one locked OS thread.
//
//go:uintptrescapes
func call(name string, args ...uintptr) uintptr {
	p := api[name]
	if p == nil {
		p = user.NewProc(name)
		api[name] = p
	}
	r, _, _ := p.Call(args...)
	return r
}
func physical() func() {
	runtime.LockOSThread()
	previous := call("SetThreadDpiAwarenessContext", ^uintptr(3))
	require(previous != 0, "cannot use physical per-monitor coordinates")
	return func() { call("SetThreadDpiAwarenessContext", previous); runtime.UnlockOSThread() }
}
func owner(h uintptr) uint32 {
	var pid uint32
	call("GetWindowThreadProcessId", h, uintptr(unsafe.Pointer(&pid)))
	return pid
}

type search struct {
	pid   uint32
	found []uintptr
}

var enumerate = windows.NewCallback(func(h uintptr, s *search) uintptr {
	var name [128]uint16
	if owner(h) == s.pid && call("IsWindowVisible", h) != 0 {
		call("GetClassNameW", h, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
		if windows.UTF16ToString(name[:]) == "FairyMinimalWindow" {
			s.found = append(s.found, h)
		}
	}
	return 1
})

func find(pid uint32) uintptr {
	s := &search{pid: pid}
	require(call("EnumWindows", enumerate, uintptr(unsafe.Pointer(s))) != 0, "window enumeration")
	if len(s.found) != 1 {
		return 0
	}
	return s.found[0]
}

//go:uintptrescapes
func message(h, code, w, l uintptr) uintptr {
	var result uintptr
	require(call("SendMessageTimeoutW", h, code, w, l, 3, 2000, uintptr(unsafe.Pointer(&result))) != 0, "native read/control request timed out")
	return result
}

type target struct {
	h       uintptr
	pid     uint32
	receipt obj
}

func (t target) check() {
	require(owner(t.h) == t.pid && call("GetForegroundWindow") == t.h, "owned GUI lost foreground; desktop input aborted")
}
func acquire(pid uint32, method string, strokes []byte) target {
	h := find(pid)
	require(h != 0, "expected exactly one visible owned window")
	idle := func() {
		end := time.Now().Add(2 * time.Second)
		keys := append([]byte{1, 2, 4, 16, 17, 18, 91, 92, 115, 13, 27, 9}, strokes...)
		for slices.ContainsFunc(keys, func(k byte) bool { return call("GetAsyncKeyState", uintptr(k))&0x8000 != 0 }) {
			require(time.Now().Before(end), "input still held; no desktop input sent")
			time.Sleep(20 * time.Millisecond)
		}
	}
	idle()
	call("SetForegroundWindow", h)
	attempts := 0
	errs := []uintptr{}
	deadline := time.Now().Add(2 * time.Second)
	var stable time.Time
	for {
		require(time.Now().Before(deadline), "owned GUI did not acquire foreground; no desktop input sent")
		fg := call("GetForegroundWindow")
		if fg == h {
			if stable.IsZero() {
				stable = time.Now()
			}
			if time.Since(stable) >= 100*time.Millisecond {
				break
			}
			time.Sleep(10 * time.Millisecond)
			continue
		}
		stable = time.Time{}
		attempts++
		self := uintptr(windows.GetCurrentThreadId())
		var msg [8]uintptr
		call("PeekMessageW", uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 0)
		var attached []uintptr
		for _, thread := range []uintptr{call("GetWindowThreadProcessId", fg, 0), call("GetWindowThreadProcessId", h, 0)} {
			if thread == 0 || thread == self || slices.Contains(attached, thread) {
				continue
			}
			if call("AttachThreadInput", self, thread, 1) == 0 {
				errs = append(errs, thread)
				continue
			}
			attached = append(attached, thread)
		}
		call("BringWindowToTop", h)
		call("SetForegroundWindow", h)
		ok := true
		for _, thread := range slices.Backward(attached) {
			if call("AttachThreadInput", self, thread, 0) == 0 {
				ok = false
			}
		}
		require(ok, "cannot detach temporary input queue")
		time.Sleep(50 * time.Millisecond)
	}
	idle()
	t := target{h, pid, obj{"method": method, "pid": pid, "hwnd": h, "foregroundVerified": true, "focusAttempts": attempts, "attachErrors": errs}}
	t.check()
	return t
}

type input struct {
	kind, pad, x, y, data, flags, stamp, align uint32
	extra                                      uintptr
}

func send(events []input) bool {
	return call("SendInput", uintptr(len(events)), uintptr(unsafe.Pointer(&events[0])), unsafe.Sizeof(input{})) == uintptr(len(events))
}
func (t target) submit(events, releases []input) {
	t.check()
	if !send(events) {
		send(releases)
		panic("incomplete input delivery")
	}
}

var keys = map[string][]byte{"enter": {13}, "escape": {27}, "alt-f4": {18, 115}, "ctrl-enter": {17, 13}, "tab": {9}, "shift-tab": {16, 9}, "ctrl-tab": {17, 9}}

func keyboard(pid uint32, method string, focus uintptr, strokes []byte) target {
	codes := keys[method]
	if method == "ime-strokes" {
		require(len(strokes) > 0 && len(strokes) <= 32, "invalid IME sequence")
		for _, v := range strokes {
			require(v >= 65 && v <= 90 || slices.Contains([]byte{8, 9, 13, 21, 27, 32}, v), "invalid stroke")
		}
		codes = strokes
	}
	require(len(codes) > 0, fmt.Sprintf("unknown key %q", method))
	t := acquire(pid, method, strokes)
	if focus != 0 {
		require(message(t.h, 0x8001, 7, 0) == focus, "owned GUI keyboard focus mismatch")
	}
	var events, releases []input
	for _, v := range codes {
		down, up := input{kind: 1, x: uint32(v)}, input{kind: 1, x: uint32(v), y: 2}
		events = append(events, down)
		releases = append(releases, up)
		if method == "ime-strokes" {
			events = append(events, up)
		}
	}
	slices.Reverse(releases)
	if method != "ime-strokes" {
		events = append(events, releases...)
	}
	t.submit(events, releases)
	t.receipt["injectedEvents"] = len(events)
	return t
}
