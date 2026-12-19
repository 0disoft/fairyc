package languageserver

import (
	"errors"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"
)

type Position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}
type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

func utf16Units(r rune) int {
	if r > 0xffff {
		return 2
	}
	return 1
}

// advance reports whether the byte after r is a client position.
// CRLF advances the line only at LF and has no position between bytes.
func (p *Position) advance(r rune, rest []byte) bool {
	if r == '\r' && len(rest) > 0 && rest[0] == '\n' {
		return false
	}
	if r == '\r' || r == '\n' {
		p.Line++
		p.Character = 0
	} else {
		p.Character += utf16Units(r)
	}
	return true
}

func bytePosition(text []byte, offset int) Position {
	if offset < 0 {
		offset = 0
	}
	if offset > len(text) {
		offset = len(text)
	}
	p := Position{}
	for i := 0; i < offset; {
		r, n := utf8.DecodeRune(text[i:])
		if i+n > offset {
			break
		}
		i += n
		p.advance(r, text[i:])
	}
	return p
}
func positionByte(text []byte, p Position) (int, bool) {
	if p.Line < 0 || p.Character < 0 {
		return 0, false
	}
	line := 0
	i := 0
	for line < p.Line {
		for i < len(text) && text[i] != '\r' && text[i] != '\n' {
			i++
		}
		if i == len(text) {
			return 0, false
		}
		if text[i] == '\r' && i+1 < len(text) && text[i+1] == '\n' {
			i++
		}
		i++
		line++
	}
	column := 0
	for i < len(text) && text[i] != '\r' && text[i] != '\n' {
		if column == p.Character {
			return i, true
		}
		r, n := utf8.DecodeRune(text[i:])
		units := utf16Units(r)
		if column+units > p.Character {
			return 0, false
		}
		column += units
		i += n
	}
	return i, column == p.Character
}
func textRange(text []byte, start, end int) Range {
	return Range{bytePosition(text, start), bytePosition(text, end)}
}
func filePath(uri string) (string, error) {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" || (u.Host != "" && u.Host != "localhost") || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("expected local file URI")
	}
	p := u.Path
	if runtime.GOOS == "windows" && len(p) > 2 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	p = filepath.FromSlash(p)
	if !filepath.IsAbs(p) {
		return "", errors.New("expected absolute file URI")
	}
	if !localPathVolume(p) {
		return "", errors.New("expected local file URI")
	}
	return filepath.Clean(p), nil
}

// A Windows absolute path can address a network share or a device namespace.
// Inspect the decoded path before any filesystem lookup.
func localPathVolume(path string) bool {
	if runtime.GOOS != "windows" {
		return true
	}
	volume := filepath.VolumeName(path)
	if len(volume) != 2 || volume[1] != ':' {
		return false
	}
	drive := volume[0]
	return (drive >= 'A' && drive <= 'Z') || (drive >= 'a' && drive <= 'z')
}

func fileURI(filename string) string {
	p := filepath.ToSlash(filename)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

func sameDocumentPath(left, right string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(left, right)
	}
	return left == right
}
func contained(root, filename string) bool {
	rel, err := filepath.Rel(root, filename)
	return err == nil && !filepath.IsAbs(rel) && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
