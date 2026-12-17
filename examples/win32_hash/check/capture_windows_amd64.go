package main

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var dwm = windows.NewLazySystemDLL("dwmapi.dll")

func (g *gui) capture(suffix string, repaint bool) {
	p := g.options.shot
	if p == "" {
		return
	}
	if suffix != "" {
		p = strings.TrimSuffix(p, filepath.Ext(p)) + suffix + ".png"
	}
	capture(g.main, p, repaint)
}
func capture(h uintptr, path string, repaint bool) {
	im := renderWindow(h, repaint)
	r := box(h, false)
	w, height := r.width(), r.height()
	writePNG(h, path, r, w, height, im)
}
func renderWindow(h uintptr, repaint bool) *image.RGBA {
	r := box(h, false)
	w, height := r.width(), r.height()
	require(w > 0 && w <= 16384 && height > 0 && height <= 16384, "invalid capture bounds")
	dc := api(gdi, "CreateCompatibleDC", 0)
	require(dc != 0, "compatible DC")
	defer api(gdi, "DeleteDC", dc)
	header := [10]uint32{40, uint32(w), uint32(-height), 1 | 32<<16}
	var pixels *byte
	bitmap := api(gdi, "CreateDIBSection", dc, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&pixels)), 0, 0)
	require(bitmap != 0 && pixels != nil, "bitmap")
	defer api(gdi, "DeleteObject", bitmap)
	old := api(gdi, "SelectObject", dc, bitmap)
	require(old != 0, "select bitmap")
	defer api(gdi, "SelectObject", dc, old)
	if repaint {
		require(call("PrintWindow", h, dc, 2) != 0, "PrintWindow")
	} else {
		api(dwm, "DwmFlush")
		source := call("GetDC", 0)
		require(source != 0, "desktop DC")
		ok := api(gdi, "BitBlt", dc, 0, 0, uintptr(w), uintptr(height), source, uintptr(r.left), uintptr(r.top), 0xcc0020)
		call("ReleaseDC", 0, source)
		require(ok != 0, "BitBlt")
	}
	api(gdi, "GdiFlush")
	data := unsafe.Slice(pixels, int(w*height*4))
	im := image.NewRGBA(image.Rect(0, 0, int(w), int(height)))
	for i := 0; i < len(data); i += 4 {
		im.Pix[i], im.Pix[i+1], im.Pix[i+2], im.Pix[i+3] = data[i+2], data[i+1], data[i], 255
	}
	return im
}
func writePNG(h uintptr, path string, r rect, w, height int32, im *image.RGBA) {
	var bounds rect
	var out image.Image = im
	if api(dwm, "DwmGetWindowAttribute", h, 9, uintptr(unsafe.Pointer(&bounds)), unsafe.Sizeof(bounds)) == 0 && bounds.left >= r.left && bounds.top >= r.top && bounds.right <= r.right && bounds.bottom <= r.bottom && bounds.width() > 0 && bounds.height() > 0 {
		out = im.SubImage(image.Rect(int(bounds.left-r.left), int(bounds.top-r.top), int(bounds.right-r.left), int(bounds.bottom-r.top)))
	}
	check(os.MkdirAll(filepath.Dir(path), 0755))
	f, e := os.Create(path)
	check(e)
	e = png.Encode(f, out)
	closed := f.Close()
	check(e)
	check(closed)
}
