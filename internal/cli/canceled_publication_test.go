package cli

import (
	"context"
	"io"
	"strings"
	"testing"
)

func requireCanceledPublication(t *testing.T, root string, args []string) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var out, diag strings.Builder
	code := RunWithContext(ctx, args, root, strings.NewReader(""), &out, &diag)
	if code != ExitPackageFailure || out.Len() != 0 || !strings.Contains(diag.String(), context.Canceled.Error()) {
		t.Errorf("canceled %v: code %d, stdout %q, stderr %q", args, code, out.String(), diag.String())
	}
}

func TestAtlasEditCanceledPublication(t *testing.T) {
	root, args := editFixture(t)
	requireCanceledPublication(t, root, append(args, "--apply"))
	if string(readSourceFixture(t, root, "src/main.fy")) != editSource {
		t.Fatal("canceled edit changed source")
	}
}

// Candidate comparison tests invoke the edit handler without a caller deadline.
func runAtlasEdit(arguments []string, root string, stdout, stderr io.Writer) int {
	return runAtlasEditContext(context.Background(), arguments, root, stdout, stderr)
}
