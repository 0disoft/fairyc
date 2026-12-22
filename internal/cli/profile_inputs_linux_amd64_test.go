package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
)

func TestTrainingClangDependencyFailure(t *testing.T) {
	root := t.TempDir()
	writeTestSource(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["bridge.c"]}`)
	writeTestSource(t, root, "plan.json", `{"program":"app","runs":[[]]}`)
	writeTestSource(t, root, "bridge.c", "#include \"missing_training_input.h\"\n")
	var out, stderr bytes.Buffer
	code := runProfile(t.Context(), []string{"inputs", "plan.json"}, root, &out, &stderr)
	if code != ExitBuildFailure || out.Len() != 0 || !strings.Contains(stderr.String(), "bridge.c") ||
		!strings.Contains(stderr.String(), "missing_training_input.h") {
		t.Fatalf("dependency failure: %d %q %s", code, out.String(), stderr.String())
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := trainingInputs(ctx, root, root+"/bridge.c", root+"/plan.json")
	if !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "bridge.c") {
		t.Fatalf("canceled dependency scan: %v", err)
	}
}
