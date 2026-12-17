package main

import (
	"bytes"
	"encoding/binary"
	random "github.com/0disoft/fairyc/examples/internal/corpus"
	"slices"
)

const seed = 20261205

type rng struct{ *random.Generator }

func (r *rng) sample(n, k int) []int {
	threshold := 21
	if k > 5 {
		p := 1
		for p < 3*k {
			p *= 4
		}
		threshold += p
	}
	out := make([]int, k)
	if n <= threshold {
		pool := make([]int, n)
		for i := range pool {
			pool[i] = i
		}
		for i := range out {
			j := r.N(n - i)
			out[i] = pool[j]
			pool[j] = pool[n-i-1]
		}
	} else {
		for i := range out {
			for {
				v := r.N(n)
				if !slices.Contains(out[:i], v) {
					out[i] = v
					break
				}
			}
		}
	}
	return out
}
func checksum(b []byte) byte {
	sum := 0
	for _, v := range b {
		sum += int(v)
	}
	return byte(sum % 251)
}
func (r *rng) packet() []byte {
	k := []int{2, 3, 8, 15, 16, 32, 63, 64, 2 + r.N(63)}[r.N(9)]
	ids := r.sample(255, k)
	slices.Sort(ids)
	b := []byte{'F', 'B', 1, byte(k)}
	for _, id := range ids {
		b = append(b, byte(id+1), byte(1+r.N(255)))
		b = binary.LittleEndian.AppendUint16(b, uint16(r.N(65536)))
	}
	return append(b, checksum(b))
}
func (r *rng) damage(b []byte, group int) []byte {
	n := len(b)
	nonzero := func() byte { return byte(1 + r.N(255)) }
	switch group {
	case 0:
		return b[:r.N(n)]
	case 1:
		i := 1 + r.N(n-2)
		return slices.Delete(b, i, i+1+r.N(min(16, n-1-i)))
	case 2:
		i := r.N(n)
		b[i] ^= 1 << r.N(8)
	case 3:
		for _, i := range r.sample(n, 2+r.N(min(12, n)-1)) {
			b[i] ^= nonzero()
		}
	case 4:
		mode := r.N(3)
		if mode == 0 {
			b[3] ^= nonzero()
		} else {
			extra := r.Bytes(1 + r.N(64))
			i := n
			if mode == 2 {
				i = 4 + r.N(n-4)
			}
			return slices.Insert(b, i, extra...)
		}
	case 5:
		b[n-1] ^= nonzero()
	case 6:
		mode := r.N(4)
		i := 4 + 4*(1+r.N(int(b[3])-1))
		switch mode {
		case 0:
			b[i] = 0
		case 1:
			b[i] = b[i-4]
		case 2:
			b[i+1] = 0
		case 3:
			b[i+2] ^= nonzero()
		}
		b[n-1] = checksum(b[:n-1])
	case 7:
		raw := r.Bytes(r.N(385))
		if r.Word()>>31 != 0 {
			return append([]byte("FB\x01"), raw...)
		}
		return raw
	}
	return b
}

type testInput struct {
	name  string
	index int
	data  []byte
}

func corpus(full bool) []testInput {
	r := rng{random.New(seed)}
	seen := map[string]bool{}
	var result []testInput
	for group, name := range []string{"truncated-prefix", "interior-deletion", "single-bit-flip", "multi-byte-corruption", "wrong-length", "checksum-corruption", "corruption-with-new-checksum", "raw-noise"} {
		count := 0
		for range 4096 {
			packet := r.packet()
			b := r.damage(slices.Clone(packet), group)
			if bytes.Equal(packet, b) || seen[string(b)] {
				continue
			}
			seen[string(b)] = true
			count++
			if full || count <= 16 {
				result = append(result, testInput{name, count, b})
			}
			if count == 128 {
				break
			}
		}
		if count != 128 {
			panic("incomplete group " + name)
		}
	}
	return result
}
