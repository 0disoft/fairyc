package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
)

func (w *work) stackArgs(args []string) []string {
	if w.stack != 0 {
		return append(args, "--stack-reserve-bytes", strconv.Itoa(w.stack))
	}
	return args
}
func offset(b []byte) int {
	require(len(b) >= 64 && string(b[:2]) == "MZ", "expected executable")
	i := int(binary.LittleEndian.Uint32(b[60:]))
	require(i >= 0 && i+104 <= len(b) && string(b[i:i+4]) == "PE\x00\x00" && binary.LittleEndian.Uint16(b[i+24:]) == 0x20b, "expected PE32+")
	return i + 24
}
func reserve(b []byte) uint64 { return binary.LittleEndian.Uint64(b[offset(b)+72:]) }
func (w *work) edit(root, exe string) obj {
	before := read(exe)
	start := offset(before)
	original := reserve(before)
	sha := digest(before)
	w.run(root, 60, w.tools["nativeStackEditor"], "/nologo", "/stack:"+strconv.Itoa(w.stack), exe)
	after := read(exe)
	require(len(before) == len(after) && reserve(after) == uint64(w.stack), "edited stack mismatch")
	copy(before[start+64:start+68], after[start+64:start+68])
	copy(before[start+72:start+80], after[start+72:start+80])
	require(bytes.Equal(before, after), "editor changed executable")
	return obj{"reserveBytes": w.stack, "originalReserveBytes": original, "originalSHA256": sha}
}
func (w *work) native(paths []string) {
	root := abs(project)
	var copies []obj
	if w.isolated {
		root, copies = w.isolate(paths)
	}
	var selection, expected []string
	for _, n := range w.names {
		test := "tests::" + w.module + "::" + n
		selection = append(selection, "--exact", test)
		expected = append(expected, test)
	}
	slices.Sort(expected)
	compiler := w.tools["compiler"]
	if w.program {
		if w.host {
			b := w.run(root, 600, compiler, "experimental", "emit-workspace-c", "--target", "x86_64-windows-msvc", "--locked")
			require(len(b) > 0 && !bytes.HasPrefix(b, []byte("FYCPARTS1")), "expected Go C source")
			p := w.file("go-native.c")
			write(p, b)
			exe := filepath.Join(root, "build/lexer-candidate.exe")
			check(os.MkdirAll(filepath.Dir(exe), 0755))
			w.run(".", 900, w.stackArgs([]string{w.tools["nativeHostBuilder"], "--source", p, "--source-sha256", digest(b), "--output", exe})...)
		} else {
			w.run(root, 600, compiler, "build", "--locked")
		}
		files, e := filepath.Glob(filepath.Join(root, "build/*.exe"))
		check(e)
		require(len(files) == 1, "expected one Windows native program")
		exe := files[0]
		var stack obj
		if w.tools["nativeStackEditor"] != "" {
			stack = w.edit(root, exe)
		}
		b := w.execute(root, "Go-native", exe)
		r := obj{"path": exe, "sha256": hash(exe), "selectedTests": expected, "stdoutBytes": len(b), "stdoutSHA256": digest(b), "stack": stack}
		if w.host {
			r["privateHost"] = obj{"frontend": "Go experimental emit-workspace-c", "sourceSHA256": hash(w.file("go-native.c")), "builderSHA256": hash(w.tools["nativeHostBuilder"]), "publicLinkContractChanged": false}
		}
		w.result["nativeProgram"] = r
	} else {
		args := append([]string{compiler, "test", "--native", "--locked", "--json", "--capture-output"}, selection...)
		if len(w.arguments) > 0 {
			args = append(args, "--", w.arguments[0])
		}
		b := w.run(root, 600, args...)
		var r struct {
			Passed, Failed int
			Engine, Lock   string
			Tests          []struct{ Identity string }
		}
		check(json.Unmarshal(b, &r))
		var names []string
		for _, test := range r.Tests {
			names = append(names, test.Identity)
		}
		slices.Sort(names)
		require(r.Passed == len(expected) && r.Failed == 0 && r.Engine == "native" && r.Lock == "verified" && slices.Equal(names, expected), "native receipt mismatch")
		w.result["native"] = json.RawMessage(b)
	}
	for _, s := range copies {
		fresh(s)
	}
}
func (w *work) execute(root, profile, exe string) []byte {
	native := profile == "Go-native"
	diag := w.streams["stderr"]
	file := profile
	if native {
		diag = nil
		file = "native"
	}
	run := func(spoof bool) []byte {
		return w.invoke(root, w.execution, w.streams["stdin"], diag, spoof, append([]string{exe}, w.arguments...)...)
	}
	b := run(false)
	switch {
	case w.artifact:
		if native {
			require(len(b) > 0 && len(b) <= 16<<20, "invalid artifact size")
			w.expected = b
		} else {
			require(bytes.Equal(b, w.expected), "artifact mismatch")
		}
	case w.identity:
		require(string(b) == identityPrefix+hash(exe)+"\n" && bytes.Equal(run(true), b), "image identity mismatch")
	case w.keys || w.lookup:
		var facts obj
		if w.keys {
			file += "-key"
			facts = keys(b, identityPrefix+hash(exe))
		} else {
			file += "-lookup"
			facts = lookup(b, identityPrefix+hash(exe))
			if !native {
				original := w.ledgers[0]["facts"].(obj)["rows"].([]obj)
				for i, r := range facts["rows"].([]obj) {
					require(original[i]["case"] == r["case"] && original[i]["normalizedSHA256"] == r["normalizedSHA256"], "lookup graph mismatch")
				}
			}
		}
		w.ledgers = append(w.ledgers, obj{"facts": facts, "profile": profile})
		write(w.file(file+"-ledger.bin"), b)
	default:
		require(bytes.Equal(b, w.streams["stdout"]), "stream mismatch")
	}
	return b
}
