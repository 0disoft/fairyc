package languageserver

import (
	"bytes"
	"context"
	"sort"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
)

func (s *server) memberCompletion(d *document, dot int, prefix string) []Completion {
	view := d.View
	if view == nil || view.unsynchronized || view.budgetExceeded || dot == 0 || d.Text[dot-1] == '.' {
		return []Completion{}
	}
	end := len(bytes.TrimRight(d.Text[:dot], " \t\r\n"))
	if end == 0 {
		return []Completion{}
	}
	module, key := view.completionLocal(d.Path)
	if module == nil && prefix == "" && (dot+1 == len(d.Text) || !identifierByte(d.Text[dot+1])) {
		view = s.probeMemberReceiver(d, dot+1)
		if view != nil {
			module, key = view.completionLocal(d.Path)
		}
	}
	if module == nil {
		return []Completion{}
	}
	owner := receiverTypeAt(view, key, end)
	if element, _, borrowed := hir.BorrowElement(owner); borrowed {
		owner = element
	}
	if owner == hir.TypeInvalid {
		return []Completion{}
	}
	members := completionCandidates{}
	add := func(name string, kind int, detail string) {
		if strings.HasPrefix(name, prefix) {
			members.add(Completion{name, kind, detail})
		}
	}
	for _, member := range view.result.members {
		local := member.source.Package == key.Package && member.module == module.Path
		if member.owner == owner && (local || !member.localOnly) {
			add(member.name, member.kind, member.detail)
		}
	}
	return members.sorted()
}

// The receiver ends immediately before the dot. Prefer the outermost typed
// expression at that boundary and reject different types at its exact span.
func receiverTypeAt(view *analysis, key sourceKey, end int) hir.Type {
	// Semantic analysis orders facts by source and start byte; incremental
	// checks replace a file's facts in place in that order.
	facts := view.result.Types
	first := sort.Search(len(facts), func(i int) bool {
		return compareSourceKey(spanSourceKey(facts[i].Expression), key) >= 0
	})
	facts = facts[first:]
	limit := sort.Search(len(facts), func(i int) bool {
		span := facts[i].Expression
		return spanSourceKey(span) != key || span.StartByte >= end
	})
	best := end
	owner := hir.TypeInvalid
	ambiguous := false
	for _, fact := range facts[:limit] {
		span := fact.Expression
		if span.StartByte > best {
			break
		}
		if span.EndByte != end || fact.CanonicalType == hir.TypeInvalid {
			continue
		}
		if span.StartByte < best {
			best, owner, ambiguous = span.StartByte, fact.CanonicalType, false
		} else if owner != fact.CanonicalType {
			ambiguous = true
		}
	}
	if ambiguous {
		return hir.TypeInvalid
	}
	return owner
}

// Insert an identifier after the incomplete dot so normal checking can type
// the unchanged receiver. The probe owns its document wrappers so admission
// cannot evict live analyses or publish diagnostics for speculative text.
func (s *server) probeMemberReceiver(d *document, offset int) *analysis {
	if len(d.Text) >= s.documentByteLimit(d.URI) {
		return nil
	}
	text := make([]byte, 0, len(d.Text)+1)
	text = append(text, d.Text[:offset]...)
	text = append(text, '_')
	text = append(text, d.Text[offset:]...)
	view, _ := s.probeDocuments(d, map[string][]byte{d.Path: text})
	return view
}

func (s *server) probeDocuments(d *document, replacements map[string][]byte) (*analysis, error) {
	ctx := s.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	documents := make(map[string]*document, len(s.docs))
	for uri, opened := range s.docs {
		documents[uri] = &document{URI: uri, Path: opened.Path, Text: opened.Text, needsFullText: opened.needsFullText}
	}
	for path, text := range replacements {
		uri := fileURI(path)
		for key, opened := range s.docs {
			if sameDocumentPath(opened.Path, path) {
				uri = key
				break
			}
		}
		documents[uri] = &document{URI: uri, Path: path, Text: text}
	}
	return analyzeDocument(ctx, documents[d.URI], d.View.root, documents, analysisOptions{
		sourceLimit: s.analysisSourceLimit(),
	})
}
