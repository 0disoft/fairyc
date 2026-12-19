/**
 * Canonical source-of-truth snippets mirrored across all locale docs and compiled by
 * scripts/check-doc-examples.mjs. Comment lines are normalized away when matching locales.
 */
export const docExamples = [
	{
		id: 'first-program-manifest',
		page: 'start/first-program.md',
		kind: 'toml',
		source: `schema = "fairyc.manifest/v1"

[package]
uid = "example.hello-fairy"
name = "hello-fairy"
version = "0.1.0"
language = "fairyc-language/22"
source = "src"`,
	},
	{
		id: 'first-program-main',
		page: 'start/first-program.md',
		kind: 'fy',
		source: `export answer() -> i32 {
    return 77
}

main() -> i32 {
    return answer() - 77
}`,
	},
	{
		id: 'first-program-test',
		page: 'start/first-program.md',
		kind: 'fy',
		source: `use main as app

@test
answer_is_77() {
    assert(app.answer() == 77)
}`,
	},
	{
		id: 'control-flow-generics',
		page: 'language/control-flow-and-functions.md',
		kind: 'fy',
		source: `pick_first[T](first: T, second: T) -> T {
    return first
}

demo_generic() -> i32 {
    return pick_first@[i32](77, 0)
}`,
	},
	{
		id: 'structs-parse-error-enum',
		page: 'language/structs-enums-and-errors.md',
		kind: 'fy',
		source: `enum ParseError {
    Empty
    InvalidByte {
        offset: u8
        byte: u8
    }
}`,
	},
	{
		id: 'structs-parse-error-switch',
		page: 'language/structs-enums-and-errors.md',
		kind: 'fy',
		source: `code_of(err: ParseError) -> i32 {
    return switch (err) {
        case .Empty: { 1 }
        case .InvalidByte { offset: pos, byte: _ }: {
            (pos as i32) + 10
        }
    }
}`,
	},
	{
		id: 'structs-add-one-result',
		page: 'language/structs-enums-and-errors.md',
		kind: 'fy',
		source: `add_one(input: result[i32, ParseError]) -> i32 fails ParseError {
    n := try input
    return n + 1
}`,
	},
	{
		id: 'memory-region-alloc',
		page: 'language/memory-and-resources.md',
		kind: 'fy',
		source: `use std.alloc

use_scratch(arena: alloc.Arena) -> i32 {
    var mutable_arena := move arena
    region scratch in edit mutable_arena {
    }
    return 0
}`,
	},
	{
		id: 'modules-app-math',
		page: 'language/modules-and-projects.md',
		kind: 'fy',
		source: `export add(a: i32, b: i32) -> i32 {
    return a + b
}`,
	},
	{
		id: 'modules-main',
		page: 'language/modules-and-projects.md',
		kind: 'fy',
		source: `use app.math as math
use std.io

@effects(console)
main() -> i32 {
    v := math.add(70, 7)
    _ := io.write_i32(v) catch err {
        return 1
    }
    return 0
}`,
	},
	{
		id: 'modules-manifest',
		page: 'language/modules-and-projects.md',
		kind: 'toml',
		source: `schema = "fairyc.manifest/v1"

[package]
uid = "example.my-app"
name = "my-app"
version = "0.1.0"
language = "fairyc-language/22"
source = "src"

[workspace]
members = ["libs/answer"]

[dependencies.answer]
path = "libs/answer"
version = "0.1.0"
features = []`,
	},
	{
		id: 'win32-build-json',
		page: 'examples/c-interop-and-win32.md',
		kind: 'json',
		source: `{
  "schema": "fairyc.windows-build/v1",
  "subsystem": "windows",
  "libraries": ["user32.lib", "gdi32.lib", "imm32.lib"],
  "sources": ["native/window.c", "native/ime.c"],
  "resources": ["native/app.rc"]
}`,
	},
	{
		id: 'win32-app-toml',
		page: 'examples/c-interop-and-win32.md',
		kind: 'toml',
		source: `[app]
product_name = "My Tool"
company_name = "Example Co"
description = "My Tool desktop utility"
executable_name = "my-tool.exe"
package_name = "my-tool"
assembly_name = "example.my-tool"
icon = "native/app.ico"`,
	},
];
