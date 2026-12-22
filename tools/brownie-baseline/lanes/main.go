// Command lanes emits a test-only bridge in the same unit as the Fairy example.
// Resolve the function through emitter metadata, never by scanning generated C.
package main

import (
	"fmt"
	"os"
	"slices"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func main() {
	if err := emit(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func emit() error {
	w, err := workspaceloader.Load("examples/bulk_lanes")
	if err != nil {
		return err
	}
	in, err := workspacecompiler.Prepare(w)
	if err != nil {
		return err
	}
	r, err := in.Check()
	if err != nil {
		return err
	}
	if !r.Verified {
		return fmt.Errorf("lanes verification: %v %v", r.Semantic.Diagnostics, r.Semantic.Unsupported)
	}
	id, err := w.RootPackageID()
	if err != nil {
		return err
	}
	prefix := hir.QualifiedModulePath(id, "main") + "::"
	u, err := cbackend.Emit(r.MIR, prefix+"main", cbackend.Stage0Profile())
	if err != nil {
		return err
	}
	lane := slices.Index(u.Functions, prefix+"lane")
	if lane < 0 {
		return fmt.Errorf("lane function not reachable")
	}
	_, err = fmt.Fprintf(os.Stdout, `#define main fairy_example_main
%s
#undef main
int64_t fairy_lane16(const uint8_t *p, uintptr_t pos, uintptr_t mode, uintptr_t arg) {
    return (int64_t)fy_fn_%d((fy_byte_slice){.data=p+pos,.length=16},mode,arg,(uint8_t)arg);
}
`, u.Source, lane)
	return err
}
