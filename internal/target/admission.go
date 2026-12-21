package target

// Admission describes implemented operations, independently of target
// maturity, installed tools and the default distribution inventory.
type Admission struct {
	RecordLayout bool   `json:"recordLayout,omitempty"`
	Check        bool   `json:"check"`
	EmitC        bool   `json:"emitC"`
	LinkLibrary  bool   `json:"linkLibrary"`
	HostRun      bool   `json:"hostRun"`
	Tool         string `json:"tool,omitempty"`
	Reason       string `json:"reason,omitempty"`
}

func Operations(id ID, host Host) Admission {
	if support, ok := LookupNativeSupport(id); ok {
		return Admission{Check: true, EmitC: true, LinkLibrary: true, HostRun: support.CanRunOn(host)}
	}
	switch id {
	case RISCV64LinuxGNU:
		return Admission{Check: true, EmitC: true}
	case RISCV64NoneELF, X8664NoneELF:
		return Admission{Check: true}
	case Wasm32Emscripten:
		return Admission{RecordLayout: true, Check: true, LinkLibrary: true, Tool: "emcc", Reason: "use experimental build-lib with --cc emcc for scalar libraries; standalone emission and host execution are unavailable"}
	}
	return Admission{}
}

func LookupForCheck(id ID) (Spec, bool) {
	if !Operations(id, Host{}).Check {
		return Spec{}, false
	}
	return Lookup(id)
}

func LookupForC(id ID) (Spec, bool) {
	if !Operations(id, Host{}).EmitC {
		return Spec{}, false
	}
	return Lookup(id)
}
