package sdkstdlib

import (
	"embed"
	"fmt"
	"io/fs"

	"github.com/0disoft/fairyc/internal/packagecontent"
)

//go:embed retained/stage0.87
var retainedSources embed.FS

const retainedSourceDirectory = "retained/stage0.87"

// ReadRetainedSource returns the exact embedded bytes for source navigation.
func ReadRetainedSource(relative string) ([]byte, error) {
	if !validSourcePath(relative) {
		return nil, fs.ErrNotExist
	}
	if relative == "std/vec.fy" {
		return retainedSources.ReadFile(retainedSourceDirectory + "/optional/" + relative)
	}
	return retainedSources.ReadFile(retainedSourceDirectory + "/" + relative)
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
	switch version {
	case Version:
		if vector {
			return LoadVector()
		}
		return Load()
	case "0.0.0-stage0.87":
		definition, err := loadSources(retainedSources, retainedSourceDirectory)
		if err != nil || !vector {
			return definition, err
		}
		vectorSource, err := ReadRetainedSource("std/vec.fy")
		if err != nil {
			return Definition{}, err
		}
		return withVector(definition, vectorSource)
	default:
		return Definition{}, fmt.Errorf("SDK version %q is not bundled with this compiler", version)
	}
}
