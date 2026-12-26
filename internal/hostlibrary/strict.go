package hostlibrary

import (
	"debug/elf"
	"fmt"
	"path/filepath"
)

const importHeader = "fairyc_imports.h"

// A successful dynamic resolution cannot prove a C definition was checked.
func checkDefinitions(dir string, objects, imports []string) error {
	defined := map[string]bool{}
	for _, obj := range objects {
		f, err := elf.Open(filepath.Join(dir, obj))
		if err != nil {
			return err
		}
		symbols, err := f.Symbols()
		f.Close()
		if err != nil && err != elf.ErrNoSymbols {
			return err
		}
		for _, s := range symbols {
			if s.Section != elf.SHN_UNDEF && elf.ST_BIND(s.Info) == elf.STB_GLOBAL && elf.ST_TYPE(s.Info) == elf.STT_FUNC {
				defined[s.Name] = true
			}
		}
	}
	for _, name := range imports {
		if !defined[name] {
			return fmt.Errorf("unverified host definition %q: --strict-abi requires a strong C function in a declared translation unit", name)
		}
	}
	return nil
}
