package main

import (
	"flag"
	"os"
	"slices"
)

var changeGuard func(string, string, string) obj

type guiOptions struct {
	usability       string
	contrast        bool
	hover           bool
	slowIO, changes bool
	slowSave        string
	jobMiB          int
	jobOnly         bool
	shot            string
}

var isolate func(string, string) obj
var narratorSmoke func() obj
var runGUI func(string, guiOptions) obj

func (o *guiOptions) flags() {
	flag.StringVar(&o.usability, "usability", "", "keyboard, accessibility, display or all")
	flag.BoolVar(&o.contrast, "high-contrast", false, "temporarily enable system high contrast")
	flag.StringVar(&o.shot, "screenshot", "", "owned sample window PNG")
	flag.BoolVar(&o.hover, "desktop-hover", false, "verify desktop cursor hover")
	flag.BoolVar(&o.slowIO, "slow-io", false, "pending I/O gate")
	flag.BoolVar(&o.changes, "source-changes", false, "source change gate")
	flag.StringVar(&o.slowSave, "slow-save", "", "pending save mode")
	flag.IntVar(&o.jobMiB, "job-mib", 16, "large-file size in MiB")
	flag.BoolVar(&o.jobOnly, "job-only", false, "file and job checks without physical input")
}
func (o guiOptions) run(exe string) obj {
	require(runGUI != nil, "requires Windows AMD64")
	require(o.jobMiB >= 16 && o.jobMiB <= 256, "expected --job-mib 16..256")
	require(slices.Contains([]string{"", "keyboard", "accessibility", "display", "all"}, o.usability), "invalid usability mode")
	require(!o.contrast || o.usability == "display" || o.usability == "all", "high contrast requires display or all")
	active := 0
	for _, v := range []bool{o.slowIO, o.slowSave != "", o.changes, o.jobOnly, o.usability != ""} {
		if v {
			active++
		}
	}
	require(active == 0 || active == 1 && !o.hover && o.shot == "", "select a single verification mode")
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
