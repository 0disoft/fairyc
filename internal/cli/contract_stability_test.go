package cli

import (
	"strings"
	"testing"
)

func TestStableExitCodeContract(t *testing.T) {
	got := []int{
		ExitSuccess,
		ExitInvalidInvocation,
		ExitSourceDiagnostics,
		ExitInternalFailure,
		ExitProgramTrap,
		ExitBuildFailure,
		ExitPackageFailure,
	}
	want := []int{0, 2, 3, 4, 5, 6, 7}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("exit contract[%d] = %d, want %d", index, got[index], want[index])
		}
	}
}

func TestStableHelpInventoryOwnsTopLevelCommands(t *testing.T) {
	for _, command := range []string{
		"fairyc new <package-name> --uid <package-uid>",
		"fairyc check [--locked]",
		"fairyc lock [--native",
		"fairyc prepare [--release | --all] [--dry-run] [--json]",
		"fairyc migrate --check",
		"fairyc fmt --check <file.fy>",
		"fairyc fmt --check --workspace",
		"fairyc build [--release] [--locked]",
		"fairyc abi-diff <baseline.json> <candidate.json>",
		"fairyc ffi-check <module> --header <header> [--ownership-report [--strict]]",
		"fairyc ffi-wrap <module> [--check <header>]",
		"fairyc ownership-diff <baseline-directory> <candidate-directory>",
		"fairyc ownership-diff --templates <baseline-directory> <candidate-directory>",
		"fairyc package-bundle export --v2 [--release]",
		"fairyc package-bundle export --v2 --mixed-modules [--release]",
		"fairyc package-bundle verify <bundle> --trust <policy>",
		"fairyc package-bundle import <bundle> --trust <policy> [--dry-run]",
		"fairyc package-bundle build <bundle> --trust <policy>",
		"fairyc verify-library <bundle.zip> [--expected-sha256 <hex>]",
		"fairyc review-bundle export <trust.json>",
		"fairyc review-bundle replay <trust.json>",
		"fairyc review-bundle verify-build <review.zip>",
		"fairyc review-bundle pack-build <review.zip>",
		"fairyc review-bundle verify-handoff <handoff.zip>",
		"fairyc package [--locked] [--json]",
		"fairyc run [--release] [--locked] [--compile-timeout-seconds <1..600>] [--link-timeout-seconds <1..600>] [-- <program-args...>]",
		"fairyc test [--json]",
		"fairyc explain <diagnostic-code>",
		"fairyc explain ownership <file.fy>:<line>",
		"fairyc targets",
		"fairyc doctor",
		"fairyc doctor --workspace [--json]",
		"fairyc experimental parse <file.fy>",
	} {
		if !strings.Contains(usage, command) {
			t.Fatalf("help inventory is missing %q", command)
		}
	}
	if strings.Contains(usage, "fairyc emit c --target") {
		t.Fatal("removed stable emit command reappeared in help inventory")
	}
	if !strings.Contains(usage, "New Win32 starters use built-in") ||
		!strings.Contains(usage, "Markerless projects also use built-in tools") {
		t.Fatal("help does not distinguish built-in Win32 tooling from legacy helpers")
	}
}

func TestStableConfigDiscoveryRemainsExactRootOnly(t *testing.T) {
	for _, forbidden := range []string{"parent directory", "environment override", "user config", "system config"} {
		if strings.Contains(strings.ToLower(usage), forbidden) {
			t.Fatalf("help unexpectedly advertises configuration discovery %q", forbidden)
		}
	}
}
