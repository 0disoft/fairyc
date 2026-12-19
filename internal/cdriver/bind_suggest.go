package cdriver

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
)

// Suggestions are deliberately not handlePlan. A reviewer must select the
// resource, decide its effects and submit a separate handles/v3 plan.
type HandleSuggestions struct {
	Schema       string             `json:"schema"`
	HeaderSHA256 string             `json:"headerSha256"`
	Target       string             `json:"target"`
	Candidates   []handleSuggestion `json:"candidates"`
}
type handleSuggestion struct {
	Contract       proposedHandle `json:"contract"`
	Evidence       []string       `json:"evidence"`
	RequiresReview bool           `json:"requiresReview"`
}
type proposedHandle struct {
	Type       string           `json:"type"`
	Factory    string           `json:"factory"`
	Acquire    string           `json:"acquire"`
	Release    string           `json:"release"`
	Output     string           `json:"output"`
	Consume    string           `json:"consume"`
	Pointee    string           `json:"pointee,omitempty"`
	Parent     string           `json:"parent,omitempty"`
	Parameters []suggestedParam `json:"parameters,omitempty"`
	Effects    []string         `json:"effects"`
}
type suggestedParam struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

var handleNotes = regexp.MustCompile(`@ffi_([a-z_]+)\(([a-zA-Z_][a-zA-Z_0-9]*)\)`)
var handlePairs = [][2]string{{"open", "close"}, {"open", "end"}, {"create", "destroy"}, {"alloc", "free"}, {"init", "deinit"}, {"prepare", "finalize"}, {"begin", "end"}, {"acquire", "release"}}

// Read only the immediately preceding comment, never notes from a different
// declaration or a textual occurrence inside the function body.
func declarationNotes(source []byte, d cDecl) map[string]string {
	notes := map[string]string{}
	offset := d.Range.Begin.Offset
	if offset <= 0 || offset > len(source) {
		return notes
	}
	prefix := strings.TrimSpace(string(source[max(0, offset-4096):offset]))
	if strings.HasSuffix(prefix, "*/") {
		i := strings.LastIndex(prefix, "/*")
		if i < 0 {
			return notes
		}
		prefix = prefix[i:]
	} else {
		prefix = strings.TrimSpace(prefix[strings.LastIndexByte(prefix, '\n')+1:])
		if !strings.HasPrefix(prefix, "//") {
			return notes
		}
	}
	for _, m := range handleNotes.FindAllStringSubmatch(prefix, -1) {
		if _, exists := notes[m[1]]; exists {
			notes["conflict"] = "yes"
		}
		notes[m[1]] = m[2]
	}
	return notes
}

func pairedReleases(name string, notes map[string]string) []string {
	if explicit := notes["release"]; explicit != "" {
		return []string{explicit}
	}
	var result []string
	for _, pair := range handlePairs {
		if name == pair[0] || strings.HasSuffix(name, "_"+pair[0]) {
			result = append(result, strings.TrimSuffix(name, pair[0])+pair[1])
		}
		if strings.HasPrefix(name, pair[0]+"_") {
			result = append(result, pair[1]+strings.TrimPrefix(name, pair[0]))
		}
	}
	return result
}

func proposedType(name string) string {
	var b strings.Builder
	for _, part := range strings.Split(name, "_") {
		if part != "" {
			b.WriteString(strings.ToUpper(part[:1]) + part[1:])
		}
	}
	return b.String() + "Handle"
}

