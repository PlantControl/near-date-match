package match

import "testing"

func placed(t *testing.T, in Input, p Params) (opt, greedy int) {
	t.Helper()
	m, err := Build(in, p)
	if err != nil {
		t.Fatal(err)
	}
	r := mustRun(t, in, p)
	opt = r.Summary().OfferedCases
	ss, so, err := m.Solve()
	if err != nil {
		t.Fatal(err)
	}
	if got := m.PlacedCases(ss, so); got != opt {
		t.Fatalf("PlacedCases(Solve) = %d, Run offered %d", got, opt)
	}
	shares, over := m.Greedy()
	used := make([]int64, len(m.Pools))
	for oi, o := range m.Options {
		used[o.Pool] += shares[oi]
	}
	for pi, pool := range m.Pools {
		if used[pi] > pool.Cap {
			t.Errorf("greedy pool %d: %d shares over cap %d", pi, used[pi], pool.Cap)
		}
	}
	for ui, u := range m.Units {
		sum := over[ui]
		for oi, o := range m.Options {
			if o.Unit == ui {
				sum += shares[oi]
			}
		}
		if sum != u.Shares {
			t.Errorf("greedy %s: %d shares, want %d", u.Pallet.ID, sum, u.Shares)
		}
	}
	b, err := GreedyBaseline(in, p)
	if err != nil {
		t.Fatal(err)
	}
	if b.Placed != m.PlacedCases(shares, over) {
		t.Errorf("baseline = %+v", b)
	}
	return opt, b.Placed
}

// Greedy gives the cooler to A (also fits tomorrow's mobile market) and strands
// frozen B, whose only option is that cooler/freezer slot.
func TestGreedyCoolerShort(t *testing.T) {
	cooler := partner("P-1", 1, 0)
	cooler.HasFreezer = true
	mob := Partner{ID: "M-1", Type: "Mobile market host", GetsFoodBy: Delivery, SameDay: SameDayYes}
	in := Input{
		Pallets:  []Pallet{pallet("A", Refrigerated, 1, 20, 0), pallet("B", Frozen, 1, 20, 0)},
		Partners: []Partner{cooler, mob},
		Events:   []Event{event("2026-12-11", "P-1", "Pantry day", 10), event("2026-12-12", "M-1", MobileMarket, 70)},
	}
	opt, greedy := placed(t, in, DefaultParams())
	if opt != 40 || greedy != 20 {
		t.Errorf("optimizer %d, greedy %d; want 40, 20", opt, greedy)
	}
}

func TestGreedySample(t *testing.T) {
	in, err := LoadDir("../../data/sample")
	if err != nil {
		t.Fatal(err)
	}
	opt, greedy := placed(t, in, DefaultParams())
	if opt < greedy {
		t.Errorf("optimizer %d < greedy %d", opt, greedy)
	}
	t.Logf("sample: optimizer %d cases, greedy %d", opt, greedy)
}
