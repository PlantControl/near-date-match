package flow

import (
	"errors"
	"math"
	"math/big"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

func certify(t *testing.T, balances []int64, arcs []Arc, s Solution) *big.Int {
	t.Helper()
	if len(s.Flows) != len(arcs) || len(s.Potentials) != len(balances) {
		t.Fatalf("solution shape %d/%d", len(s.Flows), len(s.Potentials))
	}
	net := make([]*big.Int, len(balances))
	for i := range net {
		net[i] = new(big.Int)
	}
	objective := new(big.Int)
	for i, a := range arcs {
		f := s.Flows[i]
		if f < a.Lower || f > a.Capacity {
			t.Fatalf("arc %d flow %d outside [%d,%d]", i, f, a.Lower, a.Capacity)
		}
		bf := big.NewInt(f)
		net[a.Tail].Add(net[a.Tail], bf)
		net[a.Head].Sub(net[a.Head], bf)
		objective.Add(objective, new(big.Int).Mul(bf, big.NewInt(a.Cost)))
		reduced := new(big.Int).Add(big.NewInt(a.Cost), s.Potentials[a.Tail].Big())
		reduced.Sub(reduced, s.Potentials[a.Head].Big())
		if (f < a.Capacity && reduced.Sign() < 0) || (f > a.Lower && reduced.Sign() > 0) {
			t.Fatalf("arc %d violates reduced-cost optimality", i)
		}
	}
	for i, b := range balances {
		if net[i].Cmp(big.NewInt(b)) != 0 {
			t.Fatalf("node %d net %v, balance %d", i, net[i], b)
		}
	}
	if objective.Cmp(s.Cost.Big()) != 0 {
		t.Fatalf("cost %v, recomputed %v", s.Cost, objective)
	}
	return objective
}

func TestLaterAugmentationReroutesEarlierChoice(t *testing.T) {
	var arcs []Arc
	for _, a := range [][3]int{{0, 2, 0}, {0, 3, 1}, {1, 2, 0}, {1, 3, 10}} {
		arcs = append(arcs, Arc{Tail: a[0], Head: a[1], Capacity: 1, Cost: int64(a[2])})
	}
	s, err := MinCostFlow([]int64{1, 1, -1, -1}, arcs)
	if err != nil {
		t.Fatal(err)
	}
	if s.Cost.String() != "1" || !slices.Equal(s.Flows, []int64{0, 1, 1, 0}) {
		t.Fatalf("got %v %v", s.Cost, s.Flows)
	}
}

func TestReportsObjectiveOverflow(t *testing.T) {
	arc := Arc{Capacity: math.MaxInt64, Cost: math.MinInt64}
	if _, err := MinCostFlow([]int64{0}, []Arc{arc, arc, arc}); !errors.Is(err, ErrOverflow) {
		t.Fatalf("got %v", err)
	}
}

func TestLowerBoundsMultiarcsAndDisconnectedNegativeCycles(t *testing.T) {
	balances := []int64{1, -1, 0, 0}
	arcs := []Arc{
		{0, 1, 1, 1, 4}, {0, 1, 0, 3, -1}, {1, 0, 0, 2, 2},
		{2, 3, 0, 3, -6}, {3, 2, 0, 2, 1}, {3, 3, 0, 5, -4},
		{0, 0, 2, 3, 5},
	}
	s, err := MinCostFlow(balances, arcs)
	if err != nil {
		t.Fatal(err)
	}
	if certify(t, balances, arcs, s).Int64() != -16 || !slices.Equal(s.Flows, []int64{1, 0, 0, 2, 2, 5, 2}) {
		t.Fatalf("got %v %v", s.Cost, s.Flows)
	}
}

func TestLargeIntegerCostsCapacitiesAndBalances(t *testing.T) {
	const hi, lo = math.MaxInt64, math.MinInt64
	mul := func(a, b int64) *big.Int { return new(big.Int).Mul(big.NewInt(a), big.NewInt(b)) }
	cases := []struct {
		balances []int64
		arcs     []Arc
		want     *big.Int
	}{
		{[]int64{hi, -hi}, []Arc{{0, 1, 0, hi, hi}}, mul(hi, hi)},
		{[]int64{0}, []Arc{{0, 0, 0, hi, lo}}, mul(hi, lo)},
		{[]int64{hi, 1, lo}, []Arc{{0, 2, 0, hi, lo}, {1, 2, 0, 1, hi}}, new(big.Int).Add(mul(hi, lo), big.NewInt(hi))},
		{[]int64{1, 0, -1}, []Arc{{0, 1, 0, 2, hi}, {1, 2, 0, 2, hi}}, mul(2, hi)},
	}
	for _, c := range cases {
		s, err := MinCostFlow(c.balances, c.arcs)
		if err != nil {
			t.Fatal(err)
		}
		if got := certify(t, c.balances, c.arcs, s); got.Cmp(c.want) != 0 {
			t.Fatalf("cost %v, want %v", got, c.want)
		}
	}
}

func TestEmptyInfeasibleAndInvalid(t *testing.T) {
	for _, b := range [][]int64{nil, {0}} {
		if s, err := MinCostFlow(b, nil); err != nil || !s.Cost.IsZero() {
			t.Fatalf("empty: %v", err)
		}
	}
	if _, err := MinCostFlow([]int64{2, -2}, []Arc{{0, 1, 0, 1, 0}}); !errors.Is(err, ErrInfeasible) {
		t.Fatalf("got %v", err)
	}
	if _, err := MinCostFlow([]int64{0, 0}, []Arc{{0, 1, 1, 1, 0}}); !errors.Is(err, ErrInfeasible) {
		t.Fatalf("got %v", err)
	}
	invalid := []struct {
		balances []int64
		arcs     []Arc
		reason   string
	}{
		{[]int64{1}, nil, "balances must sum to zero"},
		{[]int64{0}, []Arc{{0, 1, 0, 0, 0}}, "arc endpoint outside balances"},
		{[]int64{0}, []Arc{{-1, 0, 0, 0, 0}}, "arc endpoint outside balances"},
		{[]int64{0}, []Arc{{0, 0, 0, -1, 0}}, "require 0 <= lower <= capacity"},
		{[]int64{0}, []Arc{{0, 0, -1, 1, 0}}, "require 0 <= lower <= capacity"},
		{[]int64{0}, []Arc{{0, 0, 2, 1, 0}}, "require 0 <= lower <= capacity"},
	}
	for _, c := range invalid {
		_, err := MinCostFlow(c.balances, c.arcs)
		var invalid *InvalidError
		if !errors.As(err, &invalid) || invalid.Reason != c.reason {
			t.Fatalf("got %v, want %q", err, c.reason)
		}
	}
}

// bruteForce enumerates every integer flow within bounds.
func bruteForce(balances []int64, arcs []Arc) (*big.Int, bool) {
	flows := make([]int64, len(arcs))
	var best *big.Int
	var walk func(int)
	walk = func(i int) {
		if i == len(arcs) {
			net := make([]int64, len(balances))
			cost := new(big.Int)
			for j, a := range arcs {
				net[a.Tail] += flows[j]
				net[a.Head] -= flows[j]
				cost.Add(cost, big.NewInt(flows[j]*a.Cost))
			}
			if slices.Equal(net, balances) && (best == nil || cost.Cmp(best) < 0) {
				best = cost
			}
			return
		}
		for f := arcs[i].Lower; f <= arcs[i].Capacity; f++ {
			flows[i] = f
			walk(i + 1)
		}
	}
	walk(0)
	return best, best != nil
}

func TestRandomAgainstBruteForce(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261105, 1))
	for trial := range 3000 {
		nodes := 1 + rng.IntN(4)
		balances := make([]int64, nodes)
		for i := range nodes - 1 {
			balances[i] = int64(rng.IntN(5) - 2)
			balances[nodes-1] -= balances[i]
		}
		arcs := make([]Arc, rng.IntN(6))
		for i := range arcs {
			capacity := int64(rng.IntN(4))
			arcs[i] = Arc{
				Tail: rng.IntN(nodes), Head: rng.IntN(nodes),
				Lower: int64(rng.IntN(int(capacity) + 1)), Capacity: capacity,
				Cost: int64(rng.IntN(13) - 6),
			}
			if rng.IntN(3) > 0 {
				arcs[i].Lower = 0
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
			t.Fatalf("trial %d: cost %v, brute force %v", trial, got, want)
		}
	}
}

