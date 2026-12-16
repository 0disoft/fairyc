package sdkstdlib

import (
	"crypto/sha256"
	"embed"
	"fmt"
	"io/fs"

	"github.com/0disoft/fairyc/internal/packagecontent"
)

//go:embed sources/std/*.fy sources/optional/std/*.fy namefirst/std/*.fy namefirst/optional/std/*.fy retained
var bundles embed.FS

// NameFirstVersion is the default bundled SDK for language 22.
const NameFirstVersion = "2.2.0"
const PreviousNameFirstVersion = "2.1.0"
const Version = "2.0.0"
const PreviousVersion = "1.0.0"

// CandidateVersion labels the 1.0 compatibility candidate. It uses the
// frozen 0.9.0 bytes, with an independent package instance identity.
const CandidateVersion = "1.0.0-rc.1"
const ContractBaselineVersion = "0.9.0"
const contractSourceDirectory = "retained/1.0.0"

const vectorSourcePath = "std/vec.fy"
const jsonSourcePath = "std/json.fy"

// OptionalModules selects precisely the optional sources required by imports.
type OptionalModules uint16

const (
	VectorModule OptionalModules = 1 << iota
	JSONModule
	AllocatorModule
	MemoryModule
	KernelOnly
	SearchModule
	NumericModule
	SIMDModule
	KernelModules = MemoryModule | SearchModule | NumericModule | SIMDModule
	// AllOptionalModules is the portable subset shared with the previous SDK.
	AllOptionalModules = VectorModule | JSONModule | AllocatorModule
)

var optionalSources = [...]struct {
	importPath string
	sourcePath string
	module     OptionalModules
}{
	{"std::vec", vectorSourcePath, VectorModule},
	{"std::json", jsonSourcePath, JSONModule},
	{"std::search", "std/search.fy", SearchModule},
	{"std::numeric", "std/numeric.fy", NumericModule},
	{"std::simd", "std/simd.fy", SIMDModule},
	{"std::memory", "std/memory.fy", MemoryModule},
	{"std::allocator", "std/allocator.fy", AllocatorModule},
}

func OptionalModuleForImport(path string) OptionalModules {
	for _, source := range optionalSources {
		if path == source.importPath {
			return source.module
		}
	}
	return 0
}

type sdkBundle struct {
	version   string
	directory string
}

var bundledSDKs = [...]sdkBundle{
	{Version, "sources"},
	{NameFirstVersion, "namefirst"},
	{PreviousNameFirstVersion, "sources"},
	{PreviousVersion, contractSourceDirectory},
	{ContractBaselineVersion, contractSourceDirectory},
	{CandidateVersion, contractSourceDirectory},
	{"0.8.0", "retained/0.8.0"},
	{"0.7.0", "retained/0.7.0"},
	{"0.6.0", "retained/0.6.0"},
	{"0.5.0", "retained/0.5.0"},
	{"0.4.0", "retained/0.4.0"},
	{"0.3.0", "retained/0.3.0"},
	{"0.2.0", "retained/stage0.90"},
	{"0.1.0", "retained/stage0.90"},
	{"0.0.0-stage0.90", "retained/stage0.90"},
	{"0.0.0-stage0.89", "retained/stage0.89"},
	{"0.0.0-stage0.88", "retained/stage0.88"},
	{"0.0.0-stage0.87", "retained/stage0.87"},
}

func (bundle sdkBundle) readSource(relative string) ([]byte, error) {
	if !validSourcePath(relative) {
		return nil, fs.ErrNotExist
	}
	for _, source := range optionalSources {
		if relative == source.sourcePath {
			return bundles.ReadFile(bundle.directory + "/optional/" + relative)
		}
	}
	if bundle.version == NameFirstVersion {
		catalog, err := extensions()
		if err != nil {
			return nil, err
		}
		for _, path := range catalog {
			if path == relative {
				return bundles.ReadFile(bundle.directory + "/optional/" + relative)
			}
		}
	}
	if bundle.version == PreviousNameFirstVersion && (relative == "std/process.fy" || relative == "std/io.fy") {
		return bundles.ReadFile("namefirst/" + relative)
	}
	return bundles.ReadFile(bundle.directory + "/" + relative)
}

