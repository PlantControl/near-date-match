//go:build goexperiment.simd

package flow

import (
	"math"
	"simd/archsimd"
)

func vectorAssignmentAvailable(cols int) bool {
	return cols >= 16 && archsimd.X86.AVX2()
}

func hungarianVector(cell []int64, rows, cols int) ([]int, error) {
	u := make([]int64, rows+1)
	v := make([]int64, cols+1)
	owner := make([]int, cols+1)
	way := make([]int64, cols+1)
	label := make([]int64, cols+1)
	visited := make([]int, rows)
	entered := make([]int64, rows)
	for i := 1; i <= rows; i++ {
		owner[0] = i
		j := 0
		distance := int64(0)
		for k := range label {
			label[k] = math.MaxInt64
		}
		n := 0
		for {
			visited[n], entered[n] = j, distance
			n++
			label[j] = math.MinInt64
			r := owner[j]
			row := cell[(r-1)*cols : r*cols]
			distance, j = relaxAssignment(row, v[1:], label[1:], way[1:], distance-u[r], j)
			if distance == math.MaxInt64 {
				return nil, ErrInfeasible
			}
			if owner[j] == 0 {
				break
			}
		}
		// Labels include the cumulative delta. A visited column accrues only the
		// potential changes between entering the tree and reaching the free column.
		for k, col := range visited[:n] {
			delta := distance - entered[k]
			u[owner[col]] += delta
			v[col] -= delta
		}
		for j != 0 {
			prev := int(way[j])
			owner[j] = owner[prev]
			j = prev
		}
	}
	columns := make([]int, rows)
	for j, r := range owner[1:] {
		if r != 0 {
			columns[r-1] = j
		}
	}
	return columns, nil
}

func relaxAssignment(row, v, label, way []int64, offset int64, predecessor int) (int64, int) {
	inf := archsimd.BroadcastInt64x4(math.MaxInt64)
	visited := archsimd.BroadcastInt64x4(math.MinInt64)
	shift := archsimd.BroadcastInt64x4(offset)
	parent := archsimd.BroadcastInt64x4(int64(predecessor))
	column := archsimd.LoadInt64x4Array(&[4]int64{1, 2, 3, 4})
	step := archsimd.BroadcastInt64x4(4)
	minimum := inf
	minColumn := column
	j := 0
	for ; j+4 <= len(row); j += 4 {
		cost := archsimd.LoadInt64x4(row[j:])
		old := archsimd.LoadInt64x4(label[j:])
		candidate := cost.Sub(archsimd.LoadInt64x4(v[j:])).Add(shift)
		improves := candidate.Less(old).And(cost.NotEqual(inf))
		value := candidate.IfElse(improves, old)
		value.Store(label[j:])
		parent.IfElse(improves, archsimd.LoadInt64x4(way[j:])).Store(way[j:])
		best := value.Less(minimum).And(value.NotEqual(visited))
		minimum = value.IfElse(best, minimum)
		minColumn = column.IfElse(best, minColumn)
		column = column.Add(step)
	}
	var lows, indices [4]int64
	minimum.StoreArray(&lows)
	minColumn.StoreArray(&indices)
	best, index := int64(math.MaxInt64), 0
	for k, x := range lows {
		if x < best || x == best && int(indices[k]) < index {
			best, index = x, int(indices[k])
		}
	}
	for ; j < len(row); j++ {
		if label[j] == math.MinInt64 {
			continue
		}
		if c := row[j]; c != math.MaxInt64 {
			if cur := c - v[j] + offset; cur < label[j] {
				label[j], way[j] = cur, int64(predecessor)
			}
		}
		if label[j] < best {
			best, index = label[j], j+1
		}
	}
	return best, index
}
