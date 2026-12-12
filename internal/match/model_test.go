package match

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func day(s string) time.Time {
	d, err := time.Parse(dateLayout, s)
	if err != nil {
		panic(err)
	}
	return d
}

func pallet(id string, s Storage, days, onHand, open int) Pallet {
	return Pallet{ID: id, Item: id, Storage: s, EstDaysLeft: &days, CasesOnHand: onHand, OpenOrderCases: open, Lbs: float64(onHand) * 20}
}

func partner(id string, cold, dry float64) Partner {
	return Partner{ID: id, Type: "Church pantry", GetsFoodBy: DockPickup, HasCooler: cold > 0, ColdPallets: cold, DryPallets: dry, SameDay: SameDayYes}
}

func event(date, id, typ string, households int) Event {
	return Event{Date: day(date), PartnerID: id, Type: typ, Start: 16 * 60, FoodDrop: NoClock, ExpectedHouseholds: households}
}

func optionKeys(m *Model) map[string]Option {
	out := map[string]Option{}
	for _, o := range m.Options {
		s := m.Slots[o.Slot]
		out[fmt.Sprintf("%s>%s %s %s", m.Units[o.Unit].Pallet.ID, s.Partner.ID, s.Event.Date.Format(dateLayout), s.Event.Opens())] = o
	}
	return out
}

func TestEligibilityRules(t *testing.T) {
	in, err := LoadDir("testdata/rules")
	if err != nil {
		t.Fatal(err)
	}
	m, err := Build(in, DefaultParams())
	if err != nil {
		t.Fatal(err)
	}
	opts := optionKeys(m)
	cases := map[string]bool{
		"R0>P-01 2026-12-11 13:00": true,  // cutoff is inclusive
		"R0>P-01 2026-12-11 12:00": false, // before cutoff
		"R0>P-01 2026-12-13 10:00": false, // past last good day
		"R0>P-02 2026-12-11 16:00": false, // no cooler
		"R0>P-03 2026-12-11 16:00": false, // run-date mobile market: truck order confirmed
		"R1>P-03 2026-12-12 16:00": true,  // mobile market takes cold
		"R1>P-09 2026-12-11 16:00": false, // run-date delivery partner
		"R1>P-09 2026-12-12 10:00": true,  // same partner next day
		"R0>P-05 2026-12-11 16:00": false, // school pantry day
		"R0>P-06 2026-12-11 16:00": false, // same-day no
		"R0>P-06 2026-12-12 10:00": false, // 0 days left
		"R0>P-07 2026-12-11 16:00": true,
		"R0>P-08 2026-12-11 16:00": true,
		"R1>P-06 2026-12-11 16:00": false, // same-day no blocks today
		"R1>P-06 2026-12-12 10:00": true,  // allowed tomorrow
		"R1>P-01 2026-12-13 10:00": false, // day after last good day
		"F2>P-04 2026-12-11 16:00": true,
		"F2>P-01 2026-12-11 13:00": false, // no freezer
		"F2>P-03 2026-12-12 16:00": false, // no frozen at mobile markets
		"D1>P-02 2026-12-11 16:00": true,
		"D1>P-02 2026-12-12 10:00": false, // cancelled
		"D1>P-03 2026-12-11 16:00": false,
		"D1>P-03 2026-12-12 16:00": true,
		"D1>P-06 2026-12-12 10:00": true,
	}
	for k, want := range cases {
		if _, got := opts[k]; got != want {
			t.Errorf("%s: arc = %v, want %v", k, got, want)
		}
	}
	for k, o := range opts {
		wantCall := strings.Contains(k, ">P-07 ") || strings.Contains(k, ">P-08 ")
		if o.NeedsCall != wantCall {
			t.Errorf("%s: needs_call = %v", k, o.NeedsCall)
		}
	}
	for _, u := range m.Units {
		if strings.HasPrefix(u.Pallet.ID, "X") {
			t.Errorf("check pallet %s entered supply", u.Pallet.ID)
		}
	}
	for _, p := range m.Pools {
		s := m.Slots[p.Slot]
		if s.Partner.ID == "P-06" && p.Kind == ColdPool && p.Cap != 10 {
			t.Errorf("0.5 cold pallets cap = %d shares, want 10", p.Cap)
		}
		if p.Kind == MobilePool && p.Cap != 40 {
			t.Errorf("mobile cap = %d, want 40 (70 households / 35 per pallet)", p.Cap)
		}
	}
}

