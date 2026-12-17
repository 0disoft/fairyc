package main

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unsafe"
)

var targetDesktop string

func objectName(h uintptr) string {
	var b [256]uint16
	var n uint32
	require(h != 0 && call("GetUserObjectInformationW", h, 2, uintptr(unsafe.Pointer(&b)), unsafe.Sizeof(b), uintptr(unsafe.Pointer(&n))) != 0, "desktop name")
	return windows.UTF16ToString(b[:])
}
func inputName() string {
	h := call("OpenInputDesktop", 0, 0, 0x101)
	require(h != 0, "input desktop")
	defer call("CloseDesktop", h)
	return objectName(h)
}
func openDesktop(s string) uintptr {
	h := call("OpenDesktopW", uintptr(unsafe.Pointer(wide(s))), 0, 0, 0x101)
	require(h != 0, "open desktop")
	return h
}
func emptyClipboard() {
	acquireClipboard(0)
	defer call("CloseClipboard")
	require(call("EmptyClipboard") != 0, "clear clipboard")
}

type owned struct {
	windows.ProcessInformation
	stdout, stderr string
}

func startOwned(dir, desktop string, flags uint32, args ...string) (p owned, err error) {
	in, e := os.Open(os.DevNull)
	check(e)
	defer in.Close()
	out, e := os.CreateTemp(dir, "stdout")
	check(e)
	defer out.Close()
	diag, e := os.CreateTemp(dir, "stderr")
	check(e)
	defer diag.Close()
	p.stdout = out.Name()
	p.stderr = diag.Name()
	si := windows.StartupInfo{Desktop: wide(desktop), Flags: windows.STARTF_USESTDHANDLES, StdInput: windows.Handle(in.Fd()), StdOutput: windows.Handle(out.Fd()), StdErr: windows.Handle(diag.Fd())}
	si.Cb = uint32(unsafe.Sizeof(si))
	for _, h := range []windows.Handle{si.StdInput, si.StdOutput, si.StdErr} {
		check(windows.SetHandleInformation(h, 1, 1))
		defer windows.SetHandleInformation(h, 1, 0)
	}
	err = windows.CreateProcess(wide(args[0]), wide(windows.ComposeCommandLine(args)), nil, nil, true, windows.CREATE_NO_WINDOW|flags, nil, nil, &si, &p.ProcessInformation)
	return
}
func (p owned) stop() {
	defer windows.CloseHandle(p.Thread)
	defer windows.CloseHandle(p.Process)
	stopProcess(p.Process)
}
func stopProcess(h windows.Handle) {
	status, e := windows.WaitForSingleObject(h, 0)
	check(e)
	if status == uint32(windows.WAIT_TIMEOUT) {
		check(windows.TerminateProcess(h, 1))
		status, e = windows.WaitForSingleObject(h, 5000)
		check(e)
	}
	require(status == 0, "owned process stop")
}
func (p owned) wait(ms uint32) error {
	status, e := windows.WaitForSingleObject(p.Process, ms)
	if e != nil {
		return e
	}
	if status != 0 {
		return fmt.Errorf("desktop process timeout")
	}
	var code uint32
	if e = windows.GetExitCodeProcess(p.Process, &code); e != nil {
		return e
	}
	if code != 0 {
		return fmt.Errorf("desktop process exit %d", code)
	}
	return nil
}
func (g *gui) launch(image string) func() {
	if targetDesktop != "" {
		p, e := startOwned(g.root, targetDesktop, 0, image)
		check(e)
		g.pid = p.ProcessId
		go func() { g.err = p.wait(windows.INFINITE); close(g.done) }()
		return func() {
			if g.alive() {
				stopProcess(p.Process)
				<-g.done
			}
			p.stop()
			require(len(read(p.stdout))+len(read(p.stderr)) == 0, "unexpected desktop app output")
		}
	}
	cmd := exec.Command(image)
	cmd.Stdout = &g.out
	cmd.Stderr = &g.diag
	in, e := cmd.StdinPipe()
	check(e)
	if e = cmd.Start(); e != nil {
		in.Close()
		panic(e)
	}
	g.pid = uint32(cmd.Process.Pid)
	go func() { g.err = cmd.Wait(); close(g.done) }()
	return func() {
		in.Close()
		if g.alive() {
			cmd.Process.Kill()
			<-g.done
		}
	}
}
func init() {
	isolate = isolated
	narratorSmoke = shellNarrator
	if len(os.Args) == 6 && os.Args[1] == "desktop-watchdog" {
		runtime.LockOSThread()
		h := guardParent(os.Args[2])
		original := openDesktop(os.Args[3])
		event, e := windows.OpenEvent(windows.SYNCHRONIZE, false, wide(os.Args[4]))
		check(e)
		save(os.Args[5], []byte("ready"))
		windows.WaitForMultipleObjects([]windows.Handle{h, event}, false, 90000)
		require(call("SwitchDesktop", original) != 0, "restore desktop")
		os.Exit(0)
	}
	if len(os.Args) == 5 && os.Args[1] == "desktop-worker" {
		runtime.LockOSThread()
		name := inputName()
		require(strings.HasPrefix(name, "FairyHashVerify-") && name == os.Args[4] && objectName(call("GetThreadDesktop", api(kernel, "GetCurrentThreadId"))) == name, "isolated desktop not selected")
		targetDesktop = objectName(call("GetProcessWindowStation")) + "\\" + name
		check(json.NewEncoder(os.Stdout).Encode(verifyGUI(os.Args[2], guiOptions{usability: os.Args[3], jobMiB: 16})))
		os.Exit(0)
	}
}
func isolated(image, mode string) (result obj) {
	require(mode == "keyboard" || mode == "narrator", "invalid desktop mode")
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	root := temp()
	defer os.RemoveAll(root)
	before := inputName()
	original := openDesktop(before)
	defer call("CloseDesktop", original)
	token := rand.Text()
	name := "FairyHashVerify-" + token
	desk := call("CreateDesktopW", uintptr(unsafe.Pointer(wide(name))), 0, 0, 0, 0x1ff, 0)
	require(desk != 0, "create private desktop")
	defer call("CloseDesktop", desk)
	key := "Local\\FairyRestore-" + token
	event, e := windows.CreateEvent(nil, 1, 0, wide(key))
	check(e)
	defer windows.CloseHandle(event)
	job, e := windows.CreateJobObject(nil, nil)
	check(e)
	defer func() {
		if job != 0 {
			windows.CloseHandle(job)
		}
	}()
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, e = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
	check(e)
	preserveClipboard(func() {
		emptyClipboard()
		ready := filepath.Join(root, "ready")
		guard := helper("desktop-watchdog", strconv.Itoa(os.Getpid()), before, key, ready)
		check(guard.Start())
		done := make(chan error, 1)
		go func() { done <- guard.Wait() }()
		defer func() {
			restored := call("SwitchDesktop", original) != 0
			check(windows.SetEvent(event))
			select {
			case e := <-done:
				check(e)
			case <-time.After(5 * time.Second):
				panic("watchdog timeout")
			}
			require(restored && inputName() == before, "desktop restoration")
		}()
		for until := time.Now().Add(5 * time.Second); ; {
			if _, e := os.Stat(ready); e == nil {
				break
			}
			require(time.Now().Before(until), "desktop watchdog did not arm")
			time.Sleep(20 * time.Millisecond)
		}
		exe, e := os.Executable()
		check(e)
		p, e := startOwned(root, objectName(call("GetProcessWindowStation"))+"\\"+name, windows.CREATE_SUSPENDED, exe, "desktop-worker", image, mode, name)
		check(e)
		defer p.stop()
		check(windows.AssignProcessToJobObject(job, p.Process))
		require(call("SwitchDesktop", desk) != 0 && inputName() == name, "switch desktop")
		_, e = windows.ResumeThread(p.Thread)
		check(e)
		e = p.wait(75000)
		check(windows.CloseHandle(job))
		job = 0
		b, diag := read(p.stdout), read(p.stderr)
		if e != nil || len(diag) > 0 {
			panic(fmt.Sprintf("isolated desktop: %v %s %s", e, b, diag))
		}
		check(json.Unmarshal(b, &result))
		require(result["ok"] == true, "isolated checks")
	})
	result["isolatedInputDesktop"] = true
	result["originalDesktopRestored"] = true
	result["processTreeContained"] = true
	return
}
