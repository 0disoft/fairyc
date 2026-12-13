package cdriver

import (
	"debug/elf"
	"encoding/binary"
	"testing"
)

func TestRV64ImagePolicy(t *testing.T) {
	data := make([]byte, 128)
	copy(data, "\x7fELF\x02\x01\x01")
	put := binary.LittleEndian
	put.PutUint16(data[16:], uint16(elf.ET_EXEC))
	put.PutUint16(data[18:], uint16(elf.EM_RISCV))
	put.PutUint32(data[20:], 1)
	put.PutUint64(data[24:], 0x10000)
	put.PutUint64(data[32:], 64)
	put.PutUint32(data[48:], 5)
	put.PutUint16(data[52:], 64)
	put.PutUint16(data[54:], 56)
	put.PutUint16(data[56:], 1)
	put.PutUint32(data[64:], uint32(elf.PT_LOAD))
	put.PutUint32(data[68:], uint32(elf.PF_X|elf.PF_R))
	put.PutUint64(data[80:], 0x10000)
	put.PutUint64(data[96:], 128)
	put.PutUint64(data[104:], 128)
	if err := verifyRV64(data); err != nil {
		t.Fatal(err)
	}
	for offset, value := range map[int]byte{18: byte(elf.EM_X86_64), 48: 1, 64: byte(elf.PT_INTERP), 68: byte(elf.PF_R), 26: 2} {
		invalid := append([]byte(nil), data...)
		invalid[offset] = value
		if verifyRV64(invalid) == nil {
			t.Fatalf("admitted invalid header at %d", offset)
		}
	}
}
