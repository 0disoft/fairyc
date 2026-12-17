package main

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

func sameFile(a, b string) bool {
	x, e := os.Stat(a)
	check(e)
	y, e := os.Stat(b)
	check(e)
	return os.SameFile(x, y)
}
func (g *gui) files() obj {
	var rows []obj
	for i, b := range [][]byte{{}, []byte("abc"), append(sequence(65536), 255)} {
		src := g.path(fmt.Sprintf("파일-Ω-%d.bin", i))
		save(src, b)
		g.choose(202, src)
		hash := digest(b)
		g.wait("digest", func() bool { return g.hash() == hash && g.enabled(204) })
		path := g.text(201)
		require(sameFile(src, path) && g.progress() == 100, "file completion")
		out := g.path(fmt.Sprintf("보고서-%d.json", i))
		g.choose(204, out)
		g.wait("save", func() bool { return g.status() == "✓ 결과 저장 완료" && g.enabled(204) })
		matches(read(out), expected(path, len(b), hash))
		if i == 1 {
			alias := g.path("원본-하드링크.bin")
			check(os.Link(src, alias))
			for _, dst := range []string{src, alias} {
				g.choose(202, src)
				g.wait("ready", func() bool { return strings.HasPrefix(g.status(), "✓ 계산 완료") && g.enabled(204) })
				g.choose(204, dst, true)
				g.wait("source protection", func() bool {
					return g.status() == "원본 파일에는 덮어쓸 수 없어요." && g.enabled(202) && g.enabled(204)
				})
				require(bytes.Equal(read(src), b) && bytes.Equal(read(dst), b), "source overwritten")
			}
		}
		rows = append(rows, obj{"bytes": len(b), "sha256": hash, "reportSaved": true})
	}
	return obj{"cases": len(rows), "observations": rows, "sourceAndHardLinkProtected": true}
}
func millis(start time.Time) float64 { return time.Since(start).Seconds() * 1000 }
func integer(s string) int           { v, e := strconv.Atoi(s); check(e); return v }
func clock(parts []string) int {
	return integer(parts[0])*3600 + integer(parts[1])*60 + integer(parts[2])
}

var counts = regexp.MustCompile(`^(\d+) / (\d+) 바이트$`)
var running = regexp.MustCompile(`^(\d+)% · 경과 (\d+):(\d{2}):(\d{2})$`)
var finished = regexp.MustCompile(`^✓ 계산 완료 · 경과 (\d+):(\d{2}):(\d{2})$`)

func (g *gui) job() obj {
	mib := g.options.jobMiB
	p := g.path("large-job.bin")
	hash := fixtureFile(p, mib)
	g.choose(202, p)
	g.wait("busy", func() bool { return !g.enabled(202) })
	start := time.Now()
	var samples []float64
	var summaries []string
	var progress [][3]int
	var last time.Time
	resize := -1.0
	captured := false
	for !g.enabled(202) {
		require(time.Since(start) < 120*time.Second, "large job timeout")
		before := time.Now()
		message(g.main, 0)
		samples = append(samples, millis(before))
		s := g.text(209)
		if len(summaries) == 0 || summaries[len(summaries)-1] != s {
			summaries = append(summaries, s)
		}
		if time.Since(last) >= 150*time.Millisecond {
			last = time.Now()
			label := running.FindStringSubmatch(g.status())
			position := g.progress()
			parts := counts.FindStringSubmatch(s)
			if parts != nil && label != nil && s == g.text(209) {
				done, total, percent := integer(parts[1]), integer(parts[2]), integer(label[1])
				if total == mib<<20 && percent == position && percent == min(99, done*100/total) {
					progress = append(progress, [3]int{done, percent, clock(label[2:])})
					if !captured && percent >= 10 && g.options.shot != "" {
						g.capture("-working", false)
						captured = true
					}
				}
			}
		}
		if resize < 0 && len(samples) >= 3 {
			before = time.Now()
			g.resize(1000, 600)
			g.wait("busy layout", g.layout)
			resize = millis(before)
		}
		time.Sleep(30 * time.Millisecond)
	}
	elapsed := time.Since(start).Seconds()
	require(g.hash() == hash && resize >= 0 && len(summaries) > 0, "large job digest or layout")
	g.wait("large job save", func() bool { return g.enabled(204) })
	require(len(progress) >= 2, "insufficient progress")
	end := progress[len(progress)-1]
	require(end[1] > progress[0][1] && (elapsed < 2 || end[2] >= 1), "no progress")
	for i, v := range progress[1:] {
		for j, x := range v {
			require(x >= progress[i][j], "progress regression")
		}
	}
	final := finished.FindStringSubmatch(g.status())
	require(g.progress() == 100 && final != nil && math.Abs(float64(clock(final[1:]))-elapsed) <= 2, "final progress/time")
	var cancellation []obj
	for cycle := range 2 {
		p := g.path("cancel-job.bin")
		fixtureFile(p, 16)
		g.choose(202, p)
		g.wait("cancel button", func() bool { return !g.enabled(202) && visible(g.c(212)) && g.enabled(212) && !visible(g.c(202)) })
		g.wait("partial progress", func() bool { pos := g.progress(); return pos > 0 && pos < 100 })
		before := time.Now()
		message(g.c(212), 0xf5)
		g.wait("cancel idle", func() bool { return g.enabled(202) }, 3)
		ms := millis(before)
		require(ms <= 500 && g.alive() && visible(g.main) && strings.HasPrefix(g.status(), "취소됨 · 경과 "), "cancel status or latency")
		g.wait("open restored", func() bool { return !visible(g.c(212)) && !g.enabled(212) && visible(g.c(202)) })
		require(!g.enabled(204) && !g.enabled(208) && g.text(203) == "" && g.progress() < 100, "partial digest after cancellation")
		if cycle == 0 && g.options.shot != "" {
			g.capture("-cancelled", false)
		}
		check(os.Remove(p))
		cancellation = append(cancellation, obj{"cycle": cycle, "responseMs": ms, "windowKept": true, "inputRemoved": true})
	}
	next := g.path("after-cancel.txt")
	save(next, []byte("abc"))
	g.choose(202, next)
	g.wait("reuse", func() bool { return g.enabled(204) })
	require(g.hash() == digest([]byte("abc")) && g.enabled(208) && g.progress() == 100, "stale cancellation")
	slices.Sort(samples)
	peak := samples[len(samples)-1]
	require(peak <= 500 && resize <= 1000, "UI response exceeded bound")
	return obj{"bytes": mib << 20, "observedBusySeconds": elapsed, "observedMiBPerSecond": float64(mib) / elapsed, "sha256": hash, "pingSamples": len(samples), "pingMaxMs": peak, "pingP95Ms": samples[len(samples)*95/100], "resizeMs": resize, "summaryUpdates": len(summaries), "progressObserved": true, "progressSamples": len(progress), "cancellation": cancellation, "cancelAndReuse": true, "progressFirst": progress[0], "progressLast": end}
}
