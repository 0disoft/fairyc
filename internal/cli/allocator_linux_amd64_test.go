package cli

import (
	"os"
	"strings"
	"testing"
)

func TestAllocatorPolicies(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, `module main;
import std::allocator as a;
import std::vec as vec;

fn Result<usize,u32> acquire(ref a::Allocator owner, usize n) {
    let b=a::create_in(owner,n)?;
    return .ok(a::view(ref b).len);
}
fn Result<i32,u32> run() {
    let system=a::system()?;
    var data=a::create_in(ref system,4)?;
    mem::fill(a::view_mut(ref mut data),9);
    assert(a::resize(ref mut data,8).is_ok);
    assert(a::view(ref data)[3]==9 && a::view(ref data)[4]==0);
    assert(a::resize(ref mut data,0).is_ok);
    let fixed=a::fixed_buffer(8)?;
    {
        var b=a::create_in(ref fixed,8)?;
        mem::fill(a::view_mut(ref mut b),7);
        assert(!acquire(ref fixed,1).is_ok);
        assert(!a::resize(ref mut b,9).is_ok);
        assert(a::view(ref b)[7]==7);
    }
    assert(acquire(ref fixed,8).is_ok);
    var arena=a::bump(12)?;
    assert(acquire(ref arena,8).is_ok);
    assert(!acquire(ref arena,5).is_ok);
    assert(a::reset(ref mut arena)==0);
    assert(acquire(ref arena,12).is_ok);
    let pool=a::fixed_pool(12,2)?;
    var v=a::empty_in<i32>(ref pool);
    assert(a::push<i32>(ref mut v,11).is_ok);
    assert(a::push<i32>(ref mut v,22).is_ok);
    assert(a::push<i32>(ref mut v,33).is_ok);
    assert(switch(a::push<i32>(ref mut v,44)){case .ok(_):{false}case .err(x):{x==44}});
    assert(a::len<i32>(ref v)==3 && *a::at<i32>(ref v,0)==11);
    assert(switch(a::pop<i32>(ref mut v)){case .some(x):{x==33}case .none:{false}});
    {
        var b=a::create_in(ref pool,12)?;
        mem::fill(a::view_mut(ref mut b),255);
        assert(!acquire(ref pool,1).is_ok);
    }
    let again=a::create_in(ref pool,12)?;
    assert(a::view(ref again)[11]==0);
    let normal=vec::empty<i32>();
    assert(vec::len<i32>(ref normal)==0);
    return .ok(42);
}
fn i32 main(){return switch(run()){case .ok(n):{n}case .err(_):{1}};}`)
	lockTestWorkspace(t, root)
	checkLockedNativeWorkspaceStatus(t, root, 42)
}

func TestAllocatorLifetime(t *testing.T) {
	for _, body := range []string{
		"var b=a::create_in(ref owner,4)?;destroy(owner);",
		"var v=a::empty_in<i32>(ref owner);discard a::reset(ref mut owner);",
		"let alias=ref owner;let v=a::empty_in<i32>(alias);destroy(owner);",
	} {
		root := writeWorkspaceSessionFixture(t, `module main;
import std::allocator as a;
fn void destroy(a::Allocator value){}
fn Result<i32,u32> test(){var owner=a::bump(128)?;`+body+`return .ok(1);}
fn i32 main(){return 0;}`)
		if code, _, diag := runForTest([]string{"check"}, root); code != ExitSourceDiagnostics || !strings.Contains(diag, "E1110") {
			t.Fatalf("%s: %d %s", body, code, diag)
		}
	}
}

