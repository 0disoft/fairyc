package cli

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/nativesupport"
)

func TestSDKVecPushWithinCapacityStableCLI(t *testing.T) {
	runSDKNativeFixture(t, `module main;
import std::vec as vec;

fn i32 main() {
    var vec::Vec<i32> values = vec::empty<i32>();
    assert(vec::reserve<i32>(ref mut values, 2).is_ok);
    assert(vec::push_within_capacity<i32>(ref mut values, 20).is_ok);
    assert(vec::push_within_capacity<i32>(ref mut values, 22).is_ok);
    let ref i32[] view = vec::view_i32(ref values);
    assert(view.len == 2 && view[0] + view[1] == 42);
    return 0;
}
`)
}

func TestSDKVecPushWithinCapacity(t *testing.T) {
	host, err := cdriver.HostNativeTarget()
	if err != nil {
		t.Skip(err)
	}
	workspace := checkedIntegerConversionWorkspace(t, sdkVecCapacitySource)
	var diagnostics strings.Builder
	lowered, code := lowerWorkspaceExecutable(workspace.Root, false, workspaceCompilePolicy{stableDiagnostics: true}, "SDK vector capacity probe", &diagnostics)
	if code != ExitSuccess {
		t.Fatalf("lower: exit=%d %s", code, diagnostics.String())
	}
	unit, err := cbackend.EmitStorageTransfers(lowered.program, lowered.entryName, cbackend.Profile{Target: host, Dialect: cbackend.DialectC11})
	if err != nil {
		t.Fatal(err)
	}
	symbols := slices.DeleteFunc(unit.ForeignSymbols, func(symbol string) bool {
		return symbol == "vec_probe_allocations" || symbol == "vec_probe_drop" ||
			symbol == "vec_probe_drops" || symbol == "vec_probe_drop_order"
	})
	support, err := nativesupport.Source(host, symbols, nativesupport.Options{SDKStorage: true})
	if err != nil {
		t.Fatal(err)
	}
	const allocationEntry = `uint32_t fy_std_system_heap_allocate_v0(
    size_t size,
    size_t alignment,
    struct fy_std_system_heap_block_v0 *output
) {`
	if strings.Count(support, allocationEntry) != 1 {
		t.Fatal("expected one production allocator entry point")
	}
	support = "static unsigned vec_probe_allocation_count;\n" +
		strings.Replace(support, allocationEntry, allocationEntry+"\n    ++vec_probe_allocation_count;", 1) +
		sdkVecCapacityObservers
	toolchain, err := cdriver.ResolveNativeToolchain(host, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, profile := range []cdriver.Profile{cdriver.LowProfile, cdriver.OptimizedProfile} {
		t.Run(profile.Name, func(t *testing.T) {
			artifact, err := toolchain.Build(cdriver.NativeBuildOptions{
				Profile: profile, UnitSource: unit.Source, RuntimeSource: support,
			})
			if err != nil {
				t.Fatal(err)
			}
			outcome, err := toolchain.Execute(artifact, cdriver.NativeExecutionOptions{
				WorkingDirectory: t.TempDir(), Timeout: 10 * time.Second, RejectOutput: true,
			})
			if err != nil || outcome.ExitCode != 0 || outcome.Stdout != "" || outcome.Stderr != "" || outcome.TrapCategory != "" {
				t.Fatalf("vector capacity probe: %+v, err=%v", outcome, err)
			}
		})
	}
}

func TestSDKVecPushWithinCapacityRejectsLiveBorrow(t *testing.T) {
	workspace := checkedIntegerConversionWorkspace(t, `module main;
import std::vec as vec;

fn i32 main() {
    var vec::Vec<i32> values = vec::empty<i32>();
    assert(vec::push<i32>(ref mut values, 42).is_ok);
    let ref i32 borrowed = vec::at<i32>(ref values, 0);
    discard vec::push_within_capacity<i32>(ref mut values, 19);
    return *borrowed;
}
`)
	code, stdout, stderr := runForTest([]string{"check"}, workspace.Root)
	if code != ExitSourceDiagnostics || stdout != "" || !strings.Contains(stderr, "E2101") {
		t.Fatalf("live element loan: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

const sdkVecCapacitySource = `module main;
import std::vec as vec;

unsafe extern C fn u32 vec_probe_allocations();
unsafe extern C fn void vec_probe_drop(usize id);
unsafe extern C fn usize vec_probe_drops();
unsafe extern C fn u32 vec_probe_drop_order();

resource Tracked {
    usize id;
    cleanup { unsafe { vec_probe_drop(this.id); }; }
}

fn bool returns_value(Result<usize, usize> result, usize expected) {
    return switch (result) {
        case .ok(_): { false }
        case .err(value): { value == expected }
    };
}

fn void check_scalars() {
    var vec::Vec<usize> values = vec::empty<usize>();
    let u32 initial = unsafe { vec_probe_allocations() };
    assert(returns_value(vec::push_within_capacity<usize>(ref mut values, 31), 31));
    assert(vec::len<usize>(ref values) == 0 && vec::capacity<usize>(ref values) == 0);
    assert(unsafe { vec_probe_allocations() } == initial);

    assert(vec::reserve<usize>(ref mut values, 1).is_ok);
    let u32 reserved = unsafe { vec_probe_allocations() };
    assert(reserved == initial + 1);
    let usize capacity = vec::capacity<usize>(ref values);
    var usize index = 0;
    while (index < capacity) {
        let usize next = index + 1;
        assert(switch (vec::push_within_capacity<usize>(ref mut values, next)) {
            case .ok(length): { length == next }
            case .err(_): { false }
        });
        index = next;
    }
    assert(returns_value(vec::push_within_capacity<usize>(ref mut values, capacity + 1), capacity + 1));
    assert(vec::capacity<usize>(ref values) == capacity && vec::len<usize>(ref values) == capacity);
    index = 0;
    while (index < capacity) {
        assert(*vec::at<usize>(ref values, index) == index + 1);
        index += 1;
    }
    assert(switch (vec::pop<usize>(ref mut values)) {
        case .some(value): { value == capacity }
        case .none: { false }
    });
    assert(vec::push_within_capacity<usize>(ref mut values, 42).is_ok);
    assert(*vec::at<usize>(ref values, capacity - 1) == 42);
    assert(unsafe { vec_probe_allocations() } == reserved);
    assert(vec::push<usize>(ref mut values, 99).is_ok);
    assert(unsafe { vec_probe_allocations() } == reserved + 1);
    assert(vec::len<usize>(ref values) == capacity + 1);
}

fn usize check_resources() {
    var vec::Vec<Tracked> values = vec::empty<Tracked>();
    assert(vec::reserve<Tracked>(ref mut values, 1).is_ok);
    let u32 reserved = unsafe { vec_probe_allocations() };
    let usize capacity = vec::capacity<Tracked>(ref values);
    var usize id = 1;
    while (id <= capacity) {
        assert(vec::push_within_capacity<Tracked>(ref mut values, Tracked { .id = id }).is_ok);
        id += 1;
    }
    assert(unsafe { vec_probe_drops() } == 0);
    assert(switch (vec::push_within_capacity<Tracked>(ref mut values, Tracked { .id = id })) {
        case .ok(_): { false }
        case .err(returned): {
            assert(unsafe { vec_probe_drops() } == 0);
            returned.id == id
        }
    });
    assert(unsafe { vec_probe_drops() } == 1);
    assert(vec::capacity<Tracked>(ref values) == capacity && vec::len<Tracked>(ref values) == capacity);
    assert(unsafe { vec_probe_allocations() } == reserved);
    return id;
}

fn i32 main() {
    check_scalars();
    let usize expected_drops = check_resources();
    assert(unsafe { vec_probe_drops() } == expected_drops);
    assert(unsafe { vec_probe_drop_order() } == 1);
    return 0;
}
`

const sdkVecCapacityObservers = `
static uintptr_t vec_probe_drop_count;
static uintptr_t vec_probe_last_id;
static uint32_t vec_probe_reverse_order = 1;

uint32_t vec_probe_allocations(void) { return vec_probe_allocation_count; }
uintptr_t vec_probe_drops(void) { return vec_probe_drop_count; }
uint32_t vec_probe_drop_order(void) { return vec_probe_reverse_order && vec_probe_last_id == 1; }

void vec_probe_drop(uintptr_t id) {
    if (vec_probe_drop_count != 0 && id + 1 != vec_probe_last_id) {
        vec_probe_reverse_order = 0;
    }
    vec_probe_last_id = id;
    ++vec_probe_drop_count;
}
`
