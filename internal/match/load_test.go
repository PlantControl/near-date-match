package match

import (
	"strings"
	"testing"
)

func TestLoadRulesFixture(t *testing.T) {
	in, err := LoadDir("testdata/rules")
	if err != nil {
		t.Fatal(err)
	}
	if len(in.Pallets) != 7 || len(in.Partners) != 8 || len(in.Events) != 12 || len(in.Stops) != 4 {
		t.Fatalf("got %d pallets, %d partners, %d events, %d stops", len(in.Pallets), len(in.Partners), len(in.Events), len(in.Stops))
	}
	byID := map[string]Pallet{}
	for _, p := range in.Pallets {
		byID[p.ID] = p
	}
	if p := byID["X9"]; p.EstDaysLeft != nil {
		t.Errorf("blank est_days_left = %d, want nil", *p.EstDaysLeft)
	}
	if p := byID["R0"]; p.EstDaysLeft == nil || *p.EstDaysLeft != 0 || p.OpenOrderCases != 0 || p.LabelDate.IsZero() {
		t.Errorf("R0 = %+v", p)
	}
	if p := byID["XN"]; *p.EstDaysLeft != -2 || p.OpenOrderCases != 5 || p.Free() != 15 {
		t.Errorf("XN = %+v", p)
	}
	pt := map[string]Partner{}
	for _, p := range in.Partners {
		pt[p.ID] = p
	}
	if pt["P-08"].SameDay != SameDayUnknown || pt["P-06"].SameDay != SameDayNo || pt["P-07"].SameDay != SameDayCallFirst {
		t.Errorf("same-day answers: %q %q %q", pt["P-08"].SameDay, pt["P-06"].SameDay, pt["P-07"].SameDay)
	}
	if pt["P-06"].ColdPallets != 0.5 {
		t.Errorf("fractional storage = %v", pt["P-06"].ColdPallets)
	}
	var cancelled int
	for _, e := range in.Events {
		if e.Cancelled {
			cancelled++
		}
		if e.Type == MobileMarket && (e.Opens().String() != "16:00" || *e.PalletsPlanned != 8) {
			t.Errorf("mobile market = %+v", e)
		}
	}
	if cancelled != 1 {
		t.Errorf("cancelled = %d", cancelled)
	}
}

func TestLoadBadRow(t *testing.T) {
	_, err := loadFile("testdata/bad", InventoryFile, LoadPallets)
	if err == nil || !strings.Contains(err.Error(), "p1_inventory_on_hand.csv:3: column est_days_left") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadMissingColumn(t *testing.T) {
	_, err := LoadPartners(strings.NewReader("partner_id\nP-1\n"), "p.csv")
	if err == nil || !strings.Contains(err.Error(), "p.csv:2: column type: missing from header") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadDirMissingFile(t *testing.T) {
	if _, err := LoadDir("testdata/bad"); err == nil || !strings.Contains(err.Error(), "est_days_left") {
		t.Fatalf("err = %v", err)
	}
	if _, err := LoadDir("testdata/none"); err == nil {
		t.Fatal("want error for missing dir")
	}
}

func TestLoadSample(t *testing.T) {
	in, err := LoadDir("../../data/sample")
	if err != nil {
		t.Fatal(err)
	}
	if len(in.Pallets) != 309 || len(in.Partners) != 95 || len(in.Events) != 437 {
		t.Fatalf("got %d pallets, %d partners, %d events", len(in.Pallets), len(in.Partners), len(in.Events))
	}
	var n int
	for _, s := range in.Stops {
		if s.StopType == Delivery && SameDate(s.Date, DefaultParams().Date) {
			n++
		}
	}
	if n != 11 {
		t.Fatalf("Dec 11 deliveries = %d, want 11", n)
	}
}
