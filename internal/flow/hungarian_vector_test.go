package flow

import (
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestAssignmentVectorParity(t *testing.T) {
	if !vectorAssignmentAvailable(64) {
		t.Skip("vector assignment unavailable")
	}
	rng := rand.New(rand.NewPCG(37, 923))
	for _, cols := range []int{16, 17, 18, 19, 31, 32, 33, 63, 64, 65} {
		for trial := range 48 {
			rows := 1 + rng.IntN(cols)
			cell := make([]int64, rows*cols)
			scale := int64(1)
			if trial%2 == 1 {
				scale = math.MaxInt64 / int64(8*(rows+cols+1)) / 3
			}
			for k := range cell {
				switch {
				case trial%6 == 0:
					cell[k] = 0
				case rng.IntN(4) == 0:
					cell[k] = math.MaxInt64
				default:
					cell[k] = scale * (rng.Int64N(7) - 3)
				}
			}
			if trial%6 == 1 {
				for j := range cols {
					cell[j] = math.MaxInt64
				}
			}
			want, wantErr := hungarianScalar(cell, rows, cols)
			got, err := hungarianVector(cell, rows, cols)
			if !errors.Is(err, wantErr) || !slices.Equal(got, want) {
				t.Fatalf("%dx%d trial %d: got %v (%v), want %v (%v)", rows, cols, trial, got, err, want, wantErr)
			}
		}
	}
}
