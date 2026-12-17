package main

import (
	"reflect"
	"strings"
)

func (s *session) keyboardCheck() obj {
	press := func(key, focus string) obj { return s.add(s.key(key, focus)) }
	empty := press("enter", "input")
	require(n(empty, "keyAction") == 1 && n(empty, "clicks") == 1 && empty["result"] == "Enter a message first." && empty["status"] == "WM_KEYDOWN: Enter (empty input)", "Enter did not run Fairy empty-input policy exactly once")
	const sample = "키보드로 Fairy 실행 Ω"
	edited := s.request("input\t" + sample)
	a := press("enter", "input")
	require(n(a, "keyAction") == 1 && n(a, "clicks") == 2 && same(a, edited, "edits") && a["input"] == sample && a["result"] == "Result: "+sample && a["status"] == "WM_KEYDOWN: Enter", "Enter did not apply Unicode input through Fairy exactly once")
	ignored := press("ctrl-enter", "input")
	require(n(ignored, "keyAction") == 0 && sameData(ignored, a), "modified Enter must leave application state unchanged")
	button := press("enter", "apply")
	require(n(button, "keyAction") == 1 && n(button, "clicks") == 3 && same(button, a, "result"), "Enter on button")
	require(reflect.DeepEqual(s.request("state"), without(button, "desktopInput")), "duplicate keyboard action")
	close := press("escape", "input")
	require(close["closed"] == true && n(close, "keyAction") == 3 && !s.alive(), "Escape did not follow Fairy close policy and exit 0")
	return s.report("win32-keyboard")
}
func (s *session) deniedEscape() {
	for _, bad := range []string{"arm-key\t0\t201", "arm-key\t13\t999", "arm-key\t27junk\t201"} {
		require(s.wire(bad)["ok"] == false, "invalid arm accepted")
	}
	require(reflect.DeepEqual(s.request("state"), s.initial), "arm changed state")
	for _, focus := range []string{"input", "apply"} {
		v := s.key("escape", focus)
		require(v["closed"] == false && n(v, "keyAction") == 3 && s.alive(), "Escape denial")
	}
	edited := s.request("input\tafter Escape denial")
	a := s.key("enter", "input")
	require(n(a, "clicks") == 1 && same(a, edited, "edits") && a["result"] == "Result: after Escape denial" && n(s.request("state"), "clicks") == 1, "lost interaction after denial")
}
func (s *session) focusCheck() obj {
	const sample = "포커스 이동 Fairy Ω"
	base := s.request("input\t" + sample)
	for i, k := range []string{"tab", "tab", "shift-tab", "shift-tab", "ctrl-tab", "tab"} {
		focus := "keep"
		if i == 0 {
			focus = "input"
		}
		v := s.add(s.key(k, focus))
		require(n(v, "focus") == []int{202, 201, 202, 201, 201, 202}[i] && n(v, "keyAction") == []int{4, 4, 4, 4, 0, 4}[i], "Tab focus policy did not apply Fairy target: "+k)
		require(sameData(v, base) && reflect.DeepEqual(s.request("state"), without(v, "desktopInput")), "Tab changed state or focus")
	}
	a := s.add(s.key("enter", "keep"))
	require(n(a, "keyFocus") == 202 && n(a, "clicks") == 1 && a["result"] == "Result: "+sample, "Enter after navigation")
	require(s.add(s.key("escape", "keep"))["closed"] == true && !s.alive(), "Escape after navigation")
	return s.report("win32-focus")
}
func hangul(v obj) bool {
	ime := sub(v, "ime")
	return ime["open"] == true && n(ime, "conversion")&1 != 0
}
func imeCheck(image string) obj {
	var rows []obj
	for _, key := range []string{"enter", "escape", "tab", "focus-loss"} {
		func() {
			s := open(image)
			defer s.finish()
			require(n(sub(s.initial, "ime"), "language") == 1042, "actual Korean layout required")
			initial := hangul(s.initial)
			if !initial {
				require(hangul(s.ime(21)), "could not enter Hangul mode")
			}
			typed := s.ime([]byte("GKSRMF")...)
			ime := sub(typed, "ime")
			require(ime["composing"] == true, "missing Hangul composition")
			row := obj{"shortcut": key, "typed": typed}
			if key == "focus-loss" {
				applied := s.key("enter", "apply")
				returned := s.key("enter", "input")
				require(n(applied, "clicks") == 1 && n(returned, "clicks") == 2 && n(returned, "keyFlags") == 0 && returned["result"] == "Result: 한글", "stale IME after focus loss")
				row["applied"] = applied
				row["returned"] = returned
			} else {
				require(typed["input"] == "한글" && ime["composition"] == "글" && n(ime, "starts") > 0 && n(ime, "updates") > 0, "two-set composition")
				revised := s.ime(8)
				require(revised["input"] == "한그" && sub(revised, "ime")["composition"] == "그", "physical Backspace")
				rebuilt := s.ime('F')
				require(rebuilt["input"] == "한글" && sub(rebuilt, "ime")["composing"] == true, "rebuild Hangul")
				v := s.key(key, "keep")
				require(v["closed"] != true && n(v, "clicks") == 0 && n(v, "focus") == 201 && n(v, "keyAction") == 0 && n(v, "keyFlags") == 32, "IME shortcut executed an application action during composition: "+key)
				require(v["input"] == "한글" || key == "escape" && v["input"] == "한", "committed text changed")
				require(sub(v, "ime")["composing"] == false && n(sub(v, "ime"), "ends") > n(sub(rebuilt, "ime"), "ends"), "composition incomplete")
				var second obj
				if key != "escape" {
					second = s.key(key, "keep")
					if key == "enter" {
						require(n(second, "clicks") == 1 && second["result"] == "Result: 한글", "Enter after IME")
					} else {
						require(n(second, "focus") == 202 && n(second, "keyAction") == 4, "Tab after IME")
					}
				}
				row["revised"] = revised
				row["rebuilt"] = rebuilt
				row["compositionKey"] = v
				row["applicationKey"] = second
			}
			if !initial {
				require(!hangul(s.ime(21)), "IME mode not restored")
			}
			v := s.key("escape", "keep")
			require(v["closed"] == true && !s.alive(), "IME close")
			row["closeReply"] = v
			rows = append(rows, row)
		}()
	}
	return obj{"ok": true, "verification": "actual-korean-ime", "observations": rows, "inputMethod": "physical-two-set-keys", "syntheticComposition": false, "processExited": true}
}
func (s *session) controls() obj {
	ready := s.add(s.initial)
	req := func(line string) obj { return s.add(s.request(line)) }
	require(ready["schema"] == "fairyc.win32-example-control/v1" && ready["ok"] == true && ready["title"] == "Fairy C - Win32" && ready["visible"] == true && n(ready, "clicks") == 0 && n(ready, "edits") == 0 && ready["input"] == "", "initial controls")
	empty := req("click")
	require(n(empty, "clicks") == 1 && n(empty, "edits") == 0 && empty["result"] == "Enter a message first.", "empty click")
	const sample = `제로디 Win32 "입력" \ Ω`
	edit := func(text string, last obj, count int) obj {
		v := req("input\t" + text)
		require(v["input"] == text && n(v, "edits") == count && same(v, last, "clicks", "result") && v["status"] == "WM_COMMAND: EN_CHANGE", "edit notification")
		return v
	}
	edited := edit(sample, empty, 1)
	a := req("click")
	require(n(a, "clicks") == 2 && same(a, edited, "edits") && a["result"] == "Result: "+sample && a["status"] == "WM_COMMAND: BN_CLICKED", "click notification")
	long := strings.Repeat("x", 127)
	replaced := edit(long, a, 2)
	bounded := req("click")
	require(bounded["result"] == "Result: "+long && same(bounded, replaced, "edits"), "bounded input")
	for _, bad := range []string{"unknown", "input\t" + long + "x", "input\t\xff", "input\tbad\x00text", strings.Repeat("x", 1200)} {
		require(s.wire(bad)["ok"] == false, "invalid command")
	}
	require(reflect.DeepEqual(req("state"), bounded), "state mutation")
	cleared := edit("", bounded, 3)
	v := req("click")
	require(v["result"] == "Enter a message first." && same(v, cleared, "edits"), "cleared click")
	require(req("close")["closed"] == true, "GUI close")
	s.wait()
	r := s.report("real-win32-controls")
	r["rejectedNativeCommands"] = 5
	return r
}
