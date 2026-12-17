package main

import (
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
	"unsafe"
)

type pipeGate struct {
	h   windows.Handle
	ov  windows.Overlapped
	pin runtime.Pinner
}

func gate(name string) *pipeGate {
	p, e := windows.UTF16PtrFromString(name)
	check(e)
	h, e := windows.CreateNamedPipe(p, 0x40000002, 0, 1, 4096, 4096, 0, nil)
	check(e)
	event, e := windows.CreateEvent(nil, 1, 0, nil)
	if e != nil {
		windows.CloseHandle(h)
		panic(e)
	}
	g := &pipeGate{h: h, ov: windows.Overlapped{HEvent: event}}
	g.pin.Pin(&g.ov)
	if e = windows.ConnectNamedPipe(h, &g.ov); e != nil && e != windows.ERROR_IO_PENDING {
		windows.CloseHandle(h)
		windows.CloseHandle(event)
		g.pin.Unpin()
		panic(e)
	}
	return g
}
func (p *pipeGate) attached(id uint32) bool {
	if p.h == 0 {
		return false
	}
	status, e := windows.WaitForSingleObject(p.ov.HEvent, 0)
	check(e)
	if status != 0 {
		return false
	}
	var actual, n uint32
	check(windows.GetOverlappedResult(p.h, &p.ov, &n, false))
	return windows.GetNamedPipeClientProcessId(p.h, &actual) == nil && actual == id
}
func (p *pipeGate) release() {
	if p.h == 0 {
		return
	}
	windows.CancelIoEx(p.h, &p.ov)
	windows.CloseHandle(p.h)
	p.h = 0
	status, e := windows.WaitForSingleObject(p.ov.HEvent, 3000)
	check(e)
	require(status == 0, "named pipe cancellation timeout")
	windows.CloseHandle(p.ov.HEvent)
	p.pin.Unpin()
}

type gates []*pipeGate