func (bundle sdkBundle) sourceFiles(modules OptionalModules) ([]packagecontent.File, error) {
	files, err := readSourceFiles(bundles, bundle.directory)
	if err != nil {
		return nil, err
	}
	if bundle.version == PreviousNameFirstVersion {
		for i := range files {
			files[i].Bytes, err = bundle.readSource(files[i].Path)
			if err != nil {
				return nil, err
			}
		}
	}
	if modules&KernelOnly != 0 {
		if modules&KernelModules == 0 || modules&AllOptionalModules != 0 {
			return nil, fmt.Errorf("invalid kernel SDK selection")
		}
		files = nil
	}
	for _, source := range optionalSources {
		if modules&source.module == 0 {
			continue
		}
		contents, err := bundle.readSource(source.sourcePath)
		if err != nil {
			return nil, fmt.Errorf("SDK %q does not bundle %s: %w", bundle.version, source.importPath, err)
		}
		files = append(files, packagecontent.File{Path: source.sourcePath, Bytes: contents})
	}
	return files, nil
}

func findBundle(version string) (sdkBundle, error) {
	for _, bundle := range bundledSDKs {
		if bundle.version == version {
			return bundle, nil
		}
	}
	return sdkBundle{}, fmt.Errorf("SDK version %q is not bundled with this compiler", version)
}

// ReadSource returns the exact source bytes from a bundled SDK version.
func ReadSource(version, relative string) ([]byte, error) {
	bundle, err := findBundle(version)
	if err != nil {
		return nil, err
	}
	return bundle.readSource(relative)
}

// ReadSourceByDigest resolves a source navigation URI against all bundled SDKs.
func ReadSourceByDigest(relative, digest string) ([]byte, bool) {
	for _, bundle := range bundledSDKs {
		text, err := bundle.readSource(relative)
		if err == nil && fmt.Sprintf("%x", sha256.Sum256(text)) == digest {
			return text, true
		}
	}
	return nil, false
}

// Pin identifies the exact source bundle after lockfile validation has checked
// the standard library identity, language and runtime ABI.
type Pin struct {
	Files   map[string]string
	Version string
	Digest  packagecontent.Digest
}

// LoadVersion loads one bundled source revision for the current language and
// runtime ABI. The caller specifies whether the source graph requires std::vec.
func LoadVersion(version string, vector bool) (Definition, error) {
	var modules OptionalModules
	if vector {
		modules = VectorModule
	}
	return LoadWithModules(version, modules)
}

// LoadWithModules parses the exact source bundle for the requested import shape.
func LoadWithModules(version string, modules OptionalModules) (Definition, error) {
	bundle, err := findBundle(version)
	if err != nil {
		return Definition{}, err
	}
	files, err := bundle.sourceFiles(modules)
	if err != nil {
		return Definition{}, err
	}
	return loadSources(files)
}

// MatchesBundledDigest authenticates a pin even when editor imports have changed.
func MatchesBundledDigest(pin Pin) bool {
	if len(pin.Files) > 0 {
		return pin.matchesIndex()
	}
	return matchesLegacyPin(pin)
}

func matchesLegacyPin(pin Pin) bool {
	bundle, err := findBundle(pin.Version)
	if err != nil {
		return false
	}
	limit := AllOptionalModules
	if bundle.version == NameFirstVersion {
		limit |= KernelModules | KernelOnly
	}
	for modules := OptionalModules(0); modules <= limit; modules++ {
		files, err := bundle.sourceFiles(modules)
		if err != nil {
			continue
		}
		digest, err := packagecontent.Compute(files)
		if err == nil && digest == pin.Digest {
			return true
		}
	}
	return false
}
