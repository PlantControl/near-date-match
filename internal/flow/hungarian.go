package flow

import (
	"math"

	"github.com/PlantControl/near-date-match/internal/int128"
)

// hungarian solves a rows ≤ cols assignment by shortest augmenting paths
// over a dense matrix, one row at a time, with row and column potentials
// (Jonker–Volgenant style, no heap). cell holds row-major costs, forbidden
// as math.MaxInt64. Every potential and label is a shortest-path length
// over at most rows+cols edges, so |value| < 2(rows+cols)·C; the caller
// keeps 8(rows+cols)·C within int64.
func hungarian(cell []int64, rows, cols int) ([]int, error) {
	if vectorAssignmentAvailable(cols) {
		return hungarianVector(cell, rows, cols)
	}
	return hungarianScalar(cell, rows, cols)
}

func hungarianScalar(cell []int64, rows, cols int) ([]int, error) {
	const inf = math.MaxInt64
	u := make([]int64, rows+1)
	v := make([]int64, cols+1)
	owner := make([]int, cols+1) // 1-based row matched to column j, 0 if free
	way := make([]int, cols+1)
	minv := make([]int64, cols+1)
	used := make([]bool, cols+1)
	for i := 1; i <= rows; i++ {
		owner[0] = i
		j0 := 0
		for j := range minv {
			minv[j], used[j] = inf, false
		}
		for {
			used[j0] = true
			i0 := owner[j0]
			row := cell[(i0-1)*cols : i0*cols]
			ui := u[i0]
			delta, j1 := int64(inf), 0
			for j := 1; j <= cols; j++ {
				if used[j] {
					continue
				}
				if c := row[j-1]; c != inf {
					if cur := c - ui - v[j]; cur < minv[j] {
						minv[j], way[j] = cur, j0
					}
				}
				if minv[j] < delta {
					delta, j1 = minv[j], j
				}
			}
			if delta == inf {
				return nil, ErrInfeasible
			}
			for j := 0; j <= cols; j++ {
				if used[j] {
					u[owner[j]] += delta
					v[j] -= delta
				} else if minv[j] != inf {
					minv[j] -= delta
				}
			}
			j0 = j1
			if owner[j0] == 0 {
				break
			}
		}
		for j0 != 0 {
			j1 := way[j0]
			owner[j0] = owner[j1]
			j0 = j1
		}
	}
	columns := make([]int, rows)
	for j := 1; j <= cols; j++ {
		if owner[j] != 0 {
			columns[owner[j]-1] = j - 1
		}
	}
	return columns, nil
}

// denseAssignment returns the assignment from hungarian, or ok false when the
// matrix is wider than tall in rows or its costs exceed the proven bound.
func denseAssignment(costs [][]int64, allowed func(row, col int) bool) (Assignment, bool, error) {
	rows, cols := len(costs), len(costs[0])
	if rows > cols {
		return Assignment{}, false, nil
	}
	var maxCost uint64
	cell := make([]int64, rows*cols)
	for i, row := range costs {
		for j, c := range row {
			if allowed != nil && !allowed(i, j) {
				cell[i*cols+j] = math.MaxInt64
				continue
			}
			cell[i*cols+j] = c
			maxCost = max(maxCost, absolute(c))
		}
	}
	if maxCost > math.MaxInt64/uint64(8*(rows+cols+1)) {
		return Assignment{}, false, nil
	}
	columns, err := hungarian(cell, rows, cols)
	if err != nil {
		return Assignment{}, true, err
	}
	var c checked
	var cost int128.Int
	for i, j := range columns {
		cost = c.add(cost, int128.From64(costs[i][j]))
	}
	if c.overflow {
		return Assignment{}, true, ErrOverflow
	}
	return Assignment{Cost: cost, Columns: columns}, true, nil
}
