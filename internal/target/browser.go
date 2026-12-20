package target

import "slices"

const Wasm32Emscripten ID = "wasm32-unknown-emscripten"

// The provisional ILP32 model is descriptive only. No native host or
// calling-convention classifier is registered for the browser.
var wasm32EmscriptenSpec = func() Spec {
	word := Layout{SizeBytes: 4, AlignmentBytes: 4}
	lang := slices.Clone(x8664LinuxGNUSpec.LanguageScalars)
	for i, s := range lang {
		if s.Name == "isize" || s.Name == "usize" {
			lang[i].Layout = word
		}
	}
	c := slices.Clone(x8664LinuxGNUSpec.CScalars)
	c = slices.DeleteFunc(c, func(s Scalar) bool { return s.Name == "c.ssize_t" })
	for i, s := range c {
		switch s.Name {
		case "c.long", "c.ulong", "c.size_t":
			c[i].Layout = word
		}
	}
	return Spec{
		SchemaVersion: SchemaV0, ID: Wasm32Emscripten, Architecture: "wasm32", OperatingSystem: "unknown", Environment: "emscripten",
		Endianness: "little", DataModel: "ilp32", Pointer: word, FunctionPointer: word,
		LanguageScalars: lang, CScalars: c, Stack: StackRules{CallAlignmentBytes: 16},
		CallingConvention: "wasm32-emscripten", AggregateLayout: "wasm32-ilp32", ReturnClassifier: "unavailable",
		ObjectFormat: "wasm", SymbolModel: "wasm", UnwindModel: "none", DebugContract: "unavailable",
		ReprCFeatures: []string{}, Evidence: Evidence{EmissionSubset: "description-only", Missing: []string{"browser-runtime", "c-layout-probes", "emscripten-link", "target-width-semantics"}},
	}
}()
