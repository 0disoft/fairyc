package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
)

func (r *run) toolchain(path string) {
	for _, v := range []string{"10.1.0", "10.2.0", "10.9.0"} {
		for _, leaf := range []string{"ucrt", "shared", "um"} {
			check(os.MkdirAll(filepath.Join(path+".sdk", "Include", v, leaf), 0755))
			if leaf != "shared" && !(v == "10.9.0" && leaf == "um") {
				check(os.MkdirAll(filepath.Join(path+".sdk", "Lib", v, leaf, "x64"), 0755))
			}
		}
	}
	r.oracle("oracle", "cdriver", "TestCandidateMSVCToolchainOracle", 60, "FAIRYC_MSVC_ORACLE="+path)
}
func (r *run) build(path string, o obj) ([]string, func()) {
	project := r.path("sdk-program")
	check(os.MkdirAll(filepath.Join(project, "src"), 0755))
	write(filepath.Join(project, "fairy.toml"), []byte(`schema="fairyc.manifest/v1"
[package]
uid="candidate.msvc.build-proof"
name="msvc-proof"
version="0.1.0"
language="fairyc-language/21"
source="src"
`))
	write(filepath.Join(project, "src/main.fy"), []byte(`module main;
import std::io as io;
import std::bytes as bytes;
@effects(console) fn i32 main(){let data=switch(bytes::copy(b"built by Fairy\n")){case .ok(p):{p}case .err(_):{return 1;}};let written=io::write_bytes(bytes::view(ref data));return if(written.is_ok){42}else{1};}
`))
	r.invoke("check", project, 300, nil, r.compiler, "check")
	b := r.invoke("generate", ".", 300, nil, r.candidate, "--c-workspace", project, "--locked")
	require(bytes.HasPrefix(b, []byte("FYCPARTS1\n")) && len(read(r.path("generate.stderr"))) == 0, "invalid generated packet")
	write(path, b)
	images := path + ".images"
	check(os.MkdirAll(images, 0755))
	r.oracle("runtime", "candidatebuild", "TestPacketMSVCRuntimeFixture", 300, "FAIRYC_MSVC_BUILD_FIXTURE="+path, "FAIRYC_MSVC_BUILD_RUNTIME_ASSETS=1")
	r.assets(path + ".runtime.pack")
	_, e := os.Stat(path + ".runtime.c")
	require(os.IsNotExist(e), "use fresh output without Go runtime")
	scratch := func() []string { return glob(filepath.Join(os.TempDir(), "fairyc-native-*")) }
	before := scratch()
	return []string{path, path + ".runtime.pack", path + ".compile-error", path + ".link-error"}, func() {
		require(slices.Equal(before, scratch()), "leaked scratch")
		var paths []string
		for _, profile := range []string{"development", "release"} {
			for _, mode := range []string{"dev", "opt"} {
				p := filepath.Join(images, profile+"-"+mode+".exe")
				paths = append(paths, p)
				b := read(p)
				offset := int(binary.LittleEndian.Uint32(b[60:])) + 96
				require(binary.LittleEndian.Uint64(b[offset:]) == 65536, "stack mismatch")
			}
		}
		require(bytes.Equal(read(paths[0]), read(paths[2])) && bytes.Equal(read(paths[1]), read(paths[3])), "profile outputs differ")
		r.oracle("images", "cdriver", "TestCandidateMSVCBuiltImages", 300, "FAIRYC_MSVC_BUILT_IMAGES="+images)
		o["artifacts"] = r.ids(paths)
		o["buildProfiles"] = o["profiles"]
		o["candidateProfiles"] = o["profiles"]
		o["imagesExecuted"] = 4
		o["compileAndLinkFailuresRejected"] = true
		o["scratchCleaned"] = true
		o["goPEInspectorPassed"] = true
		o["goChildBuilderInvoked"] = false
		o["runtimeAssets"] = "Go packs pinned raw sources; Fairy authenticates, selects and assembles runtime C"
		o["goRuntimeSelectionInvoked"] = false
		o["artifactValidation"] = "Bounded authored COFF/PE checks; full Go COMDAT/unwind proof not ported"
		o["cliIntegrated"] = false
	}
}
