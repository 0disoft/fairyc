package main

import (
	"time"
	"unsafe"
)

type point struct{ x, y int32 }

func cursor() point {
	var p point
	require(call("GetCursorPos", uintptr(unsafe.Pointer(&p))) != 0, "cursor position")
	return p
}
func near(a, b int) bool         { return a-b <= 1 && a-b >= -1 }
func (p point) at(x, y int) bool { return near(int(p.x), x) && near(int(p.y), y) }
func frame(h uintptr) rect {
	var r rect
	require(call("GetWindowRect", h, uintptr(unsafe.Pointer(&r))) != 0, "window bounds")
	return r
}
func hitTest(h uintptr, x, y int) uintptr {
	return message(h, 0x84, 0, uintptr(uint16(x))|uintptr(uint16(y))<<16)
}
func (s *session) mouse(transitions *[]string, drag func(int, int, func(int, int)), released func()) obj {
	method, name, hit := "close-button", "HTCLOSE", uintptr(20)
	if drag != nil {
		method, name, hit = "drag-resize", "HTBOTTOMRIGHT", 17
	}
	t := acquire(s.pid, method, nil)
	defer physical()()
	old := cursor()
	var x, y int
	if drag != nil {
		r := frame(t.h)
		x, y = int(r.Right)-2, int(r.Bottom)-2
	} else {
		var title struct {
			Size   uint32
			Title  rect
			States [6]uint32
			Rects  [6]rect
		}
		title.Size = uint32(unsafe.Sizeof(title))
		message(t.h, 0x33f, 0, uintptr(unsafe.Pointer(&title)))
		r := title.Rects[5]
		require(title.States[5]&0x18001 == 0 && r.Right > r.Left && r.Bottom > r.Top, "native close button unavailable")
		x, y = int(r.Left+r.Right)>>1, int(r.Top+r.Bottom)>>1
	}
	metric := func(i uintptr) int { return int(int32(call("GetSystemMetrics", i))) }
	left, top, w, h := metric(76), metric(77), metric(78), metric(79)
	pointer := func(x, y int, flags uint32, token uintptr) input {
		require(w > 1 && h > 1 && x >= left && x < left+w && y >= top && y < top+h, "target outside desktop")
		return input{x: uint32((x - left) * 65535 / (w - 1)), y: uint32((y - top) * 65535 / (h - 1)), flags: flags, extra: token}
	}
	up := []input{{flags: 4}}
	held, moved := false, false
	lastX, lastY := 0, 0
	defer func() {
		if moved && cursor().at(lastX, lastY) {
			call("SetCursorPos", uintptr(old.x), uintptr(old.y))
		}
	}()
	defer func() {
		if held {
			require(send(up), "drag release")
			if released != nil {
				released()
			}
		}
	}()
	wait := func(seconds int, ok func() bool, what string) {
		end := time.Now().Add(time.Duration(seconds) * time.Second)
		for !ok() {
			t.check()
			require(time.Now().Before(end), what)
			time.Sleep(10 * time.Millisecond)
		}
	}
	move := func(a, b int) {
		t.submit([]input{pointer(a, b, 0xe001, 0)}, up)
		moved, lastX, lastY = true, a, b
		wait(1, func() bool { return cursor().at(a, b) }, "cursor missed target")
	}
	probe := func(i uintptr) uintptr { return message(t.h, 0x8001, i, 0) }
	require(probe(0) == 0x46594931, "native delivery probe unavailable")
	hover := probe(5)
	move(x, y)
	target := func() {
		t.check()
		packed := uintptr(uint32(x)) | uintptr(uint32(y))<<32
		require(call("GetAncestor", call("WindowFromPoint", packed), 2) == t.h, "target occluded")
		require(hitTest(t.h, x, y) == hit, "unexpected hit test "+name)
	}
	target()
	wait(2, func() bool { return probe(5) > hover && probe(1) == hit }, "hover not delivered")
	presses := probe(2)
	token := uintptr(time.Now().UnixNano()&0x7fffffff) | 1
	transition := func(label string, event input) {
		if transitions != nil {
			r := frame(t.h)
			a, b := int(r.Right)-2, int(r.Top+r.Bottom)>>1
			require(hitTest(t.h, a, b) == 11, "expected HTRIGHT")
			t.submit([]input{pointer(a, b, 0xe001, 0)}, up)
			*transitions = append(*transitions, label)
		}
		t.submit([]input{event}, up)
	}
	target()
	transition("press", pointer(x, y, 0xc003, token))
	held = true
	wait(2, func() bool { return probe(2) > presses }, "press not delivered")
	packed := probe(8)
	a, b := int(int16(packed)), int(int16(packed>>16))
	r := t.receipt
	r["hoverDelivered"] = true
	r["pressDelivered"] = true
	r["pressMessage"] = probe(3)
	r["pressHit"] = probe(4)
	r["targetPoint"] = []int{x, y}
	r["pressPoint"] = []int{a, b}
	r["inputToken"] = token
	r["pressToken"] = probe(9)
	r["pressWindow"] = []int{int(probe(10)), int(probe(11)), int(probe(12)), int(probe(13))}
	r["hitTest"] = name
	require(r["pressHit"] == hit, "native press hit differs from "+name)
	require(r["pressToken"] == token && near(x, a) && near(y, b), "native press position/token mismatch")
	if drag != nil {
		require(r["pressMessage"] == uintptr(0xa1), "expected WM_NCLBUTTONDOWN")
		r["resizeBorder"] = []int{x, y}
		drag(x, y, move)
	} else {
		transition("release", pointer(x, y, 0xc005, token))
		held = false
		r["injectedEvents"] = 3
		r["closeButton"] = []int{x, y}
	}
	return r
}
func (s *session) desktopClose(method string, transitions *[]string) obj {
	ready := s.request("arm-close")
	require(n(ready, "pid") == int(s.pid), "close PID")
	var receipt obj
	if method == "close-button" {
		receipt = s.mouse(transitions, nil, nil)
	} else {
		receipt = keyboard(s.pid, method, 0, nil).receipt
	}
	v := s.receive()
	require(v["ok"] == true && v["systemClose"] == true, "desktop close not delivered")
	require(v["closeHandoff"] == true, "close notification was not handled before native callback returned")
	if v["closed"] == true {
		s.wait()
	}
	v["desktopInput"] = receipt
	return v
}
