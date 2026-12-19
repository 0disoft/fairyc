package languageserver

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
)

// Bound the total coordinate scans and buffer movement in one notification.
const maxDocumentChangeWork = 128 << 20

func applyDocumentChanges(original []byte, changes json.RawMessage, sizeLimit int, needsFullText bool) ([]byte, error) {
	decoder := json.NewDecoder(bytes.NewReader(changes))
	opening, err := decoder.Token()
	if err != nil || opening != json.Delim('[') {
		return nil, errors.New("invalid document changes")
	}
	text, owned := original, false
	var cursor positionCheckpoint
	remainingWork := maxDocumentChangeWork
	for decoder.More() {
		var change struct {
			Text  *string         `json:"text"`
			Range json.RawMessage `json:"range"`
		}
		if err := decoder.Decode(&change); err != nil || change.Text == nil {
			return nil, errors.New("invalid document change")
		}
		if len(*change.Text) > sizeLimit {
			return nil, errors.New("editor document limit exceeded")
		}
		if len(change.Range) == 0 {
			text, owned = []byte(*change.Text), true
			cursor = positionCheckpoint{}
			needsFullText = false
			continue
		}
		if needsFullText {
			return nil, errors.New("document needs full synchronization")
		}
		remainingWork -= len(text) + len(*change.Text)
		if remainingWork < 0 {
			return nil, errors.New("document change work limit exceeded")
		}
		start, end, ok := cursor.rangeOffsets(text, change.Range)
		if !ok {
			return nil, errors.New("invalid UTF-16 change range")
		}
		size := len(text) - (end - start) + len(*change.Text)
		if size > sizeLimit {
			return nil, errors.New("editor document limit exceeded")
		}
		if !owned && size > len(text) {
			// Avoid cloning the snapshot into a buffer that would immediately grow.
			next := make([]byte, 0, size)
			next = append(next, text[:start]...)
			next = append(next, (*change.Text)...)
			text, owned = append(next, text[end:]...), true
			continue
		}
		if !owned {
			text, owned = slices.Clone(text), true
		}
		text = slices.Replace(text, start, end, []byte(*change.Text)...)
	}
	if _, err := decoder.Token(); err != nil {
		return nil, errors.New("invalid document changes")
	}
	if needsFullText {
		return nil, errors.New("document needs full synchronization")
	}
	return text, nil
}

func rangeOffsets(text []byte, raw json.RawMessage) (int, int, bool) {
	var cursor positionCheckpoint
	return cursor.rangeOffsets(text, raw)
}

func (cursor *positionCheckpoint) rangeOffsets(text []byte, raw json.RawMessage) (int, int, bool) {
	type editPosition struct {
		Line      *int `json:"line"`
		Character *int `json:"character"`
	}
	var r struct {
		Start editPosition `json:"start"`
		End   editPosition `json:"end"`
	}
	if json.Unmarshal(raw, &r) != nil || r.Start.Line == nil || r.Start.Character == nil ||
		r.End.Line == nil || r.End.Character == nil {
		return 0, 0, false
	}
	from := Position{*r.Start.Line, *r.Start.Character}
	to := Position{*r.End.Line, *r.End.Character}
	if to.Line < from.Line || to.Line == from.Line && to.Character < from.Character {
		return 0, 0, false
	}
	// The prefix before the previous edit is unchanged. A replacement
	// starting after a lone CR can join it to an LF, invalidating the boundary.
	if from.Line < cursor.position.Line || from.Line == cursor.position.Line && from.Character < cursor.position.Character ||
		cursor.offset > 0 && text[cursor.offset-1] == '\r' {
		*cursor = positionCheckpoint{}
	}
	relative := from
	relative.Line -= cursor.position.Line
	if relative.Line == 0 {
		relative.Character -= cursor.position.Character
	}
	delta, ok := positionByte(text[cursor.offset:], relative)
	if !ok {
		return 0, 0, false
	}
	start := cursor.offset + delta
	to.Line -= from.Line
	if to.Line == 0 {
		to.Character -= from.Character
	}
	width, ok := positionByte(text[start:], to)
	if !ok {
		return 0, 0, false
	}
	*cursor = positionCheckpoint{offset: start, position: from}
	return start, start + width, true
}
