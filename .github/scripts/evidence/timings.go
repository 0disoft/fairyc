package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

func integer(s string) int { v, e := strconv.Atoi(s); check(e); return v }
func timings(id, dir string) {
	logs, e := filepath.Glob(filepath.Join(dir, "*.log"))
	check(e)
	line := regexp.MustCompile(`^[^\t]+\t[^\t]+\t\S+ (.*)$`)
	header := regexp.MustCompile(`^Windows Go CLI shard (\d+)/(\d+) runs (\d+) of (\d+) entries`)
	result := regexp.MustCompile(`^--- (PASS|SKIP|FAIL): ((?:Test|Example|Fuzz)\w*) \((\d+)\.(\d{2})s\)$`)
	seen := map[int]bool{}
	weights := map[string]int{}
	shards, total := -1, -1
	for _, log := range logs {
		data, e := os.ReadFile(log)
		check(e)
		var h []string
		count := 0
		for _, raw := range strings.Split(strings.TrimPrefix(string(data), "\ufeff"), "\n") {
			m := line.FindStringSubmatch(strings.TrimSuffix(raw, "\r"))
			if m == nil {
				continue
			}
			if match := header.FindStringSubmatch(m[1]); match != nil {
				if h != nil {
					panic(log + ": multiple headers")
				}
				h = match
			}
			if r := result.FindStringSubmatch(m[1]); r != nil {
				if _, ok := weights[r[2]]; ok || r[1] == "FAIL" {
					panic(log + ": duplicate or failed " + r[2])
				}
				weights[r[2]] = 100*integer(r[3]) + integer(r[4])
				count++
			}
		}
		if h == nil || count != integer(h[3]) {
			panic(log + ": missing header or incomplete results")
		}
		if shards < 0 {
			shards = integer(h[2])
			total = integer(h[4])
		}
		n := integer(h[1])
		if n >= shards || seen[n] || integer(h[2]) != shards || integer(h[4]) != total {
			panic(fmt.Sprintf("%s: inconsistent shard %d", log, n))
		}
		seen[n] = true
	}
	if len(seen) != shards || len(weights) != total {
		panic("incomplete shard matrix")
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	check(enc.Encode(map[string]any{"runId": integer(id), "elapsedCentiseconds": weights}))
}
