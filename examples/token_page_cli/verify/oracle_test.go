package main

import "testing"

func TestOracle(t *testing.T) {
	if n := len(fixtures()); n != 168 {
		t.Fatal(n)
	}
}
