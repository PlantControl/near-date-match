package main

import (
	"bytes"
	"encoding/csv"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRunWritesDraftPerOfferedPartner(t *testing.T) {
	out := t.TempDir()
	var stdout, stderr bytes.Buffer
	if code := cli([]string{"run", "-data", "../../internal/match/testdata/rules", "-out", out}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	f, err := os.Open(filepath.Join(out, "offers.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	col := slices.Index(rows[0], "partner_id")
	var want []string
	for _, row := range rows[1:] {
		want = append(want, row[col]+".txt")
	}
	slices.Sort(want)
	want = slices.Compact(want)
	files, _ := filepath.Glob(filepath.Join(out, "drafts", "*.txt"))
	var got []string
	for _, f := range files {
		got = append(got, filepath.Base(f))
	}
	if len(want) == 0 || !slices.Equal(got, want) {
		t.Errorf("drafts %v, want %v", got, strings.Join(want, " "))
	}
}
