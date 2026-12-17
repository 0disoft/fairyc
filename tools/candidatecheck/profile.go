package main

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
)

func init() { actions["profile-c-packet"] = profilePacket }
func profilePacket(o options) {
	b := read(o.packet)
	must(len(b) <= 64<<20 && sum(b) == o.digest, "packet identity")
	selected := map[string]string{}
	for _, s := range o.functions {
		label, sym, ok := strings.Cut(s, "=")
		must(ok && regexp.MustCompile(`^[a-z0-9_-]+$`).MatchString(label) && regexp.MustCompile(`^fy_fn_[A-Za-z0-9_]+$`).MatchString(sym) && selected[sym] == "", "invalid function ", s)
		selected[sym] = label
	}
	must(len(selected) > 0 && (o.within == "" || selected[o.within] != ""), "expected function selection")
	parts := decodeParts(b)
	h := string(parts.header)
	must(strings.Contains(h, "fairyc_private_windows_ticks_v1(void)"), "missing runtime timer")
	const depth = "fy_native_profile_depth_v1"
	const prefix = "/* fairyc.candidate-project-unit-c/v1 */\n#include \"fy_project.h\"\n"
	var within any
	if o.within != "" {
		within = o.within
		must(!bytes.Contains(b, []byte(depth)) && strings.HasSuffix(h, "#endif\n"), "scope conflict")
		h = strings.TrimSuffix(h, "#endif\n") + "extern uintptr_t " + depth + ";\n#endif\n"
	}
	pattern := regexp.MustCompile(`(?m)^extern ([^\n]+?) (fy_fn_[A-Za-z0-9_]+)\(([^\n]*)\)\{`)
	found := M{}
	wrap := func(s string) string {
		m := pattern.FindStringSubmatch(s)
		out, sym, params := m[1], m[2], m[3]
		label := selected[sym]
		if label == "" {
			return s
		}
		must(found[sym] == nil, "duplicate symbol")
		var args []string
		if params != "void" {
			for _, p := range strings.Split(params, ",") {
				arg := p[strings.LastIndex(p, " ")+1:]
				must(regexp.MustCompile(`^fy_l_[0-9]+$`).MatchString(arg), "parameter")
				args = append(args, arg)
			}
		}
		impl := "fy_profile_impl_" + strings.TrimPrefix(sym, "fy_fn_")
		decl := out + " " + impl + "(" + params + ")"
		start, finish := "", "return;"
		if out != "void" {
			start = out + " result="
			finish = "return result;"
		}
		enter, leave, condition, end := "", "", "", ""
		if o.within != "" {
			condition = "if(" + depth + "){"
			end = "}"
			if o.within == sym {
				enter = depth + "++;"
				leave = depth + "--;"
			}
		}
		found[sym] = M{"label": label, "signature": s}
		return "static " + decl + ";\n" + s + enter + "uintptr_t started=fairyc_private_windows_ticks_v1();" + start + impl + "(" + strings.Join(args, ",") + ");" + condition + "fprintf(stderr,\"FY_NATIVE_PROFILE " + label + " %llu\\n\",(unsigned long long)(fairyc_private_windows_ticks_v1()-started));" + end + leave + finish + "}\nstatic " + decl + "{"
	}
	var buf bytes.Buffer
	buf.WriteString("FYCPARTS1\n")
	put := func(s string) {
		must(len(s) <= 2097152, "oversize block")
		fmt.Fprintln(&buf, len(s))
		buf.WriteString(s)
	}
	put(h)
	put(string(parts.pool))
	fmt.Fprintln(&buf, len(parts.units))
	for i, u := range parts.units {
		original := string(u)
		must(strings.HasPrefix(original, prefix), "unit marker")
		patched := pattern.ReplaceAllStringFunc(original, wrap)
		if original != patched {
			patched = prefix + "#include <stdio.h>\n" + patched[len(prefix):]
		}
		if i == 0 && o.within != "" {
			patched = prefix + "uintptr_t " + depth + "=0;\n" + patched[len(prefix):]
		}
		put(patched)
	}
	must(len(found) == len(selected) && buf.Len() <= 64<<20, "missing function or packet too large")
	fresh(o.out)
	write(o.file("profile-packet.bin"), buf.Bytes())
	r := M{"schema": "fairyc.candidate-c-packet-profile/v1", "diagnosticOnly": true, "sourcePacket": abs(o.packet), "sourcePacketSHA256": o.digest, "packetSHA256": sum(buf.Bytes()), "functions": found, "timer": "GetTickCount64 through existing private runtime; inclusive milliseconds", "within": within, "singleThreadedScope": o.within != "", "toolSHA256": sha("tools/candidatecheck/profile.go")}
	save(o.file("receipt.json"), r)
	fmt.Print(string(encode(r)))
}
