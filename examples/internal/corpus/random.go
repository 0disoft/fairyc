package corpus

import (
	"encoding/binary"
	"math/bits"
)

// MT19937 with the original single-word array seed and rejection sampling.
// Keeping the bit stream stable preserves the historical regression corpus.
type Generator struct {
	state [624]uint32
	i     int
}

func New(seed uint32) *Generator {
	r := &Generator{i: 624}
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
func (r *Generator) Word() uint32 {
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
func (r *Generator) N(limit int) int {
	for {
		v := int(r.Word() >> (32 - bits.Len(uint(limit))))
		if v < limit {
			return v
		}
	}
}
func (r *Generator) Bytes(n int) []byte {
	var b []byte
	for len(b) < n {
		v := r.Word()
		if k := n - len(b); k < 4 {
			v >>= 8 * (4 - k)
		}
		b = binary.LittleEndian.AppendUint32(b, v)
	}
	return b[:n]
}
