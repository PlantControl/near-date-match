package match

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strconv"
	"time"
)

// FIFOFlag is a sorted pallet that "oldest first" by donation date puts in the
// wrong place against days left. Ranks are within its item_code, 1 = first out.
type FIFOFlag struct {
	Pallet                  Pallet
	FIFORank, FreshnessRank int
	Why                     string
}

// FIFOFlags compares, per item_code with more than one dated pallet, the order
// by donation_date_on_record with the order by est_days_left, and flags sorted
// pallets that FIFO misplaces against another pallet of the same item.
// Pallets without a days-left estimate are left out.
func FIFOFlags(pallets []Pallet) []FIFOFlag {
	groups := map[string][]Pallet{}
	for _, p := range pallets {
		if p.EstDaysLeft != nil {
			groups[p.ItemCode] = append(groups[p.ItemCode], p)
		}
	}
	var out []FIFOFlag
	for _, g := range groups {
		if len(g) < 2 {
			continue
		}
		for _, p := range g {
			if p.SortedOn.IsZero() {
				continue
			}
			f := FIFOFlag{
				Pallet:        p,
				FIFORank:      1 + count(g, func(q Pallet) bool { return q.Donated.Before(p.Donated) }),
				FreshnessRank: 1 + count(g, func(q Pallet) bool { return *q.EstDaysLeft < *p.EstDaysLeft }),
				Why:           fifoWhy(p, g),
			}
			if f.FIFORank != f.FreshnessRank && f.Why != "" {
				out = append(out, f)
			}
		}
	}
	slices.SortFunc(out, func(a, b FIFOFlag) int {
		if c := cmp.Compare(a.Pallet.ItemCode, b.Pallet.ItemCode); c != 0 {
			return c
		}
		return cmp.Compare(a.Pallet.ID, b.Pallet.ID)
	})
	return out
}

// fifoWhy names the most telling pallet FIFO orders the wrong way round against p;
// empty if there is none (ties alone are not flagged).
func fifoWhy(p Pallet, g []Pallet) string {
	d := *p.EstDaysLeft
	var late, early *Pallet
	for i := range g {
		q := &g[i]
		qd := *q.EstDaysLeft
		switch {
		case q.Donated.After(p.Donated) && qd < d:
			if late == nil || qd < *late.EstDaysLeft {
				late = q
			}
		case q.Donated.Before(p.Donated) && qd > d:
			if early == nil || q.Donated.Before(early.Donated) {
				early = q
			}
		}
	}
	day := func(t time.Time) string { return t.Format(time.DateOnly) }
	switch {
	case late != nil:
		return fmt.Sprintf("record date %s looks older, but sorted %s with %s; FIFO sends it before %s (%s)",
			day(p.Donated), day(p.SortedOn), daysText(d), late.ID, daysText(*late.EstDaysLeft))
	case early != nil:
		return fmt.Sprintf("sorted %s, %s; FIFO by record date %s holds it behind %s (%s, %s)",
			day(p.SortedOn), daysText(d), day(p.Donated), early.ID, day(early.Donated), daysText(*early.EstDaysLeft))
	}
	return ""
}

func daysText(d int) string {
	if d < 0 {
		return fmt.Sprintf("estimate passed %d day(s) ago", -d)
	}
	return fmt.Sprintf("%d day(s) left", d)
}

func count(g []Pallet, f func(Pallet) bool) int {
	n := 0
	for _, q := range g {
		if f(q) {
			n++
		}
	}
	return n
}

// FIFOFlagsHeader is the fifo_flags.csv header.
var FIFOFlagsHeader = []string{"pallet_id", "item_code", "donation_date_on_record", "sorted_on", "est_days_left", "fifo_rank", "freshness_rank", "why"}

// WriteFIFOFlagsCSV writes FIFO flags in order.
func WriteFIFOFlagsCSV(w io.Writer, rows []FIFOFlag) error {
	return writeCSV(w, FIFOFlagsHeader, len(rows), func(i int) []string {
		f := rows[i]
		p := f.Pallet
		return []string{p.ID, p.ItemCode, p.Donated.Format(time.DateOnly), p.SortedOn.Format(time.DateOnly),
			strconv.Itoa(*p.EstDaysLeft), strconv.Itoa(f.FIFORank), strconv.Itoa(f.FreshnessRank), f.Why}
	})
}
