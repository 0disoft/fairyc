package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"github.com/0disoft/fairyc/internal/desktopapp"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestHashVectors(t *testing.T) {
	h := sha256.New()
	count := 0
	vectors(func(_ string, b []byte) { count++; h.Write(b) })
	if count != 24 || fmt.Sprintf("%x", h.Sum(nil)) != "9e100bcefeb08fb8e269ee20bce6f4fd7446ea510718dcbd2af58720b18bd8b7" {
		t.Fatal("SHA input corpus changed")
	}
}

func TestIconPixels(t *testing.T) {
	original := read("../native/app.ico")
	generated := render(read("../native/app.svg"))
	for i := range 9 {
		decode := func(b []byte) image.Image {
			d := b[6+i*16:]
			n := binary.LittleEndian.Uint32(d[8:])
			start := binary.LittleEndian.Uint32(d[12:])
			im, e := png.Decode(bytes.NewReader(b[start : start+n]))
			check(e)
			return im
		}
		a, b := decode(original), decode(generated)
		if a.Bounds() != b.Bounds() {
			t.Fatal(i)
		}
		for p := range a.Bounds().Dy() {
			for q := range a.Bounds().Dx() {
				if color.NRGBAModel.Convert(a.At(q, p)) != color.NRGBAModel.Convert(b.At(q, p)) {
					t.Fatalf("frame %d at %d,%d", i, q, p)
				}
			}
		}
	}
}

func TestPortable(t *testing.T) {
	m := identity("..")
	guideText, legal := guide("..", m), license("..")
	b, e := desktopapp.BuildArchive(m.Executable, []byte("sample"), guideText, legal)
	check(e)
	if string(extract(b, m, guideText, legal)) != "sample" {
		t.Fatal("archive contents")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("modified license accepted")
		}
	}()
	extract(b, m, guideText, []byte("changed"))
}

func TestGateSources(t *testing.T) {
	t.Chdir("..")
	for _, mode := range []string{"slow-io", "slow-save", "source-changes"} {
		p, b := gateSources(mode)
		if len(b) <= len(read(p)) {
			t.Fatal(mode)
		}
	}
}
