// Command runtimepack writes reviewed runtime bundles and the corresponding Fairy C offset tables.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

var linuxSources = []string{
	"internal/cruntime/stage0_scalar.c",
	"internal/cstdlib/stage0_linux_console.c",
	"internal/cstdlib/stage0_linux_file.c",
	"internal/cstdlib/stage0_linux_file_portable.c",
	"internal/cstdlib/stage0_system_heap.c",
	"internal/cstdlib/stage0_byte_compare.c",
	"internal/cstdlib/stage0_buffer.c",
	"internal/cstdlib/stage0_file_buffer.c",
	"internal/cstdlib/stage0_linux_file_buffer.c",
	"internal/cstdlib/stage0_arena.c",
	"internal/cstdlib/stage0_text_view.c",
	"internal/cstdlib/stage0_linux_process_args.c",
	"internal/cstdlib/stage0_owned_text.c",
	"internal/cstdlib/stage0_vector_storage.c",
	"internal/candidatehost/linux_rooted_file.c",
	"internal/candidatehost/linux_process.c",
	"internal/candidatehost/linux_capture.c",
	"internal/candidatehost/linux_test_input.c",
	"internal/candidatehost/linux_paths.c",
	"internal/candidatehost/linux_directory.c",
	"internal/candidatehost/linux_retention.c",
	"internal/candidatehost/linux_workspace.c",
	"internal/candidatehost/linux_build_scratch.c",
	"internal/candidatehost/linux_starter.c",
	"internal/candidatehost/linux_gnu.c",
	"internal/candidatehost/linux_package_directory.c",
	"internal/candidatehost/linux_package_file.c",
	"internal/candidatehost/linux_clock.c",
	"internal/candidatehost/linux_https_protocol.c",
	"internal/candidatehost/linux_https_worker.c",
	"internal/candidatehost/linux_https_reader.c",
	"internal/candidatehost/linux_https_parent.c",
	"internal/candidatehost/linux_edit_file.c",
	"internal/cstdlib/stage0_linux_file_paths.c",
	"internal/cstdlib/stage0_linux_file_metadata.c",
	"internal/cstdlib/stage0_linux_directory.c",
	"internal/cstdlib/stage0_linux_directory_paths.c",
}
var windowsSources = []string{
	"internal/cruntime/stage0_scalar.c",
	"internal/cruntime/stage0_windows_trap_receipt.inc",
	"internal/cstdlib/stage0_windows_console.c",
	"internal/cstdlib/stage0_windows_file.c",
	"internal/cstdlib/stage0_windows_file_portable.c",
	"internal/cstdlib/stage0_windows_file_metadata.c",
	"internal/cstdlib/stage0_windows_file_link.c",
	"internal/cstdlib/stage0_windows_file_remove_tree.c",
	"internal/cstdlib/stage0_windows_directory.c",
	"internal/cstdlib/stage0_windows_process_args.c",
	"internal/cstdlib/stage0_system_heap.c",
	"internal/cstdlib/stage0_byte_compare.c",
	"internal/cstdlib/stage0_buffer.c",
	"internal/cstdlib/stage0_windows_file_buffer.c",
	"internal/cstdlib/stage0_arena.c",
	"internal/cstdlib/stage0_text_view.c",
	"internal/cstdlib/stage0_owned_text.c",
	"internal/cstdlib/stage0_vector_storage.c",
	"internal/candidatehost/windows_process.c",
	"internal/candidatehost/windows_rooted_file.c",
	"internal/cstdlib/stage0_windows_path.inc",
	"internal/cstdlib/stage0_file_buffer.c",
	"internal/candidatehost/windows_https.c",
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func source(root, name, label string) []byte {
	b, e := os.ReadFile(filepath.Join(root, name))
	check(e)
	if bytes.ContainsRune(b, '\r') || !bytes.HasSuffix(b, []byte("\n")) {
		panic("noncanonical " + label + " source: " + name)
	}
	return b
}
func frame(root string) []byte {
	src := source(root, "internal/contractstatenative/graph_native_c.go", "graph frame")
	m := regexp.MustCompile("(?m)^const graphNativeFrameC = `([^`]*)`\\n?\\z").FindSubmatch(src)
	if !utf8.Valid(src) || len(m) != 2 {
		panic("expected one anchored graphNativeFrameC raw constant")
	}
	if !bytes.HasPrefix(m[1], []byte("\n")) || !bytes.HasSuffix(m[1], []byte("\n")) {
		panic("noncanonical graph frame literal")
	}
	return m[1]
}
func graph(root string) [][]byte {
	get := func(name string) []byte {
		return source(root, "internal/cstdlib/stage0_contract_state_"+name, "graph runtime")
	}
	expand := func(name, key string, header []byte) []byte {
		return bytes.Replace(get(name), []byte(`#include "stage0_contract_state_`+key+`.h"`), header, 1)
	}
	h := get("overlay.h")
	decl := expand("graph.h", "overlay", h)
	runtime := bytes.Join([][]byte{expand("overlay.c", "overlay", h), expand("graph.c", "graph", decl), expand("graph_key.c", "graph", decl)}, []byte("\n"))
	return [][]byte{decl, runtime}
}
func main() {
	defer func() {
		if e := recover(); e != nil {
			fmt.Fprintln(os.Stderr, e)
			os.Exit(1)
		}
	}()
	root := flag.String("root", ".", "source root")
	kind := flag.String("kind", "", "linux, windows, runtime or frame")
	output := flag.String("output", "", "output file")
	update := flag.Bool("update-pin", false, "rewrite the corresponding Fairy C pin")
	flag.Parse()
	var paths, names []string
	var parts [][]byte
	var header, module, comment string
	switch *kind {
	case "linux":
		paths = linuxSources
		header = "FYCLINUXASSETS1"
		module = "linux_runtime_asset_pin"
		comment = "Source authority and order: linuxSources in that tool."
	case "windows":
		paths = windowsSources
		header = "FYCRUNTIMEASSETS1"
		module = "native_runtime_asset_pin"
		comment = "Raw source authority and order: windowsSources in that tool; never edit offsets."
	case "runtime":
		parts = graph(*root)
		names = []string{"declarations", "runtime"}
		header = "FYCSGRAPHRUNTIME1"
		module = "module_state_graph_native_asset_pin"
		comment = "Exact cstdlib graph declarations/runtime; offsets require size AND SHA256."
	case "frame":
		parts = [][]byte{frame(*root)}
		names = []string{"content"}
		header = "FYCSGRAPHFRAME1"
		module = "module_state_graph_frame_pin"
		comment = "Exact Go graphNativeFrameC raw value; offsets require size AND SHA256."
	default:
		panic("unknown runtime kind")
	}
	for _, path := range paths {
		parts = append(parts, source(*root, path, "runtime"))
	}
	data := binary.LittleEndian.AppendUint32([]byte(header+"\n"), uint32(len(parts)))
	var spans [][2]int
	for _, part := range parts {
		if len(part) > 8<<20 {
			panic("graph " + *kind + " output exceeds 8MiB")
		}
		data = binary.LittleEndian.AppendUint32(data, uint32(len(part)))
		spans = append(spans, [2]int{len(data), len(data) + len(part)})
		data = append(data, part...)
	}
	if len(data) > 1<<20 {
		panic("bundle exceeds 1MiB")
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	var pin strings.Builder
	fmt.Fprintf(&pin, "module %s;\n\n// Generated by go run ./tools/runtimepack --kind %s --update-pin.\n// %s\n", module, *kind, comment)
	field := func(name string, v int) { fmt.Fprintf(&pin, "pub fn usize %s(){return %d;}\n", name, v) }
	if paths != nil {
		field("count", len(paths))
	}
	field("size", len(data))
	fmt.Fprintf(&pin, "pub fn ref u8[] digest(){return b%q;}\n", digest)
	for i, name := range names {
		field(name+"_start", spans[i][0])
		field(name+"_end", spans[i][1])
	}
	if paths != nil {
		for j, key := range []string{"start", "end"} {
			fmt.Fprintf(&pin, "pub fn usize %s(usize id){\n", key)
			for i, span := range spans {
				fmt.Fprintf(&pin, "    if(id==%d){return %d;}", i+1, span[j])
				if j == 0 && *kind == "windows" {
					fmt.Fprintf(&pin, " // %s", paths[i])
				}
				pin.WriteByte('\n')
			}
			pin.WriteString("    return 0;\n}\n")
		}
	}
	path := filepath.Join(*root, "examples/lexer_candidate/src", module+".fy")
	if *update {
		check(os.WriteFile(path, []byte(pin.String()), 0644))
	} else {
		b, e := os.ReadFile(path)
		if *kind != "frame" {
			b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
		}
		if e != nil || string(b) != pin.String() {
			panic("pin drift: review before using --update-pin")
		}
	}
	if *output != "" {
		check(os.MkdirAll(filepath.Dir(*output), 0755))
		check(os.WriteFile(*output, data, 0644))
	}
	check(json.NewEncoder(os.Stdout).Encode(map[string]any{"sources": paths, "size": len(data), "sha256": digest}))
}
