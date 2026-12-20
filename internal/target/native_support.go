package target

// Host identifies an operating system and architecture using Go's names.
type Host struct {
	OS   string `json:"os"`
	Arch string `json:"arch"`
}

// NativeSupport describes where a target can be built and where it runs.
// OptIn concerns command and distribution policy, independently of ABI evidence.
type NativeSupport struct {
	ID    ID   `json:"id"`
	Host  Host `json:"host"`
	OptIn bool `json:"optIn"`
	cross Host
}

type targetProfile struct {
	spec   *Spec
	goArch string
	optIn  bool
	cross  Host
}

// Keep this inventory in canonical target ID order.
var profiles = [...]targetProfile{
	{spec: &aarch64AppleDarwinSpec, goArch: "arm64", optIn: true},
	{spec: &aarch64LinuxGNUSpec, goArch: "arm64", optIn: true, cross: Host{OS: "linux", Arch: "amd64"}},
	{spec: &x8664LinuxGNUSpec, goArch: "amd64"},
	{spec: &x8664WindowsMSVCSpec, goArch: "amd64"},
}

func (profile targetProfile) native() NativeSupport {
	return NativeSupport{ID: profile.spec.ID, Host: Host{OS: profile.spec.OperatingSystem, Arch: profile.goArch},
		OptIn: profile.optIn, cross: profile.cross}
}

// LookupNativeSupport returns the host policy for an explicit target ID.
func LookupNativeSupport(id ID) (NativeSupport, bool) {
	for _, profile := range profiles {
		if profile.spec.ID == id {
			return profile.native(), true
		}
	}
	return NativeSupport{}, false
}

// AllNativeSupport lists known native profiles, including opt-in targets, in
// canonical target ID order.
func AllNativeSupport() []NativeSupport {
	result := make([]NativeSupport, 0, len(profiles))
	for _, profile := range profiles {
		result = append(result, profile.native())
	}
	return result
}

// DefaultNativeSupport selects the default target for host-level commands.
func DefaultNativeSupport(host Host) (NativeSupport, bool) {
	for _, profile := range profiles {
		support := profile.native()
		if !support.OptIn && support.Host == host {
			return support, true
		}
	}
	return NativeSupport{}, false
}

// CanBuildFrom includes the declared cross-build host, if one is available.
func (support NativeSupport) CanBuildFrom(host Host) bool {
	return support.ID != "" && (host == support.Host || support.cross != (Host{}) && host == support.cross)
}

// NativeCapabilities describes target policy for a process host, independently
// of local tool discovery and of any particular release's test results.
type NativeCapabilities struct {
	Build                      string `json:"build"`
	Execution                  string `json:"execution"`
	Distribution               string `json:"distribution"`
	RequiresPhysicalValidation bool   `json:"requiresPhysicalValidation"`
}

func (support NativeSupport) CanRunOn(host Host) bool {
	return support.ID != "" && host == support.Host
}

func (support NativeSupport) Capabilities(host Host) NativeCapabilities {
	policy := NativeCapabilities{Build: "unavailable", Execution: "target-host-required", Distribution: "standard"}
	if support.CanRunOn(host) {
		policy.Build, policy.Execution = "native", "native"
	} else if support.CanBuildFrom(host) {
		policy.Build = "cross"
	}
	if support.OptIn {
		policy.Distribution = "preview"
		policy.RequiresPhysicalValidation = true
	}
	return policy
}

// SupportsVolatileScalar requires a naturally aligned scalar no wider than
// a native word. This describes code generation, not a device bus guarantee.
func (s *Spec) SupportsVolatileScalar(name string) bool {
	if !Operations(s.ID, Host{}).EmitC {
		return false
	}
	var width uint32
	switch name {
	case "u8":
		width = 1
	case "i32", "u32":
		width = 4
	case "usize":
		width = s.Pointer.SizeBytes
	case "i64":
		width = 8
	default:
		return false
	}
	if width > s.Pointer.SizeBytes {
		return false
	}
	for _, scalar := range s.LanguageScalars {
		if scalar.Name == name {
			return scalar.Layout.SizeBytes == width && scalar.Layout.AlignmentBytes == width
		}
	}
	return false
}
