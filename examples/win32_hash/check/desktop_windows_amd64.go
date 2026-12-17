package main

import (
	"fmt"
	"golang.org/x/sys/windows"
	"math"
	"slices"
	"time"
	"unsafe"
)

type event struct {
	kind, pad, x, y, data, flags, stamp, align uint32
	extra                                      uintptr
}

func send(events []event) bool {
	return call("SendInput", uintptr(len(events)), uintptr(unsafe.Pointer(&events[0])), unsafe.Sizeof(event{})) == uintptr(len(events))
}
func idle(keys []int) {
	end := time.Now().Add(2 * time.Second)
	list := append([]int{1, 2, 4, 5, 6, 9, 13, 16, 17, 18, 27, 91, 92, 115}, keys...)
	for slices.ContainsFunc(list, func(k int) bool { return call("GetAsyncKeyState", uintptr(k))&0x8000 != 0 }) {
		require(time.Now().Before(end), "held input; no keys sent")
		time.Sleep(20 * time.Millisecond)
	}
}
func (g *gui) thread(h uintptr) uintptr {
	id := call("GetWindowThreadProcessId", h, 0)
	require(h != 0 && id != 0 && pid(h) == g.pid && g.alive(), "expected owned window")
	return id
}
func (g *gui) activate(h uintptr) {
	idle(nil)
	target := g.thread(h)
	call("SetForegroundWindow", h)
	current := uintptr(windows.GetCurrentThreadId())
	var queued [8]uintptr
	call("PeekMessageW", uintptr(unsafe.Pointer(&queued)), 0, 0, 0, 0)
	var stable time.Time
	end := time.Now().Add(2 * time.Second)
	for time.Now().Before(end) {
		fg := call("GetForegroundWindow")
		if fg == h {
			if stable.IsZero() {
				stable = time.Now()
			}
			if time.Since(stable) >= 100*time.Millisecond {
				return
			}
			time.Sleep(10 * time.Millisecond)
			continue
		}
		stable = time.Time{}
		var attached []uintptr
		for _, t := range []uintptr{call("GetWindowThreadProcessId", fg, 0), target} {
			if t != 0 && t != current && !slices.Contains(attached, t) && call("AttachThreadInput", current, t, 1) != 0 {
				attached = append(attached, t)
			}
		}
		call("BringWindowToTop", h)
		call("SetForegroundWindow", h)
		ok := true
		for _, t := range slices.Backward(attached) {
			if call("AttachThreadInput", current, t, 0) == 0 {
				ok = false
			}
		}
		require(ok, "cannot detach foreground input")
		time.Sleep(20 * time.Millisecond)
	}
	panic("foreground denied; no keys sent")
}
func (g *gui) chord(h uintptr, keys ...int) {
	require(len(keys) > 0, "empty keys")
	for _, k := range keys {
		require(slices.Contains([]int{9, 13, 16, 17, 18, 27, 32, 45, 65, 67, 78, 79, 83, 88}, k), "unsupported key")
	}
	g.activate(h)
	idle(keys)
	g.thread(h)
	require(call("GetForegroundWindow") == h, "lost foreground")
	var down, up []event
	for _, k := range keys {
		down = append(down, event{kind: 1, x: uint32(k)})
		up = append(up, event{kind: 1, x: uint32(k), y: 2})
	}
	slices.Reverse(up)
	if !send(append(down, up...)) {
		send(up)
		panic("incomplete keyboard delivery")
	}
	g.keyReceipts = append(g.keyReceipts, obj{"hwnd": h, "keys": keys, "events": len(keys) * 2, "foregroundVerified": true})
}
func (g *gui) focus() int {
	var v struct {
		size, flags                               uint32
		active, focus, capture, menu, move, caret uintptr
		box                                       rect
	}
	v.size = uint32(unsafe.Sizeof(v))
	require(call("GetGUIThreadInfo", g.thread(g.main), uintptr(unsafe.Pointer(&v))) != 0, "focus unavailable")
	return int(int32(call("GetDlgCtrlID", v.focus)))
}

type point struct{ x, y int32 }

func (p point) root() uintptr {
	return call("GetAncestor", call("WindowFromPoint", uintptr(uint32(p.x))|uintptr(uint32(p.y))<<32), 2)
}
func position() point {
	var p point
	require(call("GetCursorPos", uintptr(unsafe.Pointer(&p))) != 0, "cursor")
	return p
}
func (p point) move() bool {
	for _, k := range []uintptr{1, 2, 4, 5, 6} {
		if call("GetAsyncKeyState", k)&0x8000 != 0 {
			return false
		}
	}
	metric := func(k uintptr) int32 { return int32(call("GetSystemMetrics", k)) }
	x, y, w, h := p.x-metric(76), p.y-metric(77), metric(78), metric(79)
	if min(w, h) <= 1 || x < 0 || y < 0 || x >= w || y >= h {
		return false
	}
	norm := func(a, d int32) uint32 { return uint32(math.RoundToEven(float64(a) * 65535 / float64(d-1))) }
	if !send([]event{{x: norm(x, w), y: norm(y, h), flags: 0xc001}}) {
		return false
	}
	for end := time.Now().Add(time.Second); time.Now().Before(end); {
		q := position()
		if math.Abs(float64(q.x-p.x)) <= 2 && math.Abs(float64(q.y-p.y)) <= 2 {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}
func (g *gui) background() obj {
	time.Sleep(100 * time.Millisecond)
	dc := call("GetDC", 0)
	require(dc != 0, "desktop DC")
	defer call("ReleaseDC", 0, dc)
	colors := obj{}
	for _, id := range []uintptr{0, 209, 211} {
		name, h, p := "canvas", g.main, point{2, 2}
		if id != 0 {
			name = fmt.Sprint(id)
			h = g.c(id)
			r := box(h, true)
			require(min(r.right, r.bottom) >= 4, "control bounds")
			p = point{}
			if id == 209 {
				p = point{r.right - 2, r.bottom - 2}
			}
		}
		require(call("ClientToScreen", h, uintptr(unsafe.Pointer(&p))) != 0 && p.root() == g.main, "occluded "+name)
		color := uint32(api(gdi, "GetPixel", dc, uintptr(p.x), uintptr(p.y)))
		require(color != 0xffffffff, "unreadable pixel")
		colors[name] = color
	}
	return colors
}
func (g *gui) paint(stage string) {
	c := g.background()
	expected := c["canvas"]
	if len(g.paints) > 0 {
		expected = g.paints[0]["colors"].(obj)["canvas"]
	}
	for end := time.Now().Add(2 * time.Second); ; {
		if c["canvas"] == expected && c["209"] == expected && c["211"] == expected {
			break
		}
		if time.Now().After(end) {
			g.capture("-paint-failure", false)
			panic("control background mismatch: " + stage)
		}
		time.Sleep(50 * time.Millisecond)
		c = g.background()
	}
	g.paints = append(g.paints, obj{"stage": stage, "colors": c})
}
