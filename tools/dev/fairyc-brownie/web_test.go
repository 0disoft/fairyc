package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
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

func TestWeb24Review(t *testing.T) {
	files, err := approvedInputs(web24Review, hashNative(web24Review))
	if err != nil || len(files.Engine) != 26 || files.Engine["fairy.lock"] != "d69d7762693c3e9a08b506b5cd0bbc7793148df93e63389f65525079e49fb602" || files.Brownie["target.json"] == "" {
		t.Fatal(err, files)
	}
	var r struct {
		Language          int
		SDK, EngineSHA256 string
	}
	if err = json.Unmarshal(web24Review, &r); err != nil || r.Language != 24 || r.SDK != sdkstdlib.NameFirstVersion || r.EngineSHA256 != migratedDigest {
		t.Fatal(err, r)
	}
	bad := bytes.Replace(web24Review, []byte("2.2.0"), []byte("2.0.0"), 1)
	if _, err := approvedInputs(bad, hashNative(bad)); err == nil {
		t.Fatal("accepted substituted SDK")
	}
}

func TestGeneratedLoaderReview(t *testing.T) {
	const pin = "54bc52cef96a1c9778c30694b7076533bb387cee74f039a4795702ed749a765b"
	current, err := approvedInputs(loaderReview, pin)
	if err != nil {
		t.Fatal(err)
	}
	prior, err := approvedInputs(web24Review, hashNative(web24Review))
	if err != nil || !reflect.DeepEqual(current, prior) {
		t.Fatal("loader profile must inherit the frozen engine, kit and host", err)
	}
	bad := bytes.Replace(loaderReview, []byte("verified-module"), []byte("session"), 1)
	if _, err := approvedInputs(bad, hashNative(bad)); err == nil {
		t.Fatal("self-approved initialization")
	}
}
