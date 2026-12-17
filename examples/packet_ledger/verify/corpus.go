package main

import (
	"bytes"
	"encoding/binary"
	"math/bits"
	"slices"
)

const seed = 20261205

// MT19937 with the original single-word array seed and rejection sampling.
// Keeping the bit stream stable preserves the historical regression corpus.
type rng struct {
	state [624]uint32
	i     int
}

func seeded() *rng {
	r := &rng{i: 624}
	a := &r.state
	a[0] = 19650218
	for i := 1; i < 624; i++ {
		a[i] = 1812433253*(a[i-1]^(a[i-1]>>30)) + uint32(i)
	}
	i := 1
	for pass := 0; pass < 2; pass++ {
		for range 624 - pass {
			x := a[i-1] ^ (a[i-1] >> 30)
			if pass == 0 {
				a[i] = (a[i] ^ x*1664525) + seed
			} else {
				a[i] = (a[i] ^ x*1566083941) - uint32(i)
			}
			i++
			if i == 624 {
				a[0] = a[623]
				i = 1
			}
		}
	}
	a[0] = 1 << 31
	return r
}
func (r *rng) word() uint32 {
	a := &r.state
	if r.i == 624 {
		for i := range a {
			v := a[i]&0x80000000 | a[(i+1)%624]&0x7fffffff
			a[i] = a[(i+397)%624] ^ v>>1
			if v&1 != 0 {
				a[i] ^= 0x9908b0df
			}
		}
		r.i = 0
	}
	v := a[r.i]
	r.i++
	v ^= v >> 11
	v ^= v << 7 & 0x9d2c5680
	v ^= v << 15 & 0xefc60000
	return v ^ v>>18
}
func (r *rng) n(limit int) int {
	for {
		v := int(r.word() >> (32 - bits.Len(uint(limit))))
		if v < limit {
			return v
		}
	}
}
func (r *rng) raw(n int) []byte {
	var b []byte
	for len(b) < n {
		v := r.word()
		if k := n - len(b); k < 4 {
			v >>= 8 * (4 - k)
		}
		b = binary.LittleEndian.AppendUint32(b, v)
	}
	return b[:n]
}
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
			j := r.n(n - i)
			out[i] = pool[j]
			pool[j] = pool[n-i-1]
		}
	} else {
		for i := range out {
			for {
				v := r.n(n)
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
	k := []int{2, 3, 8, 15, 16, 32, 63, 64, 2 + r.n(63)}[r.n(9)]
	ids := r.sample(255, k)
	slices.Sort(ids)
	b := []byte{'F', 'B', 1, byte(k)}
	for _, id := range ids {
		b = append(b, byte(id+1), byte(1+r.n(255)))
		b = binary.LittleEndian.AppendUint16(b, uint16(r.n(65536)))
	}
	return append(b, checksum(b))
}
func (r *rng) damage(b []byte, group int) []byte {
	n := len(b)
	nonzero := func() byte { return byte(1 + r.n(255)) }
	switch group {
	case 0:
		return b[:r.n(n)]
	case 1:
		i := 1 + r.n(n-2)
		return slices.Delete(b, i, i+1+r.n(min(16, n-1-i)))
	case 2:
		i := r.n(n)
		b[i] ^= 1 << r.n(8)
	case 3:
		for _, i := range r.sample(n, 2+r.n(min(12, n)-1)) {
			b[i] ^= nonzero()
		}
	case 4:
		mode := r.n(3)
		if mode == 0 {
			b[3] ^= nonzero()
		} else {
			extra := r.raw(1 + r.n(64))
			i := n
			if mode == 2 {
				i = 4 + r.n(n-4)
			}
			return slices.Insert(b, i, extra...)
		}
	case 5:
		b[n-1] ^= nonzero()
	case 6:
		mode := r.n(4)
		i := 4 + 4*(1+r.n(int(b[3])-1))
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
		raw := r.raw(r.n(385))
		if r.word()>>31 != 0 {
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
	r := seeded()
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
