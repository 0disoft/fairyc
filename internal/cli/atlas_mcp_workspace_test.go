package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/atlasmap"
	"github.com/0disoft/fairyc/internal/workspaceloader"
)

func TestAtlasMCPSessionReusesPreparationAndIndexWithoutBypassingQueryPolicy(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, workspaceSessionRootSource)
	lockTestWorkspace(t, root)
	member := atlasFunctionSymbolForPackage(t, root, "example.session.answer", "value")
	main := atlasFunctionSymbolForPackage(t, root, "example.session.app", "main")
	o := impactOptions{uid: "example.session.answer", symbol: member.Visible, packages: 8, calls: 128, depth: 8, symbols: 64, output: 100000}
	session := atlasImpactSession{root: root}
	first, code := session.document(o, io.Discard)
	if code != ExitSuccess || session.files == nil || session.prepared.index == nil {
		t.Fatalf("cold query = %d, %s", code, first)
	}
	prepared, index := session.prepared, session.prepared.index
	for range 3 {
		data, code := session.document(o, io.Discard)
		if code != ExitSuccess || !bytes.Equal(data, first) || session.prepared != prepared || session.prepared.index != index {
			t.Fatalf("warm query did not reuse its exact preparation: %d, %s", code, data)
		}
	}
	selected := o
	selected.uid, selected.symbol = "example.session.app", main.Full
	data, code := session.document(selected, io.Discard)
	if code != ExitSuccess || bytes.Equal(data, first) || session.prepared != prepared || session.prepared.index != index {
		t.Fatalf("selector was not evaluated independently: %d, %s", code, data)
	}
	selected = o
	selected.depth = 0
	data, code = session.document(selected, io.Discard)
	var impact atlasmap.ImpactResult
	if code != ExitSuccess || json.Unmarshal(data, &impact) != nil || len(impact.Nodes) != 1 {
		t.Fatalf("depth limit bypassed: %d, %s", code, data)
	}
	for _, policy := range []string{"packages", "calls", "output", "package", "symbol"} {
		t.Run(policy, func(t *testing.T) {
			limited := o
			switch policy {
			case "packages":
				limited.packages = 1
			case "calls":
				limited.calls = 0
			case "output":
				limited.output = 1
			case "package":
				limited.uid = "example.missing"
			case "symbol":
				limited.symbol = strings.Repeat("1", 64)
			}
			if data, code := session.document(limited, io.Discard); code != ExitInvalidInvocation || len(data) != 0 || session.prepared != prepared {
				t.Fatalf("warm policy %s bypassed: %d, %s", policy, code, data)
			}
		})
	}
}

func TestAtlasMCPSessionInvalidatesInputsAndRecovers(t *testing.T) {
	for _, change := range []string{"closed source", "added source", "removed source", "manifest", "lock", "missing lock"} {
		t.Run(change, func(t *testing.T) {
			root := writeWorkspaceSessionFixture(t, workspaceSessionRootSource)
			writeWorkspaceFile(t, root, "src/spare.fy", "module spare; fn i32 spare() { return 1; }\n")
			lockTestWorkspace(t, root)
			symbol := atlasFunctionSymbolForPackage(t, root, "example.session.answer", "value")
			o := impactOptions{uid: "example.session.answer", symbol: symbol.Visible, packages: 8, calls: 128, depth: 8, symbols: 64, output: 100000}
			session := atlasImpactSession{root: root}
			if _, code := session.document(o, io.Discard); code != ExitSuccess {
				t.Fatalf("cold query = %d", code)
			}
			original := session.prepared
			switch change {
			case "closed source":
				name := filepath.Join(root, "libs/answer/src/answer.fy")
				info, err := os.Stat(name)
				if err != nil {
					t.Fatal(err)
				}
				writeWorkspaceFile(t, root, "libs/answer/src/answer.fy", strings.Replace(workspaceSessionMemberSource, "42", "43", 1))
				if err := os.Chtimes(name, info.ModTime(), info.ModTime()); err != nil {
					t.Fatal(err)
				}
			case "added source":
				writeWorkspaceFile(t, root, "src/extra.fy", "module extra; fn i32 extra() { return 2; }\n")
			case "removed source":
				if err := os.Remove(filepath.Join(root, "src/spare.fy")); err != nil {
					t.Fatal(err)
				}
			case "manifest":
				writeWorkspaceFile(t, root, "fairy.toml", strings.Replace(workspaceSessionRootManifest, `version = "1.0.0"`, `version = "1.0.1"`, 1))
			case "lock":
				writeWorkspaceFile(t, root, "fairy.lock", "invalid lock\n")
			case "missing lock":
				if err := os.Remove(filepath.Join(root, "fairy.lock")); err != nil {
					t.Fatal(err)
				}
			}
			if data, code := session.document(o, io.Discard); code != ExitPackageFailure || len(data) != 0 || session.prepared != nil || session.files != nil {
				t.Fatalf("stale %s query = %d, %s, retained = %t", change, code, data, session.prepared != nil)
			}
			// Only explicit locking updates the lock; the MCP query
			// must neither repair it nor become permanently poisoned by failure.
			lockTestWorkspace(t, root)
			if data, code := session.document(o, io.Discard); code != ExitSuccess || session.prepared == original {
				t.Fatalf("recovery = %d, %s", code, data)
			}
			current := session.prepared
			if _, code := session.document(o, io.Discard); code != ExitSuccess || session.prepared != current {
				t.Fatal("replacement preparation not reused")
			}
		})
	}
}

