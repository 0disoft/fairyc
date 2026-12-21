package target

const X8664NoneELF ID = "x86_64-none-elf"

func Freestanding(id ID) bool {
	return id == X8664NoneELF || id == RISCV64NoneELF
}

func SysVAMD64(id ID) bool {
	return id == X8664LinuxGNU || id == X8664NoneELF
}

// Preserve the LP64 scalar layout without admitting host services or a red zone.
var x8664NoneELFSpec = func() Spec {
	s := cloneSpec(x8664LinuxGNUSpec)
	s.ID, s.OperatingSystem, s.Environment = X8664NoneELF, "none", "elf"
	s.Stack.RedZoneBytes = 0
	s.UnwindModel, s.DebugContract = "none", "unavailable"
	s.ReprCFeatures = []string{}
	s.Evidence = Evidence{
		EmissionSubset: "amd64-freestanding-llvm-object",
		Emittable:      true,
		Missing:        []string{"board-startup", "interrupt-abi", "linker-script"},
	}
	return s
}()
