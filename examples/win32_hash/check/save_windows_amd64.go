package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func noTemps(pattern string) {
	files, e := filepath.Glob(pattern)
	check(e)
	require(len(files) == 0, "temporary file leaked")
}
func (g *gui) slowSave(mode string) obj {
	prefix := os.Getenv("FAIRY_HASH_SAVE_TEST_PIPE")
	var ps gates
	defer ps.close()
	var rows []obj
	peak := 0.0
	src := g.path("저장 원본 Ω.bin")
	payload := []byte("abc\x00\xff")
	save(src, payload)
	g.choose(202, src)
	g.ready(payload)
	want := expected(g.text(201), len(payload), digest(payload))
	first := true
	choose := func(p string, overwrite bool) {
		if !first {
			g.choose(202, src)
			g.wait("fresh hash", func() bool { return strings.HasPrefix(g.status(), "✓ 계산 완료") && g.enabled(204) })
		}
		first = false
		g.choose(204, p, overwrite)
	}
	idle := func(status string) {
		g.wait(status, func() bool { return g.status() == status && g.enabled(204) && g.enabled(202) })
	}
	unchanged := func(p string) {
		require(string(read(p)) == "old report" && bytes.Equal(read(src), payload), "existing data changed")
	}
	clean := func(p string) {
		noTemps(p + ".fairy-save-*.tmp")
		require(g.hash() == digest(payload), "hash changed during save")
	}
	blocked := func(stage, suffix string) (string, *pipeGate, float64) {
		name := "slow-save-" + stage + "-" + suffix + ".json"
		p := g.path(name)
		save(p, []byte("old report"))
		pipe := ps.open(prefix + "-" + name)
		choose(p, true)
		g.wait("pending writer", func() bool { return pipe.attached(g.pid) && len(pending(g.pid)) > 0 })
		require(!g.enabled(204) && !g.enabled(202) && !g.enabled(208), "conflicting save controls")
		return p, pipe, g.responsive(&peak)
	}
	const done = "✓ 결과 저장 완료"
	if mode != "main" {
		stage := strings.TrimPrefix(mode, "close-")
		p, pipe, ms := blocked(stage, "retain-close")
		if stage != "cleanup" {
			unchanged(p)
		}
		closing := "저장 마무리"
		if stage == "write" {
			closing = "저장 취소·정리"
		} else {
			require(!g.enabled(212), "commit cancellable")
		}
		start := time.Now()
		message(g.main, 16)
		g.wait("close cleanup", func() bool { return strings.HasPrefix(g.status(), closing) })
		time.Sleep(100 * time.Millisecond)
		require(g.alive(), "early exit")
		g.responsive(&peak)
		pipe.release()
		g.exit(3)
		elapsed := millis(start)
		if stage == "write" {
			unchanged(p)
		} else {
			matches(read(p), want)
		}
		noTemps(p + ".fairy-save-*.tmp")
		rows = append(rows, obj{"case": mode, "closeIncludingHeldGateMs": elapsed, "resizeMs": ms, "deferredClose": true, "temporaryRemoved": true})
	} else {
		for _, stage := range []string{"check", "create", "write", "flush", "publish"} {
			p, pipe, ms := blocked(stage, "complete")
			unchanged(p)
			pipe.release()
			idle(done)
			matches(read(p), want)
			clean(p)
			rows = append(rows, obj{"case": "pending-" + stage + "-completion", "resizeMs": ms, "oldResultPreservedUntilCommit": true})
		}
		for _, stage := range []string{"check", "create", "write", "flush"} {
			p, pipe, _ := blocked(stage, "cancel")
			start := time.Now()
			message(g.c(212), 0xf5)
			idle("저장 취소됨")
			ms := millis(start)
			require(ms <= 500, "slow save cancellation")
			pipe.release()
			unchanged(p)
			clean(p)
			rows = append(rows, obj{"case": "pending-" + stage + "-cancel", "cancelMs": ms, "temporaryRemoved": true})
		}
		for _, stage := range []string{"write", "flush", "publish"} {
			p := g.path("fail-save-" + stage + ".json")
			save(p, []byte("old report"))
			choose(p, true)
			idle("저장 실패: 다른 위치를 선택하세요.")
			unchanged(p)
			clean(p)
			rows = append(rows, obj{"case": stage + "-failure", "existingResultPreserved": true, "temporaryRemoved": true})
		}
		p, pipe, _ := blocked("write", "retain-cancel")
		message(g.c(212), 0xf5)
		g.wait("retained save", func() bool { return strings.HasPrefix(g.status(), "저장 취소·정리") })
		g.responsive(&peak)
		unchanged(p)
		require(!g.enabled(204), "overlapping save")
		pipe.release()
		idle("저장 취소됨")
		unchanged(p)
		clean(p)
		follow := g.path("after-cancel.json")
		choose(follow, false)
		idle(done)
		matches(read(follow), want)
		rows = append(rows, obj{"case": "retained-cancel-and-reuse", "workerLimit": 1, "latePublishPrevented": true})
		p, pipe, _ = blocked("write", "alias-change")
		check(os.Remove(p))
		check(os.Link(src, p))
		pipe.release()
		idle("원본 파일에는 덮어쓸 수 없어요.")
		clean(p)
		require(bytes.Equal(read(p), payload) && bytes.Equal(read(src), payload), "source alias overwritten")
		rows = append(rows, obj{"case": "source-alias-rechecked-before-commit", "sourceProtected": true})
		p = g.path("collision.json")
		save(p, []byte("old report"))
		foreign := p + ".fairy-save-0.tmp"
		save(foreign, []byte("foreign"))
		choose(p, true)
		idle(done)
		require(string(read(foreign)) == "foreign", "foreign temporary changed")
		matches(read(p), want)
		check(os.Remove(foreign))
		clean(p)
		rows = append(rows, obj{"case": "exclusive-temporary-collision", "foreignTemporaryPreserved": true})
		message(g.main, 16)
		g.exit(3)
	}
	return obj{"verification": "actual-win32-hash-slow-save", "mode": mode, "cases": len(rows), "observations": rows, "actualPendingIO": true, "pingMaxMs": peak, "oldResultsProtected": true, "temporaryCleanup": true, "physicalInput": false, "pixelInspection": false}
}