func solveBoth(t *testing.T, balances []int64, arcs []Arc) (Solution, error) {
	t.Helper()
	narrow, errNarrow := MinCostFlow(balances, arcs)
	forceWide = true
	wide, errWide := MinCostFlow(balances, arcs)
	forceWide = false
	if !errors.Is(errNarrow, errWide) && (errNarrow == nil || errWide == nil || errNarrow.Error() != errWide.Error()) {
		t.Fatalf("errors differ: %v vs %v", errNarrow, errWide)
	}
	if narrow.Cost != wide.Cost || !slices.Equal(narrow.Flows, wide.Flows) || !slices.Equal(narrow.Potentials, wide.Potentials) {
		t.Fatalf("kernels differ")
	}
	return narrow, errNarrow
}

func TestNarrowKernelMatchesWide(t *testing.T) {
	for _, f := range fixtures(t) {
		solveBoth(t, f.balances, f.arcs)
	}
	rng := rand.New(rand.NewPCG(99, 3))
	for range 2000 {
		nodes := 1 + rng.IntN(30)
		balances := make([]int64, nodes)
		for i := range nodes - 1 {
			balances[i] = int64(rng.IntN(41) - 20)
			balances[nodes-1] -= balances[i]
		}
		arcs := make([]Arc, rng.IntN(5*nodes))
		costLimit := []int64{10, 1 << 20, math.MaxInt64 / 512, math.MaxInt64}[rng.IntN(4)]
		for i := range arcs {
			capacity := int64(rng.IntN(25))
			arcs[i] = Arc{
				Tail: rng.IntN(nodes), Head: rng.IntN(nodes), Capacity: capacity,
				Cost: rng.Int64N(costLimit) - rng.Int64N(costLimit),
			}
			if rng.IntN(5) == 0 {
				arcs[i].Lower = int64(rng.IntN(int(capacity) + 1))
			}
		}
		s, err := solveBoth(t, balances, arcs)
		if err == nil {
			certify(t, balances, arcs, s)
		}
	}
}

