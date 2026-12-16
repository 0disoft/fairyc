package target

// LinuxLLVM describes the hosted LLVM transport, independently of native
// execution evidence on a physical target.
type LinuxLLVM struct {
	Driver string
	Static bool
	ABI    string
}

func LinuxProfile(id ID) (LinuxLLVM, bool) {
	s, ok := Lookup(id)
	if !ok {
		return LinuxLLVM{}, false
	}
	switch id {
	case X8664LinuxGNU:
		return LinuxLLVM{"clang", false, s.CallingConvention}, true
	case AArch64LinuxGNU:
		return LinuxLLVM{"aarch64-linux-gnu-gcc", true, s.CallingConvention}, true
	case RISCV64LinuxGNU:
		return LinuxLLVM{"riscv64-linux-gnu-gcc", true, s.CallingConvention}, true
	}
	return LinuxLLVM{}, false
}
