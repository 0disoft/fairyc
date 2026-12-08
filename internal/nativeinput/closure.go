package nativeinput

import (
	"fmt"
	"os"
	"path"
	"regexp"
	"strings"
)

const ClosureFileName = "fairy.native-inputs.json"
const ClosureSchema = "fairyc.native-inputs/v1"

// Closure is the extra project-local input set for a verified native build.
type Closure struct {
	Manifest File
	Files    []File
	assets   map[string]bool
}

func LoadClosure(root *os.Root, policy LoadOptions) (*Closure, error) {
	policy = policy.WithDefaults()
	data, err := Read(root, ClosureFileName, MaxManifestBytes, policy)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ClosureFileName, err)
	}
	var schema string
	var headers, resources []string
	err = DecodeConfig(data, ClosureFileName, "verified native", map[string]any{
		"schema": &schema, "headers": &headers, "resources": &resources,
	})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ClosureFileName, err)
	}
	if schema != ClosureSchema || len(headers)+len(resources) > 64 {
		return nil, fmt.Errorf("%s requires schema %s and at most 64 inputs", ClosureFileName, ClosureSchema)
	}
	closure := &Closure{Manifest: NewFile(ClosureFileName, data), assets: make(map[string]bool)}
	seen := make(map[string]bool)
	total := 0
	for _, group := range []struct {
		paths  []string
		binary bool
	}{{headers, false}, {resources, true}} {
		for _, name := range group.paths {
			ext := path.Ext(name)
			switch {
			case !group.binary && ext != ".h":
				return nil, fmt.Errorf("invalid verified native header %q", name)
			case group.binary && ext != ".bin" && ext != ".ico" && ext != ".bmp" && ext != ".cur":
				return nil, fmt.Errorf("invalid verified native asset %q", name)
			}
			key := strings.ToLower(name)
			if !ValidPath(name, ext) || seen[key] || strings.EqualFold(strings.SplitN(name, "/", 2)[0], "build") {
				return nil, fmt.Errorf("invalid/duplicate verified native input %q", name)
			}
			seen[key] = true
			read := Read
			if group.binary {
				read = readBytes
				closure.assets[name] = true
			}
			input, err := read(root, name, MaxInputBytes, policy)
			if err != nil {
				return nil, fmt.Errorf("verified native input %q: %w", name, err)
			}
			total += len(input)
			if total > maxDeclaredBytes {
				return nil, fmt.Errorf("verified native extra inputs exceed 32 MiB")
			}
			closure.Files = append(closure.Files, NewFile(name, input))
		}
	}
	return closure, nil
}

var (
	fileResource   = regexp.MustCompile("^[1-9][0-9]{0,4}[ \\t]+(?:RCDATA|ICON|BITMAP|CURSOR)[ \\t]+\"([A-Za-z0-9_./-]+)\"$")
	inlineResource = regexp.MustCompile("^[1-9][0-9]{0,4}[ \\t]+RCDATA[ \\t]*\\{[ \\t]*[0-9]+[ \\t]*(?:,[ \\t]*[0-9]+[ \\t]*)*\\}$")
)

// ValidateResources admits only the RC forms whose file reads can be
// identified before running the SDK resource compiler.
func (closure *Closure) ValidateResources(scripts []File) error {
	for _, script := range scripts {
		for index, text := range strings.Split(string(script.Data), "\n") {
			line := strings.Trim(text, " \t\r")
			if line == "" || inlineResource.MatchString(line) {
				continue
			}
			match := fileResource.FindStringSubmatch(line)
			if match == nil {
				return fmt.Errorf("verified native resource %s:%d uses an unsupported RC statement", script.Name, index+1)
			}
			if !closure.assets[match[1]] {
				return fmt.Errorf("verified native resource %s:%d uses undeclared asset %q", script.Name, index+1, match[1])
			}
		}
	}
	return nil
}
