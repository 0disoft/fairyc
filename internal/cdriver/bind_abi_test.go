package cdriver

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestBindFactoryDataModels(t *testing.T) {
	for _, tc := range []struct{ id, long, wide string }{
		{"x86_64-windows-msvc", "i32", "long long"}, {"x86_64-linux-gnu", "i64", "long"}, {"riscv64-linux-gnu", "i64", "long"}, {"aarch64-linux-gnu", "i64", "long"},
	} {
		a, err := headerABI(tc.id, cDecl{})
		if err != nil || a.types["long"] != tc.long || a.pointer != 8 || a.size != 8 {
			t.Fatal(tc, err)
		}
		args, err := a.factoryParameters("fairyc.handles/v3", []json.RawMessage{json.RawMessage(`{"name":"offset","type":"i64"}`), json.RawMessage(`{"name":"data","type":"bytes","ownership":"borrow"}`)})
		if err != nil || !slices.Equal(args.types, []string{tc.wide, "const unsigned char *", "unsigned " + tc.wide}) {
			t.Fatal(tc, args, err)
		}
	}
}
