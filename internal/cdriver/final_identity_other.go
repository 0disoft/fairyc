//go:build !linux

package cdriver

func eligibleFinalGCC(string) bool             { return false }
func finalSignature([]string) ([32]byte, bool) { return [32]byte{}, false }
