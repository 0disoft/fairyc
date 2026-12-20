package cli

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/cdriver"
)

type bindingDetail struct {
	Decisions  []cdriver.ContractDecision `json:"contractDecisions,omitempty"`
	Source     *bindingSource             `json:"source,omitempty"`
	Target     string                     `json:"target"`
	Paths      []bindingPath              `json:"impactPaths"`
	Unresolved []bindingUnknown           `json:"unresolved"`
}

type bindingPath struct {
	Side  string   `json:"side"`
	Nodes []string `json:"nodes"`
	Via   []string `json:"via"`
}

type bindingUnknown struct {
	Side  string `json:"side"`
	Owner string `json:"owner"`
	Via   string `json:"via"`
	Type  string `json:"type"`
}

type bindingEdge struct{ key, via string }

// Each side has its own reverse edges. A removed typedef must never
// connect a baseline field to a candidate-only use.
func (r *bindingDetail) trace(side string, rows map[string]*cdriver.HeaderDeclaration, changed []string, affected map[string]bool) {
	users := map[string][]bindingEdge{}
	for _, owner := range slices.Sorted(maps.Keys(rows)) {
		d := rows[owner]
		add := func(spelling, via string) {
			missing := false
			tokens := headerIdentifier.FindAllString(spelling, -1)
			for i := 0; i < len(tokens); i++ {
				token := tokens[i]
				kind := "TypedefDecl"
				switch token {
				case "struct", "union", "enum":
					kind = "RecordDecl"
					if token == "enum" {
						kind = "EnumDecl"
					}
					i++
					if i == len(tokens) {
						missing = true
						break
					}
					token = tokens[i]
				case "void", "const", "volatile", "restrict", "_Atomic", "_Bool", "_Complex", "signed", "unsigned", "short", "long", "int", "char", "float", "double", "__int128", "__restrict":
					continue
				}
				key := kind + ":" + token
				if rows[key] == nil {
					missing = true
					continue
				}
				users[key] = append(users[key], bindingEdge{owner, via})
			}
			if missing {
				r.Unresolved = append(r.Unresolved, bindingUnknown{side, owner, via, spelling})
			}
		}
		switch d.Kind {
		case "FunctionDecl":
			result, suffix, _ := strings.Cut(d.Type, "(")
			if strings.HasPrefix(suffix, "*") {
				// A returned function pointer has type references after its parameter list.
				add(d.Type, "signature")
			} else {
				add(strings.TrimSpace(result), "return")
			}
		case "TypedefDecl":
			// Members here come from an anonymous owned tag. Its synthetic
			// spelling can match an unrelated named tag in the same header.
			if len(d.Members) == 0 {
				add(d.Type, "typedef")
			}
		}
		if d.Kind == "EnumDecl" {
			continue
		}
		for i, m := range d.Members {
			via := "field:" + m.Name
			if d.Kind == "FunctionDecl" {
				via = fmt.Sprintf("parameter:%d", i+1)
			}
			add(m.Type, via)
		}
	}
	// One shortest witness per affected function on each side. A changed
	// signature itself is a one-node path. Sorted seeds also settle ties.
	queue := []string{}
	parent := map[string]bindingEdge{}
	for _, key := range changed {
		if rows[key] != nil {
			queue = append(queue, key)
			parent[key] = bindingEdge{}
		}
	}
	for len(queue) > 0 {
		key := queue[0]
		queue = queue[1:]
		if d := rows[key]; d.Kind == "FunctionDecl" {
			affected[d.Name] = true
			path := bindingPath{Side: side, Nodes: []string{key}, Via: []string{}}
			for p := parent[key]; p.key != ""; p = parent[p.key] {
				path.Nodes = append(path.Nodes, p.key)
				path.Via = append(path.Via, p.via)
			}
			slices.Reverse(path.Nodes)
			slices.Reverse(path.Via)
			r.Paths = append(r.Paths, path)
			continue
		}
		for _, edge := range users[key] {
			if _, seen := parent[edge.key]; seen {
				continue
			}
			parent[edge.key] = bindingEdge{key, edge.via}
			queue = append(queue, edge.key)
		}
	}
}
