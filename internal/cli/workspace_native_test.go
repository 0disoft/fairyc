package cli

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/compiler"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func TestParseWorkspaceTargetOptions(t *testing.T) {
	t.Parallel()
	build, err := parseWorkspaceTargetOptions("build-workspace", []string{
		"--profile", "optimized", "--locked", "--output", "build/app.exe", "--target", string(target.X8664WindowsMSVC),
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	if build.targetID != target.X8664WindowsMSVC || build.profile != cdriver.OptimizedProfile || build.output != "build/app.exe" || !build.locked {
		t.Fatalf("build options = %+v", build)
	}
	linuxBuild, err := parseWorkspaceTargetOptions("build-workspace", []string{
		"--output", "build/app", "--profile", "optimized", "--cc", "gcc", "--target", string(target.X8664LinuxGNU),
	}, true)
	if err != nil || linuxBuild.targetID != target.X8664LinuxGNU || linuxBuild.compilerName != "gcc" ||
		linuxBuild.output != "build/app" || linuxBuild.profile != cdriver.OptimizedProfile {
		t.Fatalf("Linux build options = %+v, %v", linuxBuild, err)
	}
	clangBuild, err := parseWorkspaceTargetOptions("build-workspace", []string{
		"--target", string(target.X8664LinuxGNU), "--cc", "clang", "--profile", "low", "--output", "build/app",
	}, true)
	if err != nil || clangBuild.compilerName != "clang" {
		t.Fatalf("Linux Clang build options = %+v, %v", clangBuild, err)
	}
	run, err := parseWorkspaceTargetOptions("run-workspace", []string{
		"--target", string(target.X8664WindowsMSVC), "--profile", "low",
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	if run.targetID != target.X8664WindowsMSVC || run.profile != cdriver.LowProfile || run.output != "" || run.locked {
		t.Fatalf("run options = %+v", run)
	}
	linuxRun, err := parseWorkspaceTargetOptions("run-workspace", []string{
		"--target", string(target.X8664LinuxGNU), "--cc", "gcc", "--profile", "optimized", "--locked",
	}, false)
	if err != nil || linuxRun.targetID != target.X8664LinuxGNU || linuxRun.compilerName != "gcc" ||
		linuxRun.profile != cdriver.OptimizedProfile || !linuxRun.locked || linuxRun.output != "" {
		t.Fatalf("Linux run options = %+v, %v", linuxRun, err)
	}

	for _, test := range []struct {
		command       string
		arguments     []string
		requireOutput bool
		contains      string
	}{
		{command: "build-workspace", requireOutput: true, contains: "requires --target"},
		{command: "build-workspace", arguments: []string{"main.fy"}, requireOutput: true, contains: "does not accept"},
		{command: "build-workspace", arguments: []string{"--target", string(target.X8664WindowsMSVC), "--profile", "low"}, requireOutput: true, contains: "requires --output"},
		{command: "build-workspace", arguments: []string{"--target", string(target.X8664LinuxGNU), "--profile", "low", "--output", "build/app"}, requireOutput: true, contains: "requires --cc"},
		{command: "build-workspace", arguments: []string{"--target", string(target.X8664LinuxGNU), "--cc", "msvc", "--profile", "low", "--output", "build/app"}, requireOutput: true, contains: "--cc gcc or --cc clang"},
		{command: "build-workspace", arguments: []string{"--target", string(target.X8664LinuxGNU), "--cc", "gcc", "--profile", "low", "--output", "build/app.exe"}, requireOutput: true, contains: "Linux output must not end"},
		{command: "build-workspace", arguments: []string{"--target", string(target.X8664WindowsMSVC), "--cc", "gcc", "--profile", "low", "--output", "build/app.exe"}, requireOutput: true, contains: "does not accept --cc"},
		{command: "run-workspace", arguments: []string{"--target", string(target.X8664WindowsMSVC), "--profile", "low", "--output", "build/app.exe"}, contains: "does not accept"},
		{command: "run-workspace", arguments: []string{"--target", string(target.X8664LinuxGNU), "--profile", "low"}, contains: "requires --cc"},
		{command: "run-workspace", arguments: []string{"--target", string(target.X8664WindowsMSVC), "--cc", "gcc", "--profile", "low"}, contains: "does not accept --cc"},
		{command: "run-workspace", arguments: []string{"--target", string(target.X8664WindowsMSVC), "--profile", "fast"}, contains: "profile low"},
		{command: "run-workspace", arguments: []string{"--target", string(target.X8664WindowsMSVC), "--profile"}, contains: "requires a value"},
		{command: "run-workspace", arguments: []string{"--target", string(target.X8664WindowsMSVC), "--profile", "low", "--locked", "--locked"}, contains: "more than once"},
	} {
		if _, err := parseWorkspaceTargetOptions(test.command, test.arguments, test.requireOutput); err == nil || !strings.Contains(err.Error(), test.contains) {
			t.Errorf("parseWorkspaceTargetOptions(%q, %q) error = %v; want containing %q", test.command, test.arguments, err, test.contains)
		}
	}
}

func TestParseStableNativeOptions(t *testing.T) {
	t.Parallel()
	for _, command := range []string{"build", "run"} {
		development, err := parseStableNativeOptions(command, nil)
		if err != nil || development.locked || development.release {
			t.Fatalf("%s development options = %+v, %v", command, development, err)
		}
		release, err := parseStableNativeOptions(command, []string{"--locked", "--release"})
		if err != nil || !release.locked || !release.release {
			t.Fatalf("%s release options = %+v, %v", command, release, err)
		}
		for _, arguments := range [][]string{
			{"main.fy"},
			{"--profile", "optimized"},
			{"--release", "--release"},
			{"--locked", "--locked"},
		} {
			if _, err := parseStableNativeOptions(command, arguments); err == nil {
				t.Errorf("parseStableNativeOptions(%q, %q) succeeded", command, arguments)
			}
		}
	}
	cached, err := parseStableNativeOptions("build", []string{"--cache", "--locked", "--release"})
	if err != nil || !cached.cache || !cached.locked || !cached.release {
		t.Fatalf("cached build options = %+v, %v", cached, err)
	}
	for _, args := range [][]string{{"--cache"}, {"--cache", "--locked", "--cache"}} {
		if _, err := parseStableNativeOptions("build", args); err == nil {
			t.Errorf("build accepted %q", args)
		}
	}
	if _, err := parseStableNativeOptions("run", []string{"--locked", "--cache"}); err == nil {
		t.Error("run accepted --cache")
	}
}

func TestSplitStableRunArgumentsSeparatesProgramArguments(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name              string
		arguments         []string
		compilerArguments []string
		programArguments  []string
	}{
		{name: "no delimiter", arguments: []string{"--release", "--locked"}, compilerArguments: []string{"--release", "--locked"}},
		{name: "bare delimiter", arguments: []string{"--"}, programArguments: []string{}},
		{name: "option then delimiter", arguments: []string{"--release", "--", "x"}, compilerArguments: []string{"--release"}, programArguments: []string{"x"}},
		{name: "flag-looking program argument", arguments: []string{"--", "--locked"}, programArguments: []string{"--locked"}},
		{name: "empty program argument", arguments: []string{"--", ""}, programArguments: []string{""}},
		{name: "multiple program arguments", arguments: []string{"--", "a", "b", "c"}, programArguments: []string{"a", "b", "c"}},
	}
	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			compilerArguments, programArguments, err := splitStableRunArguments(test.arguments)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(compilerArguments, test.compilerArguments) {
				t.Errorf("compiler arguments = %v, want %v", compilerArguments, test.compilerArguments)
			}
			if !slices.Equal(programArguments, test.programArguments) {
				t.Errorf("program arguments = %v, want %v", programArguments, test.programArguments)
			}
		})
	}
}

