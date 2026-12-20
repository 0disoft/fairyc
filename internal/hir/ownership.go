package hir

import "strings"

// OwnershipMode is one parameter or return slot in a C ownership contract.
type OwnershipMode string

const (
	Borrow          OwnershipMode = "borrow"
	Retain          OwnershipMode = "retain"
	Consume         OwnershipMode = "consume"
	ConsumeSuccess  OwnershipMode = "consume_success"
	OutOwned        OwnershipMode = "out_owned"
	OutOwnedSuccess OwnershipMode = "out_owned_success"
	Owned           OwnershipMode = "owned"
)

func (m OwnershipMode) Consumes() bool  { return m == Consume || m == ConsumeSuccess }
func (m OwnershipMode) Acquires() bool  { return m == OutOwned || m == OutOwnedSuccess || m == Owned }
func (m OwnershipMode) OnSuccess() bool { return m == ConsumeSuccess || m == OutOwnedSuccess }

// OwnershipContract stores the result last, preserving the v6 wire order.
// A nil slot list represents scalar-only declarations or the explicit escape.
type OwnershipContract struct {
	Release   string
	Slots     []OwnershipMode
	Unchecked bool
}

func (c OwnershipContract) Acquires() bool {
	for _, m := range c.Slots {
		if m.Acquires() {
			return true
		}
	}
	return false
}

func (c OwnershipContract) Encode() string {
	if c.Unchecked {
		return "unchecked"
	}
	var b strings.Builder
	if c.Release != "" {
		b.WriteString("v7:" + c.Release + ":")
	}
	for i, m := range c.Slots {
		if i != 0 {
			b.WriteByte(',')
		}
		b.WriteString(string(m))
	}
	return b.String()
}

func DecodeOwnership(encoded string, params []Type, result Type) (OwnershipContract, bool) {
	c := OwnershipContract{Unchecked: encoded == "unchecked"}
	if rest, ok := strings.CutPrefix(encoded, "v7:"); ok {
		c.Release, encoded, ok = strings.Cut(rest, ":")
		if !ok || c.Release == "" || strings.ContainsAny(c.Release, ",\r\n\x00") {
			return OwnershipContract{}, false
		}
	}
	if !c.Unchecked && encoded != "" {
		if strings.Count(encoded, ",") != len(params) {
			return OwnershipContract{}, false
		}
		for s := range strings.SplitSeq(encoded, ",") {
			c.Slots = append(c.Slots, OwnershipMode(s))
		}
	}
	return c, c.Valid(params, result)
}

func ValidOwnership(encoded string, params []Type, result Type) bool {
	_, ok := DecodeOwnership(encoded, params, result)
	return ok
}

func (c OwnershipContract) Valid(params []Type, result Type) bool {
	if c.Release != "" && !c.Acquires() {
		return false
	}
	if len(c.Slots) > 0 && (c.Unchecked || len(c.Slots) != len(params)+1) {
		return false
	}
	hasPointer := false
	for i := 0; i <= len(params); i++ {
		t := result
		if i < len(params) {
			t = params[i]
		}
		elem, mutable, ptr := RawPointerElement(t)
		hasPointer = hasPointer || ptr
		if len(c.Slots) == 0 {
			continue
		}
		mode := c.Slots[i]
		if !ptr {
			if mode != "" {
				return false
			}
			continue
		}
		if i == len(params) {
			if mode != Owned && mode != Borrow {
				return false
			}
			continue
		}
		if mode.OnSuccess() && result != TypeI32 {
			return false
		}
		switch mode {
		case Borrow, Retain, Consume, ConsumeSuccess:
		case OutOwned, OutOwnedSuccess:
			if _, _, inner := RawPointerElement(elem); !inner || !mutable {
				return false
			}
		default:
			return false
		}
	}
	return hasPointer == (c.Unchecked || len(c.Slots) > 0)
}
