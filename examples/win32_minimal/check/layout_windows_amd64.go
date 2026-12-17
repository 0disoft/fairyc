package main

import (
	"fmt"
	"reflect"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func monitors() []obj {
	defer physical()()
	scale := windows.NewLazySystemDLL("shcore.dll").NewProc("GetScaleFactorForMonitor")
	var rows []obj
	visit := windows.NewCallback(func(h, dc uintptr, r *rect, v uintptr) uintptr {
		var n int32
		status, _, _ := scale.Call(h, uintptr(unsafe.Pointer(&n)))
		row := obj{"bounds": []int32{r.Left, r.Top, r.Right, r.Bottom}, "scalePercent": nil}
		if status == 0 {
			row["scalePercent"] = n
		}
		rows = append(rows, row)
		return 1
	})
	require(call("EnumDisplayMonitors", 0, 0, visit, 0) != 0, "monitor query")
	return rows
}
func layout(v obj) {
	require(v["ok"] == true && n(v, "resizes") >= 1, "missing Fairy layout acknowledgement")
	scale := func(x int) int { return (x*n(v, "dpi") + 48) / 96 }
	w := max(scale(320), n(sub(v, "client"), "width"))
	x := scale(16)
	expected := map[string][4]int{"label": {x, x, w - 2*x, scale(20)}, "input": {x, scale(44), w - scale(132), scale(28)}, "apply": {w - scale(100), scale(44), scale(84), scale(28)}, "result": {x, scale(94), w - 2*x, scale(48)}, "status": {x, scale(154), w - 2*x, scale(24)}}
	actual, fonts := sub(v, "layout"), sub(v, "fonts")
	require(len(actual) == 5 && len(fonts) == 5 && v["perMonitorV2"] == true && n(v, "windowDpi") > 0, "DPI awareness or controls")
	for name, want := range expected {
		box := sub(actual, name)
		require([4]int{n(box, "x"), n(box, "y"), n(box, "width"), n(box, "height")} == want, "actual control rectangles differ from the Fairy layout at current DPI")
		require(n(fonts, name) == scale(12), "DPI font height")
	}
	m := sub(v, "minimum")
	require(len(m) == 2 && n(m, "width") == scale(400) && n(m, "height") == scale(240), "Fairy minimum size changed")
}
func (s *session) resize(dpi bool) obj {
	layout(s.initial)
	sample := "크기를 바꿔도 유지 Ω"
	if dpi {
		sample = "DPI를 바꿔도 유지 Ω"
		require(s.initial["dpi"] == s.initial["windowDpi"] && n(s.initial, "dpiInjections") == 0, "initial OS DPI")
	}
	s.request("input\t" + sample)
	base := s.request("click")
	require(base["result"] == "Result: "+sample, "layout setup")
	prior := base
	for i, size := range [][2]int{{800, 480}, {400, 240}, {400, 480}, {400, 480}, {640, 360}} {
		d := n(base, "dpi")
		cmd := "resize"
		if dpi {
			d = []int{96, 144, 192, 96, n(s.initial, "windowDpi")}[i]
			size = [2]int{480, 270}
			cmd = fmt.Sprintf("dpi-test\t%d", d)
		}
		w, h := (size[0]*d+48)/96, (size[1]*d+48)/96
		v := s.add(s.request(fmt.Sprintf("%s\t%d\t%d", cmd, w, h)))
		layout(v)
		box := sub(v, "window")
		require(n(box, "width") == w && n(box, "height") == h && same(box, sub(base, "window"), "x", "y") && sameData(v, base), "DPI/resize changed window or application data")
		if dpi {
			require(n(v, "dpi") == d && n(v, "dpiChanges") == n(prior, "dpiChanges")+1 && n(v, "dpiInjections") == n(prior, "dpiInjections")+1, "DPI event rejected")
			require(len(box) == 4 && reflect.DeepEqual(v["dpiSuggested"], box) && reflect.DeepEqual(v["dpiApplied"], box) && same(v, s.initial, "windowDpi"), "DPI rectangle mismatch")
		} else {
			prev := sub(prior, "window")
			require(n(v, "resizes") > n(prior, "resizes") || same(prev, box, "width", "height") && n(v, "resizes") == n(prior, "resizes"), "resize acknowledgement")
			require(!same(prev, box, "width") || same(v, prior, "layout"), "height-only resize changed layout")
		}
		prior = v
	}
	m := sub(base, "minimum")
	w, h := n(m, "width"), n(m, "height")
	invalid := []string{"resize\t0\t240", fmt.Sprintf("resize\t%d\t%d", w-1, h), fmt.Sprintf("resize\t%d\t%d", w, h-1), "resize\t4097\t240", "resize\t400\t4097", "resize\t-800\t480", "resize\t800\t480junk", "resize\t800", "resize\t800\t480\textra"}
	if dpi {
		invalid = []string{"dpi-test\t0\t640\t360", "dpi-test\t95\t640\t360", "dpi-test\t385\t640\t360", "dpi-test\t144\t0\t360", "dpi-test\t144\t640\t360junk", "dpi-test\t144\t640"}
	}
	for _, bad := range invalid {
		require(s.wire(bad)["ok"] == false, "invalid dimensions accepted")
	}
	require(reflect.DeepEqual(prior, s.request("state")), "invalid command mutated state")
	if !dpi {
		for _, v := range []any{true, 3.5, "800", 0, 4097} {
			_, ok := dimension(v, 1, 4096)
			require(!ok, "invalid controller resize")
		}
		require(reflect.DeepEqual(prior, s.request("state")), "invalid resize mutated state")
	}
	a := s.request("click")
	require(n(a, "clicks") == n(prior, "clicks")+1 && same(a, prior, "result"), "controls after resize")
	s.closeGUI()
	r := s.report("real-win32-resize")
	r["rejectedNativeCommands"] = len(invalid)
	if dpi {
		r["verification"] = "injected-win32-dpi"
		r["monitors"] = monitors()
		r["physicalMonitorTransitionTested"] = false
		r["physicalMonitorTransitionReason"] = "message injection verifies the handler; no monitor move was performed"
	} else {
		r["rejectedControllerCommands"] = 5
		r["rejectedPythonCommands"] = 5
	}
	return r
}
func (s *session) drag() obj {
	baseline := s.request("state")
	layout(baseline)
	var rows []obj
	var final obj
	wait := func(predicate func(obj) bool, fail string) obj {
		end := time.Now().Add(2 * time.Second)
		for {
			v := s.request("state")
			if predicate(v) {
				return v
			}
			require(time.Now().Before(end), fail)
			time.Sleep(20 * time.Millisecond)
		}
	}
	receipt := s.mouse(nil, func(x, y int, move func(int, int)) {
		prior := wait(func(v obj) bool { return v["sizing"] == true && v["mouseDown"] == true }, "native sizing loop")
		dx := 0
		for _, delta := range []int{64, 128, 192, 96} {
			move(x+delta, y+delta/2)
			sign := 1
			if delta < dx {
				sign = -1
			}
			v := wait(func(r obj) bool { return (n(sub(r, "window"), "width")-n(sub(prior, "window"), "width"))*sign > 1 }, "no native window resize")
			layout(v)
			require(v["sizing"] == true && v["mouseDown"] == true && n(v, "liveLayouts") > n(prior, "liveLayouts") && n(v, "resizes") > n(prior, "resizes") && n(v, "sizeEntries") > n(baseline, "sizeEntries") && same(v, baseline, "sizeExits"), "Fairy layout did not update while the mouse was held")
			require(sameData(v, baseline), "application state changed")
			rows = append(rows, v)
			prior = v
			dx = delta
		}
	}, func() {
		final = wait(func(v obj) bool { return v["sizing"] == false && v["mouseDown"] == false }, "drag did not exit")
	})
	layout(final)
	require(n(final, "sizeExits") > n(baseline, "sizeExits"), "drag exit missing")
	return obj{"ok": true, "verification": "win32-live-drag", "desktopInput": receipt, "observations": rows, "finalState": final, "released": true}
}
