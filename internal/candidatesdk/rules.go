package candidatesdk

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/target"
)

const beginRules = "// BEGIN generated SDK contracts\n"
const endRules = "// END generated SDK contracts\n"

// The first six tags are reserved by the candidate's type_state. Nominal
// records are resolved against authenticated declarations, never as scalars.
var scalarTags = map[string]string{
	"i32": "1", "u32": "4", "usize": "5",
	"ptr u8": "pointers::make(3,false)", "ptr mut u8": "pointers::make(3,true)",
	"ptr void": "pointers::make(7,false)", "ptr mut void": "pointers::make(7,true)",
	"ptr mut usize": "pointers::make(5,true)",
}
var fileRecords = []string{"raw_file_result", "raw_file_position_result", "raw_file_size_result", "raw_file_kind_result", "raw_file_attribute_result", "raw_file_buffer_result", "raw_file_id", "raw_open_options", "raw_directory_entry_result"}
var modules = []string{"alloc", "bytes", "fs", "io", "num", "process", "text", "vec"}

// GenerateRules replaces only the delimited declarations. Keep record layout,
// nominal resolution and authentication independent of the generated table.
func GenerateRules(source []byte) ([]byte, error) {
	before, rest, ok := bytes.Cut(source, []byte(beginRules))
	_, after, end := bytes.Cut(rest, []byte(endRules))
	if !ok || !end || bytes.Count(source, []byte(beginRules)) != 1 || bytes.Count(source, []byte(endRules)) != 1 {
		return nil, fmt.Errorf("expected one SDK contract block")
	}
	entries, err := Contracts(sdkstdlib.Version)
	if err != nil {
		return nil, err
	}
	if len(entries) != len(ruleSymbols) {
		return nil, fmt.Errorf("current SDK rule inventory incomplete")
	}
	old, err := Contracts("0.0.0-stage0.90")
	if err != nil {
		return nil, err
	}
	for _, prev := range old {
		c := entries[prev.Rule-1]
		if c.Module != prev.Module || c.Function != prev.Function || c.Result != prev.Result || !slices.Equal(c.Parameters, prev.Parameters) || !slices.Equal(c.Effects, prev.Effects) {
			return nil, fmt.Errorf("retained SDK signature changed for %s", c.Symbol)
		}
	}
	var out bytes.Buffer
	out.Write(before)
	out.WriteString(beginRules)
	out.WriteString("// Regenerate with fairyc-candidate-sdk-embed --write. Rule IDs start at one.\n")
	var names, results strings.Builder
	var owners, arity, records, effects []byte
	var params, returns, views, nominals, mutable strings.Builder
	out.WriteString("pub fn usize rule(ref u8[] symbol){\n")
	for _, c := range entries {
		owner := slices.Index(modules, strings.TrimPrefix(c.Module, "std::")) + 1
		if owner == 0 || !slices.Contains(c.Targets, target.X8664LinuxGNU) || !slices.Contains(c.Targets, target.X8664WindowsMSVC) {
			return nil, fmt.Errorf("unexpected candidate module or target for %s", c.Symbol)
		}
		var bits byte
		for _, effect := range c.Effects {
			switch effect {
			case "console":
				bits |= 1
			case "filesystem":
				bits |= 2
			default:
				return nil, fmt.Errorf("unknown effect %q on %s", effect, c.Symbol)
			}
		}
		effects = append(effects, bits)
		owners = append(owners, byte(owner))
		arity = append(arity, byte(len(c.Parameters)))
		fmt.Fprintf(&out, "    if(bytes::equal(symbol,b%q)){return %d;}\n", c.Symbol, c.Rule)
		names.WriteString(c.Function + "\\0")
		results.WriteString(c.Result + "\\0")
		record := byte(0)
		if index := slices.Index(fileRecords, c.Result); index >= 0 {
			record = byte(index + 6)
		} else if tag, ok := scalarTags[c.Result]; ok {
			fmt.Fprintf(&returns, "    if(code==%d){return %s;}\n", c.Rule, tag)
		} else if !slices.Contains([]string{"raw_console_read_result", "raw_console_write_result", "raw_process_args_result", "raw_text_result"}, c.Result) {
			return nil, fmt.Errorf("unknown SDK result %q", c.Result)
		}
		records = append(records, record)
		if len(c.Parameters) == 0 {
			continue
		}
		fmt.Fprintf(&params, "    if(code==%d){", c.Rule)
		for i, p := range c.Parameters {
			tag, ok := scalarTags[p]
			if !ok {
				tag = "0"
				switch p {
				case "ptr raw_text_view":
					fmt.Fprintf(&views, "    if(code==%d && index==%d){return true;}\n", c.Rule, i)
				case "ptr raw_open_options", "ptr mut raw_file_id":
					id := 6 + slices.Index(fileRecords, p[strings.LastIndexByte(p, ' ')+1:])
					fmt.Fprintf(&nominals, "    if(code==%d && index==%d){return %d;}\n", c.Rule, i, id)
					if strings.HasPrefix(p, "ptr mut ") {
						fmt.Fprintf(&mutable, "    if(code==%d && index==%d){return true;}\n", c.Rule, i)
					}
				default:
					return nil, fmt.Errorf("unknown SDK parameter %q", p)
				}
			}
			fmt.Fprintf(&params, "if(index==%d){return %s;}", i, tag)
		}
		params.WriteString("return 0;}\n")
	}
	out.WriteString("    return 0;\n}\n")
	for _, table := range []struct {
		name string
		data []byte
	}{{"module_id", owners}, {"parameter_count", arity}, {"result_record", records}} {
		fmt.Fprintf(&out, "pub fn usize %s(usize code){let data=%s;return if(code>0 && code<=data.len){data[code-1] as usize}else{0};}\n", table.name, quoted(table.data))
	}
	fmt.Fprintf(&out, "pub fn u32 effects(usize code){let data=%s;return if(code>0 && code<=data.len){data[code-1] as u32}else{0};}\n", quoted(effects))
	out.WriteString("pub fn bool valid(usize code){return module_id(code)==3;}\n")
	fmt.Fprintf(&out, "pub fn ref u8[] function_name(usize code){return item(b\"%s\",if(code>0){code-1}else{%d});}\n", names.String(), len(entries))
	fmt.Fprintf(&out, "pub fn ref u8[] result_name(usize code){return item(b\"%s\",if(code>0){code-1}else{%d});}\n", results.String(), len(entries))
	fmt.Fprintf(&out, "pub fn ref u8[] record_name(usize code){return item(b\"%s\\0\",if(code>=6 && code<=14){code-6}else{9});}\n", strings.Join(fileRecords, "\\0"))
	for _, f := range []struct {
		signature string
		body      *strings.Builder
		fallback  string
	}{
		{"u32 scalar_result(usize code)", &returns, "0"}, {"u32 parameter(usize code,usize index)", &params, "0"},
		{"usize parameter_record(usize code,usize index)", &nominals, "0"}, {"bool parameter_mutable(usize code,usize index)", &mutable, "false"}, {"bool view_parameter(usize code,usize index)", &views, "false"},
	} {
		fmt.Fprintf(&out, "pub fn %s{\n%s    return %s;\n}\n", f.signature, f.body.String(), f.fallback)
	}
	out.WriteString(endRules)
	out.Write(after)
	return out.Bytes(), nil
}
