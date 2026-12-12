package main

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/PlantControl/near-date-match/internal/match"
)

const rulesDir = "../../internal/match/testdata/rules"

var uploadFiles = map[string]string{
	"inventory": match.InventoryFile, "partners": match.PartnersFile,
	"calendar": match.CalendarFile, "deliveries": match.DeliveryFile,
}

func post(t *testing.T, query string, files map[string]string, fields map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for field, path := range files {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		fw, _ := mw.CreateFormFile(field, filepath.Base(path))
		fw.Write(b)
	}
	for k, v := range fields {
		mw.WriteField(k, v)
	}
	mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/v1/match"+query, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	handler().ServeHTTP(rec, req)
	return rec
}

func rulesFiles(dir string, skip ...string) map[string]string {
	m := map[string]string{}
	for field, name := range uploadFiles {
		if !slices.Contains(skip, field) {
			m[field] = filepath.Join(dir, name)
		}
	}
	return m
}

func rulesResult(t *testing.T) match.Result {
	t.Helper()
	in, err := match.LoadDir(rulesDir)
	if err != nil {
		t.Fatal(err)
	}
	r, err := match.Run(in, match.DefaultParams())
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestServeJSON(t *testing.T) {
	rec := post(t, "", rulesFiles(rulesDir), nil)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var got struct {
		Params   map[string]any
		Offers   []map[string]string
		Overflow []map[string]string
		Check    []map[string]string
		AtRisk   []map[string]string `json:"at_risk"`
		Drafts   map[string]string
		Summary  map[string]int
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	r := rulesResult(t)
	if len(got.Offers) != len(r.Offers) || len(got.Overflow) != len(r.Overflow) || len(got.Check) != len(r.Check) || len(got.AtRisk) != len(r.AtRisk) {
		t.Fatalf("lengths: offers %d/%d overflow %d/%d check %d/%d at_risk %d/%d",
			len(got.Offers), len(r.Offers), len(got.Overflow), len(r.Overflow), len(got.Check), len(r.Check), len(got.AtRisk), len(r.AtRisk))
	}
	for i, o := range r.Offers {
		g := got.Offers[i]
		if g["pallet_id"] != o.Pallet.ID || g["partner_id"] != o.Partner.ID || g["cases"] != itoa(o.Cases) {
			t.Errorf("offer %d = %v, want %s→%s %d", i, g, o.Pallet.ID, o.Partner.ID, o.Cases)
		}
	}
	for _, d := range match.Drafts(r) {
		if got.Drafts[d.PartnerID] != d.Text {
			t.Errorf("draft %s differs", d.PartnerID)
		}
	}
	if s := r.Summary(); got.Summary["offered_cases"] != s.OfferedCases || got.Summary["check"] != s.Check {
		t.Errorf("summary %v, want %+v", got.Summary, s)
	}
	if got.Params["date"] != "2026-12-11" || got.Params["same_day_cutoff"] != "13:00" {
		t.Errorf("params %v", got.Params)
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func TestServeCSVAndHTMLMatchCLI(t *testing.T) {
	out := t.TempDir()
	if code := cli([]string{"run", "-data", rulesDir, "-out", out}, &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Fatal("run failed")
	}
	for _, q := range []struct{ query, file, ctype string }{
		{"?format=csv&list=offers", "offers.csv", "text/csv"},
		{"?format=csv&list=overflow", "overflow.csv", "text/csv"},
		{"?format=csv&list=check", "check.csv", "text/csv"},
		{"?format=csv&list=at_risk", "at_risk.csv", "text/csv"},
		{"?format=html", "printout.html", "text/html"},
	} {
		rec := post(t, q.query, rulesFiles(rulesDir), nil)
		want, err := os.ReadFile(filepath.Join(out, q.file))
		if err != nil {
			t.Fatal(err)
		}
		if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), want) || !strings.HasPrefix(rec.Header().Get("Content-Type"), q.ctype) {
			t.Errorf("%s: %d %s, body differs from CLI %s:\n%s", q.query, rec.Code, rec.Header().Get("Content-Type"), q.file, rec.Body)
		}
	}
}

func TestServeParams(t *testing.T) {
	rec := post(t, "", rulesFiles(rulesDir), map[string]string{"horizon": "0", "same_day_cutoff": "09:30", "mobile_households_per_pallet": "50"})
	var got struct{ Params map[string]any }
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Params["horizon"] != 0.0 || got.Params["same_day_cutoff"] != "09:30" || got.Params["mobile_households_per_pallet"] != 50.0 {
		t.Errorf("params %v", got.Params)
	}
}

func TestServeErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		query  string
		files  map[string]string
		fields map[string]string
		want   string
	}{
		{"missing file", "", rulesFiles(rulesDir, "partners"), nil, "missing file partners"},
		{"bad row", "", func() map[string]string {
			m := rulesFiles(rulesDir)
			m["inventory"] = "../../internal/match/testdata/bad/" + match.InventoryFile
			return m
		}(), nil, "inventory:3: column est_days_left"},
		{"bad date", "", rulesFiles(rulesDir), map[string]string{"date": "Dec 11"}, `date "Dec 11"`},
		{"bad int", "", rulesFiles(rulesDir), map[string]string{"horizon": "five"}, "horizon"},
		{"negative horizon", "", rulesFiles(rulesDir), map[string]string{"horizon": "-1"}, "horizon"},
		{"zero mobile households", "", rulesFiles(rulesDir), map[string]string{"mobile_households_per_pallet": "0"}, "mobile households per pallet"},
		{"bad list", "?format=csv&list=nope", rulesFiles(rulesDir), nil, "list"},
		{"bad format", "?format=xml", rulesFiles(rulesDir), nil, "format"},
	} {
		rec := post(t, tc.query, tc.files, tc.fields)
		var e struct{ Error string }
		json.Unmarshal(rec.Body.Bytes(), &e)
		if rec.Code != 400 || !strings.Contains(e.Error, tc.want) {
			t.Errorf("%s: %d %s", tc.name, rec.Code, rec.Body)
		}
	}
}

func TestServeNoDeliveries(t *testing.T) {
	without := post(t, "?format=csv&list=offers", rulesFiles(rulesDir, "deliveries"), nil)
	with := post(t, "?format=csv&list=offers", rulesFiles(rulesDir), nil)
	if without.Code != 200 || with.Code != 200 || !bytes.Equal(with.Body.Bytes(), without.Body.Bytes()) {
		t.Errorf("deliveries changed offers: %d %d\n%s\n---\n%s", with.Code, without.Code, with.Body, without.Body)
	}
}

func TestServeTooLarge(t *testing.T) {
	big := filepath.Join(t.TempDir(), "big.csv")
	if err := os.WriteFile(big, bytes.Repeat([]byte("x"), maxRequestBytes+1), 0o644); err != nil {
		t.Fatal(err)
	}
	files := rulesFiles(rulesDir)
	files["inventory"] = big
	if rec := post(t, "", files, nil); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

func TestHealthz(t *testing.T) {
	rec := httptest.NewRecorder()
	handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != 200 {
		t.Errorf("%d", rec.Code)
	}
}
