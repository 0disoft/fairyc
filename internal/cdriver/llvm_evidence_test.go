package cdriver

import "testing"

func TestHeaderProbes(t *testing.T) {
	for _, s := range []string{`# if __has_include ("linux/close_range.h")`, `#if __STDC_HOSTED__ && __has_include_next(<stdint.h>)`} {
		if !literalProbe.MatchString(s) {
			t.Fatal(s)
		}
	}
	for _, s := range []string{`#if __has_include(SELECT)`, `#if __has_include(<a.h>) || __has_include(<b.h>)`} {
		if literalProbe.MatchString(s) {
			t.Fatal(s)
		}
	}
}
