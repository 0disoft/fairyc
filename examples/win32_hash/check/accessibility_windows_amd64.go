package main

import (
	"fmt"
	"golang.org/x/sys/windows"
	"math"
	"os"
	"slices"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var cycles = [][]int{{201, 203, 214, 217, 202}, {217, 214, 203, 201, 202}, {201, 203, 214, 217, 208, 204, 202}, {204, 208, 217, 214, 203, 201, 202}, {201, 203, 212}, {203, 201, 212}}

func (g *gui) keyboard() obj {
	g.activate(g.main)
	g.wait("Open focus", func() bool { return g.focus() == 202 })
	var trace []int
	cycle := func(reverse bool, ids []int) {
		keys := []int{9}
		if reverse {
			keys = []int{16, 9}
		}
		for _, id := range ids {
			g.chord(g.main, keys...)
			g.wait("keyboard focus", func() bool { require(call("GetForegroundWindow") == g.main, "lost foreground"); return g.focus() == id })
			trace = append(trace, id)
		}
	}
	cycle(false, cycles[0])
	cycle(true, cycles[1])
	choose := func(p string) {
		g.chooseDialog(g.unique("#32770"), p, false, func(h uintptr) { g.chord(h, 18, 78); g.chord(h, 13) })
	}
	p := g.path("키보드-입력&.txt")
	save(p, []byte("abc"))
	hash := digest([]byte("abc"))
	g.chord(g.main, 13)
	choose(p)
	g.ready([]byte("abc"))
	cycle(false, cycles[2])
	cycle(true, cycles[3])
	preserveClipboard(func() {
		cycle(false, cycles[2][:5])
		copy := func(keys ...int) {
			g.chord(g.main, keys...)
			g.wait("keyboard copy", func() bool { return g.status() == "✓ 해시 복사 완료" && clipboardText() == hash })
		}
		copy(13)
		cycle(true, []int{217, 214, 203})
		copy(18, 67)
	})
	out := g.path("키보드-보고서.json")
	g.chord(g.main, 18, 83)
	choose(out)
	g.wait("Alt+S", func() bool { return g.status() == "✓ 결과 저장 완료" && g.enabled(204) })
	matches(read(out), expected(g.text(201), 3, hash))
	for i := 0; i < 6 && g.focus() != 204; i++ {
		g.chord(g.main, 9)
		time.Sleep(50 * time.Millisecond)
	}
	require(g.focus() == 204, "Save missing from tab cycle")
	g.chord(g.main, 13)
	g.chord(g.unique("#32770"), 27)
	g.wait("Escape", func() bool { return len(g.windows("#32770")) == 0 })
	large := g.path("keyboard-cancel.bin")
	fixtureFile(large, 256)
	for _, keys := range [][]int{{13}, {18, 88}} {
		g.chord(g.main, 18, 79)
		choose(large)
		g.wait("Cancel focus", func() bool { return visible(g.c(212)) && g.focus() == 212 })
		cycle(false, cycles[4])
		cycle(true, cycles[5])
		g.chord(g.main, keys...)
		g.wait("Open restored", func() bool { return g.enabled(202) })
		require(g.alive() && strings.HasPrefix(g.status(), "취소됨"), "keyboard cancellation")
	}
	return obj{"actualSendInput": true, "focusTrace": trace, "shortcuts": []string{"Alt+O", "Alt+C", "Alt+S", "Alt+X"}, "enterButtons": []string{"Open", "Copy", "Save", "Cancel"}, "receipts": g.keyReceipts}
}

type com struct{ vt *[22]uintptr }

func hr(result uintptr) {
	if int32(result) < 0 {
		panic(fmt.Sprintf("UI Automation HRESULT %#x", uint32(result)))
	}
}

//go:uintptrescapes
func (c *com) invoke(method int, args ...uintptr) {
	a := append([]uintptr{uintptr(unsafe.Pointer(c))}, args...)
	status, _, _ := syscall.SyscallN(c.vt[method], a...)
	hr(status)
}
func (c *com) release() {
	if c != nil {
		c.invoke(2)
	}
}

var automation = windows.NewLazySystemDLL("oleaut32.dll")

func (c *com) property(id uintptr) any {
	var v struct {
		kind        uint16
		reserved    [3]uint16
		data, extra uint64
	}
	defer api(automation, "VariantClear", uintptr(unsafe.Pointer(&v)))
	c.invoke(10, id, uintptr(unsafe.Pointer(&v)))
	switch v.kind {
	case 8:
		p := *(**uint16)(unsafe.Pointer(&v.data))
		if p == nil {
			return ""
		}
		return windows.UTF16PtrToString(p)
	case 3:
		return int(int32(v.data))
	case 11:
		return uint16(v.data) != 0
	case 5:
		return math.Float64frombits(v.data)
	}
	return nil
}
func (g *gui) inspect() ([]obj, map[string]obj) {
	hr(api(ole, "CoInitializeEx", 0, 0))
	defer api(ole, "CoUninitialize")
	cls, e := windows.GUIDFromString("{ff48dba4-60ef-4201-aa87-54103eef594e}")
	check(e)
	iid, e := windows.GUIDFromString("{30cbe57d-d9d0-452a-ab13-7ac5ac4825ee}")
	check(e)
	var client, root, condition, list *com
	hr(api(ole, "CoCreateInstance", uintptr(unsafe.Pointer(&cls)), 0, 1, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&client))))
	defer client.release()
	client.invoke(6, g.main, uintptr(unsafe.Pointer(&root)))
	defer root.release()
	require(root.property(30002) == int(g.pid), "UIA root PID")
	client.invoke(21, uintptr(unsafe.Pointer(&condition)))
	defer condition.release()
	root.invoke(6, 4, uintptr(unsafe.Pointer(condition)), uintptr(unsafe.Pointer(&list)))
	defer list.release()
	var count int32
	list.invoke(3, uintptr(unsafe.Pointer(&count)))
	ids := map[string]uintptr{"id": 30011, "name": 30005, "type": 30003, "enabled": 30010, "focusable": 30009, "focused": 30008, "accessKey": 30007, "value": 30045, "readOnly": 30046, "valuePattern": 30043, "rangePattern": 30033, "rangeValue": 30047, "rangeMin": 30049, "rangeMax": 30050, "liveSetting": 30135}
	var rows []obj
	byID := map[string]obj{}
	for i := range count {
		func() {
			var control *com
			list.invoke(4, uintptr(i), uintptr(unsafe.Pointer(&control)))
			defer control.release()
			if control.property(30002) != int(g.pid) {
				return
			}
			row := obj{}
			for k, id := range ids {
				row[k] = control.property(id)
			}
			rows = append(rows, row)
			byID[fmt.Sprint(row["id"])] = row
		}()
	}
	return rows, byID
}
func (g *gui) accessibility() obj {
	var events []obj
	hook := call("SetWinEventHook", 0x8019, 0x8019, 0, windows.NewCallback(func(h, ev, hwnd uintptr, object, child int32, thread, ticks uint32) uintptr {
		if hwnd == g.c(205) && object == -4 && child == 0 {
			events = append(events, obj{"event": ev, "text": text(hwnd)})
		}
		return 0
	}), uintptr(g.pid), 0, 0)
	require(hook != 0, "status observer")
	defer func() { require(call("UnhookWinEvent", hook) != 0, "release status observer") }()
	drain := func() {
		var m [8]uintptr
		p := uintptr(unsafe.Pointer(&m))
		for call("PeekMessageW", p, 0, 0, 0, 1) != 0 {
			call("TranslateMessage", p)
			call("DispatchMessageW", p)
		}
	}
	event := func(prefix string) {
		g.wait("status event "+prefix, func() bool {
			drain()
			return slices.ContainsFunc(events, func(r obj) bool { return strings.HasPrefix(r["text"].(string), prefix) })
		})
	}
	orders := obj{}
	order := func(i int) {
		control := g.c(202)
		if i >= 4 {
			control = g.c(212)
		}
		var ids []int
		for range cycles[i] {
			control = call("GetNextDlgTabItem", g.main, control, uintptr(i%2))
			ids = append(ids, int(call("GetDlgCtrlID", control)))
		}
		require(slices.Equal(ids, cycles[i]), "native tab order")
		orders[[]string{"initial", "initialReverse", "completed", "completedReverse", "busy", "busyReverse"}[i]] = ids
	}
	controls, a := g.inspect()
	order(0)
	order(1)
	for k, t := range map[string]int{"202": 50000, "201": 50004, "203": 50004, "214": 50004, "213": 50012} {
		require(a[k]["type"] == t && a[k]["name"].(string) != "", "role/name "+k)
	}
	for _, k := range []string{"201", "203", "214"} {
		require(a[k]["valuePattern"] == true && a[k]["readOnly"] == (k != "214"), "value pattern "+k)
	}
	require(a["214"]["enabled"] == true && a["213"]["rangePattern"] == true && a["213"]["rangeMin"] == 0.0 && a["213"]["rangeMax"] == 100.0, "accessible input/range")
	for k, key := range map[string]string{"202": "Alt+o", "204": "Alt+s", "208": "Alt+c"} {
		require(strings.EqualFold(a[k]["accessKey"].(string), key), "shortcut "+key)
	}
	require(a["204"]["enabled"] == false && a["208"]["enabled"] == false, "initial actions")
	p := g.path("접근성-파일.txt")
	save(p, []byte("abc"))
	g.choose(202, p)
	g.ready([]byte("abc"))
	complete, a := g.inspect()
	require(a["201"]["value"] == p && strings.ReplaceAll(a["203"]["value"].(string), "\r\n", "") == digest([]byte("abc")), "accessible values")
	require(a["213"]["rangeValue"] == 100.0 && a["204"]["enabled"] == true && a["208"]["enabled"] == true && a["205"]["liveSetting"] == 1, "accessible completion")
	event("✓ 계산 완료")
	func() {
		acquireClipboard(0)
		defer call("CloseClipboard")
		message(g.c(208), 0xf5)
		g.wait("copy failure", func() bool { return strings.HasPrefix(g.status(), "복사 실패") })
	}()
	event("복사 실패")
	_, a = g.inspect()
	require(a["205"]["liveSetting"] == 2, "assertive error")
	order(2)
	order(3)
	large := g.path("accessible-busy.bin")
	save(large, nil)
	check(os.Truncate(large, 256<<20))
	g.choose(202, large)
	g.wait("busy", func() bool { return visible(g.c(212)) })
	busy, a := g.inspect()
	require(a["212"]["enabled"] == true && a["212"]["name"].(string) != "" && strings.EqualFold(a["212"]["accessKey"].(string), "alt+x"), "Cancel accessibility")
	for _, k := range []string{"204", "208", "214", "217"} {
		require(a[k]["enabled"] == false, "busy control "+k)
	}
	require(a["205"]["liveSetting"] == 0, "busy announcements")
	drain()
	before := len(events)
	for end := time.Now().Add(250 * time.Millisecond); time.Now().Before(end); {
		time.Sleep(20 * time.Millisecond)
		drain()
	}
	require(before == len(events) && visible(g.c(212)), "unexpected progress announcements")
	order(4)
	order(5)
	message(g.c(212), 0xf5)
	g.wait("cancel", func() bool { return g.enabled(202) })
	event("취소됨")
	return obj{"ok": true, "processId": g.pid, "controls": controls, "provider": "native-IUIAutomation", "completed": complete, "busy": busy, "screenReaderVoiceTested": false, "nativeTabOrders": orders, "nativeOrderIsPhysicalInput": false, "statusLiveEvents": events, "progressAnnouncementsSuppressed": true}
}