func TestRulesRun(t *testing.T) {
	in, err := LoadDir("testdata/rules")
	if err != nil {
		t.Fatal(err)
	}
	r := mustRun(t, in, DefaultParams())
	if len(r.Check) != 2 || r.Check[0].Pallet.ID != "X9" || r.Check[1].Pallet.ID != "XN" {
		t.Errorf("check = %+v", r.Check)
	}
	if len(r.AtRisk) != 1 || r.AtRisk[0].Pallet.ID != "AR" {
		t.Errorf("at risk = %+v", r.AtRisk)
	}
	for _, o := range r.Offers {
		if o.Event.Type == SchoolPantryDay {
			t.Errorf("school offer %+v", o)
		}
		if o.Reason == "" {
			t.Errorf("no reason on %s", o.Pallet.ID)
		}
	}
}

// mustRun runs and checks the done-when invariants.
func mustRun(t *testing.T, in Input, p Params) Result {
	t.Helper()
	r, err := Run(in, p)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Build(in, p)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	used := map[string]int64{}
	for _, o := range r.Offers {
		got[o.Pallet.ID] += o.Cases
		if o.Cases <= 0 {
			t.Errorf("empty offer row %+v", o)
		}
		kind, _ := PoolFor(o.Event, o.Partner, o.Pallet.Storage, p)
		used[fmt.Sprintf("%s %s %s %s", o.Partner.ID, o.Event.Date, o.Event.Opens(), kind)] += o.Shares
	}
	for _, o := range r.Overflow {
		got[o.Pallet.ID] += o.Cases
	}
	for _, u := range m.Units {
		if got[u.Pallet.ID] != u.Free {
			t.Errorf("%s: offered+overflow = %d, want %d free", u.Pallet.ID, got[u.Pallet.ID], u.Free)
		}
	}
	for _, pool := range m.Pools {
		s := m.Slots[pool.Slot]
		k := fmt.Sprintf("%s %s %s %s", s.Partner.ID, s.Event.Date, s.Event.Opens(), pool.Kind)
		if used[k] > pool.Cap {
			t.Errorf("%s: %d shares over cap %d", k, used[k], pool.Cap)
		}
	}
	return r
}

func TestSplitRoundTrip(t *testing.T) {
	in := Input{
		Pallets:  []Pallet{pallet("A", Refrigerated, 1, 30, 10)},
		Partners: []Partner{partner("P-1", 0.5, 0), partner("P-2", 0.5, 0)},
		Events:   []Event{event("2026-12-11", "P-1", "Pantry day", 10), event("2026-12-11", "P-2", "Pantry day", 10)},
	}
	r := mustRun(t, in, DefaultParams())
	if len(r.Offers) != 2 || len(r.Overflow) != 0 {
		t.Fatalf("offers = %+v overflow = %+v", r.Offers, r.Overflow)
	}
	var shares int64
	for _, o := range r.Offers {
		shares += o.Shares
		if o.Destinations != 2 || !strings.Contains(strings.Join(o.Flags, ";"), "split") {
			t.Errorf("destinations = %d flags = %v", o.Destinations, o.Flags)
		}
	}
	if shares != 13 || r.Offers[0].Cases+r.Offers[1].Cases != 20 {
		t.Errorf("shares = %d, cases = %d+%d", shares, r.Offers[0].Cases, r.Offers[1].Cases)
	}
}

func TestCapsAndOverflow(t *testing.T) {
	in := Input{
		Pallets: []Pallet{
			pallet("U0", Refrigerated, 0, 20, 0),
			pallet("U1", Refrigerated, 1, 20, 0),
			pallet("U4", Refrigerated, 4, 20, 0),
		},
		Partners: []Partner{partner("P-1", 1, 0)},
		Events:   []Event{event("2026-12-11", "P-1", "Pantry day", 10)},
	}
	r := mustRun(t, in, DefaultParams())
	if len(r.Offers) != 1 || r.Offers[0].Pallet.ID != "U0" || r.Offers[0].Cases != 20 {
		t.Fatalf("urgent pallet should win: %+v", r.Offers)
	}
	actions := map[string]string{}
	for _, o := range r.Overflow {
		actions[o.Pallet.ID] = o.Action
	}
	if actions["U1"] != MoveToday || actions["U4"] != RerunTomorrow || len(actions) != 2 {
		t.Errorf("overflow = %v", actions)
	}
	if !strings.Contains(r.Offers[0].Reason, "has cold storage") || !strings.Contains(strings.Join(r.Offers[0].Flags, ";"), "partner pickup today") {
		t.Errorf("offer = %+v", r.Offers[0])
	}
}

