package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var user = windows.NewLazySystemDLL("user32.dll")
var kernel = windows.NewLazySystemDLL("kernel32.dll")
var gdi = windows.NewLazySystemDLL("gdi32.dll")
var methods = map[string]*windows.LazyProc{}

// GUI operations run on one locked OS thread.
//
//go:uintptrescapes
func api(d *windows.LazyDLL, n string, a ...uintptr) uintptr {
	p := methods[n]
	if p == nil {
		p = d.NewProc(n)
		methods[n] = p
	}
	r, _, _ := p.Call(a...)
	return r
}

//go:uintptrescapes
func call(n string, a ...uintptr) uintptr { return api(user, n, a...) }

type rect struct{ left, top, right, bottom int32 }

func (r rect) width() int32  { return r.right - r.left }
func (r rect) height() int32 { return r.bottom - r.top }
func box(h uintptr, client bool) rect {
	var r rect
	method := "GetWindowRect"
	if client {
		method = "GetClientRect"
	}
	require(h != 0 && call(method, h, uintptr(unsafe.Pointer(&r))) != 0, method)
	return r
}
func child(h, id uintptr) uintptr { return call("GetDlgItem", h, id) }
func visible(h uintptr) bool      { return call("IsWindowVisible", h) != 0 }
func enabled(h uintptr) bool      { return call("IsWindowEnabled", h) != 0 }
func kind(h uintptr) string {
	var name [128]uint16
	call("GetClassNameW", h, uintptr(unsafe.Pointer(&name[0])), 128)
	return windows.UTF16ToString(name[:])
}
func pid(h uintptr) uint32 {
	var v uint32
	call("GetWindowThreadProcessId", h, uintptr(unsafe.Pointer(&v)))
	return v
}

type enumeration struct{ handles []uintptr }

var callback = windows.NewCallback(func(h uintptr, v *enumeration) uintptr { v.handles = append(v.handles, h); return 1 })

func enumerate(h uintptr) []uintptr {
	e := new(enumeration)
	if h == 0 {
		call("EnumWindows", callback, uintptr(unsafe.Pointer(e)))
	} else {
		call("EnumChildWindows", h, callback, uintptr(unsafe.Pointer(e)))
	}
	return e.handles
}

//go:uintptrescapes
func message(h, code uintptr, args ...uintptr) uintptr {
	var w, l, result uintptr
	if len(args) > 0 {
		w = args[0]
	}
	if len(args) > 1 {
		l = args[1]
	}
	if h == 0 || call("SendMessageTimeoutW", h, code, w, l, 3, 3000, uintptr(unsafe.Pointer(&result))) == 0 {
		panic(fmt.Sprintf("native request %#x to %d failed", code, h))
	}
	return result
}
func post(h, code uintptr) {
	require(h != 0 && call("PostMessageW", h, code, 0, 0) != 0, "native button post")
}
func text(h uintptr) string {
	b := make([]uint16, 32768)
	message(h, 13, uintptr(len(b)), uintptr(unsafe.Pointer(&b[0])))
	return windows.UTF16ToString(b)
}
func set(h uintptr, s string) {
	p, e := windows.UTF16PtrFromString(s)
	check(e)
	require(message(h, 12, 0, uintptr(unsafe.Pointer(p))) != 0, "native edit rejected text")
}
func themed(id uint32) bool {
	p, e := windows.OpenProcess(0x410, false, id)
	check(e)
	defer windows.CloseHandle(p)
	dll := windows.NewLazySystemDLL("psapi.dll")
	var modules [256]uintptr
	var needed uint32
	require(api(dll, "EnumProcessModules", uintptr(p), uintptr(unsafe.Pointer(&modules[0])), unsafe.Sizeof(modules), uintptr(unsafe.Pointer(&needed))) != 0 && needed <= uint32(unsafe.Sizeof(modules)), "owned module list")
	for _, m := range modules[:needed/8] {
		var path [32768]uint16
		if api(dll, "GetModuleFileNameExW", uintptr(p), m, uintptr(unsafe.Pointer(&path[0])), 32768) != 0 {
			s := strings.ToLower(windows.UTF16ToString(path[:]))
			if strings.Contains(s, "microsoft.windows.common-controls") && strings.HasSuffix(s, "comctl32.dll") {
				return true
			}
		}
	}
	return false
}

