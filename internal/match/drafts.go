package match

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Draft is a plain-text offer message for one partner, for staff to edit and send.
type Draft struct {
	PartnerID string
	Text      string
}

// Drafts returns one draft per partner with offers, by partner_id.
// Offers keep their Result order within a draft.
func Drafts(r Result) []Draft {
	by := map[string][]Offer{}
	for _, o := range r.Offers {
		by[o.Partner.ID] = append(by[o.Partner.ID], o)
	}
	var out []Draft
	for _, id := range slices.Sorted(maps.Keys(by)) {
		out = append(out, Draft{id, draftText(r.Params, by[id])})
	}
	return out
}

func draftText(p Params, offers []Offer) string {
	pt := offers[0].Partner
	var b strings.Builder
	b.WriteString("DRAFT for staff review. Edit before sending; neardate sends nothing.\n")
	if slices.ContainsFunc(offers, func(o Offer) bool { return o.NeedsCall }) {
		ans := string(pt.SameDay)
		if ans == "" {
			ans = "unknown"
		}
		fmt.Fprintf(&b, "CALL FIRST: same-day answer is %s. Phone %s before sending.\n", ans, pt.ID)
	}
	fmt.Fprintf(&b, "\nTo: %s (%s)\nSubject: Near-date food offer from MCFB, %s\n\n", pt.ID, pt.Type, p.Date.Format("Mon Jan 2"))
	b.WriteString("MCFB has short-life food for your upcoming distribution. It needs to go out soon:\n\n")
	for _, o := range offers {
		fmt.Fprintf(&b, "- %s (%s, pallet %s), %d cases, about %d lbs, %s left, for your %s %s %s.\n",
			o.Pallet.Item, o.Pallet.Storage, o.Pallet.ID, o.Cases, o.ApproxLbs, days(o.DaysLeft),
			strings.ToLower(o.Event.Type), o.Event.Date.Format("Mon Jan 2"), o.Event.Opens())
		fmt.Fprintf(&b, "  Getting there: %s.\n", getsThere(o))
		if o.Destinations > 1 {
			n, s := o.Destinations-1, "s"
			if n == 1 {
				s = ""
			}
			fmt.Fprintf(&b, "  Shared: this pallet is split with %d other partner%s; these cases are your part.\n", n, s)
		}
	}
	b.WriteString("\nPlease confirm by ____ (time) whether you can take this. If we don't hear back, we will offer it to another partner.\n\nThank you,\nMCFB\n")
	return b.String()
}

func getsThere(o Offer) string {
	switch {
	case o.TruckToday:
		return "on the MCFB truck already coming to you today"
	case slices.Contains(o.Flags, "needs added stop"):
		return "MCFB would add a stop for you on today's truck"
	case slices.Contains(o.Flags, "partner pickup today"):
		return "your pickup at the MCFB dock today"
	case o.Partner.GetsFoodBy == DockPickup:
		return "your pickup at the MCFB dock"
	}
	return "MCFB delivery"
}

// WriteDrafts writes each draft to dir/<partner_id>.txt and removes
// other .txt files there, so a stale draft is never mistaken for today's.
func WriteDrafts(dir string, r Result) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	old, err := filepath.Glob(filepath.Join(dir, "*.txt"))
	if err != nil {
		return err
	}
	for _, f := range old {
		if err := os.Remove(f); err != nil {
			return err
		}
	}
	for _, d := range Drafts(r) {
		if d.PartnerID == "" || filepath.Base(d.PartnerID) != d.PartnerID || d.PartnerID == ".." {
			return fmt.Errorf("partner_id %q can't be a file name", d.PartnerID)
		}
		if err := os.WriteFile(filepath.Join(dir, d.PartnerID+".txt"), []byte(d.Text), 0o644); err != nil {
			return err
		}
	}
	return nil
}
