package candidatesdk

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/target"
)

func TestContractVersions(t *testing.T) {
	current, err := Contracts(sdkstdlib.Version)
	if err != nil || len(current) != 75 {
		t.Fatalf("current: %d %v", len(current), err)
	}
	historical, err := Contracts("0.0.0-stage0.90")
	if err != nil || len(historical) != 72 {
		t.Fatalf("retained: %d %v", len(historical), err)
	}
	for i, c := range current {
		if c.Rule != i+1 || len(c.Targets) == 0 || !slices.IsSorted(c.Targets) {
			t.Fatalf("contract %d: %+v", i, c)
		}
		if i < len(historical) && historical[i].Symbol != c.Symbol {
			t.Fatalf("rule %d renumbered", c.Rule)
		}
	}
	scan := current[74]
	if scan.Symbol != "fy_std_text_scan_utf8_v0" || scan.Module != "std::text" || scan.Result != "u32" || !slices.Equal(scan.Parameters, []string{"ptr u8", "usize", "ptr mut usize"}) {
		t.Fatal(scan)
	}
	if !slices.Equal(current[2].Targets, []target.ID{target.RISCV64LinuxGNU, target.X8664LinuxGNU, target.X8664WindowsMSVC}) {
		t.Fatal(current[2])
	}
}

func TestGeneratedRules(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "examples", "lexer_candidate", "src", "sdk_file_rules.fy"))
	if err != nil {
		t.Fatal(err)
	}
	gen, err := GenerateRules(src)
	if err != nil || !bytes.Equal(src, gen) {
		t.Fatalf("refresh SDK contracts with --write: %v", err)
	}
	for _, invalid := range [][]byte{nil, bytes.Repeat(src, 2), bytes.Replace(src, []byte(endRules), nil, 1)} {
		if _, err := GenerateRules(invalid); err == nil {
			t.Fatal("accepted ambiguous or missing markers")
		}
	}
}
