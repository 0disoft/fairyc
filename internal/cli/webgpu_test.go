package cli

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV45WebGPU(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"fairy.toml", "src/main.fy"} {
		data, err := os.ReadFile(filepath.Join("../../examples/webgpu_submit", name))
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(root, name)
		if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"lock"}, {"experimental", "emit-webgpu", "--locked"}} {
		if c, out, msg := runForTest(args, root); c != 0 {
			t.Fatal(c, out, msg)
		}
	}
	path := filepath.Join(root, "build/webgpu/scene.bin")
	packet, err := os.ReadFile(path)
	if err != nil || len(packet) != 128 || string(packet[:4]) != "FGP1" {
		t.Fatal(err, len(packet))
	}
	for i, want := range map[int]uint32{2: 2, 3: 7, 7: 40, 16: 0, 19: 0, 20: 0, 21: math.Float32bits(1), 22: 0, 23: 0, 24: math.Float32bits(1), 27: math.Float32bits(1), 28: 5, 30: 2, 31: 6} {
		if got := binary.LittleEndian.Uint32(packet[4*i:]); got != want {
			t.Fatal(i, want, got)
		}
	}
	src := filepath.Join(root, "src/main.fy")
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ from, to, diag string }{
		{"return submit(move encoder)", "first := submit(move encoder)\n    return submit(move encoder)", "E1101"},
		{"5, 0, n, 6", "5, 1, n, 6", "invalid WebGPU"},
		{"5, 0, n, 6", "5, 0, n, 5", "invalid WebGPU"},
		{"0, 255, 0", "0, 256, 0", "invalid WebGPU"},
	} {
		putBoundary(t, root, strings.Replace(string(data), tc.from, tc.to, 1))
		if c, out, msg := runForTest([]string{"experimental", "emit-webgpu"}, root); c == 0 || !strings.Contains(msg, tc.diag) {
			t.Fatal(c, out, msg)
		}
		if now, err := os.ReadFile(path); err != nil || !bytes.Equal(now, packet) {
			t.Fatal("bad scene replaced previous packet", err)
		}
	}
}

func TestV414Packet(t *testing.T) {
	words := []int32{2, 7, 1, 1, 1, 7, 20, 8, 8, 2, 1280, 720, 3, 4, 0, 255, 0, 5, 0, 1, 6}
	b, err := gpuPacket(words)
	if err != nil || len(b) != 132 || string(b[:4]) != "FGP2" {
		t.Fatal(err, len(b))
	}
	for i, v := range map[int]uint32{1: 7, 2: 1, 3: 16, 4: 32, 5: 16, 6: 1, 7: 1, 13: 1280, 14: 720, 17: math.Float32bits(1280), 18: math.Float32bits(720)} {
		if binary.LittleEndian.Uint32(b[i*4:]) != v {
			t.Fatal(i)
		}
	}
	for _, tc := range [][2]int32{{0, 3}, {1, 0}, {1, -1}, {2, 0}, {2, 2}, {10, 0}, {11, -1}, {10, 4097}, {18, 1}, {19, 0}} {
		bad := append([]int32(nil), words...)
		bad[tc[0]] = tc[1]
		if _, err := gpuPacket(bad); err == nil {
			t.Fatal(tc)
		}
	}
	if _, err := gpuPacket(words[3:]); err == nil {
		t.Fatal("FGP1 size")
	}
}
