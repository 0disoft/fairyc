package cli

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/atlasmap"
)

const effectReviewAppUID = "example.session.app"

func effectReviewArgs(symbol string) []string {
	args := []string{"experimental", "atlas-effects", "--package-uid", effectReviewAppUID}
	if symbol != "" {
		args = append(args, "--symbol", symbol)
	}
	return args
}

func readEffectReview(t *testing.T, root string, args []string) (atlasmap.EffectReview, string) {
	t.Helper()
	code, out, stderr := runForTest(args, root)
	var review atlasmap.EffectReview
	if code != ExitSuccess || stderr != "" || json.Unmarshal([]byte(out), &review) != nil ||
		review.Schema != "fairyc.atlas-effect-review/v1" || review.PackageUID != effectReviewAppUID ||
		strings.Contains(out, root) || review.DeclaredEffects == nil || review.ReachableEffects == nil ||
		review.ExternalCalls == nil || review.Omissions == nil || review.EffectSources == nil {
		t.Fatalf("atlas-effects = %d %q %q", code, out, stderr)
	}
	return review, out
}

func TestAtlasEffectsReviewsDependencyEffectChange(t *testing.T) {
	const source = `module main;
import answer as answer;
@effects(console, filesystem) fn i32 main() { return answer::value(); }
@effects(clock) fn i32 unrelated() { return 0; }
`
	root := writeWorkspaceSessionFixture(t, source)
	lockTestWorkspace(t, root)
	entry := atlasFunctionSymbolForPackage(t, root, effectReviewAppUID, "main")
	args := effectReviewArgs(entry.Full)
	before, out := readEffectReview(t, root, args)
	if before.Entry == nil || before.Entry.Symbol != entry.Visible || before.Entry.Name != "main" ||
		!slices.Equal(before.DeclaredEffects, []string{"console", "filesystem"}) || len(before.ReachableEffects) != 0 || before.State != "bounded" {
		t.Fatalf("baseline report: %s", out)
	}
	writeWorkspaceFile(t, root, "libs/answer/src/answer.fy", `module answer;
@effects(filesystem) fn i32 helper() { return 42; }
@effects(filesystem) pub fn i32 value() { return helper(); }
`)
	if code, out, stderr := runForTest(args, root); code != ExitPackageFailure || out != "" || stderr == "" {
		t.Fatalf("stale lock = %d %q %q", code, out, stderr)
	}
	if code, out, stderr := runForTest([]string{"check"}, root); code != ExitSuccess {
		t.Fatalf("refresh lock = %d %q %q", code, out, stderr)
	}
	lockTestWorkspace(t, root)
	after, out := readEffectReview(t, root, args)
	if !slices.Equal(after.DeclaredEffects, before.DeclaredEffects) || !slices.Equal(after.ReachableEffects, []string{"filesystem"}) ||
		after.State != "bounded" || len(after.EffectSources) != 3 {
		t.Fatalf("dependency update report: %s", out)
	}
	for _, row := range after.EffectSources {
		if row.Declaration.PackageInstance == after.PackageInstance {
			if !row.InSubject || row.Reached || row.Declaration.Name != "main" {
				t.Fatalf("unexpected entry declaration: %+v", row)
			}
		} else if row.InSubject || !row.Reached || row.Declaration.Module != "answer" ||
			!slices.Contains([]string{"helper", "value"}, row.Declaration.Name) || !slices.Equal(row.Effects, []string{"filesystem"}) {
			t.Fatalf("unexpected dependency declaration: %+v", row)
		}
	}
	_, again := readEffectReview(t, root, args)
	if again != out {
		t.Fatal("same locked input produced different review bytes")
	}
	whole, out := readEffectReview(t, root, effectReviewArgs(""))
	if whole.Entry != nil || !slices.Equal(whole.DeclaredEffects, []string{"clock", "console", "filesystem"}) ||
		!slices.Equal(whole.ReachableEffects, []string{"filesystem"}) {
		t.Fatalf("package report: %s", out)
	}
}

