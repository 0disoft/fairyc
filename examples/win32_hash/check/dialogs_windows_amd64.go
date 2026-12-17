package main

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

func (g *gui) selectFile(path, display string, button uintptr) {
	g.choose(202, path)
	g.wait("file selection", func() bool {
		p := g.text(201)
		return p != "" && sameFile(p, path) && g.enabled(button) && (display == "" || g.text(203) == display)
	})
}
func (g *gui) titlePaint(source, path, display string) {
	title := g.c(206)
	settled := func(s string) []byte {
		p := g.path(s + ".png")
		var prior []byte
		for end := time.Now().Add(2 * time.Second); ; {
			capture(title, p, false)
			b := read(p)
			if bytes.Equal(prior, b) {
				return b
			}
			require(time.Now().Before(end), "title paint did not settle")
			prior = b
			time.Sleep(50 * time.Millisecond)
		}
	}
	for i := range 2 {
		time.Sleep(100 * time.Millisecond)
		call("ShowWindow", g.main, 3)
		g.wait("maximize", g.layout)
		g.tooltip(206, filepath.Base(source), true)
		g.tooltip(201, path, true)
		time.Sleep(100 * time.Millisecond)
		before := settled("expanded-title")
		g.capture("-maximized", false)
		reset := g.path("refresh.txt")
		save(reset, []byte("repaint"))
		g.selectFile(reset, "", 202)
		g.tooltip(206, "refresh.txt", false)
		g.selectFile(source, display, 202)
		time.Sleep(100 * time.Millisecond)
		fresh := settled("fresh-title")
		if !bytes.Equal(before, fresh) {
			if g.options.shot != "" {
				save(g.shotName("-expanded-title"), before)
				save(g.shotName("-fresh-title"), fresh)
			}
			panic("stale filename ellipsis")
		}
		require(text(title) == filepath.Base(source), "filename changed")
		call("ShowWindow", g.main, 9)
		g.wait("restore", g.layout)
		g.paint(fmt.Sprintf("filename-cycle-%d", i))
	}
}
func (g *gui) dialogs() obj {
	if g.options.hover {
		defer position().move()
	}
	g.activate(g.main)
	require(call("SetWindowPos", g.main, ^uintptr(0), 0, 0, 0, 0, 0x13) != 0, "paint exposure")
	g.paint("initial")
	g.cancel(202)
	require(g.text(201) == "" && g.text(203) == "" && !g.enabled(204), "open cancellation")
	job := g.job()
	var rows []obj
	var source, display string
	for i, data := range [][]byte{{}, []byte("abc"), sequence(256 * 4097)} {
		source = g.path(fmt.Sprintf("입력 Ω-%d-%s&끝.bin", i, strings.Repeat("긴이름", 30)))
		save(source, data)
		hash := digest(data)
		display = hash[:32] + "\r\n" + hash[32:]
		g.choose(202, source)
		g.wait("digest and actions", func() bool { return g.text(203) == display && g.enabled(204) && g.enabled(208) })
		require(g.text(206) == filepath.Base(source) && g.text(209) == fmt.Sprintf("%d 바이트", len(data)), "file summary")
		require(g.progress() == 100 && !visible(g.c(212)) && !g.enabled(212), "completion")
		g.copyDigest(hash, i == 1)
		path := g.text(201)
		require(utf8.RuneCountInString(path) > 127 && sameFile(path, source), "long file path")
		g.tooltip(206, filepath.Base(source), true)
		g.tooltip(201, path, true)
		if i == 0 {
			g.titlePaint(source, path, display)
		}
		if i == 1 {
			g.cancel(202)
			g.cancel(204)
			require(g.text(201) == path && g.text(203) == display, "cancellation changed digest")
			if g.options.shot != "" {
				p := g.path("sample.txt")
				save(p, []byte("abc"))
				g.selectFile(p, display, 204)
				g.tooltip(206, "sample.txt", false)
				g.capture("", true)
				g.selectFile(source, display, 204)
			}
		}
		target := g.path(fmt.Sprintf("보고서-%d.json", i))
		if i == 2 {
			save(target, []byte("owned old report"))
		}
		g.choose(204, target, i == 2)
		g.wait("save result", func() bool { return g.status() == "✓ 결과 저장 완료" && g.enabled(204) })
		matches(read(target), expected(path, len(data), hash))
		rows = append(rows, obj{"bytes": len(data), "sha256": hash, "unicodePath": true, "saved": true, "inputPathCharacters": utf8.RuneCountInString(path), "overwritten": i == 2})
	}
	before := read(source)
	g.choose(204, source, true)
	g.wait("source protection", func() bool { return g.status() == "원본 파일에는 덮어쓸 수 없어요." })
	require(bytes.Equal(read(source), before), "GUI damaged source")
	g.paint("source-protection")
	g.capture("-protected-visible", false)
	g.capture("-protected-repaint", true)
	a, r := box(g.main, true), box(g.main, false)
	scale := func(n int) int {
		return int(math.RoundToEven(float64(n) * float64(call("GetDpiForWindow", g.main)) / 96))
	}
	for _, size := range [][2]int{{520, 376}, {800, 450}} {
		w, h := size[0], size[1]
		g.resize(scale(w)+int(r.width()-a.width()), scale(h)+int(r.height()-a.height()))
		g.wait("resize", g.layout)
		g.paint(fmt.Sprintf("resized-%dx%d", w, h))
		if w == 800 {
			g.capture("-resized-visible", false)
		}
		require(g.text(203) == display && message(g.c(203), 0xba) == 2, "two-line digest layout")
	}
	call("ShowWindow", g.main, 6)
	time.Sleep(100 * time.Millisecond)
	require(g.alive(), "minimize exit")
	call("ShowWindow", g.main, 9)
	g.wait("restore", g.layout)
	g.paint("restored")
	large := g.path("close-during-hash.bin")
	save(large, nil)
	check(os.Truncate(large, 64<<20))
	g.choose(202, large)
	g.wait("close while busy", func() bool { return !g.enabled(202) })
	message(g.main, 16)
	g.exit(12)
	check(os.Remove(large))
	noTemps(g.path("*.tmp"))
	mode := "native-messages"
	if g.options.hover {
		mode = "desktop"
	}
	return obj{"verification": "actual-win32-hash-dialogs", "observations": rows, "nativeOpenAndSave": true, "cancellationPreservesResult": true, "sourceProtected": true, "closeDuringHash": true, "twoLineDigest": true, "clipboardDigest": true, "clipboardRestored": true, "clipboardBusyRecovery": true, "nativeVisualStyles": true, "responsiveLayout": true, "minimizeRestore": true, "filenameResizeRepaint": true, "boundedDigestLayout": true, "nativeTooltips": true, "desktopHoverVerified": g.options.hover, "controlBackgrounds": true, "paintObservations": g.paints, "largeJob": job, "tooltipInput": mode, "tooltipObservations": g.tips, "privateAutomationProtocol": false}
}
