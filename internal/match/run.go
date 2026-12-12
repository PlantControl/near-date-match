package match

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/PlantControl/near-date-match/internal/flow"
)

// Offer is a proposed placement of cases from one pallet to one event.
type Offer struct {
	Pallet       Pallet
	DaysLeft     int
	Cases        int
	Shares       int64
	ApproxLbs    int
	Destinations int
	Event        Event
	Partner      Partner
	TruckToday   bool
	NeedsCall    bool
	Flags        []string
	Reason       string
}

// Overflow actions.
const (
	MoveToday     = "move today"
	RerunTomorrow = "re-run tomorrow"
)

// Overflow is the cases of a supply pallet left without a partner event.
type Overflow struct {
	Pallet   Pallet
	DaysLeft int
	Free     int
	Cases    int
	Action   string
	Reason   string
}

// Flagged is a pallet listed for staff with why.
type Flagged struct {
	Pallet Pallet
	Why    string
}

// AtRisk is a short-life pallet with cases on open orders. OperatingDaysLeft counts
// Mon–Sat days after the run date up to its last good day; ActToday means none are left.
type AtRisk struct {
	Flagged
	OperatingDaysLeft int
	ActToday          bool
}

// OperatingDays counts Mon–Sat days in (from, from+n].
func OperatingDays(from time.Time, n int) int {
	c := 0
	for i := 1; i <= n; i++ {
		if from.AddDate(0, 0, i).Weekday() != time.Sunday {
			c++
		}
	}
	return c
}

// Result is a draft for staff: offers ranked by urgency, overflow,
// pallets needing a food-safety check, and pallets at risk from open orders.
type Result struct {
	Params   Params
	Offers   []Offer
	Overflow []Overflow
	Check    []Flagged
	AtRisk   []AtRisk
	FIFO     []FIFOFlag
}

// Run builds the model, solves it as a min-cost flow and verifies the solution.
func Run(in Input, p Params) (Result, error) {
	m, err := Build(in, p)
	if err != nil {
		return Result{}, err
	}
	shares, over, err := m.Solve()
	if err != nil {
		return Result{}, err
	}
	r := Result{Params: p}
	for ui, u := range m.Units {
		var opts []int
		var w []int64
		for oi, o := range m.Options {
			if o.Unit == ui && shares[oi] > 0 {
				opts = append(opts, oi)
				w = append(w, shares[oi])
			}
		}
		cases := apportion(u.Free, append(w, over[ui]))
		var rows []Offer
		for k, oi := range opts {
			if cases[k] == 0 {
				continue
			}
			rows = append(rows, m.offer(oi, cases[k], shares[oi]))
		}
		for k := range rows {
			rows[k].Destinations = len(rows)
			if len(rows) > 1 {
				rows[k].Flags = append(rows[k].Flags, "split")
			}
		}
		r.Offers = append(r.Offers, rows...)
		if left := cases[len(cases)-1]; left > 0 {
			r.Overflow = append(r.Overflow, m.overflow(ui, left))
		}
	}
	sort.SliceStable(r.Offers, func(i, j int) bool {
		a, b := r.Offers[i], r.Offers[j]
		switch {
		case a.DaysLeft != b.DaysLeft:
			return a.DaysLeft < b.DaysLeft
		case !a.Event.Date.Equal(b.Event.Date):
			return a.Event.Date.Before(b.Event.Date)
		case a.Event.Opens() != b.Event.Opens():
			return a.Event.Opens() < b.Event.Opens()
		case a.Pallet.ID != b.Pallet.ID:
			return a.Pallet.ID < b.Pallet.ID
		}
		return a.Partner.ID < b.Partner.ID
	})
	for _, pl := range in.Pallets {
		d := pl.EstDaysLeft
		switch {
		case pl.Free() > 0 && d == nil:
			r.Check = append(r.Check, Flagged{pl, "no days-left estimate; staff food-safety call"})
		case pl.Free() > 0 && *d < 0:
			r.Check = append(r.Check, Flagged{pl, fmt.Sprintf("estimate passed %d day(s) ago; staff food-safety call", -*d)})
		}
		if d != nil && *d >= 0 && *d <= p.Horizon && pl.OpenOrderCases > 0 {
			a := AtRisk{Flagged: Flagged{pl, fmt.Sprintf("%d case(s) on open orders, %d day(s) left; export has no delivery date", pl.OpenOrderCases, *d)}}
			a.OperatingDaysLeft = OperatingDays(p.Date, *d)
			if a.OperatingDaysLeft == 0 {
				a.ActToday = true
				a.Why += "; no delivery day left before it spoils: move today"
			}
			r.AtRisk = append(r.AtRisk, a)
		}
	}
	sortFlagged(r.Check)
	sort.SliceStable(r.AtRisk, func(i, j int) bool { return r.AtRisk[i].Pallet.ID < r.AtRisk[j].Pallet.ID })
	r.FIFO = FIFOFlags(in.Pallets)
	return r, nil
}

