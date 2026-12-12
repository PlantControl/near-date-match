package match

import (
	"encoding/csv"
	"io"
	"strconv"
	"strings"
)

var palletCols = []string{"pallet_id", "item_description", "storage", "location", "est_days_left", "est_basis"}

func palletRow(p Pallet) []string {
	d := ""
	if p.EstDaysLeft != nil {
		d = strconv.Itoa(*p.EstDaysLeft)
	}
	return []string{p.ID, p.Item, string(p.Storage), p.Location, d, p.EstBasis}
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func writeCSV(w io.Writer, head []string, n int, row func(int) []string) error {
	cw := csv.NewWriter(w)
	cw.Write(head)
	for i := range n {
		cw.Write(row(i))
	}
	cw.Flush()
	return cw.Error()
}

// OffersHeader is the offers.csv header.
var OffersHeader = append(append([]string{}, palletCols...),
	"cases", "approx_lbs", "destinations", "partner_id", "event_date", "distribution_type",
	"start_time", "gets_food_by", "truck_today", "flags", "needs_call", "reason")

// WriteOffersCSV writes offers in order.
func WriteOffersCSV(w io.Writer, offers []Offer) error {
	return writeCSV(w, OffersHeader, len(offers), func(i int) []string {
		o := offers[i]
		return append(palletRow(o.Pallet),
			strconv.Itoa(o.Cases), strconv.Itoa(o.ApproxLbs), strconv.Itoa(o.Destinations),
			o.Partner.ID, o.Event.Date.Format(dateLayout), o.Event.Type, o.Event.Start.String(),
			o.Partner.GetsFoodBy, yesNo(o.TruckToday), strings.Join(o.Flags, "; "), yesNo(o.NeedsCall), o.Reason)
	})
}

// OverflowHeader is the overflow.csv header.
var OverflowHeader = append(append([]string{}, palletCols...), "free_cases", "cases_left", "action", "reason")

// WriteOverflowCSV writes overflow rows in order.
func WriteOverflowCSV(w io.Writer, rows []Overflow) error {
	return writeCSV(w, OverflowHeader, len(rows), func(i int) []string {
		o := rows[i]
		return append(palletRow(o.Pallet), strconv.Itoa(o.Free), strconv.Itoa(o.Cases), o.Action, o.Reason)
	})
}

// FlaggedHeader is the check.csv header.
var FlaggedHeader = append(append([]string{}, palletCols...), "cases_on_hand", "cases_on_open_orders", "why")

// WriteFlaggedCSV writes check rows in order.
func WriteFlaggedCSV(w io.Writer, rows []Flagged) error {
	return writeCSV(w, FlaggedHeader, len(rows), func(i int) []string {
		f := rows[i]
		return append(palletRow(f.Pallet), strconv.Itoa(f.Pallet.CasesOnHand), strconv.Itoa(f.Pallet.OpenOrderCases), f.Why)
	})
}

// AtRiskHeader is the at_risk.csv header.
var AtRiskHeader = append(append([]string{}, FlaggedHeader...), "operating_days_left", "act_today")

// WriteAtRiskCSV writes at-risk rows in order.
func WriteAtRiskCSV(w io.Writer, rows []AtRisk) error {
	return writeCSV(w, AtRiskHeader, len(rows), func(i int) []string {
		a := rows[i]
		return append(palletRow(a.Pallet), strconv.Itoa(a.Pallet.CasesOnHand), strconv.Itoa(a.Pallet.OpenOrderCases), a.Why,
			strconv.Itoa(a.OperatingDaysLeft), yesNo(a.ActToday))
	})
}
