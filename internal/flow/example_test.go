package flow_test

import (
	"fmt"

	"github.com/PlantControl/near-date-match/internal/flow"
)

// The README example.
func Example() {
	balances := []int64{5, 0, -5}
	arcs := []flow.Arc{
		{Tail: 0, Head: 1, Capacity: 3, Cost: 1},
		{Tail: 1, Head: 2, Capacity: 3, Cost: 1},
		{Tail: 0, Head: 2, Capacity: 5, Cost: 5},
	}
	s, err := flow.MinCostFlow(balances, arcs)
	if err != nil {
		panic(err)
	}
	ok, _ := flow.Verify(balances, arcs, s)
	fmt.Println(s.Cost, s.Flows, ok)

	allowed := func(row, col int) bool { return !(row == 0 && col == 1) }
	a, _ := flow.MinCostAssignment([][]int64{{4, 0, 1}, {2, 3, 4}}, allowed)
	fmt.Println(a.Cost, a.Columns)

	p, _ := flow.PlanInventory(flow.Inventory{
		Demand: []int64{0, 3}, OrderCapacity: []int64{4, 4}, OrderCost: []int64{1, 9},
		StockCapacity: []int64{4, 4}, HoldingCost: []int64{1, 0}, TerminalMin: 1,
	})
	fmt.Println(p.Cost, p.Orders, p.Stock)
	// Output:
	// 16 [3 3 2] true
	// 3 [2 0]
	// 8 [4 0] [4 1]
}
