package cbackend

import "github.com/0disoft/fairyc/internal/hir"

type BrowserProfile struct {
	Name    string
	Flag    string
	Options CABILibraryOptions
}

// BrowserProfiles lists the admitted combinations by value to keep builds independent.
func BrowserProfiles() []BrowserProfile {
	return []BrowserProfile{
		{Name: "scalar"},
		{Name: "cells", Flag: "--abi5-cells", Options: CABILibraryOptions{BrowserCells: true}},
		{Name: "runtime", Flag: "--abi5-runtime", Options: CABILibraryOptions{BrowserRuntime: true}},
		{Name: "frames", Flag: "--frame-buffer", Options: CABILibraryOptions{BrowserFrames: true}},
		{Name: "frames-v2", Flag: "--frame-buffer-v2", Options: CABILibraryOptions{BrowserFramesV2: true}},
		{Name: "f32-bits", Flag: "--f32-bits", Options: CABILibraryOptions{BrowserF32Bits: true}},
	}
}

func (o CABILibraryOptions) BrowserProfile() (BrowserProfile, bool) {
	for _, profile := range BrowserProfiles() {
		if o == profile.Options {
			return profile, true
		}
	}
	return BrowserProfile{}, false
}

// BrowserFunction retains the meaning of each word before C ABI lowering.
type BrowserFunction struct {
	Symbol     string   `json:"symbol"`
	Parameters []string `json:"parameters"`
	Result     string   `json:"result"`
}

func browserType(t hir.Type) string {
	if t == hir.TypeF32 {
		return "f32-bits"
	}
	return t.String()
}

// FrameSignatureError retains the verified export types for tooling.
type FrameSignatureError struct {
	Parameters []hir.Type
	Result     hir.Type
}

const FrameSignature = "(i32, i32) -> i32"

func (*FrameSignatureError) Error() string { return "fairy_step requires " + FrameSignature }