func TestDAGStartsAtLowerBounds(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261106, 11))
	for trial := range 3000 {
		nodes := 2 + rng.IntN(4)
		balances := make([]int64, nodes)
		for i := range nodes - 1 {
			balances[i] = int64(rng.IntN(5) - 2)
			balances[nodes-1] -= balances[i]
		}
		arcs := make([]Arc, 1+rng.IntN(5))
		for i := range arcs {
			tail := rng.IntN(nodes - 1)
			capacity := int64(1 + rng.IntN(3))
			arcs[i] = Arc{Tail: tail, Head: tail + 1 + rng.IntN(nodes-1-tail), Capacity: capacity, Cost: int64(rng.IntN(13) - 8)}
			if rng.IntN(4) == 0 {
				arcs[i].Lower = int64(rng.IntN(int(capacity) + 1))
			}
		}
		arcs[0].Cost, arcs[0].Lower = -5, 0
		p, err := newPlan(balances, arcs)
		if err != nil || p.base == nil {
			t.Fatalf("trial %d: DAG plan not potential-initialized (%v)", trial, err)
		}
		want, feasible := bruteForce(balances, arcs)
		s, err := solveBoth(t, balances, arcs)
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
			t.Fatalf("trial %d: cost %v, brute force %v", trial, got, want)
		}
	}
}

func TestAssignmentFlowPhasesBoundedByRows(t *testing.T) {
	for _, f := range fixtures(t) {
		if !strings.HasPrefix(f.name, "assignment-") {
			continue
		}
		rows := int64(0)
		for _, b := range f.balances {
			rows += max(b, 0)
		}
		phases := int64(0)
		onPhase = func() { phases++ }
		_, err := MinCostFlow(f.balances, f.arcs)
		onPhase = nil
		if err != nil {
			t.Fatal(err)
		}
		if phases > rows {
			t.Fatalf("%s: %d shortest-path phases for %d rows", f.name, phases, rows)
		}
	}
}
