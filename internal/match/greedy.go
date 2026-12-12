package match

// Baseline is what "closest date first" by hand would place, in cases.
type Baseline struct{ Placed, Overflow int }

// GreedyBaseline builds the model and places it with Greedy.
func GreedyBaseline(in Input, p Params) (Baseline, error) {
	m, err := Build(in, p)
	if err != nil {
		return Baseline{}, err
	}
	placed := m.PlacedCases(m.Greedy())
	var free int
	for _, u := range m.Units {
		free += u.Free
	}
	return Baseline{Placed: placed, Overflow: free - placed}, nil
}

// Greedy is the by-hand baseline "closest date first": units by days left,
// each into its earliest events with room, under the same options and pool caps
// as Solve. Same return shape as Solve.
func (m *Model) Greedy() (shares, overflow []int64) {
	shares = make([]int64, len(m.Options))
	room := make([]int64, len(m.Pools))
	for pi, p := range m.Pools {
		room[pi] = p.Cap
	}
	overflow = make([]int64, len(m.Units))
	for ui, u := range m.Units {
		overflow[ui] = u.Shares
	}
	// Units are sorted by days left and options by unit then slot (event date, open time),
	// so one pass over Options is the greedy order.
	for oi, o := range m.Options {
		n := min(overflow[o.Unit], room[o.Pool])
		shares[oi] = n
		room[o.Pool] -= n
		overflow[o.Unit] -= n
	}
	return shares, overflow
}

// PlacedCases converts a share placement to offered cases the way Run does.
func (m *Model) PlacedCases(shares, overflow []int64) int {
	var total int
	for ui, u := range m.Units {
		var w []int64
		for oi, o := range m.Options {
			if o.Unit == ui && shares[oi] > 0 {
				w = append(w, shares[oi])
			}
		}
		cases := apportion(u.Free, append(w, overflow[ui]))
		total += u.Free - cases[len(cases)-1]
	}
	return total
}
