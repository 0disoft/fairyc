package cdriver

import (
	"github.com/0disoft/fairyc/internal/llvmbackend"
	"testing"
)

func TestLLVMGroups(t *testing.T) {
	units := make([]llvmbackend.Unit, 20)
	for i := range units {
		units[i].Source = "std/search.fy"
	}
	units[3].Source = "main.fy"
	groups := llvmGroups(units)
	if len(groups) != 3 {
		t.Fatal(len(groups))
	}
	for _, g := range groups {
		for _, u := range g {
			if u.Source != g[0].Source {
				t.Fatal("mixed sources")
			}
		}
	}
}
