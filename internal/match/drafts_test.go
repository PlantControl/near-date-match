package match

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

var update = flag.Bool("update", false, "rewrite golden files")

func TestDraftsGolden(t *testing.T) {
	in, err := LoadDir("testdata/drafts")
	if err != nil {
		t.Fatal(err)
	}
	r, err := Run(in, DefaultParams())
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	stale := filepath.Join(dir, "OLD.txt")
	if err := os.WriteFile(stale, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteDrafts(dir, r); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*"))
	var names []string
	for _, f := range files {
		names = append(names, filepath.Base(f))
	}
	if want := []string{"C-02.txt", "Y-01.txt"}; !slices.Equal(names, want) {
		t.Fatalf("drafts %v, want %v (none for N-03, stale removed)", names, want)
	}
	for _, name := range names {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join("testdata", "drafts", "golden", name)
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
}

func TestDraftsBadPartnerID(t *testing.T) {
	r := Result{Params: DefaultParams(), Offers: []Offer{{Partner: Partner{ID: "../x"}}}}
	if err := WriteDrafts(t.TempDir(), r); err == nil {
		t.Error("want error for partner_id with a path")
	}
}
