package main

import "testing"

func TestBenchmarkCorpus(t *testing.T) {
	data, n, sum := payload()
	if n != 103690 || sum != 2108743530 || len(data) != n/5*809 {
		t.Fatal(len(data), n, sum)
	}
}