func TestSplitStableRunArgumentsRejectsEmbeddedNUL(t *testing.T) {
	t.Parallel()
	for _, arguments := range [][]string{
		{"--", "a\x00b"},
		{"--locked", "--", "ok", "\x00"},
	} {
		_, _, err := splitStableRunArguments(arguments)
		if err == nil || !strings.Contains(err.Error(), "NUL byte") {
			t.Errorf("splitStableRunArguments(%q) error = %v; want NUL rejection", arguments, err)
		}
	}
}

func TestStableRunRejectsEmbeddedNULBeforeCompilation(t *testing.T) {
	t.Parallel()
	code, stdout, stderr := runForTest([]string{"run", "--", "a\x00b"}, t.TempDir())
	if code != ExitInvalidInvocation || stdout != "" || !strings.Contains(stderr, "NUL byte") {
		t.Fatalf("Run() = code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestStableRunRejectsUnknownFlagBeforeDelimiter(t *testing.T) {
	t.Parallel()
	code, stdout, stderr := runForTest([]string{"run", "--bogus", "--", "x"}, t.TempDir())
	if code != ExitInvalidInvocation || stdout != "" || !strings.Contains(stderr, "accepts only optional --release and --locked") {
		t.Fatalf("Run() = code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestStableBuildRejectsProgramDelimiter(t *testing.T) {
	t.Parallel()
	code, stdout, stderr := runForTest([]string{"build", "--", "x"}, t.TempDir())
	if code != ExitInvalidInvocation || stdout != "" || !strings.Contains(stderr, "accepts only optional --release, --locked, and --cache") {
		t.Fatalf("Run() = code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestStableNativeCommandsPreserveWorkspaceFailureCategories(t *testing.T) {
	t.Parallel()
	for _, command := range []string{"build", "run"} {
		code, stdout, stderr := runForTest([]string{command}, t.TempDir())
		if code != ExitPackageFailure || stdout != "" || !strings.Contains(stderr, "fairy.toml") {
			t.Fatalf("%s missing stable workspace = (%d, %q, %q)", command, code, stdout, stderr)
		}
	}

	root := t.TempDir()
	writeWorkspaceFile(t, root, "fairy.toml", `schema = "fairyc.manifest/v1"
[package]
uid = "example.stable-build.invalid"
name = "invalid"
version = "1.0.0"
language = "fairyc-language/21"
source = "src"
`)
	writeWorkspaceFile(t, root, "src/main.fy", "module main;\nfn i32 broken( { return 0; }\n")
	for _, command := range []string{"build", "run"} {
		code, stdout, stderr := runForTest([]string{command}, root)
		if code != ExitSourceDiagnostics || stdout != "" || !strings.Contains(stderr, "E0007") {
			t.Fatalf("stable %s source diagnostics = (%d, %q, %q)", command, code, stdout, stderr)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "build")); !os.IsNotExist(err) {
		t.Fatalf("build path after source failure = %v", err)
	}

	writeWorkspaceFile(t, root, "src/main.fy", "module main;\n@mystery\nfn i32 main() { return 42; }\n")
	for _, command := range []string{"build", "run"} {
		code, stdout, stderr := runForTest([]string{command}, root)
		if code != ExitSourceDiagnostics || stdout != "" ||
			!strings.Contains(stderr, "semantic subset does not support function attribute @mystery") ||
			strings.Contains(stderr, "experimental semantic subset") {
			t.Fatalf("stable %s unsupported semantics = (%d, %q, %q)", command, code, stdout, stderr)
		}
	}
}

func TestPackageWorkspaceReachesQualifiedWindowsCEmission(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeNativeWorkspace(t, root, true)
	workspace, err := workspaceloader.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	input, err := workspace.SemanticInput()
	if err != nil {
		t.Fatal(err)
	}
	checked, err := compiler.CheckPackages(input)
	if err != nil {
		t.Fatal(err)
	}
	if !checked.Verified {
		t.Fatalf("workspace did not reach verified MIR: %+v", checked.Semantic)
	}
	entry, err := workspaceEntryName(workspace)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(entry, "$p") || !strings.HasSuffix(entry, "::main::main") {
		t.Fatalf("workspace entry = %q", entry)
	}
	unit, err := cbackend.Emit(checked.MIR, entry, cbackend.Stage0WindowsMSVCProfile())
	if err != nil {
		t.Fatal(err)
	}
	if unit.Entry != entry || len(unit.Functions) != 2 || !strings.Contains(unit.Source, "int main(void)") {
		t.Fatalf("C unit = entry %q, functions %v", unit.Entry, unit.Functions)
	}
}

func TestStdTextQuickstartReachesQualifiedWindowsCEmission(t *testing.T) {
	t.Parallel()
	repositoryRoot := filepath.Join("..", "..")
	manifest, err := os.ReadFile(filepath.Join(repositoryRoot, "examples", "std_text_quickstart", "fairy.toml"))
	if err != nil {
		t.Fatal(err)
	}
	entrySource, err := os.ReadFile(filepath.Join(repositoryRoot, "examples", "std_text_quickstart", "src", "main.fy"))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	writeWorkspaceFile(t, root, "fairy.toml", string(manifest))
	writeWorkspaceFile(t, root, "src/main.fy", string(entrySource))
	workspace, err := workspaceloader.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	input, err := workspace.SemanticInput()
	if err != nil {
		t.Fatal(err)
	}
	checked, err := compiler.CheckPackages(input)
	if err != nil {
		t.Fatal(err)
	}
	if !checked.Verified {
		t.Fatalf("std::text quickstart did not reach verified MIR: %+v", checked.Semantic)
	}
	entry, err := workspaceEntryName(workspace)
	if err != nil {
		t.Fatal(err)
	}
	unit, err := cbackend.Emit(checked.MIR, entry, cbackend.Stage0WindowsMSVCProfile())
	if err != nil {
		t.Fatal(err)
	}
	if unit.Entry != entry || !strings.Contains(unit.Source, "fy_std_string_copy_storage_v0") ||
		!strings.Contains(unit.Source, "fy_std_cstring_from_text_storage_v0") ||
		!strings.Contains(unit.Source, "fy_std_text_utf8_valid_v0") ||
		!strings.Contains(unit.Source, "int main(void)") {
		t.Fatalf("std::text C unit = entry %q, foreign symbols %v", unit.Entry, unit.ForeignSymbols)
	}
}

func TestStdAllocQuickstartReachesQualifiedWindowsCEmission(t *testing.T) {
	t.Parallel()
	repositoryRoot := filepath.Join("..", "..")
	manifest, err := os.ReadFile(filepath.Join(repositoryRoot, "examples", "std_alloc_quickstart", "fairy.toml"))
	if err != nil {
		t.Fatal(err)
	}
	entrySource, err := os.ReadFile(filepath.Join(repositoryRoot, "examples", "std_alloc_quickstart", "src", "main.fy"))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	writeWorkspaceFile(t, root, "fairy.toml", string(manifest))
	writeWorkspaceFile(t, root, "src/main.fy", string(entrySource))
	workspace, err := workspaceloader.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	input, err := workspace.SemanticInput()
	if err != nil {
		t.Fatal(err)
	}
	checked, err := compiler.CheckPackages(input)
	if err != nil {
		t.Fatal(err)
	}
	if !checked.Verified {
		t.Fatalf("std::alloc quickstart did not reach verified MIR: %+v", checked.Semantic)
	}
	entry, err := workspaceEntryName(workspace)
	if err != nil {
		t.Fatal(err)
	}
	unit, err := cbackend.Emit(checked.MIR, entry, cbackend.Stage0WindowsMSVCProfile())
	if err != nil {
		t.Fatal(err)
	}
	if unit.Entry != entry || !strings.Contains(unit.Source, "fy_std_arena_initialize_v0") ||
		!strings.Contains(unit.Source, "fy_std_arena_drop_v0") || !strings.Contains(unit.Source, "int main(void)") {
		t.Fatalf("std::alloc C unit = entry %q, foreign symbols %v", unit.Entry, unit.ForeignSymbols)
	}
}

func TestRegionQuickstartReachesQualifiedWindowsCEmission(t *testing.T) {
	t.Parallel()
	repositoryRoot := filepath.Join("..", "..")
	manifest, err := os.ReadFile(filepath.Join(repositoryRoot, "examples", "regions", "fairy.toml"))
	if err != nil {
		t.Fatal(err)
	}
	entrySource, err := os.ReadFile(filepath.Join(repositoryRoot, "examples", "regions", "src", "main.fy"))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	writeWorkspaceFile(t, root, "fairy.toml", string(manifest))
	writeWorkspaceFile(t, root, "src/main.fy", string(entrySource))
	workspace, err := workspaceloader.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	input, err := workspace.SemanticInput()
	if err != nil {
		t.Fatal(err)
	}
	checked, err := compiler.CheckPackages(input)
	if err != nil {
		t.Fatal(err)
	}
	if !checked.Verified {
		t.Fatalf("Region quickstart did not reach verified MIR: %+v", checked.Semantic)
	}
	entry, err := workspaceEntryName(workspace)
	if err != nil {
		t.Fatal(err)
	}
	unit, err := cbackend.Emit(checked.MIR, entry, cbackend.Stage0WindowsMSVCProfile())
	if err != nil {
		t.Fatal(err)
	}
	wantSymbols := []string{
		"fy_std_arena_drop_v0",
		"fy_std_arena_initialize_v0",
		"fy_std_region_allocate_zeroed_v0",
		"fy_std_region_begin_v0",
		"fy_std_region_reset_v0",
	}
	for _, symbol := range wantSymbols {
		if !slices.Contains(unit.ForeignSymbols, symbol) {
			t.Fatalf("Region C unit is missing foreign symbol %q: %v", symbol, unit.ForeignSymbols)
		}
	}
	if unit.Entry != entry ||
		!strings.Contains(unit.Source, "fy_std_region_begin_v0") ||
		!strings.Contains(unit.Source, "fy_std_region_allocate_zeroed_v0") ||
		!strings.Contains(unit.Source, "fy_std_region_reset_v0") ||
		!strings.Contains(unit.Source, ".tag = FY_RESULT_OK") ||
		!strings.Contains(unit.Source, ".tag = FY_RESULT_ERR") ||
		!strings.Contains(unit.Source, "sizeof(int32_t), _Alignof(int32_t)") ||
		!strings.Contains(unit.Source, "sizeof(fy_array_") ||
		!strings.Contains(unit.Source, "sizeof(fy_struct_") {
		t.Fatalf("Region C unit = entry %q, foreign symbols %v", unit.Entry, unit.ForeignSymbols)
	}
}

func TestExperimentalWorkspaceBuildRejectsMissingRootEntryBeforeToolchain(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeNativeWorkspace(t, root, false)
	code, stdout, stderr := runForTest([]string{
		"experimental", "build-workspace", "--target", string(target.X8664WindowsMSVC),
		"--profile", "low", "--output", "build/app.exe",
	}, root)
	if code != ExitInvalidInvocation || stdout != "" || !strings.Contains(stderr, "root entry") {
		t.Fatalf("Run() = code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestStableWorkspaceBuildRejectsMissingRootEntryBeforeToolchain(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeNativeWorkspace(t, root, false)
	code, stdout, stderr := runForTest([]string{"build"}, root)
	if code != ExitInvalidInvocation || stdout != "" || !strings.Contains(stderr, "root entry") {
		t.Fatalf("Run() = code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(root, "build", "app.exe")); !os.IsNotExist(err) {
		t.Fatalf("stable build artifact after missing entry = %v", err)
	}
}

func TestStableWorkspaceRunRecordTagsWithPrivateTransports(t *testing.T) {
	if _, err := cdriver.HostNativeTarget(); err != nil {
		t.Skip(err)
	}
	for _, test := range []struct {
		name, source string
	}{
		{"closure", `module main;
@repr(C) struct fy_closure_i32 { i32 value; }
fn i32 main() {
    let record = fy_closure_i32 { .value = 41 };
    let fn i32(i32) identity = fn [] i32(i32 x) { return x; };
    return identity(record.value) - 41;
}
`},
		{"mutable-struct-view", `module main;
@repr(C) struct fy_mut_struct_slice { i32 value; }
struct Point { i32 value; }
fn void change(ref mut Point[] items) {
    for (let ref mut Point item in items) { item.value = 7; }
}
fn i32 main() {
    let record = fy_mut_struct_slice { .value = 7 };
    var points = [Point { .value = 0 }, Point { .value = 0 }];
    let ref mut Point[] view = ref mut points;
    change(view);
    return points[0].value - record.value;
}
`},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			writeTestSource(t, root, "fairy.toml", `schema = "fairyc.manifest/v1"
[package]
uid = "test.native-record-tag"
name = "native-record-tag"
version = "1.0.0"
language = "fairyc-language/21"
source = "src"
`)
			writeTestSource(t, root, "src/main.fy", test.source)
			if code, out, diag := runForTest([]string{"check"}, root); code != ExitSuccess || diag != "" {
				t.Fatalf("check: %d %q %q", code, out, diag)
			}
			prepareLockedBuildFixture(t, root)
			args, _ := nativeProofCommand(t, root, "run")
			if code, out, diag := runForTest(args, root); code != ExitSuccess || out != "" || diag != "" {
				t.Fatalf("run: %d %q %q", code, out, diag)
			}
		})
	}
}

func TestStableWorkspaceRunRejectsMissingRootEntryBeforeToolchain(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeNativeWorkspace(t, root, false)
	stdin := &countingReader{}
	var stdout strings.Builder
	var stderr strings.Builder
	code := RunWithInput([]string{"run"}, root, stdin, &stdout, &stderr)
	if code != ExitInvalidInvocation || stdout.String() != "" || !strings.Contains(stderr.String(), "root entry") {
		t.Fatalf("RunWithInput() = code %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
	}
	if stdin.reads != 0 {
		t.Fatalf("stable run consumed stdin %d time(s) before successful compilation", stdin.reads)
	}
	if matches, err := filepath.Glob(filepath.Join(root, "build", "*.exe")); err != nil || len(matches) != 0 {
		t.Fatalf("stable run artifacts after missing entry = %v, %v", matches, err)
	}
}

type countingReader struct {
	reads int
}

func (reader *countingReader) Read([]byte) (int, error) {
	reader.reads++
	return 0, io.EOF
}

func TestExperimentalWorkspaceBuildFailsClosedOutsideWindowsAMD64(t *testing.T) {
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
		t.Skip("live package-aware MSVC build belongs to the configured Windows host smoke")
	}
	root := t.TempDir()
	writeNativeWorkspace(t, root, true)
	code, stdout, stderr := runForTest([]string{
		"experimental", "build-workspace", "--target", string(target.X8664WindowsMSVC),
		"--profile", "low", "--output", "build/app.exe",
	}, root)
	if code != ExitBuildFailure || stdout != "" || !strings.Contains(stderr, "requires windows/amd64") {
		t.Fatalf("Run() = code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if matches, err := filepath.Glob(filepath.Join(root, "build", "*.exe")); err != nil || len(matches) != 0 {
		t.Fatalf("build artifacts = %v, %v", matches, err)
	}
}

func writeNativeWorkspace(t *testing.T, root string, withEntry bool) {
	t.Helper()
	writeWorkspaceFile(t, root, "fairy.toml", `schema = "fairyc.manifest/v1"
[package]
uid = "example.native.app"
name = "app"
version = "1.0.0"
language = "fairyc-language/21"
source = "src"
[workspace]
members = ["libs/answer"]
[dependencies.answer]
path = "libs/answer"
version = "1.0.0"
features = []
`)
	entry := "fn i32 not_main() { return answer::value(); }"
	if withEntry {
		entry = "fn i32 main() { return answer::value(); }"
	}
	writeWorkspaceFile(t, root, "src/main.fy", "module main;\n\nimport answer as answer;\n\n"+entry+"\n")
	writeWorkspaceFile(t, root, "libs/answer/fairy.toml", `schema = "fairyc.manifest/v1"
[package]
uid = "example.native.answer"
name = "answer"
version = "1.0.0"
language = "fairyc-language/21"
source = "src"
`)
	writeWorkspaceFile(t, root, "libs/answer/src/answer.fy", "module answer;\n\npub fn i32 value() { return 42; }\n")
}
