package cdriver

import (
	_ "embed"
	"slices"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
)

//go:embed rv64virt/uart.S
var virtUART []byte

//go:embed rv64virt/timer.S
var virtTimer []byte

type boardCall struct {
	args   []hir.Type
	result hir.Type
	timer  bool
}

var virtCalls = map[string]boardCall{
	"board_hart":       {result: hir.TypeUSize},
	"board_dtb":        {result: hir.TypeUSize},
	"board_map":        {args: []hir.Type{hir.TypeUSize, hir.TypeUSize, hir.TypeUSize}, result: hir.TypeUSize},
	"board_read":       {args: []hir.Type{hir.TypeUSize}, result: hir.TypeI32},
	"board_write":      {args: []hir.Type{hir.TypeUSize, hir.TypeI32}, result: hir.TypeI32},
	"board_timer_wait": {result: hir.TypeI32, timer: true},
	"board_timer_stop": {result: hir.TypeI32, timer: true},
	"board_pop":        {result: hir.TypeI32, timer: true},
	"board_dropped":    {result: hir.TypeI32, timer: true},
}

func VirtImport(f mir.ForeignFunction, timer bool) bool {
	c, ok := virtCalls[f.LinkName]
	return ok && (!c.timer || timer) && f.ABI == "C" && f.ResultType == c.result && slices.Equal(f.ParameterTypes, c.args)
}