func (ps *gates) open(name string) *pipeGate { p := gate(name); *ps = append(*ps, p); return p }
func (ps *gates) close() {
	for _, p := range slices.Backward(*ps) {
		p.release()
	}
}
func pending(pid uint32) []uint32 {
	snap, e := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	check(e)
	defer windows.CloseHandle(snap)
	var t windows.ThreadEntry32
	t.Size = uint32(unsafe.Sizeof(t))
	var ids []uint32
	for e = windows.Thread32First(snap, &t); e == nil; e = windows.Thread32Next(snap, &t) {
		if t.OwnerProcessID != pid {
			continue
		}
		h, e := windows.OpenThread(0x40, false, t.ThreadID)
		if e != nil {
			continue
		}
		var flag uint32
		if api(kernel, "GetThreadIOPendingFlag", uintptr(h), uintptr(unsafe.Pointer(&flag))) != 0 && flag != 0 {
			ids = append(ids, t.ThreadID)
		}
		windows.CloseHandle(h)
	}
	require(e == windows.ERROR_NO_MORE_FILES, "thread enumeration")
	return ids
}
func (g *gui) waitThreads(ids []uint32) {
	g.wait("retired threads", func() bool {
		for _, id := range ids {
			h, e := windows.OpenThread(windows.SYNCHRONIZE, false, id)
			if e == nil {
				status, e := windows.WaitForSingleObject(h, 0)
				windows.CloseHandle(h)
				check(e)
				if status != 0 {
					return false
				}
			}
		}
		return true
	})
}
func (g *gui) responsive(peak *float64) float64 {
	for range 3 {
		start := time.Now()
		message(g.main, 0)
		*peak = max(*peak, millis(start))
	}
	start := time.Now()
	g.resize(900, 550)
	g.wait("pending layout", g.layout)
	ms := millis(start)
	require(ms <= 500 && *peak <= 500, "pending operation blocked window")
	return ms
}
func (g *gui) noResult() {
	require(!g.enabled(204) && !g.enabled(208) && g.text(203) == "", "partial digest exposed")
}
func (g *gui) ready(payload []byte) {
	g.wait("hash ready", func() bool { return g.enabled(204) })
	require(g.hash() == digest(payload), "hash mismatch")
}
func (g *gui) slowIO() obj {
	prefix := os.Getenv("FAIRY_HASH_TEST_PIPE")
	var ps gates
	defer ps.close()
	var rows []obj
	peak := 0.0
	blocked := func(name string) (*pipeGate, float64) {
		path := g.path(name)
		save(path, []byte("abc"))
		p := ps.open(prefix + "-" + name)
		g.choose(202, path)
		g.wait("worker pending", func() bool { return p.attached(g.pid) && len(pending(g.pid)) > 0 })
		g.noResult()
		return p, g.responsive(&peak)
	}
	cancel := func() float64 {
		start := time.Now()
		message(g.c(212), 0xf5)
		g.wait("idle after cancel", func() bool { return g.enabled(202) }, 2)
		ms := millis(start)
		require(ms <= 500 && g.alive() && strings.HasPrefix(g.status(), "취소됨"), "pending cancellation")
		g.noResult()
		return ms
	}
	p, ms := blocked("slow-read-complete.bin")
	re := regexp.MustCompile(`^0% · 경과 \d+:\d{2}:0[1-9]$`)
	g.wait("elapsed time", func() bool { return re.MatchString(g.status()) }, 3)
	require(len(pending(g.pid)) > 0, "read no longer pending")
	p.release()
	g.ready([]byte("abc"))
	rows = append(rows, obj{"case": "pending-read-completion", "resizeMs": ms, "correctDigest": true, "elapsedAdvances": true})
	for _, stage := range []string{"read", "open", "meta"} {
		p, ms := blocked("slow-" + stage + "-cancel.bin")
		elapsed := cancel()
		p.release()
		rows = append(rows, obj{"case": "pending-" + stage + "-cancel", "cancelMs": elapsed, "resizeMs": ms})
	}
	normal := g.path("after-slow.txt")
	payload := []byte("new job after cancelled I/O")
	save(normal, payload)
	p, _ = blocked("slow-read-retain-late.bin")
	elapsed := cancel()
	late := pending(g.pid)
	g.choose(202, normal)
	g.ready(payload)
	require(len(pending(g.pid)) > 0, "old job not retained")
	p.release()
	g.waitThreads(late)
	unchanged := func() {
		require(g.hash() == digest(payload) && g.text(201) == normal, "late result overwrote current job")
	}
	unchanged()
	rows = append(rows, obj{"case": "late-result-isolation", "cancelMs": elapsed, "newJobFinishedBeforeOldRead": true})
	for i := 1; i <= 2; i++ {
		blocked(fmt.Sprintf("slow-read-retain-%d.bin", i))
		elapsed := cancel()
		g.wait("retained worker", func() bool { return len(pending(g.pid)) >= i })
		rows = append(rows, obj{"case": fmt.Sprintf("retained-read-%d", i), "cancelMs": elapsed})
	}
	g.choose(202, normal)
	g.wait("worker limit", func() bool { return strings.HasPrefix(g.status(), "이전 파일 읽기가") })
	retired := pending(g.pid)
	require(len(retired) >= 2, "expected two pending reads")
	ps.close()
	g.waitThreads(retired)
	g.choose(202, normal)
	g.ready(payload)
	time.Sleep(150 * time.Millisecond)
	unchanged()
	rows = append(rows, obj{"case": "bounded-workers-and-reuse", "workerLimit": 2, "lateResultsIgnored": true})
	_, ms = blocked("slow-read-close.bin")
	start := time.Now()
	message(g.main, 16)
	g.exit(2)
	closed := millis(start)
	require(closed <= 500, "slow close")
	rows = append(rows, obj{"case": "pending-read-close", "closeMs": closed, "resizeMs": ms})
	return obj{"verification": "actual-win32-hash-slow-io", "cases": len(rows), "observations": rows, "actualPendingRead": true, "pingMaxMs": peak, "cancelledWindowKept": true, "staleResultsIgnored": true, "workerLimit": 2, "closeDuringPendingRead": true, "physicalInput": false, "pixelInspection": false}
}
