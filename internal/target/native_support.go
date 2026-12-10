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
