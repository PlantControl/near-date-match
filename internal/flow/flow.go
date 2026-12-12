// Package flow solves exact integer minimum-cost flow problems.
package flow

import (
	"errors"

	"github.com/PlantControl/near-date-match/internal/int128"
)

// Arc is a directed arc with inclusive bounds Lower ≤ flow ≤ Capacity and a
// signed unit cost. Tail and Head index the balances slice.
type Arc struct {
	Tail, Head      int
	Lower, Capacity int64
	Cost            int64
}

// Solution is an optimal flow with a reduced-cost certificate: for every arc,
// Cost + Potentials[Tail] - Potentials[Head] is nonnegative when the flow is
// below Capacity and nonpositive when it is above Lower.
type Solution struct {
	Cost       int128.Int
	Flows      []int64 // in arc order
	Potentials []int128.Int
}

var (
	// ErrInfeasible reports a valid model with no feasible flow.
	ErrInfeasible = errors.New("min-cost flow is infeasible")
	// ErrOverflow reports arithmetic beyond the exact 128-bit range.
	ErrOverflow = errors.New("flow arithmetic exceeded its exact integer range")
	// ErrInternal reports a violated solver invariant.
	ErrInternal = errors.New("min-cost flow invariant failed")
)

// InvalidError reports a malformed model.
type InvalidError struct{ Reason string }

func (e *InvalidError) Error() string { return e.Reason }

// MinCostFlow minimizes total arc cost subject to arc bounds and net-outflow
// balances (positive supply, negative demand). Parallel arcs and self-loops
// are allowed. It returns ErrInfeasible for a valid model with no feasible
// flow, *InvalidError for a malformed model, and ErrOverflow when exact
// 128-bit arithmetic is insufficient.
func MinCostFlow(balances []int64, arcs []Arc) (Solution, error) {
	p, err := newPlan(balances, arcs)
	if err != nil {
		return Solution{}, err
	}
	var (
		potential []int128.Int
		residual  func(position int32) (int64, bool)
	)
	if p.narrow() {
		g, positions := newNetwork64(p)
		pot, err := g.augment(p.source(), p.sink())
		if err != nil {
			return Solution{}, err
		}
		potential = make([]int128.Int, len(pot))
		for i, v := range pot {
			potential[i] = int128.From64(v)
		}
		residual = func(e int32) (int64, bool) { return g.edges[positions[e]].capacity, true }
	} else {
		g, positions := newNetwork128(p)
		pot, err := g.augment(p.source(), p.sink(), p.unsent)
		if err != nil {
			return Solution{}, err
		}
		potential = pot
		residual = func(e int32) (int64, bool) { return g.edges[positions[e]].capacity.Int64() }
	}

	var c checked
	var cost int128.Int
	flows := make([]int64, len(arcs))
	for i, a := range arcs {
		flow := p.initial[i]
		if a.Tail != a.Head {
			r, ok := residual(int32(i))
			if !ok {
				return Solution{}, ErrInternal
			}
			flow = a.Capacity - r
		}
		cost = c.add(cost, int128.Mul64(flow, a.Cost))
		flows[i] = flow
	}
	if c.overflow {
		return Solution{}, ErrOverflow
	}
	potential = potential[:p.nodes:p.nodes]
	for i, b := range p.base {
		potential[i] = c.add(potential[i], b)
	}
	if c.overflow {
		return Solution{}, ErrOverflow
	}
	return Solution{Cost: cost, Flows: flows, Potentials: potential}, nil
}

// plan holds the validated model at a starting flow whose positive-capacity
// residual edges all have nonnegative kernel cost. When the arcs with room
// above their lower bounds form a DAG, every arc starts at its lower bound and
// the kernel costs are reduced costs under shortest-path potentials base, so
// only true supply is routed. Otherwise each arc starts at its individually
// cheapest bound and the kernel costs are the arc costs. Edge order per node
// is arc order, then source and sink edges in node order; Dijkstra's
// tie-breaking, and so the returned optimum, depends on it.
type plan struct {
	arcs      []Arc
	initial   []int64
	cost      []int64      // kernel cost per arc
	base      []int128.Int // starting potentials, nil when zero
	remaining []int128.Int
	nodes     int
	unsent    int128.Int
	maxCost   uint64  // max |kernel cost|
	offsets   []int32 // CSR row starts over nodes, source and sink
}

func (p *plan) source() int { return p.nodes }
func (p *plan) sink() int   { return p.nodes + 1 }
func (p *plan) size() int   { return p.nodes + 2 }