func TestAllocatorCustom(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, `module main;
import std::allocator as a;
@ffi_unchecked unsafe extern C fn ptr mut void hooks();
unsafe extern C fn i32 observe();
fn Result<i32,u32> run(){
    let owner=unsafe{a::custom(hooks())}?;
    var b=a::create_in(ref owner,4)?;
    mem::fill(a::view_mut(ref mut b),7);
    assert(a::resize(ref mut b,8).is_ok);
    assert(!a::resize(ref mut b,9).is_ok);
    assert(a::view(ref b)[3]==7 && a::view(ref b)[7]==0);
    let fail=a::create_in(ref owner,10)?;
    return .ok(0);
}
fn i32 main(){assert(!run().is_ok);return unsafe{observe()};}`)
	header, err := os.ReadFile("../cstdlib/allocator_v1.h")
	if err != nil {
		t.Fatal(err)
	}
	writeWorkspaceFile(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["native/hooks.c"]}`)
	writeWorkspaceFile(t, root, "native/hooks.c", string(header)+`
#include <stdint.h>
#include <stdlib.h>
static unsigned calls, releases, destroyed;
static void *resize(void *ctx, void *ptr, size_t old, size_t n, size_t align) {
    (void)ctx;
    if (align != 1 || destroyed) abort();
    if (n == 0) {
        if (old != 8 || !ptr) abort();
        ++releases;
        free(ptr);
        return NULL;
    }
    ++calls;
    return n <= 8 ? realloc(ptr, n) : NULL;
}
static void destroy(void *ctx) { (void)ctx; if (releases != 1) abort(); ++destroyed; }
static struct fy_allocator_hooks_v1 table = {NULL, resize, destroy};
void *hooks(void) {return &table;}
int32_t observe(void) {return calls==4 && releases==1 && destroyed==1 ? 42 : 1;}
`)
	for _, args := range [][]string{{"prepare", "--all"}, {"run", "--locked"}, {"run", "--release", "--locked"}} {
		want := 42
		if args[0] == "prepare" {
			want = 0
		}
		if code, out, diag := runForTest(args, root); code != want || diag != "" {
			t.Fatalf("%v: %d %s %s", args, code, out, diag)
		}
	}
}

func TestAllocatorContract(t *testing.T) {
	report, err := makeSDKContractReport("2.0.0")
	if err != nil || len(report.Bundles) != 8 {
		t.Fatalf("SDK bundles: %v %d", err, len(report.Bundles))
	}
	found := map[string]string{}
	for _, m := range report.Modules {
		if m.Name == "std::allocator" && m.Optional {
			for _, e := range m.Exports {
				found[e.Name] = e.DependsOn
			}
		}
	}
	for _, name := range []string{"create_in", "empty_in"} {
		if found[name] != "owner" {
			t.Fatalf("missing dependency for %s: %v", name, found)
		}
	}
}

func TestAllocatorVectorCleanup(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, `module main;
import std::allocator as a;
unsafe extern C fn void record_drop(i32 id);
unsafe extern C fn i32 order();
resource Token { i32 id; cleanup { unsafe { record_drop(this.id); }; } }
fn Result<i32,u32> run(){
 let owner=a::fixed_buffer(8)?;
 var v=a::empty_in<Token>(ref owner);
 assert(a::push<Token>(ref mut v,Token{.id=1}).is_ok);
 assert(a::push<Token>(ref mut v,Token{.id=2}).is_ok);
 assert(switch(a::push<Token>(ref mut v,Token{.id=3})){
 case .ok(_):{false}
 case .err(item):{item.id==3}
 });
 assert(unsafe{order()}==3);
 return .ok(42);
}
fn i32 main(){
 assert(run().is_ok);
 assert(unsafe{order()}==321);
 return 42;
}`)
	writeWorkspaceFile(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["native/drop.c"]}`)
	writeWorkspaceFile(t, root, "native/drop.c", `#include <stdint.h>
static int32_t count;
void record_drop(int32_t id) {count=count*10+id;}
int32_t order(void) {return count;}
`)
	for _, args := range [][]string{{"prepare", "--all"}, {"run", "--locked"}, {"run", "--release", "--locked"}} {
		want := 42
		if args[0] == "prepare" {
			want = 0
		}
		if code, out, diag := runForTest(args, root); code != want || diag != "" {
			t.Fatalf("%v: %d %s %s", args, code, out, diag)
		}
	}
}
