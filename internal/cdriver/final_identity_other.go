//go:build !linux

package cdriver

func gccCacheIssue(string) *FinalCacheIssue {
	return &FinalCacheIssue{"unsupported_host", "Use Linux AMD64 for the GCC final cache."}
}
func eligibleFinalGCC(string) bool             { return false }
func finalSignature([]string) ([32]byte, bool) { return [32]byte{}, false }
