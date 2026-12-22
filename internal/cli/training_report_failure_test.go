package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
)

func TestTrainingReportInterruptedPublication(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := root.Mkdir("result", 0700); err != nil {
		t.Fatal(err)
	}
	const partial = `{"schema":"fairyc.training/v2",`
	failure := errors.New("interrupted report")
	broken := func() io.Reader {
		return io.MultiReader(strings.NewReader(partial), iotest.ErrReader(failure))
	}
	publish := func(ctx context.Context, data io.Reader) error {
		return publishTrainingReport(ctx, root, "result", data)
	}
	if err := publish(t.Context(), broken()); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	files, err := os.ReadDir(filepath.Join(dir, "result"))
	if err != nil || len(files) != 0 {
		t.Fatalf("failed write left %v: %v", files, err)
	}
	const complete = partial + `"profileSHA256":"` + "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef" + `"}`
	if err := publish(t.Context(), strings.NewReader(complete)); err != nil {
		t.Fatal(err)
	}
	if err := publish(t.Context(), broken()); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := publish(ctx, strings.NewReader("{}")); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	report := func() int {
		out.Reset()
		stderr.Reset()
		return runProfile(t.Context(), []string{"report", "--output", "result"}, dir, &out, &stderr)
	}
	if code := report(); code != ExitSuccess || out.String() != complete {
		t.Fatalf("previous report: %d %q %s", code, out.String(), stderr.String())
	}
	if err := root.WriteFile(filepath.Join("result", "report.json"), []byte(partial), 0600); err != nil {
		t.Fatal(err)
	}
	if code := report(); code != ExitBuildFailure || out.Len() != 0 || !strings.Contains(stderr.String(), "report.json") {
		t.Fatalf("partial report: %d %q %s", code, out.String(), stderr.String())
	}
}
