// Package parallel defines the shared scope protocol for structured jobs.
package parallel

const MaxJobs = 64

type ScopeID uint32
type JobKind uint8
type CaptureMode uint8

const (
	Call JobKind = iota + 1
	AtomicAdd
)
const (
	View CaptureMode = iota + 1
	Edit
	Move
	Atomic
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
}
