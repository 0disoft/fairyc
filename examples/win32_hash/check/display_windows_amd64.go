package main

import (
	"encoding/json"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"unsafe"
)

type contrastState struct {
	Flags  uint32
	Scheme string
	Colors [30]uint32
}
type highContrast struct {
	Size, Flags uint32
	Scheme      *uint16
}

func colorIndices() (indices [30]int32) {
	for i := range indices {
		indices[i] = int32(i)
		if i >= 25 {
			indices[i]++
		}
	}
	return
}
func currentContrast() (s contrastState) {
	var hc highContrast
	hc.Size = uint32(unsafe.Sizeof(hc))
	require(call("SystemParametersInfoW", 0x42, uintptr(hc.Size), uintptr(unsafe.Pointer(&hc)), 0) != 0, "read high contrast")
	s.Flags = hc.Flags
	if hc.Scheme != nil {
		s.Scheme = windows.UTF16PtrToString(hc.Scheme)
	}
	for i, n := range colorIndices() {
		s.Colors[i] = uint32(call("GetSysColor", uintptr(n)))
	}
	return
}
func (s contrastState) set(flags uint32) {
	hc := highContrast{uint32(unsafe.Sizeof(highContrast{})), flags, wide(s.Scheme)}
	require(call("SystemParametersInfoW", 0x43, uintptr(hc.Size), uintptr(unsafe.Pointer(&hc)), 2) != 0, "set session contrast")
}
func (s contrastState) restore() contrastState {
	s.set(s.Flags)
	if currentContrast().Colors != s.Colors {
		indices := colorIndices()
		require(call("SetSysColors", 30, uintptr(unsafe.Pointer(&indices)), uintptr(unsafe.Pointer(&s.Colors))) != 0, "restore system colors")
	}
	now := currentContrast()
	require(now.Flags == s.Flags && now.Colors == s.Colors, "restoration not verified")
	return now
}
func guardParent(id string) windows.Handle {
	pid, e := strconv.ParseUint(id, 10, 32)
	check(e)
	h, e := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	check(e)
	return h
}
func init() {
	if len(os.Args) == 4 && os.Args[1] == "contrast-watchdog" {
		runtime.LockOSThread()
		var s contrastState
		check(json.Unmarshal(read(os.Args[2]), &s))
		h := guardParent(os.Args[3])
		save(os.Args[2]+".ready", []byte("ready"))
		windows.WaitForSingleObject(h, 45000)
		s.restore()
		windows.CloseHandle(h)
		os.Exit(0)
	}
}
func helper(args ...string) *exec.Cmd {
	exe, e := os.Executable()
	check(e)
	c := exec.Command(exe, args...)
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	return c
}
func (g *gui) canvas(ink uint32) (uint32, int) {
	r := box(g.main, false)
	p := point{5, 5}
	require(call("ClientToScreen", g.main, uintptr(unsafe.Pointer(&p))) != 0, "canvas location")
	im := renderWindow(g.main, true)
	pixel := func(x, y int32) uint32 {
		x -= r.left
		y -= r.top
		require(x >= 0 && y >= 0 && x < r.width() && y < r.height(), "outside canvas")
		c := im.RGBAAt(int(x), int(y))
		return uint32(c.R) | uint32(c.G)<<8 | uint32(c.B)<<16
	}
	a := box(g.c(207), false)
	count := 0
	for y := a.top; y < a.bottom; y++ {
		for x := a.left; x < min(a.right, a.left+160); x++ {
			if pixel(x, y) == ink {
				count++
			}
		}
	}
	return pixel(p.x, p.y), count
}
func (g *gui) contrast() obj {
	s := currentContrast()
	path := filepath.Join(g.root, "contrast.json")
	b, e := json.Marshal(s)
	check(e)
	save(path, b)
	cmd := helper("contrast-watchdog", path, strconv.Itoa(os.Getpid()))
	check(cmd.Start())
	var result obj
	func() {
		g.wait("arm contrast watchdog", func() bool { _, err := os.Stat(path + ".ready"); return err == nil }, 3)
		defer func() {
			now := s.restore()
			check(cmd.Process.Kill())
			cmd.Wait()
			if result != nil {
				result["originalFlagsAndColorsRestored"] = true
				result["originalDefaultScheme"] = s.Scheme
				result["returnedDefaultScheme"] = now.Scheme
				result["schemeCanonicalized"] = now.Scheme != s.Scheme
			}
		}()
		s.set(s.Flags | 1)
		g.wait("enable high contrast", func() bool { return currentContrast().Flags&1 != 0 })
		g.wait("high contrast canvas", func() bool {
			now := currentContrast()
			bg, ink := now.Colors[5], now.Colors[8]
			canvas, n := g.canvas(ink)
			result = obj{"osEnabled": true, "systemWindowColor": bg, "applicationCanvas": canvas, "systemTextColor": ink, "matchingTextPixels": n}
			return now.Flags&1 != 0 && canvas == bg && ink != canvas && n > 0
		}, 8)
		g.wait("high contrast layout", g.layout)
	}()
	expected := s.Colors[5]
	if s.Flags&1 == 0 {
		expected = 246 | 243<<8 | 237<<16
	}
	g.wait("restore palette", func() bool { c, _ := g.canvas(0); return c == expected })
	return result
}
func (g *gui) display() obj {
	shcore := windows.NewLazySystemDLL("shcore.dll")
	var monitors, observations []obj
	visit := windows.NewCallback(func(m, dc uintptr, r *rect, data uintptr) uintptr {
		var scale int32
		row := obj{"bounds": [4]int32{r.left, r.top, r.right, r.bottom}, "scalePercent": nil}
		if api(shcore, "GetScaleFactorForMonitor", m, uintptr(unsafe.Pointer(&scale))) == 0 {
			row["scalePercent"] = scale
		}
		monitors = append(monitors, row)
		return 1
	})
	require(call("EnumDisplayMonitors", 0, 0, visit, 0) != 0 && len(monitors) > 0, "monitor inventory")
	require(call("AreDpiAwarenessContextsEqual", call("GetWindowDpiAwarenessContext", g.main), ^uintptr(3)) != 0, "per-monitor v2")
	seen := map[int32]bool{}
	func() {
		r := box(g.main, false)
		defer func() {
			require(call("SetWindowPos", g.main, 0, uintptr(r.left), uintptr(r.top), uintptr(r.width()), uintptr(r.height()), 0x14) != 0, "restore position")
			g.wait("restore layout", g.layout)
		}()
		for _, m := range monitors {
			b := m["bounds"].([4]int32)
			require(call("SetWindowPos", g.main, 0, uintptr(b[0]+20), uintptr(b[1]+40), 0, 0, 0x15) != 0, "move window")
			scale, _ := m["scalePercent"].(int32)
			var dpi int32
			g.wait("monitor DPI", func() bool {
				dpi = int32(call("GetDpiForWindow", g.main))
				return dpi > 0 && (scale == 0 || dpi == (scale*96+50)/100)
			})
			g.wait("monitor layout", g.layout)
			height := box(g.c(203), false).height()
			require(height == (70*dpi+48)/96, "digest DPI")
			var font [23]int32
			require(api(gdi, "GetObjectW", message(g.c(201), 0x31), 92, uintptr(unsafe.Pointer(&font))) != 0 && font[0] == -((14*dpi+48)/96), "font DPI")
			seen[dpi] = true
			observations = append(observations, obj{"monitor": m, "dpi": dpi, "digestHeight": height, "fontHeight": font[0]})
		}
	}()
	result := obj{"monitors": monitors, "observations": observations, "perMonitorV2": true, "physicalDifferentDpiTransition": len(seen) > 1, "transitionSkipReason": nil}
	if len(seen) < 2 {
		result["transitionSkipReason"] = "no connected monitors with different DPI"
	}
	if g.options.contrast {
		result["highContrast"] = g.contrast()
	}
	return result
}