func suggestPair(abi bindingABI, acq, rel cDecl, signature, cleanup string, notes, end map[string]string) (handleSuggestion, bool) {
	var empty handleSuggestion
	for k := range notes {
		switch k {
		case "release", "parent", "owned", "out_owned", "out_owned_success":
		case "borrow":
			if notes["parent"] == "" || len(acq.Inner) == 0 || notes[k] != acq.Inner[0].Name {
				return empty, false
			}
		default:
			return empty, false
		}
	}
	for k := range end {
		if k != "consume" && k != "consume_success" {
			return empty, false
		}
	}
	if len(rel.Inner) != 1 {
		return empty, false
	}
	contract := proposedHandle{Type: proposedType(acq.Name), Factory: "make_" + acq.Name, Acquire: acq.Name, Release: rel.Name, Consume: "consume"}
	result, params, ok := strings.Cut(signature, "(")
	if !ok {
		return empty, false
	}
	params = strings.TrimSuffix(params, ")")
	var args []string
	if params != "void" {
		args = strings.Split(params, ", ")
	}
	if len(args) != len(acq.Inner) {
		return empty, false
	}
	result = strings.TrimSpace(result)
	var pointee string
	switch {
	case strings.HasSuffix(result, " *") && strings.HasPrefix(cleanup, "void ("):
		pointee = strings.TrimSuffix(result, " *")
		contract.Output = "owned"
		if cleanup != "void ("+pointee+" *)" || notes["out_owned"] != "" || notes["out_owned_success"] != "" || end["consume_success"] != "" {
			return empty, false
		}
		if n := notes["owned"]; n != "" && n != "Result" {
			return empty, false
		}
	case result == "int" && len(args) > 0 && strings.HasSuffix(args[len(args)-1], " **"):
		pointee = strings.TrimSuffix(args[len(args)-1], " **")
		if cleanup != "int ("+pointee+" *)" || notes["owned"] != "" {
			return empty, false
		}
		output := acq.Inner[len(args)-1].Name
		if notes["out_owned"] != "" && notes["out_owned_success"] != "" {
			return empty, false
		}
		contract.Output = "out_owned"
		if notes["out_owned_success"] != "" {
			contract.Output = "out_owned_success"
		}
		if n := notes[contract.Output]; n != "" && n != output {
			return empty, false
		}
		args = args[:len(args)-1]
	case result == "int" && len(args) == 0 && cleanup == "int (int)" && end["consume_success"] == "":
		if len(notes) > 0 && (len(notes) != 1 || notes["release"] == "") {
			return empty, false
		}
		contract.Output = "descriptor"
	default:
		return empty, false
	}
	if pointee != "" && pointee != "void" {
		if !bindingName(strings.TrimPrefix(pointee, "struct ")) {
			return empty, false
		}
		contract.Pointee = pointee
	}
	if end["consume_success"] != "" {
		if end["consume"] != "" {
			return empty, false
		}
		contract.Consume = "consume_success"
	}
	if n := end[contract.Consume]; n != "" && n != rel.Inner[0].Name {
		return empty, false
	}
	if parent := notes["parent"]; parent != "" {
		if contract.Output == "owned" || len(args) == 0 || !strings.HasSuffix(args[0], " *") {
			return empty, false
		}
		contract.Parent = proposedType(parent)
		args = args[1:]
	}
	if len(args) > 16 {
		return empty, false
	}
	for i, arg := range args {
		var typ string
		for _, t := range []string{"i32", "u32", "i64", "u64", "f32", "f64"} {
			if abi.factory[t] == arg {
				typ = t
				break
			}
		}
		if typ == "" {
			return empty, false
		}
		contract.Parameters = append(contract.Parameters, suggestedParam{fmt.Sprintf("arg%d", i), typ})
	}
	evidence := []string{acq.Name + ": " + signature, rel.Name + ": " + cleanup}
	if notes["release"] == "" {
		evidence = append(evidence, "matching acquisition and release names")
	}
	for _, n := range []map[string]string{notes, end} {
		for _, k := range slices.Sorted(maps.Keys(n)) {
			evidence = append(evidence, "@ffi_"+k+"("+n[k]+")")
		}
	}
	return handleSuggestion{contract, evidence, true}, true
}

func SuggestHandleContracts(ctx context.Context, path string) (HandleSuggestions, error) {
	var report HandleSuggestions
	f, err := os.Open(path)
	if err != nil {
		return report, err
	}
	defer f.Close()
	source, err := io.ReadAll(io.LimitReader(f, (4<<20)+1))
	if err != nil {
		return report, err
	}
	if len(source) > 4<<20 {
		return report, fmt.Errorf("suggestion header exceeds 4 MiB")
	}
	unit, err := readHeader(ctx, path)
	if err != nil {
		return report, err
	}
	abi, err := headerABI("", unit)
	if err != nil {
		return report, err
	}
	signatures := cSignatures(unit)
	decls := map[string]cDecl{}
	for _, d := range unit.Inner {
		if d.Kind == "FunctionDecl" && !d.IsImplicit && d.Loc.IncludedFrom == nil && !d.unsupportedFunction() && fairyBindingName(d.Name) {
			decls[d.Name] = d
		}
	}
	report = HandleSuggestions{"fairyc.handle-suggestions/v1", fmt.Sprintf("%x", sha256.Sum256(source)), string(abi.id), []handleSuggestion{}}
	// Only accepted output handles can supply the parent slot in a v3 plan.
	owners := map[string]string{}
	pending := slices.Sorted(maps.Keys(decls))
	for len(pending) > 0 {
		var deferred []string
		for _, name := range pending {
			acq := decls[name]
			notes := declarationNotes(source, acq)
			if parent := notes["parent"]; parent != "" {
				if owners[parent] == "" {
					deferred = append(deferred, name)
					continue
				}
				if !strings.HasPrefix(signatures[name], "int ("+owners[parent]+" *, ") {
					continue
				}
			}
			for _, release := range pairedReleases(name, notes) {
				rel, ok := decls[release]
				if !ok || name == release {
					continue
				}
				candidate, ok := suggestPair(abi, acq, rel, signatures[name], signatures[release], notes, declarationNotes(source, rel))
				if ok {
					report.Candidates = append(report.Candidates, candidate)
					if c := candidate.Contract; c.Output == "out_owned" || c.Output == "out_owned_success" {
						owners[name] = c.Pointee
						if owners[name] == "" {
							owners[name] = "void"
						}
					}
				}
			}
		}
		if len(deferred) == len(pending) {
			break
		}
		pending = deferred
	}
	return report, nil
}
