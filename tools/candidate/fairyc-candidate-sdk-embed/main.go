// Copy the owning compiler SDK bytes into deterministic private Fairy literals.
// All runtime selection/authentication/parsing/identity logic remains in Fairy.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/0disoft/fairyc/internal/candidatesdk"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
)

const candidateSDKVersion = "0.0.0-stage0.90"

func run(args []string) error {
	if len(args) == 1 && args[0] == "--contracts-json" {
		entries, err := candidatesdk.Contracts(sdkstdlib.Version)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(entries)
	}
	if len(args) != 2 || args[0] != "--write" && args[0] != "--check" {
		return fmt.Errorf("usage: sdk-embed (--write|--check) source-directory | --contracts-json")
	}
	dir, err := filepath.Abs(args[1])
	if err != nil {
		return err
	}
	files, err := candidatesdk.Generate(candidateSDKVersion)
	if err != nil {
		return err
	}
	existing, err := filepath.Glob(filepath.Join(dir, "project_sdk_data_*.fy"))
	if err != nil {
		return err
	}
	for _, path := range existing {
		if _, ok := files[filepath.Base(path)]; !ok {
			return fmt.Errorf("unexpected stale generated file: %s", path)
		}
	}
	const rules = "sdk_file_rules.fy"
	source, err := os.ReadFile(filepath.Join(dir, rules))
	if err != nil {
		return err
	}
	files[rules], err = candidatesdk.GenerateRules(source)
	if err != nil {
		return err
	}
	for name, body := range files {
		path := filepath.Join(dir, name)
		if args[0] == "--write" {
			if err := os.WriteFile(path, body, 0600); err != nil {
				return err
			}
		} else {
			actual, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if !bytes.Equal(actual, body) {
				return fmt.Errorf("embedded SDK data differs from owning source: %s", path)
			}
		}
	}
	if args[0] == "--check" {
		if err := checkAuthority(dir); err != nil {
			return err
		}
	}
	fmt.Printf("PASS: %d exact SDK source files %s\n", len(files), args[0])
	return nil
}
func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
