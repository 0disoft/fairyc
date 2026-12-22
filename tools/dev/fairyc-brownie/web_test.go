package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
)

func TestWebReview(t *testing.T) {
	inputs, err := approvedInputs(webReview, hashNative(webReview))
	if err != nil || len(inputs.Engine) != 26 || inputs.Engine["fairy.lock"] == "" || inputs.Brownie["scalar.c"] == "" {
		t.Fatalf("incomplete review: %v", err)
	}
	var review struct{ Runtime, SDK, Emcc, EngineSHA256 string }
	if err = json.Unmarshal(webReview, &review); err != nil {
		t.Fatal(err)
	}
	if review.Runtime != hashNative([]byte(cbackend.ABI5RuntimeSource())) || review.SDK != sdkstdlib.Version || review.Emcc != cdriver.BrowserCompilerVersion || review.EngineSHA256 != nativeDigest {
		t.Fatal("reviewed web inputs drifted")
	}
	if _, err = approvedInputs(webReview, ""); err == nil {
		t.Fatal("no independent digest")
	}
	changed := bytes.Replace(webReview, []byte("-O1"), []byte("-O3"), 1)
	if _, err = approvedInputs(changed, hashNative(changed)); err == nil {
		t.Fatal("self-approved option")
	}
	for name, sum := range inputs.Kit {
		dir := "examples/brownie_engine"
		switch name {
		case "stage0_text_view.c":
			dir = "internal/cstdlib"
		case "browser_loader.mjs":
			dir = "internal/cdriver"
		}
		data, err := os.ReadFile(filepath.Join("../../..", dir, name))
		if err != nil || hashNative(data) != sum {
			t.Errorf("unreviewed kit input %s: %v", name, err)
		}
	}
}
