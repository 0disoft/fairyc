package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/0disoft/fairyc/internal/target"
)

//go:embed pair370.json
var pairData []byte

type engineReview struct {
	EngineSHA256, Version, SDK, CompiledSDK   string
	Language                                  int
	Engine                                    map[string]string
	Symbols, CompileFlags, LinkFlags, Exports []string
}
type pairReview struct {
	Web21, Web24, Target  string
	NativeSDK             map[int]string
	Flags, ReferenceFlags []string
}

var pair, base, overlay = loadPair()
var nativeDigest, migratedDigest = base.EngineSHA256, overlay.EngineSHA256

func loadPair() (pairReview, engineReview, engineReview) {
	var p pairReview
	var a, b engineReview
	if json.Unmarshal(pairData, &p) != nil || hashNative(webReview) != p.Web21 || hashNative(web24Review) != p.Web24 || p.Target != string(target.X8664LinuxGNU) ||
		json.Unmarshal(webReview, &a) != nil || json.Unmarshal(webReview, &b) != nil || json.Unmarshal(web24Review, &b) != nil || a.Language != 21 || b.Language != 24 {
		panic("inconsistent embedded Brownie review")
	}
	return p, a, b
}
func reviewedEngine(digest string) (engineReview, error) {
	switch digest {
	case nativeDigest:
		return base, nil
	case migratedDigest:
		return overlay, nil
	}
	return engineReview{}, fmt.Errorf("unknown paired engine %s", digest)
}
func nativeFlags(profile string) []string {
	flags := slices.Clone(pair.Flags)
	if profile == "native-o0" {
		flags[slices.Index(flags, "-O2")] = "-O0"
	}
	if profile == "reference" {
		flags = append(flags, pair.ReferenceFlags...)
	}
	return flags
}