func TestCallCostsMoreThanADay(t *testing.T) {
	call := partner("P-CALL", 1, 0)
	call.SameDay = SameDayCallFirst
	in := Input{
		Pallets:  []Pallet{pallet("A", Refrigerated, 2, 20, 0)},
		Partners: []Partner{call, partner("P-YES", 1, 0)},
		Events:   []Event{event("2026-12-11", "P-CALL", "Pantry day", 10), event("2026-12-12", "P-YES", "Pantry day", 10)},
	}
	r := mustRun(t, in, DefaultParams())
	if len(r.Offers) != 1 || r.Offers[0].Partner.ID != "P-YES" || r.Offers[0].NeedsCall {
		t.Errorf("offers = %+v", r.Offers)
	}
}

func TestShipToday(t *testing.T) {
	in := Input{
		Pallets:  []Pallet{pallet("A", Refrigerated, 3, 20, 0)},
		Partners: []Partner{partner("P-1", 1, 0)},
		Events:   []Event{event("2026-12-11", "P-1", "Pantry day", 10)},
	}
	r := mustRun(t, in, DefaultParams())
	if !strings.Contains(strings.Join(r.Offers[0].Flags, ";"), "ship today") {
		t.Errorf("flags = %v", r.Offers[0].Flags)
	}
}

func TestApportion(t *testing.T) {
	for _, tc := range []struct {
		total int
		w     []int64
		want  string
	}{
		{20, []int64{10, 3, 0}, "[15 5 0]"},
		{1, []int64{5, 5}, "[1 0]"},
		{7, []int64{1, 1, 1}, "[3 2 2]"},
	} {
		if got := fmt.Sprint(apportion(tc.total, tc.w)); got != tc.want {
			t.Errorf("apportion(%d, %v) = %s, want %s", tc.total, tc.w, got, tc.want)
		}
	}
}

func TestSample(t *testing.T) {
	in, err := LoadDir("../../data/sample")
	if err != nil {
		t.Fatal(err)
	}
	p := DefaultParams()
	m, err := Build(in, p)
	if err != nil {
		t.Fatal(err)
	}
	var free int
	storage := map[Storage]int{}
	for _, u := range m.Units {
		free += u.Free
		storage[u.Pallet.Storage]++
	}
	if len(m.Units) != 56 || free != 1883 || storage[Refrigerated] != 34 || storage[Dry] != 22 {
		t.Errorf("supply = %d pallets, %d free cases, %v", len(m.Units), free, storage)
	}
	r := mustRun(t, in, p)
	s := r.Summary()
	if s.Check != 22 || s.AtRiskPallets != 37 || s.AtRiskCases != 145 {
		t.Errorf("check = %d, at risk = %d / %d cases", s.Check, s.AtRiskPallets, s.AtRiskCases)
	}
	for _, o := range r.Offers {
		if o.Event.Type == SchoolPantryDay {
			t.Errorf("school offer %s → %s", o.Pallet.ID, o.Partner.ID)
		}
	}
	if s.OfferedCases+s.MoveTodayCases+s.RerunCases != 1883 {
		t.Errorf("summary = %+v", s)
	}
	for _, o := range r.Offers {
		if SameDate(o.Event.Date, p.Date) && (o.Partner.GetsFoodBy != DockPickup || o.Event.Type == MobileMarket) {
			t.Errorf("run-date offer not a dock pickup: %s → %s", o.Pallet.ID, o.Partner.ID)
		}
	}
	in.Stops = nil
	if got := mustRun(t, in, p); fmt.Sprint(got.Offers) != fmt.Sprint(r.Offers) {
		t.Error("delivery sheet changed the offers")
	}
}

