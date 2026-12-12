package flow

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fixture struct {
	name     string
	balances []int64
	arcs     []Arc
}

// fixtures are the inputs of benchmarks/native/compare_highs.py (seed 20261105).
func fixtures(tb testing.TB) []fixture {
	paths, err := filepath.Glob("testdata/*.json")
	if err != nil || len(paths) == 0 {
		tb.Fatal("no fixtures", err)
	}
	var out []fixture
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			tb.Fatal(err)
		}
		var raw struct {
			Balances []int64    `json:"balances"`
			Arcs     [][5]int64 `json:"arcs"`
		}
		if err := json.Unmarshal(data, &raw); err != nil {
			tb.Fatal(err)
		}
		arcs := make([]Arc, len(raw.Arcs))
		for i, a := range raw.Arcs {
			arcs[i] = Arc{Tail: int(a[0]), Head: int(a[1]), Capacity: a[2], Cost: a[3], Lower: a[4]}
		}
		out = append(out, fixture{strings.TrimSuffix(filepath.Base(p), ".json"), raw.Balances, arcs})
	}
	return out
}

func TestFixturesCertify(t *testing.T) {
	for _, f := range fixtures(t) {
		s, err := MinCostFlow(f.balances, f.arcs)
		if err != nil {
			t.Fatalf("%s: %v", f.name, err)
		}
		certify(t, f.balances, f.arcs, s)
	}
}

func BenchmarkMinCostFlow(b *testing.B) {
	for _, f := range fixtures(b) {
		b.Run(f.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := MinCostFlow(f.balances, f.arcs); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
