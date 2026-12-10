package sdkstdlib

import (
	"crypto/sha256"
	"embed"
	"fmt"
	"io/fs"

	"github.com/0disoft/fairyc/internal/packagecontent"
)

//go:embed sources/std/*.fy sources/optional/std/vec.fy retained/stage0.87 retained/stage0.88 retained/stage0.89
var bundles embed.FS

const defaultSourceDirectory = "sources"

type sdkBundle struct {
	version   string
	directory string
}

var bundledSDKs = [...]sdkBundle{
	{Version, defaultSourceDirectory},
	{"0.0.0-stage0.89", "retained/stage0.89"},
	{"0.0.0-stage0.88", "retained/stage0.88"},
	{"0.0.0-stage0.87", "retained/stage0.87"},
}

func (bundle sdkBundle) readSource(relative string) ([]byte, error) {
	if !validSourcePath(relative) {
		return nil, fs.ErrNotExist
	}
	if relative == "std/vec.fy" {
		return bundles.ReadFile(bundle.directory + "/optional/" + relative)
	}
	return bundles.ReadFile(bundle.directory + "/" + relative)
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
	Version string
	Digest  packagecontent.Digest
}

// LoadVersion loads one bundled source revision for the current language and
// runtime ABI. The caller specifies whether the source graph requires std::vec.
func LoadVersion(version string, vector bool) (Definition, error) {
	bundle, err := findBundle(version)
	if err != nil {
		return Definition{}, err
	}
	definition, err := loadSources(bundles, bundle.directory)
	if err != nil || !vector {
		return definition, err
	}
	vectorSource, err := bundle.readSource("std/vec.fy")
	if err != nil {
		return Definition{}, err
	}
	return withVector(definition, vectorSource)
}
