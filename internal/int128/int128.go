// Package int128 provides a signed 128-bit two's-complement integer with
// overflow-checked arithmetic.
package int128

import (
	"math/big"
	"math/bits"
)

// Int is a signed 128-bit integer. The zero value is 0.
type Int struct {
	hi int64
	lo uint64
}

var (
	Max = Int{hi: 1<<63 - 1, lo: 1<<64 - 1}
	Min = Int{hi: -1 << 63}
)

// From64 widens v.
func From64(v int64) Int { return Int{hi: v >> 63, lo: uint64(v)} }

// FromParts builds the value hi·2⁶⁴ + lo.
func FromParts(hi int64, lo uint64) Int { return Int{hi: hi, lo: lo} }

// Parts returns the high signed word and low unsigned word.
func (x Int) Parts() (hi int64, lo uint64) { return x.hi, x.lo }

// Mul64 returns the exact product a·b, which always fits in 128 bits.
func Mul64(a, b int64) Int {
	hi, lo := bits.Mul64(uint64(a), uint64(b))
	// Signed correction of the unsigned product: subtract the other operand
	// from the high word for each negative factor.
	if a < 0 {
		hi -= uint64(b)
	}
	if b < 0 {
		hi -= uint64(a)
	}
	return Int{hi: int64(hi), lo: lo}
}

// Add returns x+y and whether it did not overflow.
func (x Int) Add(y Int) (Int, bool) {
	lo, carry := bits.Add64(x.lo, y.lo, 0)
	hi := x.hi + y.hi + int64(carry)
	ok := (x.hi^y.hi) < 0 || (hi^x.hi) >= 0
	return Int{hi: hi, lo: lo}, ok
}

// Sub returns x-y and whether it did not overflow.
func (x Int) Sub(y Int) (Int, bool) {
	lo, borrow := bits.Sub64(x.lo, y.lo, 0)
	hi := x.hi - y.hi - int64(borrow)
	ok := (x.hi^y.hi) >= 0 || (hi^x.hi) >= 0
	return Int{hi: hi, lo: lo}, ok
}

// Cmp returns -1, 0 or +1 as x is less than, equal to or greater than y.
func (x Int) Cmp(y Int) int {
	switch {
	case x.hi < y.hi:
		return -1
	case x.hi > y.hi:
		return 1
	case x.lo < y.lo:
		return -1
	case x.lo > y.lo:
		return 1
	}
	return 0
}

// Less reports x < y.
func (x Int) Less(y Int) bool {
	return x.hi < y.hi || (x.hi == y.hi && x.lo < y.lo)
}

// Sign returns -1, 0 or +1.
func (x Int) Sign() int {
	switch {
	case x.hi < 0:
		return -1
	case x.hi == 0 && x.lo == 0:
		return 0
	}
	return 1
}

// IsZero reports x == 0.
func (x Int) IsZero() bool { return x.hi == 0 && x.lo == 0 }

// Int64 returns x and whether it fits in an int64.
func (x Int) Int64() (int64, bool) {
	v := int64(x.lo)
	return v, x.hi == v>>63
}

// Big returns x as a new big.Int.
func (x Int) Big() *big.Int {
	z := new(big.Int).SetInt64(x.hi)
	z.Lsh(z, 64)
	return z.Add(z, new(big.Int).SetUint64(x.lo))
}

// FromBig returns v and whether it fits in 128 bits.
func FromBig(v *big.Int) (Int, bool) {
	if v.BitLen() > 128 {
		return Int{}, false
	}
	var m big.Int
	m.Abs(v)
	words := m.Bits()
	var lo, hi uint64
	if bits.UintSize == 64 {
		if len(words) > 0 {
			lo = uint64(words[0])
		}
		if len(words) > 1 {
			hi = uint64(words[1])
		}
	} else {
		var buf [16]byte
		m.FillBytes(buf[:])
		for i := range 8 {
			hi = hi<<8 | uint64(buf[i])
			lo = lo<<8 | uint64(buf[8+i])
		}
	}
	x := Int{hi: int64(hi), lo: lo}
	if v.Sign() < 0 {
		x = x.neg()
		return x, x.hi < 0 || x.IsZero()
	}
	return x, x.hi >= 0
}

func (x Int) neg() Int {
	lo, borrow := bits.Sub64(0, x.lo, 0)
	return Int{hi: -x.hi - int64(borrow), lo: lo}
}

// String returns the decimal form.
func (x Int) String() string { return x.Big().String() }

// Abs returns |x| as an unsigned magnitude (hi, lo); |Min| is 2¹²⁷.
func (x Int) Abs() (hi, lo uint64) {
	if x.hi < 0 {
		n := x.neg()
		return uint64(n.hi), n.lo
	}
	return uint64(x.hi), x.lo
}

// MulU64 returns x·m and whether it did not overflow.
func (x Int) MulU64(m uint64) (Int, bool) {
	hi, lo := x.Abs()
	h1, l1 := bits.Mul64(lo, m)
	h2, l2 := bits.Mul64(hi, m)
	top, carry := bits.Add64(h1, l2, 0)
	if h2 != 0 || carry != 0 {
		return Int{}, false
	}
	z := Int{hi: int64(top), lo: l1}
	if x.hi < 0 {
		if top > 1<<63 || (top == 1<<63 && l1 != 0) {
			return Int{}, false
		}
		return z.neg(), true
	}
	return z, top < 1<<63
}

// QuoRemU64 returns the quotient truncated toward zero and the remainder of
// |x| by d > 0.
func (x Int) QuoRemU64(d uint64) (Int, uint64) {
	hi, lo := x.Abs()
	qh, r := hi/d, hi%d
	ql, r := bits.Div64(r, lo, d)
	q := Int{hi: int64(qh), lo: ql}
	if x.hi < 0 {
		q = q.neg()
	}
	return q, r
}
