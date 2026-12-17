// Package desktopapp prepares project-owned Windows resources and verifies
// local package receipts. It does not compile Fairy sources or start a GUI.
package desktopapp

import (
	"context"
	"io"
	"os"
	"runtime"

	"github.com/0disoft/fairyc/internal/windowsbuild"
)

func Declared(sourceRoot string) (bool, error) {
	root, err := os.OpenRoot(sourceRoot)
	if err != nil {
		return false, nil
	}
	defer root.Close()
	if _, err = root.Stat("app.toml"); os.IsNotExist(err) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	file, err := root.Open(windowsbuild.FileName)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, windowsbuild.MaxConfigBytes+1))
	if err != nil {
		return false, err
	}
	config, err := windowsbuild.Parse(data)
	return config.Subsystem == "windows", err
}

func PrepareBuild(root string) error {
	return PrepareBuildContext(context.Background(), root)
}

// PrepareBuildContext prepares resources for both markerless and current projects.
func PrepareBuildContext(ctx context.Context, root string) error {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return nil
	}
	declared, err := Declared(root)
	if err != nil || !declared {
		return err
	}
	workspace, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer workspace.Close()
	if err = ctx.Err(); err != nil {
		return err
	}
	return PrepareResources(workspace)
}

type Report struct {
	Schema    string `json:"schema"`
	Archive   string `json:"archive"`
	SHA256    string `json:"sha256"`
	ExeBytes  int64  `json:"exeBytes"`
	ZipBytes  int64  `json:"zipBytes"`
	Signed    bool   `json:"signed"`
	Published bool   `json:"published"`
}

func ParseReport(data []byte, root string) (Report, error) {
	return ParseReportWithOptions(data, root)
}
