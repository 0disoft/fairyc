package llvmbackend

import (
	"fmt"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/target"
)

// WithTimerEvent keeps the private slice representation on the LLVM side.
// The board supplies exactly 67 words of exclusive, interrupt-owned storage.
func (m Module) WithTimerEvent(name string) (Module, error) {
	if m.Target == target.RISCV64NoneELF {
		for _, u := range m.Units {
			if u.Name == name {
				const body = `
define signext i32 @fy_timer_event(ptr %base, i64 %tick) {
  %q = insertvalue { ptr, i64 } { ptr null, i64 67 }, ptr %base, 0
  %rc = call signext i32 @HANDLER({ ptr, i64 } %q, i64 %tick)
  ret i32 %rc
}
`
				m.Units = append(slices.Clone(m.Units), Unit{Symbol: "fy_timer_event", Body: strings.Replace(body, "HANDLER", u.Symbol, 1)})
				return m, nil
			}
		}
	}
	return Module{}, fmt.Errorf("missing RV64 timer handler %q", name)
}
