package cli

import (
	"embed"
	"encoding/json"
	"io"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/source"
	"github.com/0disoft/fairyc/spec/grammar"
)

//go:embed examples/*.fy
var examplesFS embed.FS

func languageReference(args []string, out, stderr io.Writer) int {
	if len(args) == 2 && isHelp(args[1]) {
		return writeHelp(out, stderr)
	}
	entries, err := examplesFS.ReadDir("examples")
	if err != nil {
		return internalError(stderr)
	}
	var topics []string
	for _, e := range entries {
		topics = append(topics, strings.TrimSuffix(e.Name(), ".fy"))
	}
	slices.Sort(topics)
	var text string
	switch {
	case slices.Equal(args, []string{"language", "--json"}):
		report := map[string]any{"schemaVersion": "fairyc.language/v1", "language": source.LanguageV2, "sdk": sdkstdlib.NameFirstVersion, "grammar": grammar.Language22, "examples": topics}
		if json.NewEncoder(out).Encode(report) != nil {
			return outputError(stderr)
		}
		return ExitSuccess
	case slices.Equal(args, []string{"examples", "--list"}):
		text = strings.Join(topics, "\n") + "\n"
	case len(args) == 3 && args[0] == "examples" && args[1] == "--topic" && slices.Contains(topics, args[2]):
		data, err := examplesFS.ReadFile("examples/" + args[2] + ".fy")
		if err != nil {
			return internalError(stderr)
		}
		text = string(data)
	default:
		return invocationError(stderr, "expected language --json, examples --list or examples --topic <name> from examples --list")
	}
	if _, err := io.WriteString(out, text); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}
