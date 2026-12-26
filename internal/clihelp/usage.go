// Package clihelp owns the public Go CLI and bootstrap candidate help inventory.
package clihelp

import "strings"

type usageLine struct {
	goCLI     string
	candidate string
}

func shared(line string) usageLine              { return usageLine{line, line} }
func goOnly(line string) usageLine              { return usageLine{goCLI: line} }
func variant(goCLI, candidate string) usageLine { return usageLine{goCLI, candidate} }

const testNativeStart = `test [--json] [--locations] [--native [--release] [--stdin | --stdin-file <portable-workspace-file>] [--timeout-seconds <1..60>]`
const testNativeEnd = ` [--capture-output] [-- <program-args>...]] [--workspace | --package <package-uid>] [--dir <portable-test-directory>]... [--file <portable-test-path>]... [--exact <test-identity>]... [--locked]`

const CompileTimeoutFlag = "--compile-timeout-seconds"
const LinkTimeoutFlag = "--link-timeout-seconds"
const nativeDeadlineSynopsis = " [" + CompileTimeoutFlag + " <1..600>] [" + LinkTimeoutFlag + " <1..600>]"

var commands = [...]usageLine{
	shared(`new <package-name> --uid <package-uid> [--template <console|win32>]`),
	goOnly(`lock [--native [--release | --debug] [--verify-native]]`),
	goOnly(`prepare --host-library --review-abi --json [--compare-abi <build/report.json>] [--plan-sha256 <hash>]`),
	goOnly(`prepare --host-library [--strict-abi] [--cache] [--release | --all] [--dry-run] [--json]`),
	goOnly(`build-lib --host-library [--strict-abi] [--cache] --locked [--release] --output <build/library.so> [--explain-build --json [--compare-build <build/report.json>]]`),
	goOnly(`build-lib --host-library [--strict-abi] --locked [--release] --output <build/library.zip> [--explain-build --json [--compare-build <build/report.json>]]`),
	goOnly(`prepare [--release | --all] [--dry-run] [--json]`),
	goOnly(`profile merge <input>... --output <output.profdata>`),
	goOnly(`profile inspect <input>`),
	goOnly(`profile inputs <plan.json>`),
	goOnly(`profile train --plan <plan.json> [--output DIR]`),
	goOnly(`profile verify [--plan FILE] [--output DIR]`),
	goOnly(`profile report [--output DIR]`),
	goOnly(`bind <header.h> --review`),
	goOnly(`bind <header.h> --suggest-contracts`),
	goOnly(`bind <header.h> --review --target <triple> [--compare-target <triple>]`),
	goOnly(`bind <header.h> --review --compare-header <baseline.h> [--target <triple>] [--contracts <file.json>] [--diff=v2]`),
	goOnly(`bind <header.h> --review --compare-header <baseline.h> --contracts <file.json> --diff=v3 [--target <triple>] [--module <module> [--editor]]`),
	goOnly(`bind <header.h> [--contracts <file.json>] [--output <file.fy>]`),
	goOnly(`layout <struct> [--analyze | --soa <length>] [--target <id>] [--json]`),
	goOnly(`check --backend <c|native|interpreter> [--target <id>] [--locked]`),
	goOnly(`experimental emit-webgpu [--locked]`),
	goOnly(`experimental emit-batch --target <triple> --layout <aos|soa> --export <module::function> [--simd128|--scalar] [--workers <1|2|4|8>] [--locked]`),
	goOnly(`experimental build-kernel --board <rv64-virt|x86_64-limine> [--timer-irq] [--sv39] [--irq-metrics] [--release] [--locked]`),
	goOnly(`build --target <riscv64-none-elf|x86_64-none-elf> [--release] [--locked]`),
	goOnly(`build --backend <native|c> [--target <id>] [--cpu <baseline|native|rv64gc>] [--release] [--cache] [--locked] [--timings] [--explain-cache]`),
	goOnly(`build --plan [--json] [--backend <auto|native|c>] [--locked] [--cache] [--release] [--target <id>]`),
	goOnly(`build --backend auto [--release] [--locked] [--cache] [--target <id>]`),
	goOnly(`inspect --compatibility [--locked] [--target <id>] [--json]`),
	goOnly(`inspect --native-inputs [--toolchain [--target <id>]]`),
	goOnly(`build --release [--backend native] [--lto <thin|full>] [--pgo-generate | --pgo-use <profile>] [--cache]`),
	goOnly(`build --backend native --cache --jobs <1..16> [--timings] [--target <id>] [--locked] [--release]`),
	goOnly(`emit <--mir|--ir|--asm> [--target <id>] [--release] [--locked]`),
	goOnly(`build --backend native --reuse-loads <caller-evidence.json> [--release] [--cache]`),
	goOnly(`emit <--ir|--asm> --reuse-loads <caller-evidence.json>`),
	goOnly(`inspect --reuse-loads <caller-evidence.json> --optimization-report [--json]`),
	goOnly(`inspect --dependencies [--json] [--locked]`),
	goOnly(`inspect [source.fy] [--full] [--function <name>] [--asm] [--registers] [--allocations] [--vectorization] [--optimization-report] [--explain-dispatch] [--dispatch-min N] [--dispatch-map JSON] [--missed] [--json] [--cost] [--bounds] [--target <id>] [--cpu <baseline|native|rv64gc>] [--release] [--locked]`),
	goOnly(`test --target riscv64-linux-gnu --runner qemu [--release]`),
	goOnly(`build --target riscv64-linux-gnu [--release]`),
	goOnly(`language --json`),
	goOnly(`examples --list`),
	goOnly(`examples --topic <name>`),
	goOnly(`capabilities --json`),
	goOnly(`capabilities --frame-contract --json [--target wasm32-unknown-emscripten]`),
	goOnly(`capabilities --matrix [--lowering] [--operation <name>] [--backend <backend>] [--target <id>] [--json]`),
	goOnly(`capabilities --json --features`),
	goOnly(`capabilities --target <id> [--json]`),
	goOnly(`check --backend <c|native|interpreter> [--target <id>] [--locked] --report`),
	goOnly(`fix --preview --all`),
	goOnly(`fix --preview`),
	goOnly(`new <package-name> --uid <package-uid> --template v1`),
	goOnly(`new <package-name> --uid <package-uid> --template v2`),
	goOnly(`new <package-name> --uid <package-uid> --template v3`),
	goOnly(`new <package-name> --uid <package-uid> --template v4`),
	goOnly(`effects --json [--trace]`),
	goOnly(`migrate --from 1 --to 4 --check --json [--trace]`),
	goOnly(`migrate --from 3 --to 4 --check [--json] | --write`),
	goOnly(`migrate --from 3 --to 4 --plan-effects --json | --write --accept-effects <sha256>`),
	goOnly(`migrate --from 2 --to 3 --check [--json] | --write`),
	goOnly(`migrate --from 1 --to 2 --check [--json] | --write`),
	goOnly(`migrate --check | --plan | --apply | --rollback`),
	shared(`check [--locked]`),
	goOnly(`check --locked --cache`),
	goOnly(`check --json [--locked [--cache]]`),
	goOnly(`fmt --check <file.fy>`),
	goOnly(`fmt --check --workspace`),
	goOnly(`fetch --locked --offline [--dry-run] [--json]`),
	goOnly(`package-bundle export [--release]`),
	goOnly(`package-bundle export --v2 [--release]`),
	goOnly(`package-bundle export --v2 --mixed-modules [--release]`),
	goOnly(`package-bundle verify <bundle> --trust <policy> [--mixed-modules] [--release]`),
	goOnly(`package-bundle import <bundle> --trust <policy> [--dry-run] [--mixed-modules] [--release]`),
	goOnly(`package-bundle build <bundle> --trust <policy> [--mixed-modules] [--release]`),
	goOnly(`package-bundle import <bundle> <signature> <trusted-public-key-hex> [--release]`),
	goOnly(`source-bundle export <build/bundle.zip>`),
	goOnly(`source-bundle import <bundle.zip>`),
	goOnly(`review-bundle export <trust.json> <catalog.json> <signature.json> <requests.json> <build/review.zip> [--single] [--verify-native]`),
	goOnly(`review-bundle replay <trust.json> <review.zip> <sha256> [--effects | [--workspace <build/directory> [--build [--release]]] [--deny-new-effects]]`),
	goOnly(`review-bundle verify-build <review.zip> <receipt-sha256> --workspace <directory>`),
	goOnly(`review-bundle pack-build <review.zip> <receipt-sha256> <build/handoff.zip> --workspace <directory>`),
	goOnly(`review-bundle verify-handoff <handoff.zip> <receipt-sha256>`),
	variant(nativeSynopsis("build", true), nativeSynopsis("build", false)),
	goOnly(`build-lib --output <build/library.zip> --export <module::function=C_symbol> [--export <module::function=C_symbol>] [--release] [--locked] [--abi-records] [--shared] [--cmake] [--bundle-name <name>] [--abi-nested-records] [--abi-byte-arrays] [--abi-integer-arrays] [--cxx23] [--abi-report] [--verify-bundle]`),
	goOnly(`ownership-diff <baseline-directory> <candidate-directory>`),
	goOnly(`ownership-diff <baseline-directory> <candidate-directory> --ffi [--module <module> --header <relative-header>] --json`),
	goOnly(`ownership-diff --contracts <workspace> [candidate]`),
	goOnly(`ownership-diff --callers <workspace>`),
	goOnly(`ownership-diff --callers <baseline.json> <provider.json>`),
	goOnly(`ownership-diff --templates <baseline-directory> <candidate-directory>`),
	goOnly(`ffi-check <module> --header <header> --ownership-report [--strict] --json`),
	goOnly(`ffi-check <module> --header <header> [--ownership-report [--strict]]`),
	goOnly(`ffi-wrap <module> [--check <header>]`),
	goOnly(`ffi-wrap <module> --results [--review <report.json>] [--check <header>]`),
	goOnly(`abi-diff <baseline.json> <candidate.json>`),
	goOnly(`verify-library <bundle.zip> [--expected-sha256 <hex>]`),
	variant(`package [--locked] [--json]`+nativeDeadlineSynopsis, `package [--locked] [--json]`),
	variant(nativeSynopsis("run", true), nativeSynopsis("run", false)),
	variant(testNativeStart+" [--jobs <1|2>]"+testNativeEnd, testNativeStart+testNativeEnd),
	shared(`test --list [--json] [--locations] [--workspace | --package <package-uid>] [--dir <portable-test-directory>]... [--file <portable-test-path>]... [--locked]`),
	shared(`explain <diagnostic-code>`),
	goOnly(`explain ownership <file.fy>:<line> [--paths] [--json]`),
	shared(`targets`),
	goOnly(`sdk info --json`),
	goOnly(`doctor`),
	goOnly(`doctor --workspace [--json] [--deep]`),
	goOnly(`doctor --target <target-id> [--json]`),
	shared(`experimental fetch-packages [--offline]`),
	goOnly(`experimental registry-resolve <trust.json> <catalog.json> <signature.json> <requests.json>`),
	goOnly(`experimental registry-update <trust.json> <catalog.json> <signature.json> <requests.json> <current-sources.json>`),
	goOnly(`experimental registry-update-review [--batch] [--effects | --deny-new-effects] <trust.json> <catalog.json> <signature.json> <requests.json>`),
	goOnly(`experimental registry-update-review-export <trust.json> <catalog.json> <signature.json> <requests.json> <build/review.zip>`),
	goOnly(`experimental registry-update-review-replay <trust.json> <review.zip> <sha256> [--workspace <build/directory>]`),
	goOnly(`experimental git-snapshot <local-repository> <full-commit> <output.zip>`),
	goOnly(`experimental registry-prepare-release <local-repository> <full-commit> <build/kit.zip> --url <https-url> --sequence <n> --expires <UTC-RFC3339>`),
	shared(`experimental atlas-edit replace-body --package-uid <root-uid> --symbol <symbol-id> --body-file <workspace-file> --expected-source-sha256 <hash> [--apply]`),
	goOnly(`experimental atlas-edit preview-batch --package-uid <root-uid> --edit-file <workspace-file>`),
	goOnly(`experimental atlas-edit apply-batch --package-uid <root-uid> --edit-file <workspace-file>`),
	shared(`experimental atlas-mcp --allow-impact --max-packages <n> --max-calls <n> --max-depth <n> --max-symbols <n> --max-output-bytes <n> --max-requests <n>`),
	shared(`experimental atlas-impact --package-uid <uid> --symbol <symbol-id> --max-packages <n> --max-calls <n> --max-depth <0..64> --max-symbols <n> --max-output-bytes <n> [--locked]`),
	goOnly(`experimental atlas-ownership <module> --json`),
	goOnly(`experimental atlas-effects --package-uid <uid> [--symbol <symbol-id[#specialization]>]`),
	goOnly(`experimental sdk-contract <0.9.0|1.0.0-rc.1|1.0.0|2.0.0>`),
	goOnly(`experimental sdk-pin <2.0.0>`),
	goOnly(`experimental atlas-diff --baseline <workspace-directory> --package-uid <uid> --max-declarations <n> --max-output-bytes <n> [--symbol <module::function> --deny-new-effect filesystem]`),
	goOnly(`experimental atlas-diff --baseline <workspace-directory> --workspace [--affected] --max-packages <n> --max-declarations <n> --max-output-bytes <n>`),
	goOnly(`experimental test-plan --symbol <module::function|module::Resource::cleanup|symbol-id> [--package <package-uid>] [--symbol-package <package-uid>]`),
	shared(`experimental parse <file.fy>`),
	shared(`experimental check-syntax <file.fy>`),
	shared(`experimental check-semantics <file.fy> [<file.fy>...]`),
	shared(`experimental check <primary.fy> [--source <file.fy>]...`),
	shared(`experimental check-workspace [--locked]`),
	shared(`experimental atlas-pack overview --package-uid <uid> --max-records <count> --max-selection-bytes <bytes> --max-output-bytes <bytes> [--pack-version <1|2|3>] [--locked]`),
	shared(`experimental atlas-pack show --package-uid <uid> --symbol <symbol-id> --direction <outgoing|incoming|both> --relation <kind> [--relation <kind>]... --max-records <count> --max-relations <count> --max-selection-bytes <bytes> --max-output-bytes <bytes> [--pack-version <1|2|3>] [--locked]`),
	shared(`experimental atlas-pack around --package-uid <uid> --symbol <symbol-id> --direction <outgoing|incoming|both> --relation <kind> [--relation <kind>]... --max-records <count> --max-relations <count> --max-depth <depth> --max-selection-bytes <bytes> --max-output-bytes <bytes> [--pack-version <1|2|3>] [--locked]`),
	shared(`experimental atlas-symbols list --package-uid <uid> --kind <kind> [--kind <kind>]... [--module <module>] [--name <identifier>] [--after <full-symbol-id>] --max-symbols <count> --max-selection-bytes <bytes> --max-output-bytes <bytes> [--catalog-version <1|2|3>] [--locked]`),
	shared(`experimental atlas-calls list --package-uid <uid> --symbol <symbol-id> --direction <outgoing|incoming|both> --max-packages <count> --max-calls <count> --max-output-bytes <bytes> [--catalog-version <0|1|2>] [--locked]`),
	shared(`experimental atlas-text source --package-uid <uid> --symbol <symbol-id> --origin workspace-authored --max-fragments <count> --max-fragment-bytes <bytes> --max-text-bytes <bytes> --max-output-bytes <bytes> [--locked]`),
	shared(`experimental atlas-text documentation --package-uid <uid> --symbol <symbol-id> --origin workspace-authored --max-fragments <count> --max-fragment-bytes <bytes> --max-text-bytes <bytes> --max-output-bytes <bytes> [--locked]`),
	shared(`experimental atlas-evidence show --package-uid <uid> --symbol <symbol-id> --direction <outgoing|incoming|both> --relation <kind> [--relation <kind>]... --max-records <count> --max-relations <count> --max-selection-bytes <bytes> --max-fragment-bytes <bytes> --max-text-bytes <bytes> --max-facts-bytes <bytes> --max-text-document-bytes <bytes> --max-output-bytes <bytes> [--bundle-version <0|1|2>] [--locked]`),
	shared(`experimental check-workspace-cache --target <target-id> --cache-dir <build/path> --cache-max-entries <count> --cache-max-bytes <bytes> --cache-max-record-bytes <bytes> --cache-max-artifact-bytes <bytes> --cache-temp-max-age-seconds <seconds> [--locked]`),
	shared(`experimental check-workspace-session --target <target-id> --max-requests <count> --cache-max-entries <count> --cache-max-bytes <bytes> --cache-max-artifact-bytes <bytes> [--locked]`),
	shared(`experimental build-workspace --target x86_64-windows-msvc --profile <low|optimized> --output <build/path.exe> [--locked]`),
	shared(`experimental build-workspace --target x86_64-linux-gnu --cc <gcc|clang> --profile <low|optimized> --output <build/path> [--locked]`),
	goOnly(`experimental build-workspace --target aarch64-linux-gnu --cc gcc --profile <low|optimized> --output <build/path> [--locked [--json]]`),
	goOnly(`experimental run-workspace --target aarch64-linux-gnu --cc gcc --profile <low|optimized> [--locked]`),
	goOnly(`experimental build-lib --target aarch64-linux-gnu --cc gcc --output <build/library.zip> --export <module::function=C_symbol> [--export <module::function=C_symbol>] [--locked] [--release] [--abi-records] [--cmake [--bundle-name <name>]] [--cxx23]`),
	goOnly(`experimental build-lib --target wasm32-unknown-emscripten --cc emcc --output <build/library.zip> --export <module::function=C_symbol> [--release] [--bindings] [--diagnostics-json] [--cache]`),
	goOnly(`experimental build-lib --target wasm32-unknown-emscripten --cc emcc --plan --frame-contract (--frame-buffer|--frame-buffer-v2) --export <module::function=fairy_step> [--release] [--bindings] [--diagnostics-json]`),
	shared(`experimental run-workspace --target x86_64-windows-msvc --profile <low|optimized> [--locked]`),
	shared(`experimental run-workspace --target x86_64-linux-gnu --cc <gcc|clang> --profile <low|optimized> [--locked]`),
	shared(`experimental emit-workspace-c --target <target-id> [--locked]`),
	goOnly(`experimental emit-workspace-cxx --target <target-id> [--locked]`),
	shared(`experimental target-spec <target-id>`),
	goOnly(`experimental doctor-target <opt-in-target-id>`),
	shared(`experimental emit-c <entry.fy> [--source <file.fy>]...`),
	goOnly(`experimental why-emitted <entry.fy> --symbol <name> [--source <file.fy>]...`),
	goOnly(`experimental why-emitted --workspace --target <target-id> --symbol <name> [--locked]`),
	goOnly(`experimental scip`),
	shared(`experimental build <entry.fy> [--source <file.fy>]... --cc <clang|gcc> --profile <low|optimized> --output <build/path>`),
	shared(`experimental build-target <entry.fy> [--source <file.fy>]... --target x86_64-windows-msvc --profile <low|optimized> --output <build/path.exe>`),
	shared(`experimental run-target <entry.fy> [--source <file.fy>]... --target x86_64-windows-msvc --profile <low|optimized>`),
	shared(`experimental exec-target <entry.fy> [--source <file.fy>]... --target x86_64-windows-msvc --profile <low|optimized>`),
	shared(`experimental build-host <entry.fy> [--source <file.fy>]... --profile <low|optimized> --output <build/path.exe>`),
	shared(`experimental run-host <entry.fy> [--source <file.fy>]... --profile <low|optimized>`),
	shared(`experimental run <entry.fy> [--source <file.fy>]...`),
	shared(`--help`),
	shared(`--version`),
	goOnly(`--release-version`),
}