func TestAtlasMCPSessionRejectsLockChangedBetweenPreparationAndSnapshot(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, workspaceSessionRootSource)
	lockTestWorkspace(t, root)
	symbol := atlasFunctionSymbolForPackage(t, root, "example.session.answer", "value")
	o := impactOptions{uid: "example.session.answer", symbol: symbol.Visible, packages: 8, calls: 128, depth: 8, symbols: 64, output: 100000}
	workspace, code := prepareAtlasWorkspaceSchema(root, true, io.Discard, atlasmap.LogicalSchemaV3)
	if code != ExitSuccess {
		t.Fatal(code)
	}
	// Initialize the snapshot after an intervening write, using the digest
	// from locked preparation rather than the bytes now on disk.
	writeWorkspaceFile(t, root, "fairy.lock", "invalid lock\n")
	session := atlasImpactSession{
		root:     root,
		prepared: &preparedAtlasImpact{workspace: workspace},
		files:    workspaceloader.NewLockedFileSnapshot(workspace.workspace, workspace.verifiedLock),
	}
	if data, code := session.document(o, io.Discard); code != ExitPackageFailure || len(data) != 0 {
		t.Fatalf("unvalidated lock reused = %d, %s", code, data)
	}
}

func TestAtlasMCPSeesChangesBetweenProtocolRequests(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, workspaceSessionRootSource)
	lockTestWorkspace(t, root)
	symbol := atlasFunctionSymbolForPackage(t, root, "example.session.answer", "value")
	call, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/call", "params": map[string]any{"name": "atlas_impact", "arguments": map[string]string{"packageUid": "example.session.answer", "symbol": symbol.Visible}}})
	call = append(call, '\n')
	reader := &workspaceSessionStagedReader{stages: []workspaceSessionReaderStage{
		{data: []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"cli-test","version":"1"}}}` + "\n" + `{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n")},
		{data: call},
		{data: call},
		{before: func() { writeWorkspaceFile(t, root, "src/main.fy", workspaceSessionRootSource+"\n") }, data: call},
		{before: func() {
			lockTestWorkspace(t, root)
		}, data: call},
	}}
	args := []string{"experimental", "atlas-mcp", "--allow-impact", "--max-packages", "8", "--max-calls", "128", "--max-depth", "8", "--max-symbols", "64", "--max-output-bytes", "100000", "--max-requests", "8"}
	var out, stderr bytes.Buffer
	if code := RunWithInput(args, root, reader, &out, &stderr); code != ExitSuccess || stderr.Len() != 0 || strings.Count(out.String(), `"isError":false`) != 3 || strings.Count(out.String(), `"isError":true`) != 1 || strings.Contains(out.String(), root) {
		t.Fatalf("MCP recovery = %d, %s, %s", code, &out, &stderr)
	}
}

func TestAtlasMCPSessionRefreshesEditedRoot(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, workspaceSessionRootSource)
	lockTestWorkspace(t, root)
	member := atlasFunctionSymbolForPackage(t, root, "example.session.answer", "value")
	o := impactOptions{uid: "example.session.answer", symbol: member.Visible, packages: 8, calls: 128, depth: 8, symbols: 64, output: 100000}
	session := atlasImpactSession{root: root}
	first, code := session.document(o, io.Discard)
	if code != ExitSuccess {
		t.Fatal(code)
	}
	writeWorkspaceFile(t, root, "src/main.fy", workspaceSessionRootPrivateEdit)
	lockTestWorkspace(t, root)
	got, code := session.document(o, io.Discard)
	cold := atlasImpactSession{root: root}
	want, coldCode := cold.document(o, io.Discard)
	if code != ExitSuccess || coldCode != ExitSuccess || !bytes.Equal(got, want) || bytes.Equal(first, got) {
		t.Fatalf("refresh %d/%d: %s vs %s", code, coldCode, got, want)
	}
	if n := session.prepared.reuse.ReusedPackages; n != 1 {
		t.Fatalf("reused %d packages", n)
	}
}

func BenchmarkAtlasMCPRootEdit(b *testing.B) {
	root := writeWorkspaceSessionFixture(b, workspaceSessionRootSource)
	var source strings.Builder
	source.WriteString(workspaceSessionMemberSource)
	for i := range 500 {
		fmt.Fprintf(&source, "fn i32 f%d(){return value();}\n", i)
	}
	writeWorkspaceFile(b, root, "libs/answer/src/answer.fy", source.String())
	lockTestWorkspace(b, root)
	ws, code := prepareAtlasWorkspaceSchema(root, true, io.Discard, atlasmap.LogicalSchemaV3)
	if code != ExitSuccess {
		b.Fatal(code)
	}
	o := impactOptions{uid: "example.session.answer", packages: 8, calls: 1024, depth: 1, symbols: 1024, output: 4 << 20}
	member, _ := selectAtlasPartition(ws.partitions, o.uid)
	for _, s := range member.Symbols() {
		if s.Declaration.Name == "f0" {
			o.symbol = s.Visible
		}
	}
	for _, reuse := range []bool{false, true} {
		b.Run(fmt.Sprintf("reuse=%t", reuse), func(b *testing.B) {
			session := atlasImpactSession{root: root}
			if _, code := session.document(o, io.Discard); code != ExitSuccess {
				b.Fatal(code)
			}
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				b.StopTimer()
				writeWorkspaceFile(b, root, "src/main.fy", fmt.Sprintf("%s// edit %d %t\n", workspaceSessionRootSource, i, reuse))
				lockTestWorkspace(b, root)
				if !reuse {
					session.prepared.reuse = nil
				}
				b.StartTimer()
				if _, code := session.document(o, io.Discard); code != ExitSuccess {
					b.Fatal(code)
				}
				if reuse && session.prepared.reuse.ReusedCalls != 500 {
					b.Fatalf("reused %d calls", session.prepared.reuse.ReusedCalls)
				}
			}
		})
	}
}
