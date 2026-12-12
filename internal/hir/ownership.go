package hir

import "strings"

// A contract has one slot per parameter followed by the result. Empty slots
// are non-pointers. The unchecked escape is always declaration-wide.
func ValidOwnership(contract string, params []Type, result Type) bool {
	slots := strings.Split(contract, ",")
	hasPointer := false
	for i := 0; i <= len(params); i++ {
		t := result
		if i < len(params) {
			t = params[i]
		}
		elem, mutable, ptr := RawPointerElement(t)
		hasPointer = hasPointer || ptr
		if contract == "unchecked" || contract == "" {
			continue
		}
		if len(slots) != len(params)+1 {
			return false
		}
		mode := slots[i]
		if !ptr {
			if mode != "" {
				return false
			}
			continue
		}
		if i == len(params) {
			if mode != "owned" && mode != "borrow" {
				return false
			}
			continue
		}
		switch mode {
		case "borrow", "retain", "consume":
		case "consume_success":
			if result != TypeI32 {
				return false
			}
		case "out_owned", "out_owned_success":
			if _, _, inner := RawPointerElement(elem); !inner || !mutable || mode == "out_owned_success" && result != TypeI32 {
				return false
			}
		default:
			return false
		}
	}
	return hasPointer == (contract != "")
}