func TestScale(t *testing.T) {
	var in Input
	for i := range 120 {
		pt := partner(fmt.Sprintf("P-%04d", i), 6, 6)
		pt.HasFreezer = true
		pt.SameDay = []SameDay{SameDayYes, SameDayCallFirst, SameDayUnknown}[i%3]
		in.Partners = append(in.Partners, pt)
		for d := range 2 {
			in.Events = append(in.Events, event(day("2026-12-11").AddDate(0, 0, (i+3*d)%6).Format(dateLayout), pt.ID, "Pantry day", i*3))
		}
	}
	storages := []Storage{Refrigerated, Frozen, Dry}
	for i := range 1000 {
		in.Pallets = append(in.Pallets, pallet(fmt.Sprintf("U%04d", i), storages[i%3], 5-i%6/2, 40, 0))
	}
	p := DefaultParams()
	if _, err := newWeights(int64(5000*p.SharesPerPallet+1), p.Horizon); err == nil {
		t.Fatal("share-bound weights should overflow at 5000 pallets")
	}
	if _, err := newWeights(5000, p.Horizon); err != nil {
		t.Fatalf("k = 5000: %v", err)
	}
	s := mustRun(t, in, p).Summary()
	if s.OfferedPallets != 1000 || s.OfferedCases != 40000 {
		t.Errorf("summary = %+v", s)
	}
}

func TestCallFirstOnlyToday(t *testing.T) {
	call, no := partner("P-CALL", 1, 0), partner("P-NO", 1, 0)
	call.SameDay, no.SameDay = SameDayCallFirst, SameDayNo
	in := Input{
		Pallets:  []Pallet{pallet("A", Refrigerated, 2, 20, 0), pallet("B", Refrigerated, 2, 20, 0)},
		Partners: []Partner{call, no},
		Events: []Event{event("2026-12-11", "P-CALL", "Pantry day", 10),
			event("2026-12-12", "P-CALL", "Pantry day", 10), event("2026-12-12", "P-NO", "Pantry day", 10)},
	}
	m, err := Build(in, DefaultParams())
	if err != nil {
		t.Fatal(err)
	}
	opts := optionKeys(m)
	today, call12, no12 := opts["A>P-CALL 2026-12-11 16:00"], opts["A>P-CALL 2026-12-12 16:00"], opts["A>P-NO 2026-12-12 16:00"]
	if !today.NeedsCall || call12.NeedsCall || no12.NeedsCall || call12.Cost != no12.Cost {
		t.Errorf("today %+v, call tomorrow %+v, no tomorrow %+v", today, call12, no12)
	}
	r := mustRun(t, in, DefaultParams())
	for _, d := range Drafts(r) {
		calls := slices.ContainsFunc(r.Offers, func(o Offer) bool { return o.Partner.ID == d.PartnerID && o.NeedsCall })
		if strings.Contains(d.Text, "CALL FIRST") != calls {
			t.Errorf("%s draft CALL FIRST = %v, want %v", d.PartnerID, !calls, calls)
		}
	}
}

func TestActToday(t *testing.T) {
	for _, tc := range []struct {
		run       string
		days, ops int
		act       bool
	}{
		{"2026-12-11", 0, 0, true},
		{"2026-12-11", 1, 1, false},
		{"2026-12-11", 2, 1, false},
		{"2026-12-12", 1, 0, true},
		{"2026-12-12", 2, 1, false},
	} {
		p := DefaultParams()
		p.Date = day(tc.run)
		in := Input{Pallets: []Pallet{pallet("A", Dry, tc.days, 20, 5)}}
		r := mustRun(t, in, p)
		if len(r.AtRisk) != 1 {
			t.Fatalf("%s %d: at risk = %+v", tc.run, tc.days, r.AtRisk)
		}
		a := r.AtRisk[0]
		if a.OperatingDaysLeft != tc.ops || a.ActToday != tc.act || strings.Contains(a.Why, "move today") != tc.act {
			t.Errorf("%s %d days: %+v", tc.run, tc.days, a)
		}
		if got := r.Summary().AtRiskActToday; got != map[bool]int{true: 1}[tc.act] {
			t.Errorf("%s %d days: summary act today = %d", tc.run, tc.days, got)
		}
	}
}

