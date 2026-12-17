package main

import (
	"fmt"
	"path/filepath"
	"strings"
)

func (r *fileRun) modules(fixtures []M) fields {
	c := fields{"fixtures": len(fixtures), "accepted": 0, "semanticErrors": 0, "unsupported": 0, "limits": 0, "unchangedFiles": 0}
	run := func(name, path, data string, files []M) M {
		put(path, data)
		m := r.runs.call("modules-"+name, 60, nil, r.image, "--check-modules-file", path)
		m["manifest"] = unchanged(path, data)
		var inputs []M
		for _, x := range files {
			inputs = append(inputs, unchanged(str(x, "path"), str(x, "src")))
		}
		if len(inputs) > 0 {
			m["inputs"] = inputs
		}
		return m
	}
	for i, f := range fixtures {
		dir := join(r.dir, fmt.Sprintf("modules-%d", i))
		var paths []string
		var inputs []M
		for _, x := range rows(f["files"]) {
			logical := path(x)
			must(filepath.IsLocal(logical), logical)
			p := join(dir, logical)
			src := string(unhex(str(x, "inputHex")))
			put(p, src)
			paths = append(paths, projectRelative(p))
			inputs = append(inputs, M{"path": p, "src": src, "logical": logical})
		}
		sep := "\n"
		if i%2 != 0 {
			sep = "\r\n"
		}
		data := strings.Join(paths, sep)
		if i%3 != 0 {
			data += sep
		}
		m := run(str(f, "name"), join(dir, "files.txt"), data, inputs)
		c["unchangedFiles"] += len(inputs) + 1
		if f["outcome"] == "pass" {
			exactCLI(m, 0, "modules ok\n", "")
			c["accepted"]++
			continue
		}
		rejected(m)
		switch f["outcome"] {
		case "error":
			a := diagnosticLine.FindStringSubmatch(str(m, "stderr"))
			must(a != nil, m)
			found := false
			for j, x := range inputs {
				if a[1] == path(x) || a[1] == paths[j] {
					checkSemantic(f, m, "modules", a[1], str(x, "src"), str(x, "logical"))
					found = true
					break
				}
			}
			must(found, m)
			c["semanticErrors"]++
		case "unsupported":
			must(strings.Contains(str(m, "stderr"), "unsupported"), m)
			c["unsupported"]++
		case "limit":
			must(strings.Contains(str(m, "stderr"), "limit"), m)
			c["limits"]++
		default:
			panic(f["outcome"])
		}
	}
	dir := join(r.dir, "module-transport")
	p, q, manifest := join(dir, "한글 소스.fy"), join(dir, "other.fy"), join(dir, "files.txt")
	const src = "module main;"
	put(p, src)
	put(q, src)
	rel := projectRelative(p)
	const invalid = "error: invalid module manifest\n"
	for _, x := range [][3]string{
		{"empty-manifest", "", invalid}, {"blank-line", rel + "\n\n", invalid}, {"invalid-UTF8", "\xff\n", invalid}, {"BOM", "\ufeff" + rel, invalid}, {"NUL", "a\x00.fy\n", invalid}, {"TAB", "a\t.fy\n", invalid}, {"absolute-entry", p, invalid},
		{"parent-read", projectRelative(join(dir, "missing.fy")) + "\n", "error: input file read failed\n"}, {"path-over", strings.Repeat("a", 4096), "error: file path limit (4095 UTF-8 bytes)\n"}, {"manifest-over", strings.Repeat("a", 65537), "error: manifest limit (65536 bytes)\n"}} {
		exactCLI(run(x[0], manifest, x[1], nil), 2, "", x[2])
		c["unchangedFiles"]++
	}
	for _, x := range [][2]string{{"duplicate-path", rel}, {"duplicate-module", projectRelative(q)}} {
		m := run(x[0], manifest, rel+"\n"+x[1], []M{{"path": p, "src": src}, {"path": q, "src": src}})
		rejected(m)
		must(strings.Contains(str(m, "stderr"), "duplicate module"), m)
	}
	for _, x := range [][3]string{{"lexical", "module main;\xff", "E0001"}, {"syntax", "module main", "expected ;"}} {
		put(p, x[1])
		m := run(x[0], manifest, rel, nil)
		m["input"] = unchanged(p, x[1])
		rejected(m)
		must(strings.Contains(str(m, "stderr"), x[2]), m)
	}
	return c
}
