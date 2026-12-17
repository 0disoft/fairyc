// Command verify checks libpng and libcurl bindings offline on both backends.
package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}
func main() {
	dir, e := os.MkdirTemp("", "fairyc-handles-")
	check(e)
	defer os.RemoveAll(dir)
	src := "examples/handle_factories"
	if _, e := os.Stat("api.h"); e == nil {
		src = "."
	}
	compiler := os.Getenv("FAIRYC")
	if compiler == "" {
		compiler = "fairyc"
	}
	run := func(exe string, args ...string) string {
		cmd := exec.Command(exe, args...)
		cmd.Dir = dir
		cmd.Stderr = os.Stderr
		out, e := cmd.Output()
		check(e)
		return string(out)
	}
	write := func(name string, b []byte) { check(os.WriteFile(filepath.Join(dir, name), b, 0600)) }
	for _, name := range []string{"api.h", "api.c", "handles.json", "../native_backend/fairy.toml"} {
		data, e := os.ReadFile(filepath.Join(src, name))
		check(e)
		write(filepath.Base(name), data)
	}
	write("fairy.linux.json", []byte(`{"schema":"fairyc.linux-build/v1","sources":["api.c"],"libraries":["png16","curl"]}`))
	bindings := run(compiler, "bind", "api.h", "--contracts", "handles.json")
	var data bytes.Buffer
	check(png.Encode(&data, image.NewNRGBA(image.Rect(0, 0, 1, 1))))
	values := make([]string, data.Len())
	for i, b := range data.Bytes() {
		values[i] = strconv.Itoa(int(b))
	}
	tmpl, e := os.ReadFile(filepath.Join(src, "main.fy.in"))
	check(e)
	program := strings.NewReplacer("PNG_LENGTH", strconv.Itoa(len(values)), "PNG_BYTES", strings.Join(values, ", ")).Replace(string(tmpl))
	check(os.Mkdir(filepath.Join(dir, "src"), 0700))
	write("src/main.fy", []byte(bindings+program))
	for _, backend := range []string{"c", "native"} {
		run(compiler, "build", "--release", "--backend", backend)
		run(filepath.Join(dir, "build/native-backend"))
		fmt.Println("PASS", backend, "libpng and libcurl")
	}
}