func mobileHost(id string) Partner {
	return Partner{ID: id, Type: "Mobile market host", GetsFoodBy: Delivery, SameDay: SameDayYes}
}

func TestRunDateDockOnly(t *testing.T) {
	del := partner("P-DEL", 1, 1)
	del.GetsFoodBy = Delivery
	mob := mobileHost("M-1")
	mob.GetsFoodBy = DockPickup
	in := Input{
		Pallets:  []Pallet{pallet("A", Refrigerated, 2, 20, 0)},
		Partners: []Partner{del, mob, partner("P-DOCK", 1, 1)},
		Events: []Event{event("2026-12-11", "P-DEL", "Pantry day", 10), event("2026-12-12", "P-DEL", "Pantry day", 10),
			event("2026-12-11", "M-1", MobileMarket, 100), event("2026-12-12", "M-1", MobileMarket, 100),
			event("2026-12-11", "P-DOCK", "Pantry day", 10)},
	}
	m, err := Build(in, DefaultParams())
	if err != nil {
		t.Fatal(err)
	}
	opts := optionKeys(m)
	for k, want := range map[string]bool{
		"A>P-DEL 2026-12-11 16:00":  false,
		"A>P-DEL 2026-12-12 16:00":  true,
		"A>M-1 2026-12-11 16:00":    false,
		"A>M-1 2026-12-12 16:00":    true,
		"A>P-DOCK 2026-12-11 16:00": true,
	} {
		if _, got := opts[k]; got != want {
			t.Errorf("%s: arc = %v, want %v", k, got, want)
		}
	}
	for _, o := range mustRun(t, in, DefaultParams()).Offers {
		today := SameDate(o.Event.Date, day("2026-12-11"))
		if today != strings.Contains(o.Reason, "pickup at the MCFB dock today") {
			t.Errorf("reason = %q", o.Reason)
		}
	}
}

func TestMobileCapByHouseholds(t *testing.T) {
	p := DefaultParams()
	for _, tc := range []struct {
		households, perPallet int
		want                  int64
	}{
		{70, 35, 40}, {100, 35, 57}, {210, 35, 120}, {17, 35, 10}, {0, 35, 0}, {-5, 35, 0}, {100, 50, 40},
	} {
		p.MobileHouseholdsPerPallet = tc.perPallet
		e := event("2026-12-12", "M-1", MobileMarket, tc.households)
		if kind, got := PoolFor(e, mobileHost("M-1"), Dry, p); kind != MobilePool || got != tc.want {
			t.Errorf("%d households / %d: %s cap %d, want %d", tc.households, tc.perPallet, kind, got, tc.want)
		}
	}
	in := Input{
		Pallets:  []Pallet{pallet("A", Dry, 2, 20, 0), pallet("B", Dry, 2, 20, 0)},
		Partners: []Partner{mobileHost("M-1")},
		Events:   []Event{event("2026-12-12", "M-1", MobileMarket, 35)},
	}
	r := mustRun(t, in, DefaultParams())
	if s := r.Summary(); s.OfferedCases != 20 || s.RerunCases != 20 {
		t.Errorf("35 households: %+v", s)
	}
	p = DefaultParams()
	p.MobileHouseholdsPerPallet = 0
	if _, err := Build(in, p); err == nil {
		t.Error("want error for 0 households per pallet")
	}
}

func TestNoFrozenAtMobileMarket(t *testing.T) {
	mob := mobileHost("M-1")
	mob.HasFreezer, mob.HasCooler = true, true
	in := Input{
		Pallets:  []Pallet{pallet("F", Frozen, 2, 20, 0), pallet("R", Refrigerated, 2, 20, 0)},
		Partners: []Partner{mob},
		Events:   []Event{event("2026-12-12", "M-1", MobileMarket, 200)},
	}
	m, err := Build(in, DefaultParams())
	if err != nil {
		t.Fatal(err)
	}
	opts := optionKeys(m)
	if _, ok := opts["F>M-1 2026-12-12 16:00"]; ok {
		t.Error("frozen went to a mobile market")
	}
	if _, ok := opts["R>M-1 2026-12-12 16:00"]; !ok {
		t.Error("refrigerated should go to a mobile market")
	}
}
