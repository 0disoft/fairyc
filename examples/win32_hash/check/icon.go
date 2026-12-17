package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/xml"
	"image"
	"image/color"
	"image/png"
	"math"
	"strconv"
	"strings"
)

type layer struct {
	rgb    []byte
	inside func(float64, float64) bool
}

func shapes(b []byte) []layer {
	var svg struct {
		View  string `xml:"viewBox,attr"`
		Items []struct {
			XMLName xml.Name
			Fill    string `xml:"fill,attr"`
			X       string `xml:"x,attr"`
			Y       string `xml:"y,attr"`
			Width   string `xml:"width,attr"`
			Height  string `xml:"height,attr"`
			Radius  string `xml:"rx,attr"`
			Points  string `xml:"points,attr"`
		} `xml:",any"`
	}
	check(xml.Unmarshal(b, &svg))
	require(svg.View == "0 0 256 256", "expected 256px viewBox")
	number := func(s string) float64 { v, e := strconv.ParseFloat(s, 64); check(e); return v }
	var layers []layer
	for _, item := range svg.Items {
		rgb, e := hex.DecodeString(strings.TrimPrefix(item.Fill, "#"))
		check(e)
		require(len(rgb) == 3, "expected RGB")
		l := layer{rgb: rgb}
		switch item.XMLName.Local {
		case "rect":
			x, y, w, h, r := number(item.X), number(item.Y), number(item.Width), number(item.Height), number(item.Radius)
			l.inside = func(px, py float64) bool {
				dx := max(x+r-px, 0, px-(x+w-r))
				dy := max(y+r-py, 0, py-(y+h-r))
				return dx*dx+dy*dy <= r*r
			}
		case "polygon":
			var points [][2]float64
			for _, pair := range strings.Fields(item.Points) {
				a, b, ok := strings.Cut(pair, ",")
				require(ok, "polygon pair")
				points = append(points, [2]float64{number(a), number(b)})
			}
			require(len(points) >= 3, "polygon")
			l.inside = func(x, y float64) bool {
				inside := false
				for i, a := range points {
					b := points[(i+1)%len(points)]
					if (a[1] > y) != (b[1] > y) && x < (b[0]-a[0])*(y-a[1])/(b[1]-a[1])+a[0] {
						inside = !inside
					}
				}
				return inside
			}
		default:
			panic("unsupported icon element")
		}
		layers = append(layers, l)
	}
	return layers
}
func frame(layers []layer, n int) []byte {
	im := image.NewNRGBA(image.Rect(0, 0, n, n))
	sample := func(i, j int) float64 { return (float64(i) + (float64(j)+0.5)/4) * 256 / float64(n) }
	for y := range n {
		for x := range n {
			var sums [3]int
			covered := 0
			for sy := range 4 {
				for sx := range 4 {
					for i := len(layers) - 1; i >= 0; i-- {
						if l := layers[i]; l.inside(sample(x, sx), sample(y, sy)) {
							covered++
							for j, v := range l.rgb {
								sums[j] += int(v)
							}
							break
						}
					}
				}
			}
			if covered > 0 {
				value := func(i int) byte { return byte(math.RoundToEven(float64(sums[i]) / float64(covered))) }
				im.SetNRGBA(x, y, color.NRGBA{value(0), value(1), value(2), byte(math.RoundToEven(float64(255*covered) / 16))})
			}
		}
	}
	var out bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	check(enc.Encode(&out, im))
	return out.Bytes()
}
func render(svg []byte) []byte {
	layers := shapes(svg)
	sizes := []int{16, 20, 24, 32, 40, 48, 64, 128, 256}
	out := make([]byte, 6+16*len(sizes))
	out[2] = 1
	out[4] = byte(len(sizes))
	for i, n := range sizes {
		b := frame(layers, n)
		record := out[6+16*i:]
		record[0] = byte(n)
		record[1] = byte(n)
		record[4] = 1
		record[6] = 32
		binary.LittleEndian.PutUint32(record[8:], uint32(len(b)))
		binary.LittleEndian.PutUint32(record[12:], uint32(len(out)))
		out = append(out, b...)
	}
	return out
}
