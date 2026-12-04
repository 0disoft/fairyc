package nativeinput

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

// DecodeConfig reads one strict manifest object into the given field pointers.
func DecodeConfig(data []byte, filename, platform string, fields map[string]any) error {
	if len(data) == 0 || len(data) > MaxManifestBytes || !utf8.Valid(data) {
		return fmt.Errorf("%s must be bounded UTF-8 JSON", filename)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	first, err := decoder.Token()
	if err != nil || first != json.Delim('{') {
		return fmt.Errorf("%s must be an object", filename)
	}
	seen := make(map[string]bool, len(fields))
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return err
		}
		name, ok := key.(string)
		if !ok || seen[name] {
			return fmt.Errorf("duplicate/invalid %s build field %q", platform, name)
		}
		seen[name] = true
		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil {
			return err
		}
		if bytes.Equal(raw, []byte("null")) {
			return fmt.Errorf("%s build field %s cannot be null", platform, name)
		}
		value, known := fields[name]
		if !known {
			return fmt.Errorf("unknown %s build field %s", platform, name)
		}
		if err := json.Unmarshal(raw, value); err != nil {
			return err
		}
	}
	if _, err := decoder.Token(); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return fmt.Errorf("trailing %s build JSON", platform)
	}
	return nil
}

const MaxManifestBytes = 64 << 10

var (
	pathSegment     = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)
	privateFunction = regexp.MustCompile(`^(?:[A-Za-z_][A-Za-z0-9_]*::)+[A-Za-z_][A-Za-z0-9_]*$`)
)

func ValidPath(name, extension string) bool {
	if len(name) > 240 || path.Ext(name) != extension || !filepath.IsLocal(name) || strings.Contains(name, "\\") {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if !pathSegment.MatchString(part) || strings.HasSuffix(part, ".") {
			return false
		}
	}
	return true
}

func ValidatePrivateFunctions(platform string, names []string, hasC bool) error {
	if len(names) > 64 || (len(names) != 0 && !hasC) {
		return fmt.Errorf("private %s functions require C sources and permit at most 64 entries", platform)
	}
	seen := make(map[string]bool, len(names))
	for _, name := range names {
		if len(name) > 240 || !privateFunction.MatchString(name) || seen[name] {
			return fmt.Errorf("invalid/duplicate private %s function %q", platform, name)
		}
		seen[name] = true
	}
	return nil
}
