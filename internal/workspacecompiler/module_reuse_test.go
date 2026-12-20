package workspacecompiler

import (
	"bytes"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/mircodec"
)

func TestInlineLeafEditEquivalence(t *testing.T) {
	for _, experiment := range []bool{false, true} {
		t.Run(fmt.Sprint(experiment), func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, filepath.Join(root, "fairy.toml"), testAnswerManifest)
			cfg := genericPersistentConfiguration(t, t.TempDir())
			cfg.Persistent.ReusePartial = true
			cfg.Persistent.Limits.MaxEntries = 512
			cfg.Persistent.DeferMixedPublication = true
			var imports, calls []string
			write := func(i, n int) {
				marker := ""
				if i%4 == 0 {
					marker = "@inline "
				}
				writeFile(t, filepath.Join(root, "src", fmt.Sprintf("m%d.fy", i)), fmt.Sprintf("module m%d; %spub fn i32 value(){return %d;}", i, marker, n))
			}
			for i := 0; i < 99; i++ {
				write(i, 1)
				imports = append(imports, fmt.Sprintf("import m%d as m%d;", i, i))
				calls = append(calls, fmt.Sprintf("m%d::value()", i))
			}
			writeFile(t, filepath.Join(root, "src/main.fy"), "module main; "+strings.Join(imports, " ")+" fn i32 main(){return "+strings.Join(calls, "+")+";}")
			check := func(want int32, fromPackages, reused int) {
				t.Helper()
				w := loadCacheWorkspace(t, root)
				s, err := NewSession(cfg)
				if err != nil {
					t.Fatal(err)
				}
				defer s.Close()
				s.reuseInlineLeaves = experiment
				result, err := s.Check(w)
				if err != nil {
					t.Fatal(err)
				}
				fresh, err := Check(w)
				if err != nil || !fresh.Verified || !result.Compiler.Verified || result.Cache.ReassemblyFallback || !reflect.DeepEqual(fresh.Semantic.Diagnostics, result.Compiler.Semantic.Diagnostics) {
					t.Fatal(err, result.Cache)
				}
				a, err := mircodec.Encode(fresh.MIR, 8<<20)
				if err != nil {
					t.Fatal(err)
				}
				b, err := mircodec.Encode(result.Compiler.MIR, 8<<20)
				if err != nil || !bytes.Equal(a, b) {
					t.Fatalf("MIR mismatch %v %+v", err, result.Cache)
				}
				assertWorkspaceResult(t, w, result.Compiler, want)
				assertWorkspaceResult(t, w, fresh, want)
				m := result.Cache.ModuleReuse
				if m == nil || m.Total != 100 || m.FromPackages != fromPackages || m.Reused != reused || m.Lowered != 100-fromPackages-reused || result.Cache.ModulesReused != reused {
					t.Fatalf("unexpected module evidence %+v", m)
				}
				sum := 0
				for _, n := range m.Reasons {
					sum += n
				}
				if sum != m.Lowered {
					t.Fatal(m)
				}
			}
			check(99, 0, 0)
			check(99, 100, 0)
			write(1, 2)
			reused := 74
			if experiment {
				reused = 99
			}
			check(100, 0, reused)
			// Changing the inline provider invalidates its consumer as well.
			write(0, 3)
			// The first m1 edit was deferred, so m1 still misses. With the
			// experiment active the provider itself is also a new miss.
			if experiment {
				check(102, 0, 97)
			} else {
				check(102, 0, 73)
			}
			write(1, 1)
			if experiment {
				check(101, 0, 98)
			} else {
				check(101, 0, 74)
			}
		})
	}
}
