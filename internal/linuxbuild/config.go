// Package linuxbuild owns explicit C inputs for Linux application builds.
package linuxbuild

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/0disoft/fairyc/internal/nativeinput"
)

const FileName = "fairy.linux.json"
const Schema = "fairyc.linux-build/v1"

type Config struct {
	Schema           string   `json:"schema"`
	Sources          []string `json:"sources"`
	PrivateFunctions []string `json:"privateFunctions,omitempty"`
}

type Input struct {
	Name string
	Data []byte
}

type Project struct {
	Root string
	Config
	ConfigBytes []byte
	CInputs     []Input
}

func Parse(data []byte) (Config, error) {
	var config Config
	if err := nativeinput.DecodeConfig(data, FileName, "Linux", map[string]any{
		"schema": &config.Schema, "sources": &config.Sources, "privateFunctions": &config.PrivateFunctions,
	}); err != nil {
		return config, err
	}
	if config.Schema != Schema || len(config.Sources) == 0 || len(config.Sources) > 16 {
		return config, fmt.Errorf("Linux build requires schema %s and one to 16 C sources", Schema)
	}
	if err := nativeinput.ValidatePrivateFunctions("Linux", config.PrivateFunctions, true); err != nil {
		return config, err
	}
	seen := make(map[string]bool, len(config.Sources))
	for _, name := range config.Sources {
		if !nativeinput.ValidPath(name, ".c") || seen[name] {
			return config, fmt.Errorf("invalid/duplicate Linux build input %q", name)
		}
		seen[name] = true
	}
	return config, nil
}

// Load snapshots the declared sources. Transitive headers remain normal
// inputs to the trusted C compiler, outside the Fairy source lock.
func Load(directory string) (project *Project, err error) {
	absolute, err := filepath.Abs(directory)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(absolute)
	if err != nil {
		return nil, err
	}
	defer func() {
		err = errors.Join(err, root.Close())
		if err != nil {
			project = nil
		}
	}()
	project, err = LoadRoot(root, nativeinput.LoadOptions{})
	return project, err
}

// LoadRoot reads the configuration and declared inputs through an already opened root.
func LoadRoot(root *os.Root, policy nativeinput.LoadOptions) (*Project, error) {
	policy = policy.WithDefaults()
	data, err := nativeinput.Read(root, FileName, nativeinput.MaxManifestBytes, policy)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	config, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", FileName, err)
	}
	p := &Project{Root: root.Name(), Config: config, ConfigBytes: data}
	total := 0
	for _, name := range config.Sources {
		data, err := nativeinput.Read(root, name, nativeinput.MaxInputBytes, policy)
		if err != nil {
			return nil, fmt.Errorf("Linux build input %s: %w", name, err)
		}
		total += len(data)
		if total > 32<<20 {
			return nil, fmt.Errorf("Linux build inputs exceed 32 MiB")
		}
		p.CInputs = append(p.CInputs, Input{Name: name, Data: data})
	}
	return p, nil
}
