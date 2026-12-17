package main

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"testing"
)

func TestCorpus(t *testing.T) {
	var data []byte
	for _, v := range corpus(true) {
		data = binary.LittleEndian.AppendUint16(data, uint16(len(v.data)))
		data = append(data, v.data...)
	}
	if sum := fmt.Sprintf("%x", sha256.Sum256(data)); sum != "fac76c22c68da53e866df5aa9da6a2d6aa1b7e95e6c1c7af36ae4bc3b083a434" {
		t.Fatal(sum)
	}
}
