package cbackend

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
