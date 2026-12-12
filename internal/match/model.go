package match

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"time"
)

// Params are the run settings. Cutoff and mobile cap are unconfirmed assumptions.
type Params struct {
	Date               time.Time
	Horizon            int
	SharesPerPallet    int
	SameDayCutoff      Clock
	MobileExtraPallets int
}

// DefaultParams returns the Dec 11 run settings.
func DefaultParams() Params {
	return Params{
		Date:               time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC),
		Horizon:            5,
		SharesPerPallet:    20,
		SameDayCutoff:      13 * 60,
		MobileExtraPallets: 2,
	}
}

func (p Params) validate() error {
	switch {
	case p.Date.IsZero():
		return errors.New("run date is required")
	case p.Horizon < 0:
		return errors.New("horizon must be 0 or more days")
	case p.SharesPerPallet < 1:
		return errors.New("shares per pallet must be at least 1")
	case p.SameDayCutoff < 0:
		return errors.New("same-day cutoff must be HH:MM")
	case p.MobileExtraPallets < 0:
		return errors.New("mobile extra pallets must be 0 or more")
	}
	return nil
}

// Unit is a supply pallet: free cases with est_days_left in 0..horizon.
type Unit struct {
	Pallet    Pallet
	DaysLeft  int
	Free      int
	Shares    int64
	ShipToday bool
}

// Slot is an open event with its partner. TruckToday means a run-date
// delivery stop at or after 09:00 (truck bonus); OnSheetToday means any run-date stop.
type Slot struct {
	Event        Event
	Partner      Partner
	OnSheetToday bool
	TruckToday   bool
}

// PoolKind says which capacity a pool caps.
type PoolKind string

const (
	ColdPool   PoolKind = "cold"
	DryPool    PoolKind = "dry"
	MobilePool PoolKind = "mobile"
)

// Pool is a per-event capacity in shares.
type Pool struct {
	Slot int
	Kind PoolKind
	Cap  int64
}

// Option is an allowed pallet→event placement with its per-share cost.
type Option struct {
	Unit, Slot, Pool int
	Cost             int64
	NeedsCall        bool
}

// Model is the built placement problem; a greedy baseline can reuse it.
// Options are ordered by unit, then slot.
type Model struct {
	Params       Params
	Units        []Unit
	Slots        []Slot
	Pools        []Pool
	Options      []Option
	OverflowCost []int64
}

// SameDate reports whether a and b fall on the same calendar day.
func SameDate(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

func dayOffset(from, to time.Time) int {
	f := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.UTC)
	t := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, time.UTC)
	return int(math.Round(t.Sub(f).Hours() / 24))
}

// EventOpen reports whether an event can take any offer in this run.
func EventOpen(e Event, p Params) bool {
	if e.Cancelled || e.Type == SchoolPantryDay {
		return false
	}
	off := dayOffset(p.Date, e.Date)
	if off < 0 || off > p.Horizon {
		return false
	}
	return off > 0 || (e.Opens() != NoClock && e.Opens() >= p.SameDayCutoff)
}

// Eligible reports whether a pallet with daysLeft may go to event e of partner pt.
func Eligible(pl Pallet, daysLeft int, e Event, pt Partner, p Params) bool {
	if !EventOpen(e, p) {
		return false
	}
	off := dayOffset(p.Date, e.Date)
	if off > daysLeft {
		return false
	}
	if off == 0 && pt.SameDay == SameDayNo {
		return false
	}
	mobile := e.Type == MobileMarket
	switch pl.Storage {
	case Refrigerated:
		return pt.HasCooler || mobile
	case Frozen:
		return pt.HasFreezer
	default:
		return pt.DryPallets > 0 || mobile
	}
}

// NeedsCall reports whether staff must call before offering.
func NeedsCall(pt Partner) bool {
	return pt.SameDay == SameDayCallFirst || pt.SameDay == SameDayUnknown
}

// PoolFor returns the capacity kind and cap, in shares, an event offers for storage s.
func PoolFor(e Event, pt Partner, s Storage, p Params) (PoolKind, int64) {
	sp := float64(p.SharesPerPallet)
	switch {
	case e.Type == MobileMarket:
		return MobilePool, int64(p.MobileExtraPallets * p.SharesPerPallet)
	case s == Dry:
		return DryPool, int64(math.Round(pt.DryPallets * sp))
	default:
		return ColdPool, int64(math.Round(pt.ColdPallets * sp))
	}
}

// SupplyShares is max(1, round(shares × free / on hand)).
func SupplyShares(pl Pallet, sharesPerPallet int) int64 {
	if pl.CasesOnHand <= 0 {
		return 1
	}
	return max(1, int64(math.Round(float64(sharesPerPallet)*float64(pl.Free())/float64(pl.CasesOnHand))))
}

// IsSupply reports whether a pallet enters the match.
func IsSupply(pl Pallet, p Params) bool {
	return pl.Free() > 0 && pl.EstDaysLeft != nil && *pl.EstDaysLeft >= 0 && *pl.EstDaysLeft <= p.Horizon
}

