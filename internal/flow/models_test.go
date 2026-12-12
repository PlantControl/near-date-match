package flow

import (
	"errors"
	"math"
	"math/big"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/PlantControl/near-date-match/internal/int128"
)

// The cases below are ported from the Python package's oracle tests.

func TestExhaustiveWitnessBalancedNetworks(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261105, 7))
	for trial := range 320 {
		nodes := 1 + rng.IntN(4)
		arcs := make([]Arc, rng.IntN(8))
		for i := range arcs {
			capacity := int64(rng.IntN(4))
			arcs[i] = Arc{Tail: rng.IntN(nodes), Head: rng.IntN(nodes), Capacity: capacity,
				Cost: int64(rng.IntN(11) - 5), Lower: int64(rng.IntN(int(capacity) + 1))}
		}
		balances := make([]int64, nodes)
		if trial%3 == 0 {
			for i := range nodes - 1 {
				balances[i] = int64(rng.IntN(7) - 3)
				balances[nodes-1] -= balances[i]
			}
		} else {
			for _, a := range arcs {
				f := a.Lower + rng.Int64N(a.Capacity-a.Lower+1)
				balances[a.Tail] += f
				balances[a.Head] -= f
			}
		}
		want, feasible := bruteForce(balances, arcs)
		s, err := MinCostFlow(balances, arcs)
		if !feasible {
			if !errors.Is(err, ErrInfeasible) {
				t.Fatalf("trial %d: want infeasible, got %v", trial, err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("trial %d: %v", trial, err)
		}
		if got := certify(t, balances, arcs, s); got.Cmp(want) != 0 {
			t.Fatalf("trial %d: cost %v, want %v", trial, got, want)
		}
		if ok, err := Verify(balances, arcs, s); !ok || err != nil {
			t.Fatalf("trial %d: Verify rejected an optimum: %v", trial, err)
		}
	}
}

func TestVerifyRejectsTamperingAndSuboptimalFlow(t *testing.T) {
	balances := []int64{1, -1}
	arcs := []Arc{{0, 1, 0, 2, 7}, {0, 1, 0, 2, 11}}
	s, err := MinCostFlow(balances, arcs)
	if err != nil || s.Cost.String() != "7" {
		t.Fatalf("got %v %v", s.Cost, err)
	}
	if ok, _ := Verify(balances, arcs, s); !ok {
		t.Fatal("rejected the optimum")
	}
	cost := func(v int64) Solution {
		c := s
		c.Cost = int128.From64(v)
		return c
	}
	flows := func(c Solution, f ...int64) Solution { c.Flows = f; return c }
	for i, bad := range []Solution{
		cost(8),
		flows(cost(0), 0, 0),
		flows(cost(21), 3, 0),
		flows(cost(11), 0, 1),
		{Cost: s.Cost, Flows: s.Flows, Potentials: []int128.Int{{}, {}}},
		{Cost: s.Cost, Flows: s.Flows[:1], Potentials: s.Potentials},
	} {
		if ok, err := Verify(balances, arcs, bad); ok || err != nil {
			t.Fatalf("case %d accepted (err %v)", i, err)
		}
	}
	if _, err := Verify([]int64{1}, nil, s); err == nil {
		t.Fatal("malformed model accepted")
	}
}

func TestDeterministicTiedOptima(t *testing.T) {
	balances := []int64{1, -1}
	arcs := []Arc{{0, 1, 0, 1, 0}, {0, 1, 0, 1, 0}}
	first, _ := MinCostFlow(balances, arcs)
	for range 4 {
		again, _ := MinCostFlow(balances, arcs)
		if !slices.Equal(first.Flows, again.Flows) || !slices.Equal(first.Potentials, again.Potentials) {
			t.Fatal("tied optimum changed between runs")
		}
	}
}

func permutationsOf(cols, k int, visit func([]int)) {
	used := make([]bool, cols)
	chosen := make([]int, 0, k)
	var walk func()
	walk = func() {
		if len(chosen) == k {
			visit(chosen)
			return
		}
		for c := range cols {
			if !used[c] {
				used[c] = true
				chosen = append(chosen, c)
				walk()
				chosen = chosen[:len(chosen)-1]
				used[c] = false
			}
		}
	}
	walk()
}

func checkAssignment(t *testing.T, costs [][]int64, allowed func(int, int) bool, a Assignment) *big.Int {
	t.Helper()
	if len(a.Columns) != len(costs) {
		t.Fatalf("%d columns for %d rows", len(a.Columns), len(costs))
	}
	seen := map[int]bool{}
	total := new(big.Int)
	for i, c := range a.Columns {
		if seen[c] || c < 0 || c >= len(costs[i]) || (allowed != nil && !allowed(i, c)) {
			t.Fatalf("invalid column %d for row %d", c, i)
		}
		seen[c] = true
		total.Add(total, big.NewInt(costs[i][c]))
	}
	if total.Cmp(a.Cost.Big()) != 0 {
		t.Fatalf("cost %v, recomputed %v", a.Cost, total)
	}
	return total
}

func TestExhaustiveRectangularAssignments(t *testing.T) {
	rng := rand.New(rand.NewPCG(11052026, 1))
	for trial := range 160 {
		rows, cols := rng.IntN(5), rng.IntN(6)
		costs := make([][]int64, rows)
		forbidden := make([][]bool, rows)
		for i := range rows {
			costs[i], forbidden[i] = make([]int64, cols), make([]bool, cols)
			for j := range cols {
				costs[i][j], forbidden[i][j] = int64(rng.IntN(17)-8), rng.IntN(4) == 0
			}
		}
		allowed := func(i, j int) bool { return !forbidden[i][j] }
		var best *big.Int
		if rows <= cols {
			permutationsOf(cols, rows, func(columns []int) {
				sum := new(big.Int)
				for i, c := range columns {
					if forbidden[i][c] {
						return
					}
					sum.Add(sum, big.NewInt(costs[i][c]))
				}
				if best == nil || sum.Cmp(best) < 0 {
					best = sum
				}
			})
		}
		if rows == 0 {
			best = new(big.Int)
		}
		a, err := MinCostAssignment(costs, allowed)
		if best == nil {
			if !errors.Is(err, ErrInfeasible) {
				t.Fatalf("trial %d: want infeasible, got %v", trial, err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("trial %d: %v", trial, err)
		}
		if got := checkAssignment(t, costs, allowed, a); got.Cmp(best) != 0 {
			t.Fatalf("trial %d: cost %v, want %v", trial, got, best)
		}
	}
}

func TestAssignmentEdgeCases(t *testing.T) {
	if a, err := MinCostAssignment(nil, nil); err != nil || len(a.Columns) != 0 || !a.Cost.IsZero() {
		t.Fatalf("empty: %v %v", a, err)
	}
	if _, err := MinCostAssignment([][]int64{{}}, nil); !errors.Is(err, ErrInfeasible) {
		t.Fatalf("no columns: %v", err)
	}
	leftOnly := func(_, j int) bool { return j == 0 }
	if _, err := MinCostAssignment([][]int64{{0, 0}, {1, 0}}, leftOnly); !errors.Is(err, ErrInfeasible) {
		t.Fatalf("shared column: %v", err)
	}
	diagonal := func(i, j int) bool { return i == j }
	costs := [][]int64{{math.MinInt64, 0}, {0, math.MinInt64}}
	a, err := MinCostAssignment(costs, diagonal)
	if err != nil {
		t.Fatal(err)
	}
	if want := new(big.Int).Mul(big.NewInt(2), big.NewInt(math.MinInt64)); checkAssignment(t, costs, diagonal, a).Cmp(want) != 0 {
		t.Fatalf("cost %v", a.Cost)
	}
	ties := [][]int64{{1, 1, 1}, {1, 1, 1}}
	first, _ := MinCostAssignment(ties, nil)
	for range 4 {
		if again, _ := MinCostAssignment(ties, nil); !slices.Equal(first.Columns, again.Columns) {
			t.Fatal("tied assignment changed between runs")
		}
	}
	var invalid *InvalidError
	if _, err := MinCostAssignment([][]int64{{1, 2}, {3}}, nil); !errors.As(err, &invalid) {
		t.Fatalf("ragged: %v", err)
	}
}

func inventoryOracle(in Inventory) (*big.Int, bool) {
	n := len(in.Demand)
	orders := make([]int64, n)
	var best *big.Int
	var walk func(int)
	walk = func(t int) {
		if t == n {
			stock, cost := in.InitialStock, new(big.Int)
			for p := range n {
				stock += orders[p] - in.Demand[p]
				if stock < 0 || stock > in.StockCapacity[p] {
					return
				}
				cost.Add(cost, big.NewInt(orders[p]*in.OrderCost[p]+stock*in.HoldingCost[p]))
			}
			if stock >= in.TerminalMin && (best == nil || cost.Cmp(best) < 0) {
				best = cost
			}
			return
		}
		for q := int64(0); q <= in.OrderCapacity[t]; q++ {
			orders[t] = q
			walk(t + 1)
		}
	}
	walk(0)
	return best, best != nil
}

func checkPlan(t *testing.T, in Inventory, p InventoryPlan) *big.Int {
	t.Helper()
	stock, cost := in.InitialStock, new(big.Int)
	for i := range in.Demand {
		stock += p.Orders[i] - in.Demand[i]
		if p.Stock[i] != stock || p.Orders[i] < 0 || p.Orders[i] > in.OrderCapacity[i] || stock < 0 || stock > in.StockCapacity[i] {
			t.Fatalf("period %d: orders %v stock %v", i, p.Orders, p.Stock)
		}
		cost.Add(cost, new(big.Int).Mul(big.NewInt(p.Orders[i]), big.NewInt(in.OrderCost[i])))
		cost.Add(cost, new(big.Int).Mul(big.NewInt(stock), big.NewInt(in.HoldingCost[i])))
	}
	if stock < in.TerminalMin || cost.Cmp(p.Cost.Big()) != 0 {
		t.Fatalf("final stock %d, cost %v vs %v", stock, p.Cost, cost)
	}
	return cost
}

func TestExhaustiveShortInventoryPlans(t *testing.T) {
	rng := rand.New(rand.NewPCG(256770, 1))
	ints := func(n, lo, hi int) []int64 {
		v := make([]int64, n)
		for i := range v {
			v[i] = int64(lo + rng.IntN(hi-lo+1))
		}
		return v
	}
	for trial := range 200 {
		n := 1 + rng.IntN(5)
		in := Inventory{ints(n, 0, 3), ints(n, 0, 4), ints(n, -5, 6), ints(n, 0, 4), ints(n, -4, 5),
			int64(rng.IntN(4)), int64(rng.IntN(4))}
		want, feasible := inventoryOracle(in)
		p, err := PlanInventory(in)
		if !feasible {
			if !errors.Is(err, ErrInfeasible) {
				t.Fatalf("trial %d: want infeasible, got %v", trial, err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("trial %d: %v", trial, err)
		}
		if got := checkPlan(t, in, p); got.Cmp(want) != 0 {
			t.Fatalf("trial %d: cost %v, want %v", trial, got, want)
		}
	}
}

func TestInventoryEdgeCases(t *testing.T) {
	in := Inventory{[]int64{1, 2}, []int64{4, 4}, []int64{-4, 3}, []int64{3, 1}, []int64{1, 2}, 1, 1}
	p, err := PlanInventory(in)
	if err != nil || checkPlan(t, in, p).Int64() != -7 || !slices.Equal(p.Orders, []int64{3, 0}) || !slices.Equal(p.Stock, []int64{3, 1}) {
		t.Fatalf("got %v %v", p, err)
	}
	in = Inventory{[]int64{0}, []int64{3}, []int64{2}, []int64{3}, []int64{-5}, 0, 0}
	if p, err := PlanInventory(in); err != nil || checkPlan(t, in, p).Int64() != -9 {
		t.Fatalf("got %v %v", p, err)
	}
	if p, err := PlanInventory(Inventory{InitialStock: 3, TerminalMin: 2}); err != nil || !p.Cost.IsZero() {
		t.Fatalf("empty: %v", err)
	}
	if _, err := PlanInventory(Inventory{InitialStock: 2, TerminalMin: 3}); !errors.Is(err, ErrInfeasible) {
		t.Fatalf("empty infeasible: %v", err)
	}
	in = Inventory{[]int64{math.MaxInt64}, []int64{math.MaxInt64}, []int64{math.MinInt64}, []int64{0}, []int64{0}, 0, 0}
	want := new(big.Int).Mul(big.NewInt(math.MaxInt64), big.NewInt(math.MinInt64))
	if p, err := PlanInventory(in); err != nil || checkPlan(t, in, p).Cmp(want) != 0 {
		t.Fatalf("large: %v", err)
	}
	for _, bad := range []Inventory{
		{[]int64{2}, []int64{1}, []int64{0}, []int64{0}, []int64{0}, 0, 0},
		{[]int64{0}, []int64{0}, []int64{0}, []int64{1}, []int64{0}, 2, 0},
		{[]int64{0}, []int64{0}, []int64{0}, []int64{1}, []int64{0}, 0, 1},
	} {
		if _, err := PlanInventory(bad); !errors.Is(err, ErrInfeasible) {
			t.Fatalf("want infeasible, got %v", err)
		}
	}
	ties := Inventory{[]int64{0, 1}, []int64{1, 1}, []int64{1, 1}, []int64{1, 1}, []int64{0, 0}, 0, 0}
	first, _ := PlanInventory(ties)
	for range 4 {
		if again, _ := PlanInventory(ties); !slices.Equal(first.Orders, again.Orders) || !slices.Equal(first.Stock, again.Stock) {
			t.Fatal("tied plan changed between runs")
		}
	}
	var invalid *InvalidError
	for _, bad := range []Inventory{
		{[]int64{1}, nil, []int64{0}, []int64{0}, []int64{0}, 0, 0},
		{[]int64{-1}, []int64{1}, []int64{0}, []int64{0}, []int64{0}, 0, 0},
		{[]int64{0}, []int64{-1}, []int64{0}, []int64{0}, []int64{0}, 0, 0},
		{[]int64{0}, []int64{0}, []int64{0}, []int64{-1}, []int64{0}, 0, 0},
		{[]int64{0}, []int64{0}, []int64{0}, []int64{0}, []int64{0}, -1, 0},
		{[]int64{0}, []int64{0}, []int64{0}, []int64{0}, []int64{0}, 0, -1},
	} {
		if _, err := PlanInventory(bad); !errors.As(err, &invalid) {
			t.Fatalf("want invalid, got %v", err)
		}
	}
	demand := []int64{math.MaxInt64, math.MaxInt64}
	if _, err := PlanInventory(Inventory{demand, demand, []int64{0, 0}, []int64{0, 0}, []int64{0, 0}, 0, 0}); !errors.Is(err, ErrOverflow) {
		t.Fatalf("net horizon overflow: %v", err)
	}
}

func solveAssignmentBoth(t *testing.T, costs [][]int64, allowed func(int, int) bool) (Assignment, error) {
	t.Helper()
	dense, errDense := MinCostAssignment(costs, allowed)
	forceFlowAssignment = true
	viaFlow, errFlow := MinCostAssignment(costs, allowed)
	forceFlowAssignment = false
	if !errors.Is(errDense, errFlow) && (errDense == nil || errFlow == nil || errDense.Error() != errFlow.Error()) {
		t.Fatalf("errors differ: %v vs %v", errDense, errFlow)
	}
	if errDense != nil {
		return dense, errDense
	}
	if dense.Cost != viaFlow.Cost {
		t.Fatalf("dense cost %v, flow cost %v", dense.Cost, viaFlow.Cost)
	}
	seen := map[int]bool{}
	var c checked
	var total int128.Int
	for i, j := range dense.Columns {
		if seen[j] || (allowed != nil && !allowed(i, j)) {
			t.Fatalf("row %d: column %d reused or forbidden", i, j)
		}
		seen[j] = true
		total = c.add(total, int128.From64(costs[i][j]))
	}
	if c.overflow || total != dense.Cost {
		t.Fatalf("reported cost %v, columns cost %v", dense.Cost, total)
	}
	return dense, nil
}

func TestDenseAssignmentMatchesFlow(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261106, 7))
	for trial := range 1500 {
		rows, cols := 1+rng.IntN(12), 1+rng.IntN(14)
		limit := []int64{3, 100, 1 << 40, math.MaxInt64 / int64(8*(rows+cols+1)), math.MaxInt64}[rng.IntN(5)]
		costs := make([][]int64, rows)
		forbid := make([][]bool, rows)
		density := rng.IntN(4)
		for i := range rows {
			costs[i] = make([]int64, cols)
			forbid[i] = make([]bool, cols)
			for j := range cols {
				switch rng.IntN(3) {
				case 0:
					costs[i][j] = limit
				case 1:
					costs[i][j] = -limit
				default:
					costs[i][j] = rng.Int64N(limit) - rng.Int64N(limit)
				}
				forbid[i][j] = rng.IntN(4) < density
			}
		}
		var allowed func(int, int) bool
		if density > 0 {
			allowed = func(i, j int) bool { return !forbid[i][j] }
		}
		if _, err := solveAssignmentBoth(t, costs, allowed); err != nil && !errors.Is(err, ErrInfeasible) && !errors.Is(err, ErrOverflow) {
			t.Fatalf("trial %d: %v", trial, err)
		}
	}
	for _, n := range []int{48, 96} {
		costs, allowed := scaledAssignment(seeded("assignment", n), n)
		if _, err := solveAssignmentBoth(t, costs, allowed); err != nil {
			t.Fatal(err)
		}
	}
}