type gui struct {
	keyReceipts, paints, tips []obj
	root                      string
	pid                       uint32
	main                      uintptr
	done                      chan struct{}
	err                       error
	out, diag                 bytes.Buffer
	bounded                   bool
	options                   guiOptions
}

func (g *gui) path(n string) string   { return filepath.Join(g.root, n) }
func (g *gui) c(n uintptr) uintptr    { return child(g.main, n) }
func (g *gui) text(n uintptr) string  { return text(g.c(n)) }
func (g *gui) status() string         { return g.text(205) }
func (g *gui) hash() string           { return strings.ReplaceAll(g.text(203), "\r\n", "") }
func (g *gui) progress() int          { return int(message(g.c(213), 0x408)) }
func (g *gui) enabled(n uintptr) bool { return enabled(g.c(n)) }
func (g *gui) alive() bool {
	select {
	case <-g.done:
		return false
	default:
		return true
	}
}
func (g *gui) wait(label string, f func() bool, limit ...int) {
	n := 12
	if len(limit) > 0 {
		n = limit[0]
	}
	end := time.Now().Add(time.Duration(n) * time.Second)
	for !f() {
		require(time.Now().Before(end) && g.alive(), "GUI wait: "+label)
		time.Sleep(20 * time.Millisecond)
	}
}
func (g *gui) windows(name string) []uintptr {
	var list []uintptr
	for _, h := range enumerate(0) {
		if pid(h) == g.pid && visible(h) && (name == "" || kind(h) == name) {
			list = append(list, h)
		}
	}
	return list
}
func (g *gui) unique(name string) uintptr {
	var h uintptr
	g.wait(name, func() bool {
		list := g.windows(name)
		if len(list) != 1 {
			return false
		}
		h = list[0]
		return true
	})
	return h
}
func (g *gui) layout() bool {
	a := box(g.main, true)
	boxes := map[uintptr]rect{}
	left, right := a.right, int32(0)
	for id := uintptr(201); id <= 213; id++ {
		h := g.c(id)
		if h == 0 {
			return false
		}
		r := box(h, false)
		call("MapWindowPoints", 0, g.main, uintptr(unsafe.Pointer(&r)), 2)
		if r.left < 0 || r.top < 0 || r.right > a.right || r.bottom > a.bottom || r.width() <= 0 || r.height() <= 0 {
			return false
		}
		for other, p := range boxes {
			if visible(h) && visible(g.c(other)) && max(r.left, p.left) < min(r.right, p.right) && max(r.top, p.top) < min(r.bottom, p.bottom) {
				return false
			}
		}
		boxes[id] = r
		left = min(left, r.left)
		right = max(right, r.right)
	}
	dpi := int32(call("GetDpiForWindow", g.main))
	if g.bounded && (boxes[203].height() != (70*dpi+48)/96 || boxes[204].top-boxes[203].bottom > (24*dpi+48)/96) {
		return false
	}
	d := left - (a.right - right)
	return d >= -1 && d <= 1
}
func (g *gui) resize(w, h int) {
	require(call("SetWindowPos", g.main, 0, 0, 0, uintptr(w), uintptr(h), 0x16) != 0, "resize")
}
func (g *gui) dialog(button uintptr) uintptr { message(g.c(button), 0xf5); return g.unique("#32770") }
func (g *gui) cancel(button uintptr) {
	message(child(g.dialog(button), 2), 0xf5)
	g.wait("cancel dialog", func() bool { return len(g.windows("#32770")) == 0 })
}
func (g *gui) choose(button uintptr, path string, overwrite ...bool) {
	g.chooseDialog(g.dialog(button), path, len(overwrite) > 0 && overwrite[0], nil)
}
func (g *gui) chooseDialog(h uintptr, path string, overwrite bool, accept func(uintptr)) {
	edit := child(h, 1152)
	if kind(edit) != "Edit" {
		var list []uintptr
		if combo := child(h, 1148); combo != 0 {
			for _, v := range enumerate(combo) {
				if kind(v) == "Edit" {
					list = append(list, v)
				}
			}
		}
		if len(list) == 0 {
			for _, v := range enumerate(h) {
				if kind(v) == "Edit" && call("GetDlgCtrlID", v) == 1001 && kind(call("GetParent", v)) == "ComboBox" {
					list = append(list, v)
				}
			}
		}
		require(len(list) == 1, "missing filename edit")
		edit = list[0]
	}
	set(edit, path)
	if accept != nil {
		accept(h)
	} else {
		post(child(h, 1), 0xf5)
	}
	if overwrite {
		var yes uintptr
		g.wait("overwrite confirmation", func() bool {
			var list []uintptr
			for _, popup := range g.windows("#32770") {
				if v := child(popup, 6); v != 0 {
					list = append(list, v)
					continue
				}
				for _, v := range enumerate(popup) {
					if kind(v) == "Button" {
						s, _, _ := strings.Cut(strings.ReplaceAll(text(v), "&", ""), "(")
						s = strings.TrimSpace(s)
						if s == "예" || strings.EqualFold(s, "yes") {
							list = append(list, v)
						}
					}
				}
			}
			if len(list) != 1 {
				return false
			}
			yes = list[0]
			return true
		})
		post(yes, 0xf5)
	}
	g.wait("accept dialog", func() bool { return len(g.windows("#32770")) == 0 })
}
func (g *gui) exit(timeout int) {
	select {
	case <-g.done:
		check(g.err)
	case <-time.After(time.Duration(timeout) * time.Second):
		panic("window did not exit")
	}
	require(g.out.Len()+g.diag.Len() == 0, "unexpected CLI output")
}
func init() { runGUI = verifyGUI }
func verifyGUI(image string, options guiOptions) obj {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	previous := call("SetThreadDpiAwarenessContext", ^uintptr(3))
	require(previous != 0, "physical DPI context")
	defer call("SetThreadDpiAwarenessContext", previous)
	g := &gui{root: temp(), done: make(chan struct{}), options: options}
	defer os.RemoveAll(g.root)
	stop := g.launch(image)
	defer stop()
	g.main = g.unique("FairyHashWindow")
	require(themed(g.pid), "expected Common Controls v6")
	require(text(g.main) == "Fairy Hash" && !g.enabled(204) && !g.enabled(208), "initial title/save state")
	g.wait("initial layout", g.layout)
	g.bounded = true
	r := g.run()
	g.exit(12)
	r["ok"] = true
	r["processExited"] = true
	return r
}
func (g *gui) run() obj {
	if g.options.slowIO {
		return g.slowIO()
	}
	if g.options.slowSave != "" {
		return g.slowSave(g.options.slowSave)
	}
	if g.options.changes {
		return g.changes()
	}
	if mode := g.options.usability; mode != "" {
		r := obj{"verification": "actual-win32-hash-usability"}
		if mode == "narrator" {
			r["narrator"] = g.narrator()
		}
		if mode == "keyboard" || mode == "all" {
			r["keyboard"] = g.keyboard()
		}
		if mode == "accessibility" || mode == "all" {
			r["accessibility"] = g.accessibility()
		}
		if mode == "display" || mode == "all" {
			r["display"] = g.display()
		}
		message(g.main, 16)
		return r
	}
	if !g.options.jobOnly {
		return g.dialogs()
	}
	files := g.files()
	job := g.job()
	message(g.main, 16)
	return obj{"verification": "actual-win32-hash-job", "largeJob": job, "fileActions": files, "pixelInspection": false, "physicalInput": false, "privateAutomationProtocol": false}
}
func init() { changeGuard = changeCLI }
