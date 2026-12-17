package main

import (
	"bytes"
	"fmt"
	"os/exec"
	"slices"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func init() { distribution = verifyDistribution }

type rect struct{ Left, Top, Right, Bottom int32 }
type threadInfo struct {
	Size, Flags                               uint32
	Active, Focus, Capture, Menu, Move, Caret uintptr
	CaretRect                                 rect
}

func verifyDistribution(image, launch string) obj {
	b := read(image)
	m := inspect(image, b)
	for _, list := range m["imports"].(map[string][]string) {
		for _, name := range []string{"PeekNamedPipe", "ReadFile", "SetTimer", "KillTimer", "ImmGetOpenStatus", "ImmGetConversionStatus", "GetMessageExtraInfo"} {
			require(!slices.Contains(list, name), "diagnostic import: "+name)
		}
	}
	for _, s := range []string{"fairyc.win32-example-control/v1", "dpi-test\t", "--automation-stdio", "--smoke"} {
		marker := []byte(s)
		if s[0] == '-' {
			marker = nil
			for _, c := range []byte(s) {
				marker = append(marker, c, 0)
			}
		}
		require(!bytes.Contains(b, marker), "diagnostic protocol retained")
	}
	defer physical()()
	var args []string
	var flag any
	if launch != "" {
		require(launch == "smoke" || launch == "automation-stdio", "unexpected launch flag")
		flag = "--" + launch
		args = []string{flag.(string)}
	}
	cmd := exec.Command(image, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	in, e := cmd.StdinPipe()
	check(e)
	defer in.Close()
	check(cmd.Start())
	done := make(chan struct{})
	var err error
	go func() { err = cmd.Wait(); close(done) }()
	defer func() {
		select {
		case <-done:
		default:
			cmd.Process.Kill()
			<-done
		}
	}()
	pid := uint32(cmd.Process.Pid)
	var events []obj
	wait := func(label string, ok func() bool) {
		deadline := time.Now().Add(5 * time.Second)
		for !ok() {
			select {
			case <-done:
				panic(fmt.Sprintf("%s: process exited %v", label, err))
			case <-time.After(30 * time.Millisecond):
			}
			require(time.Now().Before(deadline), fmt.Sprintf("%s: %v", label, events))
		}
	}
	var h uintptr
	wait("owned window", func() bool { h = find(pid); return h != 0 })
	thread := call("GetWindowThreadProcessId", h, 0)
	focus := func() uintptr {
		var v threadInfo
		v.Size = uint32(unsafe.Sizeof(v))
		require(call("GetGUIThreadInfo", thread, uintptr(unsafe.Pointer(&v))) != 0, "focus query")
		return v.Focus
	}
	child := func(n uintptr) uintptr { return call("GetDlgItem", h, n) }
	edit, apply, result := child(201), child(202), child(203)
	text := func(target uintptr) string {
		var buf [256]uint16
		message(target, 13, 256, uintptr(unsafe.Pointer(&buf[0])))
		return windows.UTF16ToString(buf[:])
	}
	set := func(s string) {
		p, e := windows.UTF16PtrFromString(s)
		check(e)
		require(message(edit, 12, 0, uintptr(unsafe.Pointer(p))) != 0, "edit text")
	}
	key := func(method string, strokes ...byte) {
		before := focus()
		t := keyboard(pid, method, 0, strokes)
		time.Sleep(80 * time.Millisecond)
		t.receipt["focusBefore"] = before
		t.receipt["focusAfter"] = nil
		if method != "escape" {
			t.receipt["focusAfter"] = focus()
		}
		events = append(events, t.receipt)
	}
	require(text(h) == "Fairy C - Win32" && edit != 0 && apply != 0 && result != 0, "missing controls")
	require(message(h, 0x8001, 0, 0) == 0, "private probe enabled")
	wait("initial focus", func() bool { return focus() == edit })
	const sample = `제로디 "배포" \ Ω`
	set(sample)
	message(apply, 0xf5, 0, 0)
	wait("Apply", func() bool { return text(result) == "Result: "+sample })
	if focus() == apply {
		key("tab")
	}
	wait("input focus", func() bool { return focus() == edit })
	key("enter")
	wait("Enter", func() bool { return text(child(204)) == "WM_KEYDOWN: Enter" })
	key("tab")
	wait("Tab", func() bool { return focus() == apply })
	key("shift-tab")
	wait("Shift+Tab", func() bool { return focus() == edit })
	hangul := func() { set(""); key("ime-strokes", []byte("GKSRMF")...) }
	hangul()
	wait("two-set input", func() bool { s := text(edit); return s == "gksrmf" || s == "한글" })
	toggled := text(edit) == "gksrmf"
	if toggled {
		key("ime-strokes", 21)
		hangul()
		wait("Hangul", func() bool { return text(edit) == "한글" })
	}
	key("enter")
	time.Sleep(200 * time.Millisecond)
	require(text(result) == "Result: "+sample && focus() == edit, "IME Enter conflict")
	key("enter")
	wait("IME completion", func() bool { return text(result) == "Result: 한글" })
	if toggled {
		key("ime-strokes", 21)
	}
	require(call("SetWindowPos", h, 0, 0, 0, 800, 480, 0x16) != 0, "resize")
	dpi := int32(call("GetDpiForWindow", h))
	scale := func(v int32) int32 { return (v*dpi + 48) / 96 }
	var c rect
	require(call("GetClientRect", h, uintptr(unsafe.Pointer(&c))) != 0, "client area")
	want := [4]int32{scale(16), scale(44), max(scale(320), c.Right) - scale(132), scale(28)}
	wait("layout", func() bool {
		var r rect
		require(call("GetWindowRect", edit, uintptr(unsafe.Pointer(&r))) != 0, "input bounds")
		call("MapWindowPoints", 0, h, uintptr(unsafe.Pointer(&r)), 2)
		return [4]int32{r.Left, r.Top, r.Right - r.Left, r.Bottom - r.Top} == want
	})
	key("escape")
	select {
	case <-done:
		check(err)
	case <-time.After(5 * time.Second):
		panic("Escape timeout")
	}
	require(stdout.Len()+stderr.Len() == 0, "diagnostic output")
	return obj{"ok": true, "verification": "external-win32-distribution", "imageSha256": m["sha256"], "fileBytes": len(b), "launchFlag": flag, "diagnosticImportsAbsent": true, "privateProbeAbsent": true, "pipeOutputBytes": 0, "input": "한글", "resizedInput": want, "desktopInput": events, "processExited": true}
}
