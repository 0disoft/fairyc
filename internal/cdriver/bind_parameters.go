package cdriver

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// LP64 C spelling and language type. The generator never infers ownership
// from a pointer spelling.
var factoryScalars = map[string]string{
	"i32": "int", "u32": "unsigned int", "i64": "long", "u64": "unsigned long", "usize": "unsigned long", "isize": "long", "f32": "float", "f64": "double",
}

type factoryParam struct{ Name, Type, Ownership string }
type factoryArgs struct {
	types, wrapper, foreign, args []string
	borrow, guard                 string
}

var factoryName = regexp.MustCompile("^[a-z][a-z0-9_]*$")

func factoryParameters(schema string, raw []json.RawMessage) (factoryArgs, error) {
	var a factoryArgs
	used := map[string]bool{"parent": true, "owner": true, "output": true, "status": true, "raw": true, "item": true, "handle": true}
	for i, data := range raw {
		p := factoryParam{Name: fmt.Sprintf("arg%d", i)}
		if schema == "fairyc.handles/v3" {
			p.Name = ""
			dec := json.NewDecoder(bytes.NewReader(data))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&p); err != nil {
				return a, err
			}
		} else {
			if err := json.Unmarshal(data, &p.Type); err != nil {
				return a, err
			}
			if p.Type != "i32" && p.Type != "u32" {
				return a, fmt.Errorf("unsupported handle parameter %q", p.Type)
			}
		}
		n := p.Name
		if !factoryName.MatchString(n) || used[n] {
			return a, fmt.Errorf("invalid or duplicate parameter %q", n)
		}
		used[n] = true
		if c, ok := factoryScalars[p.Type]; ok && p.Ownership == "" {
			a.types = append(a.types, c)
			a.wrapper = append(a.wrapper, n+": "+p.Type)
			a.foreign = append(a.foreign, n+": "+p.Type)
			a.args = append(a.args, n)
			continue
		}
		if p.Ownership != "borrow" || (p.Type != "bytes" && p.Type != "cstring") {
			return a, fmt.Errorf("expected scalar or explicit borrowed buffer for %s", n)
		}
		a.wrapper = append(a.wrapper, n+": view []u8")
		a.foreign = append(a.foreign, n+": *const u8")
		a.args = append(a.args, n+" as *const u8")
		a.borrow += "@ffi_borrow(" + n + ")\n"
		if p.Type == "bytes" {
			if used[n+"_len"] {
				return a, fmt.Errorf("duplicate length")
			}
			used[n+"_len"] = true
			a.types = append(a.types, "const unsigned char *", "unsigned long")
			a.foreign = append(a.foreign, n+"_len: usize")
			a.args = append(a.args, n+".len")
		} else {
			a.types = append(a.types, "const char *")
			a.guard += strings.ReplaceAll(`    if NAME.len == 0 || NAME[NAME.len - 1] != 0 { return .err(-1) }
    for INDEX in 0..NAME.len - 1 {
        if NAME[INDEX] == 0 { return .err(-1) }
    }
`, "NAME", n)
		}
	}
	// A later argument may also occupy the loop variable's name.
	if a.guard != "" {
		index := "i"
		for suffix := 1; used[index]; suffix++ {
			index = fmt.Sprintf("i%d", suffix)
		}
		a.guard = strings.ReplaceAll(a.guard, "INDEX", index)
	}
	return a, nil
}
