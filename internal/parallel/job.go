// Package parallel defines the shared scope protocol for structured jobs.
package parallel

import "slices"

const MaxJobs = 64

type ScopeID uint32
type JobKind uint8
type CaptureMode uint8

const (
	Call JobKind = iota + 1
	AtomicAdd
	AtomicSub
	AtomicExchange
	AtomicCompareExchange
)
const (
	View CaptureMode = iota + 1
	Edit
	Move
	Atomic
	Copy
)

// Position is assigned by the parser, relative to the enclosing function.
// The first registration opens the scope. The final one also joins it.
type Position struct {
	Scope ScopeID
	Begin bool
	Join  bool
}

// Job is immutable after type checking. It accompanies a call or atomic
// instruction without overloading the instruction's ordinary operator.
type Job struct {
	Position Position
	Kind     JobKind
	Capture  CaptureMode
	Args     []Argument `json:",omitempty"`
}

// Argument describes one captured value. Ranges are half-open and relative
// to the original owner, never to a temporary array copy.
type Argument struct {
	Mode       CaptureMode
	Range      bool
	Start, End uint64
	// Split indexes an immutable usize parameter (one-based).
	Split  int
	Right  bool
	Slice  bool
	Fields []string `json:",omitempty"`
}

func (a Argument) Conflicts(b Argument) bool {
	if a.Mode == Atomic && b.Mode == Atomic {
		return false
	}
	if (a.Mode == View || a.Mode == Copy) && (b.Mode == View || b.Mode == Copy) {
		return false
	}
	// Two distinct scalar-array leaves of an ordinary record cannot alias.
	if len(a.Fields) > 0 && len(b.Fields) > 0 && !slices.Equal(a.Fields, b.Fields) {
		return false
	}
	if a.Split != 0 || b.Split != 0 {
		return a.Split != b.Split || a.Right == b.Right
	}
	return !a.Range || !b.Range || a.Start < b.End && b.Start < a.End
}

func AtomicKind(name string) JobKind {
	switch name {
	case "atomic_local::fetch_add":
		return AtomicAdd
	case "atomic_local::fetch_sub":
		return AtomicSub
	case "atomic_local::exchange":
		return AtomicExchange
	case "atomic_local::compare_exchange":
		return AtomicCompareExchange
	}
	return 0
}
