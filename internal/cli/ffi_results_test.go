package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const acquisitionModule = `@ffi_release(close_db)
@ffi_out_owned(outp)
extern C open_db(mode: i32, outp: **void) -> i32
@ffi_consume_success(db)
extern C close_db(db: *void) -> i32
@ffi_out_owned_success(outp)
@ffi_release(finish)
extern C prepare_stmt(outp: **void, db: borrow *void) -> i32
@ffi_consume(stmt)
extern C finish(stmt: *void) -> i32
main() -> i32 { return 0 }
`

func TestV31ResultReview(t *testing.T) {
	root := boundaryProject(t, "v3")
	putBoundary(t, root, acquisitionModule)
	headerCmd := []string{"ffi-wrap", "main", "--results"}
	code, header, diag := runForTest(headerCmd, root)
	if code != 0 || !strings.Contains(header, "fairyc_release_open_db") || !strings.Contains(header, "fairyc_owner_prepare_stmt") {
		t.Fatal(header, diag)
	}
	code, review, diag := runForTest([]string{"ownership-diff", "--contracts", "."}, root)
	if code != 0 {
		t.Fatal(diag)
	}
	dir := t.TempDir()
	save := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	save("review.json", review)
	saved := append(headerCmd, "--review", "review.json")
	if c, h, msg := runForTest(saved, dir); c != 0 || h != header {
		t.Fatal(c, h, msg)
	}
	check := append(saved, "--check", "handles.h")
	save("handles.h", header)
	if c, _, msg := runForTest(check, dir); c != 0 {
		t.Fatal(msg)
	}
	save("handles.h", header+" ")
	if c, _, _ := runForTest(check, dir); c != ExitFormattingDifference {
		t.Fatal(c)
	}
	for _, pair := range [][2]string{
		{"fyif7-sha256-", "fyif6-sha256-"},
		{`"slot":0,`, ``},
		{`"slot":0,`, `"slot":1,"slot":0,`},
		{`"release":"close_db"`, `"release":"unknown"`},
		{`"source":"declaration"`, `"source":"sdk-assumption"`},
		{`"link":"open_db"`, `"link":"bad();"`},
		{`"obligation":"unchanged"`, `"obligation":"empty"`},
		{`"condition":"status-nonzero"`, `"condition":"always"`},
		{`"link":"finish"`, `"link":"fairyc_owner_open_db"`},
	} {
		bad := strings.Replace(review, pair[0], pair[1], 1)
		if bad == review || !json.Valid([]byte(bad)) {
			t.Fatal(pair)
		}
		save("review.json", bad)
		if c, h, _ := runForTest(saved, dir); c != ExitPackageFailure || h != "" {
			t.Fatal(pair, c, h)
		}
	}
	putBoundary(t, root, strings.Replace(acquisitionModule, "@ffi_release(close_db)", "", 1))
	if c, h, _ := runForTest(headerCmd, root); c == 0 || h != "" {
		t.Fatal("missing release accepted")
	}
	legacy := boundaryProject(t, "v2")
	if c, h, _ := runForTest(headerCmd, legacy); c == 0 || h != "" {
		t.Fatal("legacy evidence accepted")
	}
}
