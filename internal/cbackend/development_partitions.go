package cbackend

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"

	"github.com/0disoft/fairyc/internal/mir"
)

// Keep separate source files independent, including when a body grows.
// Bound process fan-out for workspaces with many tiny modules.
func developmentGroups(functions []mir.Function, bodies unitBodies, include string) []string {
	const budget = 512 << 10
	const maxGroups = 96
	sources := appendPartitionGroups(nil, bodies.dropHelpers, include, budget, true)
	for start := 0; start < len(functions); {
		pkg, file := functions[start].Span.SourceFile()
		var group []string
		end := start
		for end < len(functions) {
			other, name := functions[end].Span.SourceFile()
			if other != pkg || file != name {
				break
			}
			if functions[end].InlineBody == "" {
				group = append(group, bodies.functions[end])
			}
			end++
		}
		sources = appendPartitionGroups(sources, group, include, budget, true)
		if len(sources) > maxGroups {
			return nil
		}
		start = end
	}
	return sources
}

// The emitter spells every direct call, definition, drop and adapter reference
// as fy_fn_<index>. Collect the indices in the actual generated unit so
// synthetic calls and function addresses receive the same declarations.
// A redundant match only adds a declaration. Shared inline bodies retain the
// complete prototype set in the bootstrap header.
func localPrototypes(source, include string, prototypes []string) string {
	used := make(map[int]bool)
	for rest := source; len(rest) > 0; {
		_, tail, ok := strings.Cut(rest, "fy_fn_")
		if !ok {
			break
		}
		end := 0
		for end < len(tail) && tail[end] >= '0' && tail[end] <= '9' {
			end++
		}
		if id, err := strconv.Atoi(tail[:end]); err == nil && id < len(prototypes) {
			used[id] = true
		}
		rest = tail[end:]
	}
	if len(used) == 0 {
		return source
	}
	indices := make([]int, 0, len(used))
	for id := range used {
		indices = append(indices, id)
	}
	slices.Sort(indices)
	var out strings.Builder
	out.Grow(len(source) + 64*len(indices))
	out.WriteString(include)
	for _, id := range indices {
		out.WriteString(prototypes[id])
	}
	out.WriteString(strings.TrimPrefix(source, include))
	return out.String()
}

// Stable object names depend on qualified function names, not positions in
// the sorted program. Decline renaming on a collision or when the unit can
// contain C-owned record names. Local numbering restarts in each partition.
func stableFunctionNames(functions []mir.Function) []string {
	names := make([]string, len(functions))
	seen := make(map[string]bool, len(functions))
	for i, fn := range functions {
		hash := sha256.Sum256([]byte(fn.Name))
		name := "fy_fn_s" + hex.EncodeToString(hash[:12])
		if seen[name] {
			return nil
		}
		seen[name] = true
		names[i] = name
	}
	return names
}

func identByte(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// Only rewrite complete private tokens in emitter-owned C. The generated
// location strings use octal escapes; skip quoted text and comments anyway.
func stableTokens(source string, names []string) string {
	var out strings.Builder
	out.Grow(len(source))
	locals := map[string]string{}
	start := 0
	for i := 0; i < len(source); {
		ch := source[i]
		if ch == '"' || ch == '\'' {
			i++
			for i < len(source) {
				if source[i] == '\\' {
					i += 2
					continue
				}
				i++
				if source[i-1] == ch {
					break
				}
			}
			continue
		}
		if strings.HasPrefix(source[i:], "/*") {
			n := strings.Index(source[i+2:], "*/")
			if n < 0 {
				break
			}
			i += n + 4
			continue
		}
		if !identByte(ch) {
			i++
			continue
		}
		begin := i
		for i < len(source) && identByte(source[i]) {
			i++
		}
		token := source[begin:i]
		var replacement string
		if raw, ok := strings.CutPrefix(token, "fy_fn_"); ok {
			if index, err := strconv.Atoi(raw); err == nil && index < len(names) {
				replacement = names[index]
			}
		} else if raw, ok := strings.CutPrefix(token, "fy_l_"); ok {
			if _, err := strconv.Atoi(raw); err == nil {
				if locals[token] == "" {
					locals[token] = "fy_l_" + strconv.Itoa(len(locals))
				}
				replacement = locals[token]
			}
		}
		if replacement != "" {
			out.WriteString(source[start:begin])
			out.WriteString(replacement)
			start = i
		}
	}
	out.WriteString(source[start:])
	return out.String()
}

// Group small dependency bodies with drop helpers to avoid one preprocessor
// invocation per SDK module. Root source files retain independent edit keys.
func compactDevelopmentGroups(functions []mir.Function, bodies unitBodies, include string, entry int) []string {
	root, _ := functions[entry].Span.SourceFile()
	var locals []mir.Function
	var localBodies unitBodies
	localBodies.dropHelpers = slices.Clone(bodies.dropHelpers)
	for i, fn := range functions {
		pkg, _ := fn.Span.SourceFile()
		if pkg == root {
			locals = append(locals, fn)
			localBodies.functions = append(localBodies.functions, bodies.functions[i])
		} else if fn.InlineBody == "" {
			localBodies.dropHelpers = append(localBodies.dropHelpers, bodies.functions[i])
		}
	}
	return developmentGroups(locals, localBodies, include)
}
