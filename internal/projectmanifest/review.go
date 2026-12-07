package projectmanifest

import (
	"bytes"
	"fmt"

	"github.com/BurntSushi/toml"
)

type DependencyVersionChange struct {
	Before Dependency
	After  string
}

// ReviewDependencyVersions makes one TOML copy for an isolated update review.
func ReviewDependencyVersions(contents []byte, changes []DependencyVersionChange) ([]byte, Manifest, error) {
	if _, err := Parse(contents); err != nil {
		return nil, Manifest{}, err
	}
	var raw rawManifest
	if _, err := toml.Decode(string(contents), &raw); err != nil {
		return nil, Manifest{}, err
	}
	for _, change := range changes {
		dependency := change.Before
		value, ok := raw.Dependencies[dependency.Binding]
		if !ok || value.Path != dependency.Path || value.Version != dependency.Version {
			return nil, Manifest{}, fmt.Errorf("current manifest dependency differs from the update proposal")
		}
		value.Version = change.After
		raw.Dependencies[dependency.Binding] = value
	}
	var output bytes.Buffer
	if err := toml.NewEncoder(&output).Encode(raw); err != nil {
		return nil, Manifest{}, err
	}
	manifest, err := Parse(output.Bytes())
	return output.Bytes(), manifest, err
}
