package flow

import (
	"math/big"

	"github.com/PlantControl/near-date-match/internal/int128"
)

// forceFlowAssignment disables the dense assignment path in tests.
var forceFlowAssignment = false

// Assignment gives a distinct column for each row, in row order.
type Assignment struct {
	Cost    int128.Int
	Columns []int
}

// MinCostAssignment assigns every row of a rectangular cost matrix to a
// distinct column at minimum total cost. allowed reports whether a cell may
// be used; nil allows every cell. It returns ErrInfeasible when no complete
// assignment exists and *InvalidError for a ragged matrix.
func MinCostAssignment(costs [][]int64, allowed func(row, col int) bool) (Assignment, error) {
	rows := len(costs)
	if rows == 0 {
		return Assignment{Columns: []int{}}, nil
	}
	cols := len(costs[0])
	for _, row := range costs {
		if len(row) != cols {
			return Assignment{}, &InvalidError{"cost matrix must be rectangular"}
		}
	}
	if !forceFlowAssignment {
		if a, ok, err := denseAssignment(costs, allowed); ok {
			return a, err
		}
	}
	sink := rows + cols
	var arcs []Arc
	for i, row := range costs {
		for j, cost := range row {
			if allowed == nil || allowed(i, j) {
				arcs = append(arcs, Arc{Tail: i, Head: rows + j, Capacity: 1, Cost: cost})
			}
		}
	}
	matches := len(arcs)
	for j := range cols {
		arcs = append(arcs, Arc{Tail: rows + j, Head: sink, Capacity: 1})
	}
	balances := make([]int64, sink+1)
	for i := range rows {
		balances[i] = 1
	}
	balances[sink] = -int64(rows)
	s, err := MinCostFlow(balances, arcs)
	if err != nil {
		return Assignment{}, err
	}
	columns := make([]int, rows)
	for k, a := range arcs[:matches] {
		if s.Flows[k] != 0 {
			columns[a.Tail] = a.Head - rows
		}
	}
	return Assignment{Cost: s.Cost, Columns: columns}, nil
}

// Inventory describes one item over equal-length periods. Receipts are
// immediate, demand must be met exactly, and holding cost applies to
// end-of-period stock including the last period. There is no backlog or
// disposal. Final stock may exceed TerminalMin up to its capacity.
type Inventory struct {
	Demand, OrderCapacity, OrderCost, StockCapacity, HoldingCost []int64
	InitialStock, TerminalMin                                    int64
}

// InventoryPlan gives the quantity ordered and the stock at the end of each
// period.
type InventoryPlan struct {
	Cost          int128.Int
	Orders, Stock []int64
}

// PlanInventory returns a minimum-cost plan, ErrInfeasible when none exists,
// *InvalidError for malformed input, and ErrOverflow when net horizon demand
// exceeds the signed 64-bit range.
func PlanInventory(in Inventory) (InventoryPlan, error) {
	n := len(in.Demand)
	for _, v := range [][]int64{in.OrderCapacity, in.OrderCost, in.StockCapacity, in.HoldingCost} {
		if len(v) != n {
			return InventoryPlan{}, &InvalidError{"all inventory vectors must have the same length"}
		}
	}
	for _, check := range []struct {
		values []int64
		name   string
	}{
		{in.Demand, "demand"}, {in.OrderCapacity, "order capacity"},
		{in.StockCapacity, "stock capacity"},
		{[]int64{in.InitialStock}, "initial stock"}, {[]int64{in.TerminalMin}, "terminal minimum"},
	} {
		for _, v := range check.values {
			if v < 0 {
				return InventoryPlan{}, &InvalidError{check.name + " must be nonnegative"}
			}
		}
	}
	if n == 0 {
		if in.InitialStock < in.TerminalMin {
			return InventoryPlan{}, ErrInfeasible
		}
		return InventoryPlan{Orders: []int64{}, Stock: []int64{}}, nil
	}
	if in.TerminalMin > in.StockCapacity[n-1] {
		return InventoryPlan{}, ErrInfeasible
	}
	supplier := n
	balances := make([]int64, n+1)
	net := int128.From64(-in.InitialStock)
	for t, d := range in.Demand {
		balances[t] = -d
		net, _ = net.Add(int128.From64(d))
	}
	balances[0] += in.InitialStock
	horizon, ok := net.Int64()
	if !ok {
		return InventoryPlan{}, ErrOverflow
	}
	balances[supplier] = horizon
	arcs := make([]Arc, 0, 2*n)
	for t := range n {
		arcs = append(arcs, Arc{Tail: supplier, Head: t, Capacity: in.OrderCapacity[t], Cost: in.OrderCost[t]})
	}
	for t := range n {
		a := Arc{Tail: t, Head: t + 1, Capacity: in.StockCapacity[t], Cost: in.HoldingCost[t]}
		if t == n-1 {
			a.Lower = in.TerminalMin
		}
		arcs = append(arcs, a)
	}
	s, err := MinCostFlow(balances, arcs)
	if err != nil {
		return InventoryPlan{}, err
	}
	return InventoryPlan{Cost: s.Cost, Orders: s.Flows[:n:n], Stock: s.Flows[n:]}, nil
}

// Verify checks a solution against the original model with math/big
// arithmetic, independently of the solver: bounds, balances, the reported
// cost, and both residual directions of every arc under the potentials. It
// returns an error only for a malformed model.
func Verify(balances []int64, arcs []Arc, s Solution) (bool, error) {
	var total big.Int
	for _, b := range balances {
		total.Add(&total, big.NewInt(b))
	}
	if total.Sign() != 0 {
		return false, &InvalidError{"balances must sum to zero"}
	}
	for _, a := range arcs {
		if a.Tail < 0 || a.Head < 0 || a.Tail >= len(balances) || a.Head >= len(balances) {
			return false, &InvalidError{"arc endpoint outside balances"}
		}
		if a.Lower < 0 || a.Lower > a.Capacity {
			return false, &InvalidError{"require 0 <= lower <= capacity"}
		}
	}
	if len(s.Flows) != len(arcs) || len(s.Potentials) != len(balances) {
		return false, nil
	}
	net := make([]big.Int, len(balances))
	var objective, term, reduced big.Int
	for i, a := range arcs {
		f := s.Flows[i]
		if f < a.Lower || f > a.Capacity {
			return false, nil
		}
		flow := big.NewInt(f)
		net[a.Tail].Add(&net[a.Tail], flow)
		net[a.Head].Sub(&net[a.Head], flow)
		objective.Add(&objective, term.Mul(flow, big.NewInt(a.Cost)))
		reduced.Add(big.NewInt(a.Cost), s.Potentials[a.Tail].Big())
		reduced.Sub(&reduced, s.Potentials[a.Head].Big())
		if (f < a.Capacity && reduced.Sign() < 0) || (f > a.Lower && reduced.Sign() > 0) {
			return false, nil
		}
	}
	for i, b := range balances {
		if net[i].Cmp(big.NewInt(b)) != 0 {
			return false, nil
		}
	}
	return objective.Cmp(s.Cost.Big()) == 0, nil
}
