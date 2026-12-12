package match

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestPrintoutHTML(t *testing.T) {
	p := DefaultParams()
	tomorrow := p.Date.AddDate(0, 0, 1)
	pal := func(id, item string) Pallet {
		return Pallet{ID: id, Item: item, Storage: Refrigerated, Location: "C-01"}
	}
	off := func(pl Pallet, partner, by string, d time.Time, dest int, flags ...string) Offer {
		return Offer{Pallet: pl, Cases: 5, Destinations: dest, Partner: Partner{ID: partner, GetsFoodBy: by}, Event: Event{Date: d}, Flags: flags}
	}
	a, b := pal("PA", "MILK <1 GAL> & CO"), pal("PB", "BREAD")
	r := Result{Params: p, Offers: []Offer{
		off(a, "P-1", Delivery, tomorrow, 2, "split"),
		off(b, "P-2", DockPickup, p.Date, 1, "partner pickup today"),
		off(a, "P-3", DockPickup, p.Date, 2, "partner pickup today", "ship today", "split"),
	}, Check: []Flagged{{Pallet: b}}}
	r.Offers[1].NeedsCall = true
	var buf bytes.Buffer
	if err := WritePrintoutHTML(&buf, r); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	for _, want := range []string{
		"MILK &lt;1 GAL&gt; &amp; CO",
		"Approved by",
		"food-safety check 1 pallets",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(got, "<script") || strings.Contains(got, "http") {
		t.Error("printout has a script or external link")
	}
	cell := regexp.MustCompile(`<td>(P[AB])</td>.*?<td>(\d/\d)?</td><td>(P-\d)</td><td>([a-z ]+)</td><td class="mark">(CALL)?</td>`)
	var rows []string
	for _, m := range cell.FindAllStringSubmatch(got, -1) {
		rows = append(rows, strings.Join(m[1:], " "))
	}
	want := []string{"PA 2/2 P-3 dock ", "PB  P-2 dock CALL", "PA 1/2 P-1 truck "}
	if strings.Join(rows, "|") != strings.Join(want, "|") {
		t.Errorf("rows\n got %q\nwant %q", rows, want)
	}
	heads := regexp.MustCompile(`<h2[^>]*>([^<]*)</h2>`).FindAllStringSubmatch(got, -1)
	if len(heads) != 3 || !strings.Contains(heads[0][1], "SHIP TODAY") || strings.Contains(heads[1][1], "SHIP") || !strings.Contains(heads[2][1], "Sat Dec 12") {
		t.Errorf("group heads %q", heads)
	}
}

func TestPrintoutSampleHasEveryOffer(t *testing.T) {
	in, err := LoadDir("../../data/sample")
	if err != nil {
		t.Fatal(err)
	}
	r := mustRun(t, in, DefaultParams())
	var buf bytes.Buffer
	if err := WritePrintoutHTML(&buf, r); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(buf.String(), `<span class="box">`); n != len(r.Offers) {
		t.Errorf("%d rows, want %d offers", n, len(r.Offers))
	}
}