func TestAtlasEffectsKeepsOpaqueCallsAndConcreteSpecializations(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, `module main;
@link_name("native_probe") unsafe extern C fn i32 probe();
@effects(clock) @link_name("native_clock") unsafe extern C fn i32 native_clock();
fn i32 relay<T>(T marker) { discard marker; return unsafe { probe() }; }
fn i32 isolated() { return 1; }
@effects(clock) fn i32 annotated() { return unsafe { native_clock() }; }
fn i32 main() { return relay<i32>(42) + relay<bool>(true); }
`)
	lockTestWorkspace(t, root)
	var stderr strings.Builder
	prepared, code := prepareAtlasWorkspaceSchema(root, false, &stderr, atlasmap.LogicalSchemaV3)
	if code != ExitSuccess {
		t.Fatalf("prepare workspace: %d %s", code, stderr.String())
	}
	var relay, isolated, annotated, concrete string
	for _, partition := range prepared.partitions {
		if partition.Header().PackageUID != effectReviewAppUID {
			continue
		}
		for _, symbol := range partition.Symbols() {
			switch symbol.Declaration.Name {
			case "relay":
				relay = symbol.Visible
			case "isolated":
				isolated = symbol.Visible
			case "annotated":
				annotated = symbol.Visible
			}
		}
		for _, item := range partition.Specializations() {
			if item.Declaration.Name == "relay" && item.TypeArguments[0].Name == "bool" {
				concrete = item.ID
			}
		}
	}
	if relay == "" || isolated == "" || annotated == "" || concrete == "" {
		t.Fatal("missing expected fixture symbols")
	}
	single, out := readEffectReview(t, root, effectReviewArgs(relay+"#"+concrete))
	if single.Entry == nil || single.Entry.Specialization != concrete || single.State != "partial" ||
		len(single.DeclaredEffects) != 0 || len(single.ReachableEffects) != 0 || len(single.ExternalCalls) != 1 || len(single.Omissions) != 0 {
		t.Fatalf("concrete report: %s", out)
	}
	boundary := single.ExternalCalls[0]
	if boundary.Caller.Specialization != concrete || boundary.LinkName != "native_probe" || boundary.ABI != "C" ||
		boundary.Source != "main.fy" || boundary.EndByte-boundary.StartByte != len("probe()") {
		t.Fatalf("foreign boundary: %+v", boundary)
	}
	template, out := readEffectReview(t, root, effectReviewArgs(relay))
	if len(template.ExternalCalls) != 2 || template.ExternalCalls[0].Caller.Specialization == template.ExternalCalls[1].Caller.Specialization ||
		!slices.Equal(template.Omissions, []string{"generic-template-bodies"}) {
		t.Fatalf("generic declaration report: %s", out)
	}
	other, out := readEffectReview(t, root, effectReviewArgs(isolated))
	if other.State != "bounded" || len(other.ExternalCalls) != 0 || len(other.Omissions) != 0 {
		t.Fatalf("unrelated entry report: %s", out)
	}
	known, out := readEffectReview(t, root, effectReviewArgs(annotated))
	if known.State != "partial" || len(known.ExternalCalls) != 1 || known.ExternalCalls[0].LinkName != "native_clock" ||
		!slices.Equal(known.ReachableEffects, []string{"clock"}) {
		t.Fatalf("annotated foreign call report: %s", out)
	}
}

func TestAtlasEffectsShowsUnresolvedCallCoverage(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, `module main;
fn i32 apply(fn i32(i32) action) { return action(2); }
fn i32 main() {
    let fn i32(i32) copied = fn [] i32(i32 value) { return 40 + value; };
    return apply(copied);
}
`)
	lockTestWorkspace(t, root)
	entry := atlasFunctionSymbolForPackage(t, root, effectReviewAppUID, "main")
	review, out := readEffectReview(t, root, effectReviewArgs(entry.Visible))
	if review.State != "partial" || !slices.Contains(review.Omissions, "indirect-closure-call") || len(review.ExternalCalls) != 0 {
		t.Fatalf("indirect-call report: %s", out)
	}
}

func TestAtlasEffectsCleanupEvidence(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, `module main;
@effects(console) fn i32 observe() { return 42; }
@effects(console) resource Token { i32 value; cleanup { discard observe(); } }
@effects(console) fn i32 main() { let Token token = Token { .value = 42 }; return token.value; }
fn i32 unrelated() { return 1; }
`)
	lockTestWorkspace(t, root)
	entry := atlasFunctionSymbolForPackage(t, root, effectReviewAppUID, "main")
	review, raw := readEffectReview(t, root, effectReviewArgs(entry.Visible))
	if review.State != "bounded" || !slices.Equal(review.ReachableEffects, []string{"console"}) || len(review.Calls) != 2 {
		t.Fatalf("cleanup coverage: %s", raw)
	}
	for _, edge := range review.Calls {
		if edge.Source == "" || edge.StartByte >= edge.EndByte || !(edge.Kind == "drop" && edge.Caller.Name == "main" && edge.Callee.Name == "Token" ||
			edge.Kind == "cleanup-call" && edge.Caller.Name == "Token" && edge.Callee.Name == "observe") {
			t.Fatalf("cleanup edge: %+v", edge)
		}
	}
	unrelated := atlasFunctionSymbolForPackage(t, root, effectReviewAppUID, "unrelated")
	other, _ := readEffectReview(t, root, effectReviewArgs(unrelated.Visible))
	if other.State != "bounded" || len(other.Calls) != 0 {
		t.Fatalf("unrelated entry: %+v", other)
	}
}

func TestAtlasEffectsApprovalUncertainty(t *testing.T) {
	clean := atlasmap.EffectReview{State: "bounded", ReachableEffects: []string{"clock"}}
	ffi := atlasmap.EffectReview{State: "partial", ExternalCalls: []atlasmap.EffectReviewExternal{{LinkName: "probe"}}}
	closure := atlasmap.EffectReview{State: "partial", Omissions: []string{"indirect-closure-call"}}
	if got := compareReviewEffects(ffi, closure); got.Decision != "unknown" || !slices.Equal(got.Reasons, []string{"before:external-ffi", "after:indirect-closure-call"}) {
		t.Fatalf("unknown calls: %+v", got)
	}
	if got := compareReviewEffects(clean, atlasmap.EffectReview{State: "bounded"}); got.Decision != "pass" || !slices.Equal(got.Removed, []string{"clock"}) {
		t.Fatalf("removed: %+v", got)
	}
}
