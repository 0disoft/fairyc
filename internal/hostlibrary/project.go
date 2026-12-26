// Package hostlibrary builds explicitly selected native host libraries from a
// verified Fairy program and a declared list of trusted workspace C inputs.
package hostlibrary

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/admission"
	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/nativeinput"
	"github.com/0disoft/fairyc/internal/target"
	"github.com/0disoft/fairyc/internal/workspacecompiler"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

const manifest = "fairy.host.json"

type Project struct {
	msvc                               cdriver.NativeLock
	StrictABI                          bool
	profile                            string
	imports, exports, sources, headers []string
	files                              map[string][]byte
	symbols                            []string
}

var identifier = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

func Load(ctx context.Context, root string) (*Project, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	options := (nativeinput.LoadOptions{Context: ctx}).WithDefaults()
	data, err := nativeinput.Read(dir, manifest, nativeinput.MaxManifestBytes, options)
	if err != nil {
		return nil, err
	}
	p := &Project{files: map[string][]byte{manifest: data}}
	var schema string
	if err := nativeinput.DecodeConfig(data, manifest, "host", map[string]any{
		"schema": &schema, "profile": &p.profile, "imports": &p.imports, "exports": &p.exports, "sources": &p.sources, "headers": &p.headers,
	}); err != nil {
		return nil, err
	}
	if schema != "fairyc.host-library/v1" || (p.profile != "cabi" && p.profile != "brownie-abi5") || len(p.sources) == 0 || len(p.sources) > 16 || len(p.headers) > 128 || len(p.imports) == 0 || len(p.imports) > 128 || len(p.exports) > 128 {
		return nil, fmt.Errorf("invalid %s schema, profile or input count", manifest)
	}
	seen := map[string]bool{}
	for _, name := range p.imports {
		if !identifier.MatchString(name) || seen[name] {
			return nil, fmt.Errorf("invalid or duplicate host import %q", name)
		}
		seen[name] = true
	}
	size := 0
	for i, name := range slices.Concat(p.sources, p.headers) {
		ext := filepath.Ext(name)
		if !nativeinput.ValidPath(name, ext) || strings.Contains(name, "/") || p.files[name] != nil || name == "engine.c" || (i < len(p.sources) && ext != ".c") || (i >= len(p.sources) && ext != ".h" && ext != ".inc") {
			return nil, fmt.Errorf("invalid or duplicate host input %q", name)
		}
		b, err := nativeinput.Read(dir, "host/"+name, nativeinput.MaxInputBytes, options)
		if err != nil {
			return nil, err
		}
		size += len(b)
		if size > 32<<20 {
			return nil, fmt.Errorf("host inputs exceed 32 MiB")
		}
		p.files[name] = b
	}
	return p, nil
}

func (p *Project) Emit(w workspaceloader.Workspace) error {
	prepared, err := workspacecompiler.Prepare(w)
	if err != nil {
		return err
	}
	result, err := prepared.Check()
	if err != nil {
		return err
	}
	if !result.Verified {
		return fmt.Errorf("host library verification failed; run fairyc check")
	}
	id, err := w.RootPackageID()
	if err != nil {
		return err
	}
	if p.profile == "brownie-abi5" {
		if hostTarget() == windowsTarget {
			return fmt.Errorf("brownie-abi5 requires Linux AMD64")
		}
		if p.StrictABI {
			return fmt.Errorf("--strict-abi requires cabi")
		}
		if len(p.exports) != 0 || p.files["fc5.h"] == nil || p.files["bridge.inc"] == nil {
			return fmt.Errorf("brownie-abi5 requires fc5.h, bridge.inc and fixed exports")
		}
		engine, err := cbackend.EmitNativeBrownieEngine(result.MIR, hir.QualifiedModulePath(id, ""), result.VerificationCapabilities.Storage == admission.StorageTransfers)
		if err != nil {
			return err
		}
		names := make([]string, len(engine.Imports))
		for i, f := range engine.Imports {
			names[i] = f.Symbol
		}
		slices.Sort(names)
		if !slices.Equal(names, p.imports) {
			return fmt.Errorf("expected sorted engine imports %v", names)
		}
		p.files["engine.c"] = []byte(engine.Source + "\n" + string(p.files["bridge.inc"]) + "\n" + cbackend.ABI5CellRuntimeSource())
		p.symbols = []string{"bc_get_api_v5", "bc5_analyze", "bc5_execute_mode", "bc5_query_extension", "bc5_engine_version", "bc5_engine_features", "bc5_engine_prepare", "bc5_engine_execute", "bc5_engine_release", "bc5_engine_tick"}
		return nil
	}
	exports, err := p.exportRoots(id)
	if err != nil {
		return err
	}
	lib, err := cbackend.EmitHostLibrary(result.MIR, exports, p.imports, cbackend.Profile{Target: target.ID(hostTarget()), Dialect: cbackend.DialectC11})
	if err != nil {
		return err
	}
	if p.StrictABI {
		if p.files[importHeader] != nil {
			return fmt.Errorf("reserved strict ABI header %s", importHeader)
		}
		p.files[importHeader] = []byte(lib.HostDeclarations)
	}
	if p.files[lib.HeaderName()] != nil {
		return fmt.Errorf("reserved generated header %s", lib.HeaderName())
	}
	p.files["engine.c"] = []byte(lib.Source)
	p.files[lib.HeaderName()] = []byte(lib.Header)
	p.symbols = lib.ExportedSymbols
	return nil
}
func (p *Project) exportRoots(id hir.PackageID) ([]cbackend.CABIExport, error) {
	var exports []cbackend.CABIExport
	for _, s := range p.exports {
		name, symbol, ok := strings.Cut(s, "=")
		if !ok || !strings.Contains(name, "::") || !identifier.MatchString(symbol) || symbol == "fairy_" || !strings.HasPrefix(symbol, "fairy_") {
			return nil, fmt.Errorf("expected module::function=fairy_symbol")
		}
		exports = append(exports, cbackend.CABIExport{Function: hir.QualifiedModulePath(id, name), Symbol: symbol})
	}
	return exports, nil
}

func (p *Project) Recheck(ctx context.Context, root string) error {
	if err := p.msvc.RecheckMSVC(ctx); err != nil {
		return err
	}
	current, err := Load(ctx, root)
	if err != nil {
		return err
	}
	for name, b := range current.files {
		if sha256.Sum256(p.files[name]) != sha256.Sum256(b) {
			return fmt.Errorf("host input changed during build: %s", name)
		}
	}
	return nil
}
