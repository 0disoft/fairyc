package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"

	"github.com/0disoft/fairyc/internal/cdriver"
)

func runBind(ctx context.Context, args []string, root string, out, stderr io.Writer) int {
	contract := ""
	target := ""
	compare := ""
	baseline := ""
	if (len(args) == 4 || len(args) == 6) && args[1] == "--review" && args[2] == "--compare-header" {
		if !filepath.IsLocal(args[3]) || filepath.Ext(args[3]) != ".h" {
			return invocationError(stderr, "expected local baseline .h")
		}
		baseline = filepath.Join(root, args[3])
		if len(args) == 6 {
			if args[4] != "--contracts" || !filepath.IsLocal(args[5]) {
				return invocationError(stderr, "expected --contracts <file.json>")
			}
			contract = filepath.Join(root, args[5])
		}
		args = args[:2]
	}
	if len(args) == 6 && args[1] == "--review" && args[2] == "--target" && args[4] == "--compare-target" && args[5] != "" {
		compare = args[5]
		args = args[:4]
	}
	if len(args) == 4 && args[1] == "--review" && args[2] == "--target" && args[3] != "" {
		target = args[3]
		args = args[:2]
	}
	suggest := len(args) == 2 && args[1] == "--suggest-contracts"
	if suggest {
		args = args[:1]
	}
	reviewOnly := len(args) == 2 && args[1] == "--review"
	if reviewOnly {
		args = args[:1]
	}
	if len(args) >= 3 && args[1] == "--contracts" {
		if !filepath.IsLocal(args[2]) {
			return invocationError(stderr, "expected local contract")
		}
		contract = filepath.Join(root, args[2])
		args = append([]string{args[0]}, args[3:]...)
	}
	if runtime.GOOS != "linux" && (runtime.GOOS != "windows" || runtime.GOARCH != "amd64") || (len(args) != 1 && (len(args) != 3 || args[1] != "--output")) || !filepath.IsLocal(args[0]) || filepath.Ext(args[0]) != ".h" {
		return invocationError(stderr, "expected bind <header.h> [--output <file.fy>] on Linux or Windows AMD64")
	}
	header, err := filepath.Abs(filepath.Join(root, args[0]))
	if err != nil {
		return buildFailure(stderr, err)
	}
	if suggest {
		report, err := cdriver.SuggestHandleContracts(ctx, header)
		if err != nil {
			return buildFailure(stderr, err)
		}
		if err := json.NewEncoder(out).Encode(report); err != nil {
			return outputError(stderr)
		}
		return ExitSuccess
	}
	if baseline != "" {
		return runBindingDiff(ctx, baseline, header, contract, out, stderr)
	}
	if reviewOnly {
		report, e := cdriver.HeaderReviewTarget(ctx, header, target)
		if e != nil {
			return buildFailure(stderr, e)
		}
		if compare != "" {
			other, err := cdriver.HeaderReviewTarget(ctx, header, compare)
			if err != nil {
				return buildFailure(stderr, err)
			}
			var a, b struct{ Declarations []any }
			if json.Unmarshal(report, &a) != nil || json.Unmarshal(other, &b) != nil {
				return buildFailure(stderr, fmt.Errorf("cannot compare header reports"))
			}
			report, e = json.Marshal(map[string]any{"schema": "fairyc.header-comparison/v1", "sameDeclarationsAndLayouts": reflect.DeepEqual(a, b), "first": json.RawMessage(report), "second": json.RawMessage(other)})
			if e != nil {
				return buildFailure(stderr, e)
			}
		}
		if _, e = out.Write(report); e != nil {
			return outputError(stderr)
		}
		return ExitSuccess
	}
	var src string
	var review []string
	if contract != "" {
		src, err = cdriver.ResourceBindings(ctx, header, contract)
	} else {
		src, review, err = cdriver.HeaderBindings(ctx, header)
	}
	if err != nil {
		return buildFailure(stderr, err)
	}
	for _, n := range review {
		fmt.Fprintf(stderr, "manual FFI review required for %s (omitted)\n", n)
	}
	if src == "" {
		return buildFailure(stderr, fmt.Errorf("no supported C declarations"))
	}
	if len(args) == 1 {
		if _, err = io.WriteString(out, src); err != nil {
			return outputError(stderr)
		}
		return ExitSuccess
	}
	if !filepath.IsLocal(args[2]) || filepath.Ext(args[2]) != ".fy" {
		return invocationError(stderr, "expected local .fy output")
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return buildFailure(stderr, err)
	}
	defer dir.Close()
	f, err := dir.OpenFile(args[2], os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return buildFailure(stderr, err)
	}
	_, err = f.WriteString(src)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		dir.Remove(args[2])
		return buildFailure(stderr, err)
	}
	return ExitSuccess
}
