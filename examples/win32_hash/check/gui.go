package main

import (
	"flag"
	"os"
	"slices"
)

var changeGuard func(string, string, string) obj

type guiOptions struct {
	slowIO, changes bool
	slowSave        string
	jobMiB          int
	jobOnly         bool
	shot            string
}

var runGUI func(string, guiOptions) obj

func (o *guiOptions) flags() {
	flag.BoolVar(&o.slowIO, "slow-io", false, "pending I/O gate")
	flag.BoolVar(&o.changes, "source-changes", false, "source change gate")
	flag.StringVar(&o.slowSave, "slow-save", "", "pending save mode")
	flag.IntVar(&o.jobMiB, "job-mib", 16, "large-file size in MiB")
	flag.BoolVar(&o.jobOnly, "job-only", false, "file and job checks without physical input")
}
func (o guiOptions) run(exe string) obj {
	require(runGUI != nil, "requires Windows AMD64")
	require(o.jobMiB >= 16 && o.jobMiB <= 256, "expected --job-mib 16..256")
	active := 0
	for _, v := range []bool{o.slowIO, o.slowSave != "", o.changes, o.jobOnly} {
		if v {
			active++
		}
	}
	require(active == 1, "select a single verification mode")
	if o.slowIO {
		require(os.Getenv("FAIRY_HASH_TEST_PIPE") != "", "missing test pipe")
	}
	if o.changes {
		require(os.Getenv("FAIRY_HASH_CHANGE_PIPE") != "", "missing change pipe")
	}
	if o.slowSave != "" {
		require(os.Getenv("FAIRY_HASH_SAVE_TEST_PIPE") != "" && slices.Contains([]string{"main", "close-write", "close-publish", "close-cleanup"}, o.slowSave), "invalid save gate")
	}
	return runGUI(exe, o)
}
