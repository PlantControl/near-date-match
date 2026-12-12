package main

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PlantControl/near-date-match/internal/match"
)

var update = flag.Bool("update", false, "rewrite golden files")

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", "golden", name)
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from golden:\n--- got\n%s\n--- want\n%s", name, got, want)
	}
}

func TestRunGolden(t *testing.T) {
	out := t.TempDir()
	var stdout, stderr bytes.Buffer
	if code := cli([]string{"run", "-data", "../../internal/match/testdata/rules", "-out", out}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	for _, o := range outputs {
		got, err := os.ReadFile(filepath.Join(out, o.name))
		if err != nil {
			t.Fatal(err)
		}
		golden(t, o.name, got)
	}
	golden(t, "summary.txt", []byte(strings.ReplaceAll(stdout.String(), out, "OUT")))
}

func TestRunWithoutDeliverySheet(t *testing.T) {
	data := t.TempDir()
	for _, name := range []string{match.InventoryFile, match.PartnersFile, match.CalendarFile} {
		b, err := os.ReadFile(filepath.Join("../../internal/match/testdata/rules", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(data, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out := t.TempDir()
	var stdout, stderr bytes.Buffer
	if code := cli([]string{"run", "-data", data, "-out", out}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "No delivery sheet found") {
		t.Errorf("stdout = %s", stdout.String())
	}
	offers, err := os.ReadFile(filepath.Join(out, "offers.csv"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ReplaceAll(string(offers), "truck already going (mobile market drop)", ""), "truck already going") {
		t.Errorf("truck without a sheet:\n%s", offers)
	}
}

func TestRunErrors(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"run", "-data", "testdata/nowhere"}, "missing file testdata/nowhere/p1_inventory_on_hand.csv"},
		{[]string{"run", "-data", "../../internal/match/testdata/bad"}, "p1_inventory_on_hand.csv:3: column est_days_left"},
		{[]string{"run", "-date", "Dec 11"}, `-date "Dec 11": want YYYY-MM-DD`},
		{[]string{"run", "-same-day-cutoff", "1pm"}, "-same-day-cutoff"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cli(tc.args, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), tc.want) {
			t.Errorf("%v: exit %d, stderr %q", tc.args, code, stderr.String())
		}
	}
	var stderr bytes.Buffer
	if code := cli(nil, &bytes.Buffer{}, &stderr); code != 2 || !strings.Contains(stderr.String(), "run") {
		t.Errorf("usage: exit %d %q", code, stderr.String())
	}
}
