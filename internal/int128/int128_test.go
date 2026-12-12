package int128

import (
	"math"
	"math/big"
	"math/rand/v2"
	"testing"
)

var two127 = new(big.Int).Lsh(big.NewInt(1), 127)

func fits(v *big.Int) bool {
	return v.Cmp(two127) < 0 && v.Cmp(new(big.Int).Neg(two127)) >= 0
}

func samples() []Int {
	edges := []int64{0, 1, -1, math.MaxInt64, math.MinInt64, math.MaxInt64 - 1, math.MinInt64 + 1}
	var out []Int
	for _, hi := range edges {
		for _, lo := range []uint64{0, 1, 1 << 63, math.MaxUint64, math.MaxUint64 - 1} {
			out = append(out, FromParts(hi, lo))
		}
	}
	rng := rand.New(rand.NewPCG(7, 11))
	for range 200 {
		out = append(out, FromParts(int64(rng.Uint64()), rng.Uint64()), From64(int64(rng.Uint64())))
	}
	return out
}

func TestArithmeticAgainstBig(t *testing.T) {
	values := samples()
	for _, x := range values {
		bx := x.Big()
		if back, ok := FromBig(bx); !ok || back != x {
			t.Fatalf("round trip %v", bx)
		}
		if v, ok := x.Int64(); ok != bx.IsInt64() || (ok && v != bx.Int64()) {
			t.Fatalf("Int64 %v", bx)
		}
		if x.Sign() != bx.Sign() {
			t.Fatalf("Sign %v", bx)
		}
		for _, y := range values {
			by := y.Big()
			sum := new(big.Int).Add(bx, by)
			if got, ok := x.Add(y); ok != fits(sum) || (ok && got.Big().Cmp(sum) != 0) {
				t.Fatalf("%v + %v", bx, by)
			}
			diff := new(big.Int).Sub(bx, by)
			if got, ok := x.Sub(y); ok != fits(diff) || (ok && got.Big().Cmp(diff) != 0) {
				t.Fatalf("%v - %v", bx, by)
			}
			if x.Cmp(y) != bx.Cmp(by) || x.Less(y) != (bx.Cmp(by) < 0) {
				t.Fatalf("cmp %v %v", bx, by)
			}
		}
	}
}

func TestMul64AgainstBig(t *testing.T) {
	edges := []int64{0, 1, -1, 2, -2, math.MaxInt64, math.MinInt64, math.MinInt64 + 1, 1 << 32, -(1 << 32)}
	rng := rand.New(rand.NewPCG(3, 5))
	for range 500 {
		edges = append(edges, int64(rng.Uint64()))
	}
	for _, a := range edges {
		for _, b := range edges {
			want := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
			if got := Mul64(a, b).Big(); got.Cmp(want) != 0 {
				t.Fatalf("%d * %d = %v, want %v", a, b, got, want)
			}
		}
	}
}

func TestFromBigRejectsWide(t *testing.T) {
	for _, v := range []*big.Int{two127, new(big.Int).Sub(new(big.Int).Neg(two127), big.NewInt(1)), new(big.Int).Lsh(big.NewInt(1), 200)} {
		if _, ok := FromBig(v); ok {
			t.Fatalf("accepted %v", v)
		}
	}
	if x, ok := FromBig(new(big.Int).Neg(two127)); !ok || x != Min {
		t.Fatal("rejected -2^127")
	}
}

func TestMulU64AndQuoRemU64AgainstBig(t *testing.T) {
	ms := []uint64{1, 2, 3, 1 << 32, 1<<63 - 1, 1 << 63, math.MaxUint64}
	rng := rand.New(rand.NewPCG(1, 2))
	for range 100 {
		ms = append(ms, rng.Uint64(), rng.Uint64()>>rng.IntN(64)|1)
	}
	for _, x := range samples() {
		bx := x.Big()
		for _, m := range ms {
			bm := new(big.Int).SetUint64(m)
			want := new(big.Int).Mul(bx, bm)
			if got, ok := x.MulU64(m); ok != fits(want) || (ok && got.Big().Cmp(want) != 0) {
				t.Fatalf("%v * %d", bx, m)
			}
			q, r := x.QuoRemU64(m)
			wq, wr := new(big.Int).QuoRem(bx, bm, new(big.Int))
			if q.Big().Cmp(wq) != 0 || new(big.Int).SetUint64(r).Cmp(wr.Abs(wr)) != 0 {
				t.Fatalf("%v / %d", bx, m)
			}
		}
	}
}
