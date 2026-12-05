package sdkstdlib

import (
	"embed"
	"fmt"

	"github.com/0disoft/fairyc/internal/packagecontent"
)

//go:embed retained/stage0.87
var retainedSources embed.FS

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
		const directory = "retained/stage0.87"
		definition, err := loadSources(retainedSources, directory)
		if err != nil || !vector {
			return definition, err
		}
		vectorSource, err := retainedSources.ReadFile(directory + "/optional/std/vec.fy")
		if err != nil {
			return Definition{}, err
		}
		return withVector(definition, vectorSource)
	default:
		return Definition{}, fmt.Errorf("SDK version %q is not bundled with this compiler", version)
	}
}
