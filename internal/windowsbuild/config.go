// Package windowsbuild owns explicit native Windows build inputs, separate from
// the source-language manifest and its frontend cache/lock identity.
package windowsbuild

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/0disoft/fairyc/internal/nativeinput"
)

const FileName = "fairy.windows.json"
const Schema = "fairyc.windows-build/v1"
const MaxConfigBytes = nativeinput.MaxManifestBytes
const MaxInputBytes = nativeinput.MaxInputBytes

type LoadOptions = nativeinput.LoadOptions

type Config struct {
	Schema           string   `json:"schema"`
	Subsystem        string   `json:"subsystem"`
	Libraries        []string `json:"libraries,omitempty"`
	Sources          []string `json:"sources,omitempty"`
	Resources        []string `json:"resources,omitempty"`
	PrivateFunctions []string `json:"privateFunctions,omitempty"`
}

type Input struct {
	Name string
	Data []byte
}

type Project struct {
	Root string
	Config
	ConfigBytes       []byte
	CInputs, RCInputs []Input
}

var library = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}\.lib$`)

func ValidPath(name, extension string) bool {
	return nativeinput.ValidPath(name, extension)
}

func Parse(data []byte) (Config, error) {
	var c Config
	if err := nativeinput.DecodeConfig(data, FileName, "Windows", map[string]any{
		"schema": &c.Schema, "subsystem": &c.Subsystem, "libraries": &c.Libraries,
		"sources": &c.Sources, "resources": &c.Resources, "privateFunctions": &c.PrivateFunctions,
	}); err != nil {
		return c, err
	}
	return c, c.Validate()
}

func (c Config) Validate() error {
	if c.Schema != Schema || c.Subsystem != "console" && c.Subsystem != "windows" {
		return fmt.Errorf("Windows build requires schema %s and subsystem console/windows", Schema)
	}
	if err := nativeinput.ValidatePrivateFunctions("Windows", c.PrivateFunctions, len(c.Sources) != 0); err != nil {
		return err
	}
	for _, group := range []struct {
		values    []string
		max       int
		extension string
	}{
		{c.Libraries, 32, ""}, {c.Sources, 16, ".c"}, {c.Resources, 8, ".rc"},
	} {
		if len(group.values) > group.max {
			return fmt.Errorf("too many Windows build inputs")
		}
		seen := map[string]bool{}
		for _, name := range group.values {
			valid := library.MatchString(name)
			if group.extension != "" {
				valid = ValidPath(name, group.extension)
			}
			key := strings.ToLower(name)
			if !valid || seen[key] {
				return fmt.Errorf("invalid/duplicate Windows build input %q", name)
			}
			seen[key] = true
		}
	}
	return nil
}

// Load uses a rooted filesystem, rejects declared symlink components, and
// snapshots declared C/RC text before compilation. Includes/assets are trusted
// native-tool inputs, not a sandbox or part of the Fairy frontend lock.
func Load(directory string) (*Project, error) {
	return LoadWithOptions(directory)
}

// LoadWithOptions preserves Load's inputs and results while allowing callers to
// supply cooperative cancellation and per-call filesystem dependencies.
func LoadWithOptions(directory string, options ...LoadOptions) (project *Project, err error) {
	if len(options) > 1 {
		return nil, fmt.Errorf("Windows build load accepts at most one options value")
	}
	var policy LoadOptions
	if len(options) != 0 {
		policy = options[0]
	}
	policy = policy.WithDefaults()
	if err := nativeinput.ContextError(policy.Context, nil); err != nil {
		return nil, err
	}
	absolute, err := filepath.Abs(directory)
	if err != nil {
		return nil, err
	}
	root, err := policy.OpenRoot(absolute)
	if root != nil {
		defer func() {
			err = nativeinput.ContextError(policy.Context, errors.Join(err, root.Close()))
			if err != nil {
				project = nil
			}
		}()
	}
	if err = nativeinput.ContextError(policy.Context, err); err != nil {
		return nil, err
	}
	if root == nil {
		return nil, fmt.Errorf("Windows build root handle is missing")
	}
	project, err = LoadRoot(root, policy)
	if project != nil {
		project.Root = absolute
	}
	return project, err
}

// LoadRoot reads the configuration and declared inputs through an already opened root.
func LoadRoot(root *os.Root, policy LoadOptions) (*Project, error) {
	policy = policy.WithDefaults()
	data, err := nativeinput.Read(root, FileName, MaxConfigBytes, policy)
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
	for _, group := range []struct {
		names  []string
		output *[]Input
	}{{config.Sources, &p.CInputs}, {config.Resources, &p.RCInputs}} {
		for _, name := range group.names {
			data, err := nativeinput.Read(root, name, MaxInputBytes, policy)
			if err != nil {
				return nil, fmt.Errorf("Windows build input %s: %w", name, err)
			}
			total += len(data)
			if total > 32<<20 {
				return nil, fmt.Errorf("Windows build inputs exceed 32 MiB")
			}
			*group.output = append(*group.output, Input{Name: name, Data: data})
		}
	}
	if err := nativeinput.ContextError(policy.Context, nil); err != nil {
		return nil, err
	}
	return p, nil
}
