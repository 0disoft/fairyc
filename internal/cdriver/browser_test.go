package cdriver

import "testing"

func TestBrowserCompilerPin(t *testing.T) {
	for _, s := range []string{"emcc (Emscripten) 3.1.69 ()\n", "emcc 3.1.69\r\n"} {
		if err := CheckBrowserCompiler(s); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range []string{"emcc 3.1.690", "emcc 3.1.68\n3.1.69", "clang 3.1.69", "emcc 3.1.69-rc1"} {
		if CheckBrowserCompiler(s) == nil {
			t.Fatal(s)
		}
	}
}
