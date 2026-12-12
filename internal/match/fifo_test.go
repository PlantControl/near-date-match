package match

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestFIFOFlags(t *testing.T) {
	f, err := os.Open("testdata/fifo/p1_inventory_on_hand.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	ps, err := LoadPallets(f, "fifo")
	if err != nil {
		t.Fatal(err)
	}
	got := FIFOFlags(ps)
	if len(got) != 2 {
		t.Fatalf("got %d flags, want 2 (S1, D1): %+v", len(got), got)
	}
	s, d := got[0], got[1]
	if s.Pallet.ID != "S1" || s.FIFORank != 1 || s.FreshnessRank != 2 || !strings.Contains(s.Why, "FIFO sends it before A2") {
		t.Errorf("S1 = %+v", s)
	}
	if d.Pallet.ID != "D1" || d.FIFORank != 2 || d.FreshnessRank != 1 || !strings.Contains(d.Why, "holds it behind D2") {
		t.Errorf("D1 = %+v", d)
	}
	var buf bytes.Buffer
	if err := WriteFIFOFlagsCSV(&buf, got); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if lines[0] != strings.Join(FIFOFlagsHeader, ",") || !strings.HasPrefix(lines[1], "S1,A,2026-12-01,2026-12-09,6,1,2,") {
		t.Errorf("csv:\n%s", buf.String())
	}
}
