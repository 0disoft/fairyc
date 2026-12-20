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

type bindingReview struct {
	editor                              bool
	baseline, contract, target, compare string
	diff, module                        string
}

func parseBindingReview(args []string, root string) (bindingReview, error) {
	var r bindingReview
	_, err := parseCommandFlags(args, flagSchema{Command: "bind --review", Flags: []flagDefinition{
		{Name: "--compare-header", Kind: flagScalar},
		{Name: "--contracts", Kind: flagScalar},
		{Name: "--target", Kind: flagScalar},
		{Name: "--compare-target", Kind: flagScalar},
		{Name: "--editor"},
		{Name: "--module", Kind: flagScalar},
		{Name: "--diff", Kind: flagScalar, InlineValue: true},
	}}, func(name, value string) error {
		if name == "--editor" {
			r.editor = true
			return nil
		}
		if value == "" {
			return fmt.Errorf("empty value for %s", name)
		}
		switch name {
		case "--compare-header":
			if !filepath.IsLocal(value) || filepath.Ext(value) != ".h" {
				return fmt.Errorf("expected local baseline .h")
			}
			r.baseline = filepath.Join(root, value)
		case "--contracts":
			if !filepath.IsLocal(value) {
				return fmt.Errorf("expected local contract")
			}
			r.contract = filepath.Join(root, value)
		case "--target":
			r.target = value
		case "--compare-target":
			r.compare = value
		case "--module":
			r.module = value
		case "--diff":
			if value != "v2" && value != "v3" {
				return fmt.Errorf("expected --diff=v2 or --diff=v3")
			}
			r.diff = value
		}
		return nil
	})
	if err != nil {
		return r, err
	}
	if r.compare != "" && (r.target == "" || r.baseline != "") {
		return r, fmt.Errorf("--compare-target requires --target and excludes --compare-header")
	}
	if r.baseline == "" && (r.contract != "" || r.diff != "") {
		return r, fmt.Errorf("review contracts and --diff require --compare-header")
	}
	if r.diff == "v3" && r.contract == "" {
		return r, fmt.Errorf("--diff=v3 requires --contracts")
	}
	if r.editor && r.module == "" {
		return r, fmt.Errorf("--editor requires --module")
	}
	if r.module != "" && r.diff != "v3" {
		return r, fmt.Errorf("--module requires --diff=v3")
	}
	return r, nil
}

func runBind(ctx context.Context, args []string, root string, out, stderr io.Writer) int {
	contract := ""
	var reviewRequest bindingReview
	reviewOnly := len(args) >= 2 && args[1] == "--review"
	if reviewOnly {
		var err error
		reviewRequest, err = parseBindingReview(args[2:], root)
		if err != nil {
			return invocationError(stderr, err.Error())
		}
		args = args[:1]
	}
	suggest := len(args) == 2 && args[1] == "--suggest-contracts"
	if suggest {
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
	if reviewRequest.baseline != "" {
		return runBindingDiff(ctx, reviewRequest, root, header, out, stderr)
	}
	if reviewOnly {
		report, e := cdriver.HeaderReviewTarget(ctx, header, reviewRequest.target)
		if e != nil {
			return buildFailure(stderr, e)
		}
		if reviewRequest.compare != "" {
			other, err := cdriver.HeaderReviewTarget(ctx, header, reviewRequest.compare)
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
