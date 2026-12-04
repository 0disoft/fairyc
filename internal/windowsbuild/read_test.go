package windowsbuild

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

type closingInput struct {
	*os.File
	err error
}

func (f *closingInput) Close() error {
	return errors.Join(f.File.Close(), f.err)
}

func TestLoadOptionsPreserveAbsenceAndCancellation(t *testing.T) {
	const config = `{"schema":"fairyc.windows-build/v1","subsystem":"windows"}`
	for _, stage := range []string{"default", "absent", "precanceled", "root", "root_error", "nil_root", "absent_canceled", "disappeared", "file_close", "multiple_options"} {
		t.Run(stage, func(t *testing.T) {
			directory := t.TempDir()
			if err := os.WriteFile(filepath.Join(directory, FileName), []byte(config), 0600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancelCause(context.Background())
			defer cancel(nil)
			cause := errors.New("stop loading Windows inputs")
			failure := errors.New("injected I/O error")
			var opened *os.Root
			rootCalls := 0
			policy := LoadOptions{Context: ctx, OpenRoot: func(path string) (*os.Root, error) {
				rootCalls++
				if stage == "nil_root" {
					return nil, nil
				}
				root, err := os.OpenRoot(path)
				if err != nil {
					return nil, err
				}
				opened = root
				if stage == "root" {
					cancel(cause)
				}
				if stage == "root_error" {
					return root, failure
				}
				return root, nil
			}}
			if stage == "precanceled" {
				cancel(cause)
			}
			if stage == "absent" || stage == "absent_canceled" {
				policy.Lstat = func(root *os.Root, name string) (fs.FileInfo, error) {
					if stage == "absent_canceled" {
						cancel(cause)
					}
					return nil, &os.PathError{Op: "lstat", Path: name, Err: fs.ErrNotExist}
				}
			}
			if stage == "disappeared" || stage == "file_close" {
				policy.Open = func(root *os.Root, name string) (fs.File, error) {
					if stage == "disappeared" {
						if err := root.Remove(name); err != nil {
							return nil, err
						}
						return root.Open(name)
					}
					file, err := root.Open(name)
					if err != nil {
						return nil, err
					}
					return &closingInput{File: file, err: failure}, nil
				}
			}
			options := []LoadOptions{policy}
			if stage == "multiple_options" {
				options = append(options, LoadOptions{})
			}
			project, err := LoadWithOptions(directory, options...)
			switch stage {
			case "default":
				if err != nil || project == nil || project.Subsystem != "windows" {
					t.Fatalf("load: %v %v", project, err)
				}
			case "absent":
				if project != nil || err != nil {
					t.Fatalf("absent config: %v %v", project, err)
				}
			default:
				if project != nil || err == nil {
					t.Fatalf("failure accepted: %v %v", project, err)
				}
			}
			if ctx.Err() != nil && (!errors.Is(err, cause) || !errors.Is(err, context.Canceled)) {
				t.Fatalf("lost cancellation: %v", err)
			}
			if (stage == "precanceled" || stage == "multiple_options") && rootCalls != 0 {
				t.Fatal("performed unexpected root I/O")
			}
			if (stage == "root_error" || stage == "file_close") && !errors.Is(err, failure) {
				t.Fatalf("lost I/O error: %v", err)
			}
			if stage == "disappeared" && !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("lost missing config error: %v", err)
			}
			if opened != nil {
				if _, err := opened.Stat("."); err == nil {
					t.Fatal("root was not closed")
				}
			}
		})
	}
}
