package main

var inputs = map[string][]string{
	"coff":              {"internal/pecoff/object.go", "internal/pecoff/big_object.go", "internal/cdriver/windows_project.go", "internal/pecoff/candidate_coff_oracle_test.go", "internal/cdriver/candidate_coff_oracle_test.go", "examples/lexer_candidate/src/native_coff.fy", "examples/lexer_candidate/src/native_coff_layout.fy", "examples/lexer_candidate/src/native_msvc_artifacts.fy", "examples/lexer_candidate/tests/native_coff.fy"},
	"pe":                {"internal/pecoff/executable.go", "internal/pecoff/unwind.go", "internal/pecoff/executable_test.go", "internal/pecoff/unwind_test.go", "internal/pecoff/handler_link_test.go", "internal/pecoff/candidate_pe_oracle_test.go", "examples/lexer_candidate/src/native_pe.fy", "examples/lexer_candidate/src/native_pe_unwind.fy", "examples/lexer_candidate/src/native_msvc_artifacts.fy", "examples/lexer_candidate/tests/native_pe.fy"},
	"packet-reader":     {"internal/candidatebuild/packet.go", "internal/candidatebuild/packet_decode_oracle_test.go", "examples/lexer_candidate/src/native_packet_decode.fy", "examples/lexer_candidate/tests/native_packet_decode.fy"},
	"runtime-selection": {"internal/candidatebuild/build.go", "internal/candidatebuild/runtime_selection_oracle_test.go", "internal/cstdlibcontract/contract.go", "internal/candidatehost/runtime.go", "examples/lexer_candidate/src/native_runtime_contract.fy", "examples/lexer_candidate/src/native_runtime.fy", "examples/lexer_candidate/tests/native_runtime.fy"},
	"runtime-packaging": {"examples/lexer_candidate/src/native_runtime_assets.fy", "examples/lexer_candidate/src/native_runtime_asset_pin.fy", "examples/lexer_candidate/tests/native_runtime_assets.fy", "examples/lexer_candidate/src/native_runtime.fy", "examples/lexer_candidate/src/native_runtime_contract.fy", "internal/candidatebuild/runtime_selection_oracle_test.go", "internal/candidatebuild/runtime_packaging_oracle_test.go", "internal/candidatebuild/build.go", "internal/cruntime/runtime.go", "tools/runtimepack/main.go"},
	"msvc-toolchain":    {},
	"msvc-build":        {},
}