const header = `Fairy C Stage 0 compiler prototype

Usage:
`

const commonNotes = `The experimental commands are unstable. "fairyc new" creates one no-overwrite child starter with
an explicit package UID. --template win32 selects the embedded native Windows desktop starter;
the default and --template console preserve the console starter. Generation does not invoke Python,
a native toolchain or a GUI. Win32 builds need Windows x64/MSVC/SDK. New Win32 starters use built-in
resource and ZIP tools. Markerless projects also use built-in tools.
"fairyc package" builds a release and validates an unsigned local ZIP under dist (Windows amd64 desktop
projects only). --json selects fairyc.package-report/v1; no signing, upload or version bump occurs.
"fairyc check" verifies the local workspace. "fairyc build"
creates or replaces build/<package-name>.exe on Windows or build/<package-name> on Linux GNU amd64.
Linux builds require GCC or Clang on PATH. "fairyc run" builds and executes a temporary native
image, forwards caller stdin, bounded program output, and any arguments after "--" as the
program's process arguments, preserves ordinary program status, and retains no artifact.
"fairyc test" checks the root package, one explicitly selected root-reachable local package, or every
unambiguous root-reachable local package with --workspace plus their isolated tests/ sources. It lists
canonical test identities or runs all, exact portable test directories, exact portable test files, or exact identities through the semantic interpreter or as
isolated Windows or Linux images with --native; --json selects a stable machine report for listing or execution,
--locations adds exact-current portable source anchors, and native tests receive any process arguments
after "--" in every isolated execution. Explicit --stdin attaches caller input only when exactly one
native test is selected; native tests otherwise receive EOF. Explicit --capture-output requires
native JSON execution and adds exact base64 process streams to each outcome.
Explicit --stdin-file replays one bounded workspace-contained file from byte zero to every native test.
Explicit --timeout-seconds bounds each isolated native test process and defaults to 60 seconds.
`

