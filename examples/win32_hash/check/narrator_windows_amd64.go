package main

import (
	"golang.org/x/sys/windows"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unsafe"
)

func readerPath() string {
	dir, e := windows.GetSystemDirectory()
	check(e)
	return filepath.Join(dir, "Narrator.exe")
}
func (g *gui) narrator() obj {
	require(targetDesktop != "" && strings.HasPrefix(inputName(), "FairyHashVerify-"), "isolated desktop required")
	result := obj{"screenReader": "Windows Narrator", "speechHistoryTested": false, "launchAttempted": true, "started": false, "audioRecorded": false, "observations": []obj{}}
	p, e := startOwned(g.root, targetDesktop, 0, readerPath())
	if e == windows.ERROR_ELEVATION_REQUIRED {
		result["launchWinError"] = 740
		result["skipReason"] = "Windows refused UIAccess Narrator via CreateProcess on the isolated desktop (740); speech was not tested"
		return result
	}
	check(e)
	defer func() { p.stop(); result["ownedNarratorStopped"] = true }()
	result["started"] = true
	time.Sleep(2 * time.Second)
	readerRunning(p.Process)
	phrase := func(label string) string {
		g.activate(g.main)
		time.Sleep(2 * time.Second)
		emptyClipboard()
		g.chord(g.main, 45, 17, 88)
		var s string
		g.wait("Narrator last phrase", func() bool {
			if call("IsClipboardFormatAvailable", 13) == 0 {
				return false
			}
			s = clipboardText()
			return s != ""
		})
		result["observations"] = append(result["observations"].([]obj), obj{"step": label, "spoken": s})
		return s
	}
	initial := phrase("focused Open")
	require(strings.Contains(initial, "파일") && strings.Contains(initial, "열기"), "Narrator focused Open")
	path := filepath.Join(g.root, "내레이터-입력.txt")
	save(path, []byte("abc"))
	g.choose(202, path)
	g.wait("Narrator fixture", func() bool { return g.enabled(204) })
	require(strings.Contains(phrase("hash completion live region"), "계산 완료"), "Narrator completion")
	result["speechHistoryTested"] = true
	result["receipts"] = g.keyReceipts
	return result
}
func readerRunning(h windows.Handle) {
	status, e := windows.WaitForSingleObject(h, 0)
	check(e)
	require(status == uint32(windows.WAIT_TIMEOUT), "Narrator exited early")
}
func shellNarrator() obj {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	snapshot, e := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	check(e)
	defer windows.CloseHandle(snapshot)
	var item windows.ProcessEntry32
	item.Size = uint32(unsafe.Sizeof(item))
	for e = windows.Process32First(snapshot, &item); e == nil; e = windows.Process32Next(snapshot, &item) {
		require(!strings.EqualFold(windows.UTF16ToString(item.ExeFile[:]), "Narrator.exe"), "Narrator already running")
	}
	require(e == windows.ERROR_NO_MORE_FILES, "process inventory")
	hr(api(ole, "CoInitializeEx", 0, 6))
	defer api(ole, "CoUninitialize")
	var info struct {
		size, mask                 uint32
		window                     uintptr
		verb, file, params, dir    *uint16
		show                       int32
		instance, list, class, key uintptr
		hotkey                     uint32
		icon                       uintptr
		process                    windows.Handle
	}
	info.size = uint32(unsafe.Sizeof(info))
	info.mask = 0x540
	info.verb = wide("open")
	info.file = wide(readerPath())
	require(api(windows.NewLazySystemDLL("shell32.dll"), "ShellExecuteExW", uintptr(unsafe.Pointer(&info))) != 0 && info.process != 0, "normal shell Narrator launch")
	defer windows.CloseHandle(info.process)
	defer stopProcess(info.process)
	id, e := windows.GetProcessId(info.process)
	check(e)
	time.Sleep(3 * time.Second)
	readerRunning(info.process)
	return obj{"ok": true, "method": "ShellExecuteExW/open", "runas": false, "pid": id, "ownedNarratorStopped": true}
}
