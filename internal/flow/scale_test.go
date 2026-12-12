package flow

import (
	"fmt"
	"math/rand/v2"
	"testing"
)

// The generators mirror the distributions in benchmarks/native/compare_highs.py
// with Go's PCG stream, so sizes beyond the committed fixtures are cheap to
// sweep. The inputs differ from the Python ones value for value.

func randRange(rng *rand.Rand, lo, hi int64) int64 { return lo + rng.Int64N(hi-lo+1) }

func scaledFlow(rng *rand.Rand, nodes int) ([]int64, []Arc) {
	balances := make([]int64, nodes)
	var arcs []Arc
	for tail := range nodes {
		heads := []int{(tail + 1) % nodes, rng.IntN(nodes), rng.IntN(nodes), rng.IntN(nodes)}
		for _, head := range heads {
			capacity := randRange(rng, 1, 20)
			lower := randRange(rng, 0, min(capacity, 3))
			witness := randRange(rng, lower, capacity)
			arcs = append(arcs, Arc{Tail: tail, Head: head, Lower: lower, Capacity: capacity, Cost: randRange(rng, -30, 30)})
			balances[tail] += witness
			balances[head] -= witness
		}
	}
	return balances, arcs
}

func scaledAssignment(rng *rand.Rand, rows int) ([][]int64, func(int, int) bool) {
	cols := rows + max(2, rows/4)
	costs := make([][]int64, rows)
	allowed := make([][]bool, rows)
	for i := range rows {
		costs[i] = make([]int64, cols)
		allowed[i] = make([]bool, cols)
		for j := range cols {
			if i == j || rng.IntN(4) != 0 {
				costs[i][j] = randRange(rng, -100, 100)
				allowed[i][j] = true
			}
		}
	}
	return costs, func(i, j int) bool { return allowed[i][j] }
}

func scaledInventory(rng *rand.Rand, periods int) Inventory {
	in := Inventory{InitialStock: 3, TerminalMin: 2}
	for range periods {
		d := randRange(rng, 3, 16)
		in.Demand = append(in.Demand, d)
		in.OrderCapacity = append(in.OrderCapacity, d+randRange(rng, 2, 16))
		in.OrderCost = append(in.OrderCost, randRange(rng, -2, 30))
		in.StockCapacity = append(in.StockCapacity, randRange(rng, 8, 24))
		in.HoldingCost = append(in.HoldingCost, randRange(rng, -1, 5))
	}
	return in
}

func seeded(kind string, size int) *rand.Rand {
	return rand.New(rand.NewPCG(20261106, uint64(len(kind))<<32|uint64(size)))
}

func BenchmarkScaling(b *testing.B) {
	for _, n := range []int{128, 256, 512, 1024, 2048} {
		balances, arcs := scaledFlow(seeded("flow", n), n)
		b.Run(fmt.Sprintf("flow-%d", n), func(b *testing.B) {
			for b.Loop() {
				if _, err := MinCostFlow(balances, arcs); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
	for _, n := range []int{48, 96, 192, 384} {
		costs, allowed := scaledAssignment(seeded("assignment", n), n)
		b.Run(fmt.Sprintf("assignment-%d", n), func(b *testing.B) {
			for b.Loop() {
				if _, err := MinCostAssignment(costs, allowed); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
	for _, n := range []int{288, 576, 1152, 2304, 4608} {
		in := scaledInventory(seeded("inventory", n), n)
		b.Run(fmt.Sprintf("inventory-%d", n), func(b *testing.B) {
			for b.Loop() {
				if _, err := PlanInventory(in); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