const goNativeTestNotes = `Native test --jobs=2 overlaps up to two C builds while preserving execution and report order.
The default is one C build at a time.
`

const finalNotes = `"fairyc experimental emit-workspace-c" writes one private, explicitly targeted C11 bootstrap unit
to stdout without invoking a toolchain. Its generated source is compiler-internal transport, not a
cross-release C API or standalone product artifact. Pass --release to build, run, or native test for
optimization.`
const candidateLockNotes = ` Stable workspace commands read fairy.toml and refresh fairy.lock unless
--locked is supplied.
`

func GoUsage() string        { return renderUsage(false) }
func CandidateUsage() string { return renderUsage(true) }

func renderUsage(candidate bool) string {
	var out strings.Builder
	out.WriteString(header)
	for _, entry := range commands {
		line := entry.goCLI
		if candidate {
			line = entry.candidate
		}
		if line == "" {
			continue
		}
		out.WriteString("  fairyc ")
		out.WriteString(line)
		out.WriteByte('\n')
	}
	out.WriteByte('\n')
	out.WriteString(commonNotes)
	if !candidate {
		out.WriteString(goNativeTestNotes)
	}
	if candidate {
		out.WriteString(finalNotes + candidateLockNotes)
	} else {
		out.WriteString(finalNotes + " Run fairyc lock explicitly. Locked Linux AMD64 GCC and Windows AMD64 MSVC builds and runs require\nfairyc lock --native with matching options.\n")
	}
	return out.String()
}

// NativeFlags lists the stable build or run switches in display order.
func NativeFlags(command string) []string {
	if command == "build" {
		return []string{"--release", "--locked", "--cache", "--verify-native", "--json", "--timings", "--debug", "--explain-cache", "--explain-cache=v2"}
	}
	return []string{"--release", "--locked"}
}

func NativeFlagDiagnostic(command string) string {
	if command == "build" {
		// Keep the stable rejection diagnostic. Usage lists the new locked modes.
		return "command \"build\" accepts only optional --release, --locked, and --cache"
	}
	return "command \"run\" accepts only optional --release and --locked"
}

func nativeSynopsis(command string, goCLI bool) string {
	flags := NativeFlags(command)
	if command == "build" && !goCLI {
		flags = flags[:2]
	}
	line := command + " [" + strings.Join(flags, "] [") + "]"
	line = strings.Replace(line, "[--explain-cache] [--explain-cache=v2]", "[--explain-cache | --explain-cache=v2]", 1)
	if goCLI {
		line += nativeDeadlineSynopsis
	}
	if command == "run" {
		line += " [-- <program-args...>]"
	}
	return line
}