// Solve returns shares per option and overflow shares per unit, checked with flow.Verify.
func (m *Model) Solve() (shares, overflow []int64, err error) {
	nu, np := len(m.Units), len(m.Pools)
	sink := nu + np
	bal := make([]int64, sink+1)
	var arcs []flow.Arc
	for ui, u := range m.Units {
		bal[ui] = u.Shares
		bal[sink] -= u.Shares
	}
	for _, o := range m.Options {
		arcs = append(arcs, flow.Arc{Tail: o.Unit, Head: nu + o.Pool, Capacity: m.Units[o.Unit].Shares, Cost: o.Cost})
	}
	for ui, u := range m.Units {
		arcs = append(arcs, flow.Arc{Tail: ui, Head: sink, Capacity: u.Shares, Cost: m.OverflowCost[ui]})
	}
	for pi, pool := range m.Pools {
		arcs = append(arcs, flow.Arc{Tail: nu + pi, Head: sink, Capacity: pool.Cap})
	}
	sol, err := flow.MinCostFlow(bal, arcs)
	if err != nil {
		return nil, nil, fmt.Errorf("match solver: %w", err)
	}
	ok, err := flow.Verify(bal, arcs, sol)
	if err != nil {
		return nil, nil, fmt.Errorf("match verify: %w", err)
	}
	if !ok {
		return nil, nil, errors.New("match verify: solution failed the optimality check")
	}
	no := len(m.Options)
	return sol.Flows[:no], sol.Flows[no : no+nu], nil
}

// apportion splits total across weights by largest remainder; ties go to the earlier index.
func apportion(total int, w []int64) []int {
	var sum int64
	for _, v := range w {
		sum += v
	}
	out := make([]int, len(w))
	if sum == 0 {
		return out
	}
	rem := make([]int64, len(w))
	given := 0
	for i, v := range w {
		q := int64(total) * v
		out[i] = int(q / sum)
		rem[i] = q % sum
		given += out[i]
	}
	idx := make([]int, len(w))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool { return rem[idx[a]] > rem[idx[b]] })
	for k := 0; given < total; k++ {
		out[idx[k]]++
		given++
	}
	return out
}

