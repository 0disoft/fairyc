package cdriver

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var literalProbe = regexp.MustCompile(`^#[ \t]*(if|elif)[ \t]+(?:(?:__STDC_HOSTED__|defined\(__MVS__\))[ \t]*&&[ \t]*)?__has_include(?:_next)?[ \t]*\([ \t]*[<"]([a-zA-Z0-9_./+-]+)[>"][ \t]*\)[ \t]*$`)

// Only compiler-owned Linux companions and ordinary installed headers qualify.
// Dynamic probes, custom include paths and unrecognized driver output replay
// the actual preprocessor. Track missing as well as selected candidates.
func headerEvidence(ctx context.Context, cc string, files []string) []string {
	for _, k := range []string{"CPATH", "C_INCLUDE_PATH", "CPLUS_INCLUDE_PATH", "OBJC_INCLUDE_PATH", "SDKROOT"} {
		if os.Getenv(k) != "" {
			return nil
		}
	}
	out, err := runBoundedContext(ctx, commandTimeout, cc, "-E", "-v", "-x", "c", "/dev/null")
	if err != nil {
		return nil
	}
	var dirs, paths []string
	reading, done := false, false
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "ignoring nonexistent directory ") {
			path := strings.Trim(strings.TrimPrefix(line, "ignoring nonexistent directory "), "\"")
			if !filepath.IsAbs(path) {
				return nil
			}
			paths = append(paths, path)
		}
		if line == "#include <...> search starts here:" {
			reading = true
			continue
		}
		if reading && line == "End of search list." {
			done = true
			break
		}
		if reading {
			d := strings.TrimSpace(line)
			if !filepath.IsAbs(d) {
				return nil
			}
			dirs = append(dirs, d)
		}
	}
	if !done || len(dirs) == 0 {
		return nil
	}
	paths = append(paths, dirs...)
	for _, f := range files {
		if !strings.HasSuffix(f, ".h") {
			continue
		}
		data, e := nativeDependencyReport(f)
		if e != nil {
			return nil
		}
		for _, line := range strings.Split(string(data), "\n") {
			if !strings.Contains(line, "__has_include") {
				continue
			}
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "/*") || strings.HasPrefix(line, "*") || strings.HasPrefix(line, "//") || strings.HasSuffix(line, "ifdef __has_include") || strings.HasSuffix(line, "ifndef __has_include") {
				continue
			}
			match := literalProbe.FindStringSubmatch(line)
			if match == nil || !filepath.IsLocal(match[2]) || filepath.Clean(match[2]) != match[2] {
				return nil
			}
			for _, d := range append([]string{filepath.Dir(f)}, dirs...) {
				paths = append(paths, filepath.Join(d, match[2]))
			}
		}
		// An earlier directory may acquire a header with the same relative name.
		for _, d := range dirs {
			if rel, ok := strings.CutPrefix(f, d+"/"); ok {
				for _, other := range dirs {
					paths = append(paths, filepath.Join(other, rel))
				}
			}
		}
	}
	slices.Sort(paths)
	return slices.Compact(paths)
}
