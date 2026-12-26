package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Only a compiled-in review can authorize executable inputs. A matching
// caller-supplied checksum by itself never adds a host or compiler flag.
//
//go:embed web370.json
var webReview []byte

// The alternate review only replaces the engine and its SDK. The host,
// options and allowed symbols still come from the pinned base review.
//
//go:embed web370-24.json
var web24Review []byte

//go:embed web.mjs
var webDriver []byte

type webInputs struct {
	Engine, Kit, Brownie map[string]string
}

func approvedInputs(data []byte, digest string) (webInputs, error) {
	var inputs webInputs
	if hashNative(data) != digest {
		return inputs, fmt.Errorf("web review digest mismatch")
	}
	if bytes.Equal(data, loaderReview) {
		data = web24Review
	}
	if bytes.Equal(data, web24Review) {
		var overlay struct {
			Base   string
			Engine map[string]string
		}
		if err := json.Unmarshal(data, &overlay); err != nil {
			return inputs, err
		}
		if overlay.Base != hashNative(webReview) {
			return inputs, fmt.Errorf("web base review drift")
		}
		if err := json.Unmarshal(webReview, &inputs); err != nil {
			return inputs, err
		}
		inputs.Engine = overlay.Engine
		return inputs, nil
	}
	if !bytes.Equal(data, webReview) {
		return inputs, fmt.Errorf("unsupported web review")
	}
	err := json.Unmarshal(data, &inputs)
	return inputs, err
}

func copyApproved(root, out string, files map[string]string) error {
	for name, hash := range files {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			return err
		}
		if hashNative(data) != hash {
			return fmt.Errorf("web input digest mismatch: %s", name)
		}
		if err = os.WriteFile(filepath.Join(out, name), data, 0600); err != nil {
			return err
		}
	}
	return nil
}

func web(review, digest, root, brownie, out string) error {
	data, err := os.ReadFile(review)
	if err != nil {
		return err
	}
	files, err := approvedInputs(data, digest)
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	kit := filepath.Join(filepath.Dir(exe), "..", "share", "brownie")
	if _, err = os.Lstat(out); err == nil {
		return fmt.Errorf("output already exists")
	} else if !os.IsNotExist(err) {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(out), ".fairyc-web-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	engine := filepath.Join(tmp, "engine")
	if err = os.MkdirAll(filepath.Join(engine, "src"), 0700); err != nil {
		return err
	}
	entries, err := os.ReadDir(filepath.Join(root, "src"))
	if err != nil {
		return err
	}
	if len(entries) != len(files.Engine)-2 {
		return fmt.Errorf("unexpected web engine source list")
	}
	if err = copyApproved(root, engine, files.Engine); err != nil {
		return err
	}
	for _, input := range []struct {
		root  string
		files map[string]string
	}{{kit, files.Kit}, {brownie, files.Brownie}} {
		if err = copyApproved(input.root, tmp, input.files); err != nil {
			return err
		}
	}
	if bytes.Equal(data, loaderReview) {
		if err = renderLoaders(tmp); err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(tmp, "overlay.json"), web24Review, 0600); err != nil {
			return err
		}
	} else if err = os.WriteFile(filepath.Join(tmp, "legacy-loader.mjs"), legacyLoader, 0600); err != nil {
		return err
	}
	if err = generateEngine(engine, tmp, true); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(tmp, "base.json"), webReview, 0600); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(tmp, "review.json"), data, 0600); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(tmp, "web.mjs"), webDriver, 0600); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "web.mjs", exe)
	cmd.Dir = tmp
	if log, e := cmd.CombinedOutput(); e != nil {
		return fmt.Errorf("web build: %w: %s", e, log)
	}
	return os.Rename(filepath.Join(tmp, "output"), out)
}
