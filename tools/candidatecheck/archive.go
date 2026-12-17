package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

// The dated records describe different revisions. Compare them to their own
// Git trees, never to the current compiler or another run's private cache.
type archived struct{ Tool, Report, Revision, Schema, SHA256 string }

func archiveEntries() []archived {
	var entries []archived
	check(json.Unmarshal(resource("archive.json"), &entries))
	return entries
}
func init() {
	actions["archive"] = func(o options) {
		var results []M
		for _, a := range archiveEntries() {
			if !o.selected(strings.TrimSuffix(strings.TrimPrefix(a.Tool, "tools/verify-candidate-"), ".py")) {
				continue
			}
			b := read(a.Report)
			must(sum(b) == a.SHA256 && load(a.Report)["schema"] == a.Schema, "record drift ", a.Report)
			original := run(".", 30, "git", "show", a.Revision+":"+a.Report)
			must(sum(original) == a.SHA256, "historical report mismatch ", a.Report)
			source := run(".", 30, "git", "show", a.Revision+":"+a.Tool)
			results = append(results, M{"report": a.Report, "revision": a.Revision, "reportSHA256": a.SHA256, "historicalTool": a.Tool, "historicalToolSHA256": sum(source), "schema": a.Schema})
		}
		must(len(results) > 0, "no records")
		save(o.file("archive.json"), M{"schema": "fairyc.candidate-archive-check/v1", "records": results, "recordsVerified": len(results), "compilerExecuted": false, "privateCacheReplayed": false})
		fmt.Println("Historical records verified:", len(results))
	}
	actions["source-list"] = func(o options) {
		pp := closure("", "", project+"/src", sdk)
		save(o.out, pp)
		fmt.Println(len(pp), "files")
	}
}
