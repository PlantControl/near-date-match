//go:build !amd64 || !goexperiment.simd

package flow

func vectorAssignmentAvailable(cols int) bool { return false }

func hungarianVector(cell []int64, rows, cols int) ([]int, error) {
	return hungarianScalar(cell, rows, cols)
}