func (m *Model) offer(oi, cases int, shares int64) Offer {
	o := m.Options[oi]
	u, s := m.Units[o.Unit], m.Slots[o.Slot]
	off := Offer{
		Pallet: u.Pallet, DaysLeft: u.DaysLeft, Cases: cases, Shares: shares,
		Event: s.Event, Partner: s.Partner, TruckToday: s.TruckToday, NeedsCall: o.NeedsCall,
	}
	if u.Pallet.CasesOnHand > 0 {
		off.ApproxLbs = int(math.Round(u.Pallet.Lbs * float64(cases) / float64(u.Pallet.CasesOnHand)))
	}
	today := SameDate(s.Event.Date, m.Params.Date)
	if today && s.Partner.GetsFoodBy == DockPickup {
		off.Flags = append(off.Flags, "partner pickup today")
	}
	if today && s.Partner.GetsFoodBy == Delivery && !s.OnSheetToday && !s.TruckToday {
		off.Flags = append(off.Flags, "needs added stop")
	}
	if u.ShipToday {
		off.Flags = append(off.Flags, "ship today")
	}
	why := []string{fmt.Sprintf("%s, %s left: %s %s %s %s",
		u.Pallet.Storage, days(u.DaysLeft), s.Partner.ID, strings.ToLower(s.Event.Type),
		s.Event.Date.Format("Mon Jan 2"), s.Event.Opens())}
	why = append(why, fit(m.Pools[o.Pool], s.Partner))
	switch {
	case s.TruckToday && s.Event.Type == MobileMarket:
		why = append(why, "truck already going (mobile market drop)")
	case s.TruckToday:
		why = append(why, "truck already going")
	}
	if o.NeedsCall {
		ans := string(s.Partner.SameDay)
		if ans == "" {
			ans = "unknown"
		}
		why = append(why, "call first (same-day answer: "+ans+")")
	}
	off.Reason = strings.Join(why, "; ") + "."
	return off
}

func fit(pool Pool, pt Partner) string {
	switch pool.Kind {
	case MobilePool:
		return "mobile market hands out off the truck"
	case DryPool:
		return "has dry storage (" + palletCount(pt.DryPallets) + ")"
	}
	return "has cold storage (" + palletCount(pt.ColdPallets) + ")"
}

func palletCount(n float64) string {
	if n == 1 {
		return "1 pallet"
	}
	return fmt.Sprintf("%g pallets", n)
}

func (m *Model) overflow(ui, cases int) Overflow {
	u := m.Units[ui]
	o := Overflow{Pallet: u.Pallet, DaysLeft: u.DaysLeft, Free: u.Free, Cases: cases, Action: RerunTomorrow}
	if u.DaysLeft <= 1 {
		o.Action = MoveToday
	}
	cause := "partner room taken by more urgent pallets"
	if !m.hasOption(ui) {
		cause = "no open partner event fits its storage and date"
	}
	o.Reason = fmt.Sprintf("%s, %s left: %s; local phone round or small truck first, Houston Food Bank last.", o.Action, days(u.DaysLeft), cause)
	return o
}

func days(n int) string {
	if n == 1 {
		return "1 day"
	}
	return fmt.Sprintf("%d days", n)
}

func sortFlagged(f []Flagged) {
	sort.SliceStable(f, func(i, j int) bool { return f[i].Pallet.ID < f[j].Pallet.ID })
}

// Summary is the headline counts staff see first.
type Summary struct {
	OfferedCases, OfferedPallets, SplitPallets, NeedCall int
	MoveTodayPallets, MoveTodayCases                     int
	RerunPallets, RerunCases                             int
	Check, AtRiskPallets, AtRiskCases, AtRiskActToday    int
}

// Summary counts the result. NeedCall counts offer rows.
func (r Result) Summary() Summary {
	var s Summary
	seen := map[string]bool{}
	for _, o := range r.Offers {
		s.OfferedCases += o.Cases
		if !seen[o.Pallet.ID] {
			seen[o.Pallet.ID] = true
			s.OfferedPallets++
			if o.Destinations > 1 {
				s.SplitPallets++
			}
		}
		if o.NeedsCall {
			s.NeedCall++
		}
	}
	for _, o := range r.Overflow {
		if o.Action == MoveToday {
			s.MoveTodayPallets++
			s.MoveTodayCases += o.Cases
		} else {
			s.RerunPallets++
			s.RerunCases += o.Cases
		}
	}
	s.Check = len(r.Check)
	for _, f := range r.AtRisk {
		s.AtRiskPallets++
		s.AtRiskCases += f.Pallet.OpenOrderCases
		if f.ActToday {
			s.AtRiskActToday++
		}
	}
	return s
}
