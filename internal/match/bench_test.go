package match

import (
	"fmt"
	"testing"
)

func scaleInput(pallets int) Input {
	var in Input
	partners := max(pallets/8, 12)
	for i := range partners {
		pt := partner(fmt.Sprintf("P-%05d", i), 6, 6)
		pt.HasFreezer = i%2 == 0
		pt.SameDay = []SameDay{SameDayYes, SameDayCallFirst, SameDayUnknown}[i%3]
		if i%2 == 0 {
			pt.GetsFoodBy = DockPickup
		}
		in.Partners = append(in.Partners, pt)
		for d := range 2 {
			in.Events = append(in.Events, event(day("2026-12-11").AddDate(0, 0, (i+3*d)%6).Format(dateLayout), pt.ID, "Pantry day", 20+i%200))
		}
	}
	storages := []Storage{Refrigerated, Frozen, Dry}
	for i := range pallets {
		in.Pallets = append(in.Pallets, pallet(fmt.Sprintf("U%05d", i), storages[i%3], i%6, 40, 0))
	}
	return in
}

func benchRun(b *testing.B, in Input) {
	p := DefaultParams()
	m, err := Build(in, p)
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := Run(in, p); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(len(m.Units)+len(m.Pools)+1), "nodes")
	b.ReportMetric(float64(len(m.Options)+len(m.Units)+len(m.Pools)), "arcs")
}

func BenchmarkRunSample(b *testing.B) {
	in, err := LoadDir("../../data/sample")
	if err != nil {
		b.Fatal(err)
	}
	benchRun(b, in)
}

func BenchmarkRunScale(b *testing.B) {
	for _, n := range []int{250, 1000, 2500} {
		b.Run(fmt.Sprintf("pallets=%d", n), func(b *testing.B) { benchRun(b, scaleInput(n)) })
	}
}
