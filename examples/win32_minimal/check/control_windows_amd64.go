package main

import (
	"os"
	"reflect"
	"runtime"
	"slices"
)

func init() { control = runControl }
func runControl(image, mode string) obj {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if mode == "verify-ime" {
		return imeCheck(image)
	}
	if mode == "verify-desktop-close" {
		var rows []obj
		for _, method := range []string{"close-button", "alt-f4"} {
			func() {
				s := open(image)
				defer s.finish()
				s.request("input\tFairy desktop close")
				require(s.request("click")["result"] == "Result: Fairy desktop close", "close setup")
				reply := s.desktopClose(method, nil)
				require(reply["closed"] == true && !s.alive(), "close failed")
				rows = append(rows, reply)
			}()
		}
		return obj{"ok": true, "verification": "win32-desktop-close", "observations": rows, "processExited": true}
	}
	s := open(image)
	defer s.finish()
	switch mode {
	case "verify":
		return s.controls()
	case "verify-keyboard":
		return s.keyboardCheck()
	case "verify-focus":
		return s.focusCheck()
	case "verify-resize", "verify-dpi":
		return s.resize(mode == "verify-dpi")
	case "verify-drag":
		s.request("input\t드래그 중에도 Fairy Ω")
		require(s.request("click")["result"] == "Result: 드래그 중에도 Fairy Ω", "drag setup")
		r := s.drag()
		edit := s.request("input\t드래그 완료")
		a := s.request("click")
		require(n(edit, "edits") == 2 && n(a, "clicks") == 2 && a["result"] == "Result: 드래그 완료", "drag interaction")
		s.closeGUI()
		r["processExited"] = true
		return r
	case "deny-escape":
		s.deniedEscape()
	case "deny-close":
		for range 2 {
			require(reflect.DeepEqual(s.request("close"), obj{"ok": true, "closed": false}) && reflect.DeepEqual(s.request("state"), s.initial) && s.alive(), "close denial")
		}
		v := s.request("input\tafter declined close")
		require(n(v, "edits") == 1 && v["status"] == "WM_COMMAND: EN_CHANGE", "close denial edit")
		a := s.request("click")
		require(n(a, "clicks") == 1 && a["result"] == "Result: after declined close", "close denial click")
		if os.Getenv("FAIRYC_RUN_DESKTOP_INTEGRATION") == "1" {
			for _, method := range []string{"close-button", "alt-f4"} {
				d := s.desktopClose(method, nil)
				require(d["closed"] == false && d["systemClose"] == true && sub(d, "desktopInput")["method"] == method, "desktop close denial")
				require(reflect.DeepEqual(without(s.request("state"), "focus"), without(a, "focus")) && s.alive(), "desktop denial state")
			}
			require(n(s.request("input\tafter desktop close denial"), "edits") == 2, "desktop denial edit")
			a = s.request("click")
			require(n(a, "clicks") == 2 && a["result"] == "Result: after desktop close denial", "desktop denial click")
		}
	case "mouse-target":
		var transitions []string
		v := s.desktopClose("close-button", &transitions)
		require(v["closed"] == true && !s.alive() && slices.Equal(transitions, []string{"press", "release"}), "cursor perturbations")
		return obj{"ok": true, "verification": "win32-mouse-target", "perturbations": transitions, "observation": v}
	case "":
		serve(s.initial, func(v obj, line string) obj {
			switch line {
			case "key":
				return s.key(v["key"].(string), v["focus"].(string))
			case "ime-strokes":
				return s.ime(v["keys"].([]byte)...)
			case "close-button", "alt-f4":
				return s.desktopClose(line, nil)
			case "drag-resize":
				return s.drag()
			}
			return s.wire(line)
		})
	default:
		panic("invalid mode")
	}
	return nil
}
