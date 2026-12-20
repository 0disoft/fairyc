package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/0disoft/fairyc/internal/interfacereview"
)

const maxCallerBytes = 32 << 20

func readCallerEvidence(path string) (interfacereview.CallerEvidence, error) {
	var s interfacereview.CallerEvidence
	data, err := readFFIHeader(filepath.Dir(path), filepath.Base(path), maxCallerBytes)
	if err != nil {
		return s, err
	}
	if len(data) > maxCallerBytes || json.Unmarshal(data, &s) != nil {
		return s, fmt.Errorf("expected a caller snapshot up to 32 MiB")
	}
	var compact bytes.Buffer
	encoded, err := json.Marshal(s)
	if err != nil || json.Compact(&compact, data) != nil || !bytes.Equal(compact.Bytes(), encoded) {
		// Missing fields, duplicate keys and unrecognized formats cannot prove compatibility.
		return interfacereview.CallerEvidence{}, nil
	}
	return s, nil
}

func runCallerReview(ctx context.Context, args []string, root string, out, stderr io.Writer) int {
	const usage = "ownership-diff --callers <workspace> | <baseline.json> <provider.json>"
	if len(args) != 1 && len(args) != 2 {
		return invocationError(stderr, usage)
	}
	for _, p := range args {
		if p == "" || strings.HasPrefix(p, "-") {
			return invocationError(stderr, usage)
		}
	}
	if len(args) == 1 {
		s, err := interfacereview.CaptureCallers(ctx, ownershipPath(root, args[0]))
		if err != nil {
			return packageFailure(stderr, err)
		}
		data, err := json.Marshal(s)
		if err != nil || len(data) >= maxCallerBytes {
			return packageFailure(stderr, fmt.Errorf("cannot encode caller evidence within 32 MiB"))
		}
		if _, err := out.Write(append(data, '\n')); err != nil {
			return outputError(stderr)
		}
		return ExitSuccess
	}
	a, err := readCallerEvidence(ownershipPath(root, args[0]))
	if err != nil {
		return packageFailure(stderr, err)
	}
	b, err := readCallerEvidence(ownershipPath(root, args[1]))
	if err != nil {
		return packageFailure(stderr, err)
	}
	r := interfacereview.CompareCallers(a, b)
	if json.NewEncoder(out).Encode(r) != nil {
		return outputError(stderr)
	}
	if r.Status != interfacereview.Compatible {
		return 1
	}
	return ExitSuccess
}
