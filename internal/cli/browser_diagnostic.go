package cli

import (
	"encoding/json"
	"errors"
	"io"
	"strings"

	"github.com/0disoft/fairyc/internal/backend"
	"github.com/0disoft/fairyc/internal/cbackend"
)

type browserDiagnostic struct {
	Schema   string  `json:"schema"`
	Code     string  `json:"code"`
	ExitCode int     `json:"exitCode"`
	Message  string  `json:"message"`
	Actual   *string `json:"actual,omitempty"`
	Expected string  `json:"expected,omitempty"`
	Hint     string  `json:"hint"`
}

func (d *browserDiagnostic) set(code, actual, expected, hint string) {
	d.Code, d.Actual, d.Expected, d.Hint = code, &actual, expected, hint
}

func (d *browserDiagnostic) emission(err error, exports []cbackend.CABIExport, options cbackend.CABILibraryOptions) {
	var signature *cbackend.FrameSignatureError
	var missing backend.MissingBrowserExport
	switch {
	case errors.As(err, &signature):
		params := make([]string, len(signature.Parameters))
		for i, t := range signature.Parameters {
			params[i] = t.String()
		}
		d.set("FRAME_SIGNATURE", "("+strings.Join(params, ", ")+") -> "+signature.Result.String(), cbackend.FrameSignature, "Export a function with two i32 parameters and an i32 result.")
	case errors.As(err, &missing):
		name := string(missing)
		if strings.HasPrefix(name, "$p") {
			_, name, _ = strings.Cut(name, "::")
		}
		d.set("MISSING_EXPORT", name, "module::function", "Check the module path and export the named Fairy function.")
	case (options.BrowserFrames || options.BrowserFramesV2) && (len(exports) != 1 || exports[0].Symbol != "fairy_step"):
		names := make([]string, len(exports))
		for i, item := range exports {
			names[i] = item.Symbol
		}
		d.set("FRAME_EXPORT", strings.Join(names, ", "), "fairy_step", "Use exactly one --export module::function=fairy_step.")
	}
}

func (d *browserDiagnostic) write(out io.Writer, exit int, message string) int {
	if exit == ExitSuccess {
		return exit
	}
	d.Schema = "fairyc.browser-diagnostic/v1"
	d.ExitCode = exit
	d.Message = strings.TrimSpace(strings.TrimSuffix(message, usage))
	if d.Code == "" {
		switch exit {
		case ExitInvalidInvocation:
			d.Code, d.Hint = "INVALID_INVOCATION", "Check the target, required flags and option combinations."
		case ExitSourceDiagnostics:
			d.Code, d.Hint = "SOURCE_ERROR", "Run fairyc check --target wasm32-unknown-emscripten before planning."
		case ExitBuildFailure:
			d.Code, d.Hint = "BUILD_FAILURE", "Check the reported build failure before retrying."
		default:
			d.Code, d.Hint = "COMMAND_FAILURE", "Check the reported error and output destination."
		}
	}
	if json.NewEncoder(out).Encode(d) != nil {
		return ExitInternalFailure
	}
	return exit
}