func newPlan(balances []int64, arcs []Arc) (*plan, error) {
	var c checked
	var total int128.Int
	for _, b := range balances {
		total = c.add(total, int128.From64(b))
	}
	if c.overflow {
		return nil, ErrOverflow
	}
	if !total.IsZero() {
		return nil, &InvalidError{"balances must sum to zero"}
	}
	nodes := len(balances)
	if nodes > 1<<28 || len(arcs) > 1<<28 {
		return nil, ErrOverflow
	}
	p := &plan{
		arcs: arcs, initial: make([]int64, len(arcs)), cost: make([]int64, len(arcs)),
		remaining: make([]int128.Int, nodes), nodes: nodes, offsets: make([]int32, nodes+3),
	}
	degree := p.offsets[1:]
	negative := false
	for _, a := range arcs {
		if a.Tail < 0 || a.Head < 0 || a.Tail >= nodes || a.Head >= nodes {
			return nil, &InvalidError{"arc endpoint outside balances"}
		}
		if a.Lower < 0 || a.Lower > a.Capacity {
			return nil, &InvalidError{"require 0 <= lower <= capacity"}
		}
		if a.Tail != a.Head {
			degree[a.Tail]++
			degree[a.Head]++
			negative = negative || (a.Cost < 0 && a.Capacity > a.Lower)
		}
	}
	if negative {
		p.base = reducedCosts(dagPotentials(nodes, arcs), arcs, p.cost)
	}
	for i := range balances {
		p.remaining[i] = int128.From64(balances[i])
	}
	for i, a := range arcs {
		p.initial[i] = a.Lower
		if a.Tail == a.Head {
			if a.Cost < 0 {
				p.initial[i] = a.Capacity
			}
			continue
		}
		if p.base == nil {
			p.cost[i] = a.Cost
			if a.Cost < 0 {
				p.initial[i] = a.Capacity
			}
		}
		p.maxCost = max(p.maxCost, absolute(p.cost[i]))
		start := int128.From64(p.initial[i])
		p.remaining[a.Tail] = c.sub(p.remaining[a.Tail], start)
		p.remaining[a.Head] = c.add(p.remaining[a.Head], start)
	}
	if c.overflow {
		return nil, ErrOverflow
	}
	for node, b := range p.remaining {
		switch b.Sign() {
		case 1:
			degree[p.source()]++
			degree[node]++
			p.unsent = c.add(p.unsent, b)
		case -1:
			degree[node]++
			degree[p.sink()]++
		}
	}
	if c.overflow {
		return nil, ErrOverflow
	}
	for i := 1; i < len(p.offsets); i++ {
		p.offsets[i] += p.offsets[i-1]
	}
	return p, nil
}

// reducedCosts writes each non-loop arc's reduced cost under base into cost
// and returns base, or nil when base is nil or a reduced cost leaves int64.
func reducedCosts(base []int128.Int, arcs []Arc, cost []int64) []int128.Int {
	if base == nil {
		return nil
	}
	for i, a := range arcs {
		if a.Tail == a.Head {
			continue
		}
		var c checked
		r := c.add(int128.From64(a.Cost), c.sub(base[a.Tail], base[a.Head]))
		v, ok := r.Int64()
		if c.overflow || !ok {
			return nil
		}
		cost[i] = v
	}
	return base
}

// dagPotentials returns shortest-path distances from a virtual root joined
// to every node at cost zero, over non-loop arcs with Capacity > Lower. It
// returns nil when those arcs contain a cycle or a distance would overflow.
// Every such arc then has nonnegative reduced cost, and the flow at lower
// bounds has no other residual edge.
func dagPotentials(nodes int, arcs []Arc) []int128.Int {
	usable := func(a Arc) bool { return a.Tail != a.Head && a.Capacity > a.Lower }
	edges := 0
	for _, a := range arcs {
		if usable(a) {
			edges++
		}
	}
	slab := make([]int32, 3*nodes+1+edges)
	start, indegree := slab[:nodes+1], slab[nodes+1:2*nodes+1]
	order, out := slab[2*nodes+1:3*nodes+1], slab[3*nodes+1:]
	for _, a := range arcs {
		if usable(a) {
			start[a.Tail+1]++
			indegree[a.Head]++
		}
	}
	for v := range nodes {
		start[v+1] += start[v]
	}
	for i, a := range arcs {
		if usable(a) {
			out[start[a.Tail]] = int32(i)
			start[a.Tail]++
		}
	}
	copy(start[1:], start[:nodes])
	start[0] = 0
	queued := 0
	for v, d := range indegree {
		if d == 0 {
			order[queued] = int32(v)
			queued++
		}
	}
	for k := 0; k < queued; k++ {
		v := order[k]
		for _, i := range out[start[v]:start[v+1]] {
			h := arcs[i].Head
			if indegree[h]--; indegree[h] == 0 {
				order[queued] = int32(h)
				queued++
			}
		}
	}
	if queued != nodes {
		return nil
	}
	distance := make([]int128.Int, nodes)
	var c checked
	for _, v := range order {
		for _, i := range out[start[v]:start[v+1]] {
			a := arcs[i]
			if d := c.add(distance[v], int128.From64(a.Cost)); d.Less(distance[a.Head]) {
				distance[a.Head] = d
			}
		}
	}
	if c.overflow {
		return nil
	}
	return distance
}

// build emits every residual edge pair in the documented order. add returns
// the forward edge's index; build returns it for each non-loop arc.
func (p *plan) build(add func(tail, head int, forward, reverse int128.Int, cost int64) int32) []int32 {
	positions := make([]int32, len(p.arcs))
	for i, a := range p.arcs {
		if a.Tail == a.Head {
			positions[i] = -1
			continue
		}
		positions[i] = add(a.Tail, a.Head, int128.From64(a.Capacity-p.initial[i]), int128.From64(p.initial[i]-a.Lower), p.cost[i])
	}
	for node, b := range p.remaining {
		switch b.Sign() {
		case 1:
			add(p.source(), node, b, int128.Int{}, 0)
		case -1:
			neg, _ := int128.Int{}.Sub(b)
			add(node, p.sink(), neg, int128.Int{}, 0)
		}
	}
	return positions
}

// cursors returns a copy of the row starts for filling rows in order.
func (p *plan) cursors() []int32 {
	return append([]int32(nil), p.offsets[:p.size()]...)
}

type checked struct{ overflow bool }

func (c *checked) add(a, b int128.Int) int128.Int {
	v, ok := a.Add(b)
	c.overflow = c.overflow || !ok
	return v
}

func (c *checked) sub(a, b int128.Int) int128.Int {
	v, ok := a.Sub(b)
	c.overflow = c.overflow || !ok
	return v
}

func absolute(v int64) uint64 {
	if v < 0 {
		return uint64(-(v + 1)) + 1
	}
	return uint64(v)
}