// TruckPartners returns partners on the run date's delivery sheet (any window)
// and those whose stop starts at or after 09:00, which get the truck bonus.
func TruckPartners(stops []Stop, date time.Time) (onSheet, truck map[string]bool, err error) {
	onSheet, truck = map[string]bool{}, map[string]bool{}
	for _, s := range stops {
		if s.StopType != Delivery || !SameDate(s.Date, date) {
			continue
		}
		c, err := s.WindowStart()
		if err != nil {
			return nil, nil, fmt.Errorf("delivery sheet %s stop %s: window_given: %w", s.Date.Format(dateLayout), s.Who, err)
		}
		onSheet[s.Who] = true
		if c >= 9*60 {
			truck[s.Who] = true
		}
	}
	return onSheet, truck, nil
}

const hhCap = 500

type weights struct{ truck, day, call, overflow int64 }

// newWeights makes each cost tier outweigh the whole sum of the tiers below it.
func newWeights(totalShares int64, horizon int) (weights, error) {
	n := float64(totalShares + 1)
	h := float64(horizon)
	hh := float64(hhCap / 10)
	truck := hh*n + 1
	day := (truck+hh)*n + 1
	call := (day*h+truck+hh)*n + 1
	overflow := (call+day*h+truck+hh)*n + 1
	if overflow*(h+1) > 1e18 {
		return weights{}, errors.New("too many pallets for exact ranking; lower shares per pallet or horizon")
	}
	return weights{int64(truck), int64(day), int64(call), int64(overflow)}, nil
}

func (w weights) offer(off int, needsCall, truck bool, households int) int64 {
	c := int64(off)*w.day + int64(hhCap-min(max(households, 0), hhCap))/10
	if needsCall {
		c += w.call
	}
	if !truck {
		c += w.truck
	}
	return c
}

// Build turns the input into a placement model.
func Build(in Input, p Params) (*Model, error) {
	if err := p.validate(); err != nil {
		return nil, err
	}
	partners := make(map[string]Partner, len(in.Partners))
	for _, pt := range in.Partners {
		partners[pt.ID] = pt
	}
	onSheet, truck, err := TruckPartners(in.Stops, p.Date)
	if err != nil {
		return nil, err
	}
	m := &Model{Params: p}
	for _, e := range in.Events {
		pt, ok := partners[e.PartnerID]
		if !ok {
			return nil, fmt.Errorf("calendar %s: unknown partner %s", e.Date.Format(dateLayout), e.PartnerID)
		}
		if EventOpen(e, p) {
			m.Slots = append(m.Slots, Slot{Event: e, Partner: pt, OnSheetToday: onSheet[pt.ID], TruckToday: truck[pt.ID]})
		}
	}
	sort.SliceStable(m.Slots, func(i, j int) bool {
		a, b := m.Slots[i].Event, m.Slots[j].Event
		if !a.Date.Equal(b.Date) {
			return a.Date.Before(b.Date)
		}
		if a.Opens() != b.Opens() {
			return a.Opens() < b.Opens()
		}
		return a.PartnerID < b.PartnerID
	})
	var total int64
	for _, pl := range in.Pallets {
		if IsSupply(pl, p) {
			u := Unit{Pallet: pl, DaysLeft: *pl.EstDaysLeft, Free: pl.Free(), Shares: SupplyShares(pl, p.SharesPerPallet)}
			m.Units = append(m.Units, u)
			total += u.Shares
		}
	}
	sort.SliceStable(m.Units, func(i, j int) bool {
		if m.Units[i].DaysLeft != m.Units[j].DaysLeft {
			return m.Units[i].DaysLeft < m.Units[j].DaysLeft
		}
		return m.Units[i].Pallet.ID < m.Units[j].Pallet.ID
	})
	w, err := newWeights(total, p.Horizon)
	if err != nil {
		return nil, err
	}
	pools := map[[2]int]int{}
	for ui := range m.Units {
		u := &m.Units[ui]
		u.ShipToday = true
		for si, s := range m.Slots {
			if !Eligible(u.Pallet, u.DaysLeft, s.Event, s.Partner, p) {
				continue
			}
			kind, cap := PoolFor(s.Event, s.Partner, u.Pallet.Storage, p)
			if cap <= 0 {
				continue
			}
			key := [2]int{si, int(kind[0])}
			pi, ok := pools[key]
			if !ok {
				pi = len(m.Pools)
				pools[key] = pi
				m.Pools = append(m.Pools, Pool{Slot: si, Kind: kind, Cap: cap})
			}
			off := dayOffset(p.Date, s.Event.Date)
			nc := NeedsCall(s.Partner)
			m.Options = append(m.Options, Option{
				Unit: ui, Slot: si, Pool: pi, NeedsCall: nc,
				Cost: w.offer(off, nc, s.TruckToday, s.Event.ExpectedHouseholds),
			})
			if off > 0 {
				u.ShipToday = false
			}
		}
		m.OverflowCost = append(m.OverflowCost, w.overflow*int64(p.Horizon+1-u.DaysLeft))
	}
	for ui := range m.Units {
		if !m.hasOption(ui) {
			m.Units[ui].ShipToday = false
		}
	}
	return m, nil
}

func (m *Model) hasOption(ui int) bool {
	i := sort.Search(len(m.Options), func(i int) bool { return m.Options[i].Unit >= ui })
	return i < len(m.Options) && m.Options[i].Unit == ui
}
