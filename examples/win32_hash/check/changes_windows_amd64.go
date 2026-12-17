package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type basic struct {
	created, accessed, written, changed uint64
	attrs                               uint32
}

func fileHandle(path string, access uint32) (windows.Handle, error) {
	p, e := windows.UTF16PtrFromString(path)
	check(e)
	return windows.CreateFile(p, access, 7, nil, 3, 0, 0)
}
func metadata(path string) basic {
	h, e := fileHandle(path, 128)
	check(e)
	defer windows.CloseHandle(h)
	var b basic
	check(windows.GetFileInformationByHandleEx(h, 0, (*byte)(unsafe.Pointer(&b)), uint32(unsafe.Sizeof(b))))
	return b
}
func writeTime(path string, n uint64) {
	h, e := fileHandle(path, 256)
	check(e)
	defer windows.CloseHandle(h)
	ft := windows.Filetime{LowDateTime: uint32(n), HighDateTime: uint32(n >> 32)}
	check(windows.SetFileTime(h, nil, nil, &ft))
}
func denyWrite(path string) {
	h, e := fileHandle(path, windows.GENERIC_WRITE)
	if e == nil {
		windows.CloseHandle(h)
	}
	require(e == windows.ERROR_SHARING_VIOLATION, "expected file sharing protection")
}
func replace(source, target string) {
	h, e := fileHandle(source, windows.DELETE)
	check(e)
	defer windows.CloseHandle(h)
	name, e := windows.UTF16FromString(target)
	check(e)
	name = name[:len(name)-1]
	b := make([]byte, 24+2*len(name))
	b[0] = 3
	binary.LittleEndian.PutUint32(b[16:], uint32(len(name)*2))
	for i, v := range name {
		binary.LittleEndian.PutUint16(b[20+i*2:], v)
	}
	check(windows.SetFileInformationByHandle(h, 22, &b[0], uint32(len(b))))
}
func mutate(path, name string, b []byte, first basic) {
	switch name {
	case "protected-overwrite":
		denyWrite(path)
		require(bytes.Equal(read(path), b), "overwritten")
	case "protected-timestamp":
		denyWrite(path)
		writeTime(path, first.written+10000000)
	case "change-same-size", "change-restored-mtime":
		f, e := os.OpenFile(path, os.O_RDWR, 0)
		check(e)
		defer f.Close()
		_, e = f.Write(bytes.Repeat([]byte{'X'}, 4096))
		check(e)
		check(f.Sync())
		check(f.Close())
		after := read(path)
		require(len(after) == len(b) && !bytes.Equal(after, b), "same size change")
		if name == "change-restored-mtime" {
			writeTime(path, first.written)
			last := metadata(path)
			require(last.written == first.written && last.changed != first.changed, "ChangeTime fixture")
		}
	case "change-grow":
		f, e := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
		check(e)
		_, e = f.WriteString("!")
		closed := f.Close()
		check(e)
		check(closed)
	case "change-shrink":
		check(os.Truncate(path, 128))
	case "change-replace-eof":
		p := filepath.Join(filepath.Dir(path), "replacement.bin")
		save(p, bytes.Repeat([]byte{'R'}, len(b)))
		replace(p, path)
	}
}
func (g *gui) changes() obj {
	prefix := os.Getenv("FAIRY_HASH_CHANGE_PIPE")
	var ps gates
	defer ps.close()
	payload := sequence(256 * 768)
	seed := g.path("clean-seed.bin")
	save(seed, []byte("known good"))
	var rows []obj
	peak := 0.0
	clean := func() {
		g.choose(202, seed)
		g.wait("known seed", func() bool {
			return strings.HasPrefix(g.status(), "✓ 계산 완료") && g.enabled(204) && g.text(201) == seed && g.hash() == digest([]byte("known good"))
		})
	}
	for _, name := range strings.Fields("protected-overwrite protected-timestamp change-same-size change-restored-mtime change-grow change-shrink change-replace-eof") {
		clean()
		p := g.path(name + ".bin")
		save(p, payload)
		first := metadata(p)
		pipe := ps.open(prefix + "-" + filepath.Base(p))
		g.choose(202, p)
		g.wait("change gate", func() bool { return pipe.attached(g.pid) && len(pending(g.pid)) > 0 })
		g.noResult()
		for range 3 {
			start := time.Now()
			message(g.main, 0)
			peak = max(peak, millis(start))
		}
		mutate(p, name, payload, first)
		pipe.release()
		if name == "protected-overwrite" {
			g.ready(payload)
			rows = append(rows, obj{"case": name, "overwriteDenied": true, "correctDigest": true})
			continue
		}
		g.wait("source change", func() bool { return strings.HasPrefix(g.status(), "계산 중 원본이 변경") && g.enabled(202) })
		g.noResult()
		seq := call("GetClipboardSequenceNumber")
		message(g.c(208), 0xf5)
		message(g.c(204), 0xf5)
		time.Sleep(50 * time.Millisecond)
		require(len(g.windows("#32770")) == 0 && seq == call("GetClipboardSequenceNumber"), "disabled action produced effect")
		rows = append(rows, obj{"case": name, "changeDetected": true, "digestCleared": true, "copyAndSaveBlocked": true, "relaxedTestSharing": strings.HasPrefix(name, "change-")})
	}
	clean()
	out := g.path("reused.json")
	g.choose(204, out)
	g.wait("reused report", func() bool { return g.status() == "✓ 결과 저장 완료" })
	matches(read(out), expected(seed, len("known good"), digest([]byte("known good"))))
	rows = append(rows, obj{"case": "window-reuse", "correctReport": true})
	message(g.main, 16)
	g.exit(3)
	require(peak <= 500, "source observation blocked UI")
	return obj{"verification": "actual-win32-hash-source-changes", "cases": len(rows), "observations": rows, "pingMaxMs": peak, "actualPendingIO": true, "physicalInput": false, "pixelInspection": false, "productionWriteProtectionKept": true}
}
func changeCLI(image, root, prefix string) obj {
	source := filepath.Join(root, "cli-timestamp.bin")
	save(source, sequence(256*1024))
	target := filepath.Join(root, "previous-report.json")
	save(target, []byte("previous report"))
	first := metadata(source)
	p := gate(prefix + "-" + filepath.Base(source))
	defer p.release()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, image, "--hash", source, target)
	var out, diag bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &diag
	check(cmd.Start())
	done := make(chan struct{})
	go func() { cmd.Wait(); close(done) }()
	defer func() { cancel(); <-done }()
	pid := uint32(cmd.Process.Pid)
	end := time.Now().Add(10 * time.Second)
	for !p.attached(pid) || len(pending(pid)) == 0 {
		require(time.Now().Before(end), "CLI guard gate timeout")
		select {
		case <-done:
			panic("CLI exited before gate")
		case <-time.After(10 * time.Millisecond):
		}
	}
	denyWrite(source)
	writeTime(source, first.written+10000000)
	p.release()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		panic("CLI exit timeout")
	}
	require(cmd.ProcessState.ExitCode() == 1 && diag.Len() == 0 && string(read(target)) == "previous report", "CLI change guard")
	matches(out.Bytes(), obj{"ok": false, "errorCode": 11})
	noTemps(filepath.Join(root, "*.fairy-save-*.tmp"))
	return obj{"case": "cli-source-change", "errorCode": 11, "overwriteDenied": true, "digestNotEmitted": true, "oldReportPreserved": true}
}
