// Package linuxbuild owns explicit C inputs for Linux application builds.
package linuxbuild

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/0disoft/fairyc/internal/nativeinput"
)

const FileName = "fairy.linux.json"
const Schema = "fairyc.linux-build/v1"

type Config struct {
	Schema           string   `json:"schema"`
	Libraries        []string `json:"libraries,omitempty"`
	Sources          []string `json:"sources"`
	PrivateFunctions []string `json:"privateFunctions,omitempty"`
}

type Project struct {
	Root string
	Config
	nativeinput.Snapshot
	Verified *nativeinput.Closure
}

var libraryName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

// LibraryArguments preserves declaration order after all application objects.
// Check at both the JSON boundary and the driver boundary for callers which
// construct Project values directly.
func (c Config) LibraryArguments() ([]string, error) {
	if len(c.Libraries) > 16 {
		return nil, fmt.Errorf("Linux build permits at most 16 libraries")
	}
	seen := make(map[string]bool, len(c.Libraries))
	var args []string
	for _, name := range c.Libraries {
		if !libraryName.MatchString(name) || seen[name] {
			return nil, fmt.Errorf("invalid/duplicate Linux library %q", name)
		}
		seen[name] = true
		args = append(args, "-l"+name)
	}
	return args, nil
}

func Parse(data []byte) (Config, error) {
	var config Config
	if err := nativeinput.DecodeConfig(data, FileName, "Linux", map[string]any{
		"schema": &config.Schema, "sources": &config.Sources, "libraries": &config.Libraries, "privateFunctions": &config.PrivateFunctions,
	}); err != nil {
		return config, err
	}
	if config.Schema != Schema || len(config.Sources) == 0 || len(config.Sources) > 16 {
		return config, fmt.Errorf("Linux build requires schema %s and one to 16 C sources", Schema)
	}
	if _, err := config.LibraryArguments(); err != nil {
		return config, err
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
	snapshot, err := nativeinput.LoadSnapshot(root, "Linux", nativeinput.NewFile(FileName, data), config.Sources, nil, policy)
	if err != nil {
		return nil, err
	}
	return &Project{Root: root.Name(), Config: config, Snapshot: snapshot}, nil
}
