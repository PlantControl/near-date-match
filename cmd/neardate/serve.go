package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/PlantControl/near-date-match/internal/match"
)

const maxRequestBytes = 10 << 20

func serveCmd(args []string, stdout, stderr io.Writer) error {
	fl := flag.NewFlagSet("neardate serve", flag.ContinueOnError)
	fl.SetOutput(stderr)
	addr := fl.String("addr", ":8080", "listen address")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if fl.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fl.Arg(0))
	}
	fmt.Fprintf(stdout, "neardate serving on %s (no auth: run on MCFB's network only)\n", *addr)
	srv := &http.Server{Addr: *addr, Handler: handler(), ReadHeaderTimeout: 10 * time.Second}
	return srv.ListenAndServe()
}

func handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "ok\n") })
	mux.HandleFunc("POST /v1/match", matchHandler)
	return mux
}

var uploads = []struct {
	field    string
	required bool
	load     func(*match.Input, io.Reader, string) error
}{
	{"inventory", true, func(in *match.Input, r io.Reader, n string) (err error) {
		in.Pallets, err = match.LoadPallets(r, n)
		return
	}},
	{"partners", true, func(in *match.Input, r io.Reader, n string) (err error) {
		in.Partners, err = match.LoadPartners(r, n)
		return
	}},
	{"calendar", true, func(in *match.Input, r io.Reader, n string) (err error) {
		in.Events, err = match.LoadEvents(r, n)
		return
	}},
	{"deliveries", false, func(in *match.Input, r io.Reader, n string) (err error) {
		in.Stops, err = match.LoadStops(r, n)
		return
	}},
}

func matchHandler(w http.ResponseWriter, req *http.Request) {
	q := req.URL.Query()
	format := q.Get("format")
	var out *output
	switch format {
	case "", "json":
	case "csv":
		out = findOutput(q.Get("list") + ".csv")
		if out == nil || q.Get("list") == "" {
			fail(w, http.StatusBadRequest, fmt.Errorf("list %q: want one of %s", q.Get("list"), strings.Join(csvLists(), ", ")))
			return
		}
	case "html":
		out = findOutput("printout.html")
	default:
		fail(w, http.StatusBadRequest, fmt.Errorf("format %q: want json, csv or html", format))
		return
	}
	req.Body = http.MaxBytesReader(w, req.Body, maxRequestBytes)
	if err := req.ParseMultipartForm(maxRequestBytes); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			fail(w, http.StatusRequestEntityTooLarge, fmt.Errorf("request over %d MB", maxRequestBytes>>20))
			return
		}
		fail(w, http.StatusBadRequest, fmt.Errorf("want a multipart form with the CSV exports: %w", err))
		return
	}
	defer req.MultipartForm.RemoveAll()
	r, g, err := runRequest(req.MultipartForm)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	var buf bytes.Buffer
	ctype := "application/json"
	if out != nil {
		ctype = "text/csv; charset=utf-8"
		if format == "html" {
			ctype = "text/html; charset=utf-8"
		}
		err = out.write(&buf, r)
	} else {
		err = writeJSON(&buf, r, g)
	}
	if err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", ctype)
	w.Write(buf.Bytes())
}

func runRequest(f *multipart.Form) (match.Result, match.Baseline, error) {
	var in match.Input
	for _, u := range uploads {
		fh := f.File[u.field]
		if len(fh) == 0 {
			if u.required {
				return match.Result{}, match.Baseline{}, fmt.Errorf("missing file %s", u.field)
			}
			continue
		}
		file, err := fh[0].Open()
		if err != nil {
			return match.Result{}, match.Baseline{}, fmt.Errorf("%s: %w", u.field, err)
		}
		err = u.load(&in, file, u.field)
		file.Close()
		if err != nil {
			return match.Result{}, match.Baseline{}, err
		}
	}
	p, err := formParams(f.Value)
	if err != nil {
		return match.Result{}, match.Baseline{}, err
	}
	r, err := match.Run(in, p)
	if err != nil {
		return match.Result{}, match.Baseline{}, err
	}
	g, err := match.GreedyBaseline(in, p)
	return r, g, err
}

func formParams(v map[string][]string) (match.Params, error) {
	p := match.DefaultParams()
	get := func(k string) string {
		if len(v[k]) == 0 {
			return ""
		}
		return strings.TrimSpace(v[k][0])
	}
	var err error
	if s := get("date"); s != "" {
		if p.Date, err = time.Parse(time.DateOnly, s); err != nil {
			return p, fmt.Errorf("date %q: want YYYY-MM-DD", s)
		}
	}
	if s := get("same_day_cutoff"); s != "" {
		if p.SameDayCutoff, err = match.ParseClock(s); err != nil {
			return p, fmt.Errorf("same_day_cutoff: %w", err)
		}
	}
	for k, dst := range map[string]*int{"horizon": &p.Horizon, "shares_per_pallet": &p.SharesPerPallet, "mobile_households_per_pallet": &p.MobileHouseholdsPerPallet} {
		if s := get(k); s != "" {
			if *dst, err = strconv.Atoi(s); err != nil {
				return p, fmt.Errorf("%s %q: want a whole number", k, s)
			}
		}
	}
	return p, nil
}

func findOutput(name string) *output {
	for i := range outputs {
		if outputs[i].name == name {
			return &outputs[i]
		}
	}
	return nil
}

func csvLists() []string {
	var l []string
	for _, o := range outputs {
		if n, ok := strings.CutSuffix(o.name, ".csv"); ok {
			l = append(l, n)
		}
	}
	return l
}

// writeJSON emits each CSV output as rows keyed by its header, so JSON and CSV never disagree.
func writeJSON(w io.Writer, r match.Result, g match.Baseline) error {
	p, s := r.Params, r.Summary()
	doc := map[string]any{
		"params": map[string]any{
			"date": p.Date.Format(time.DateOnly), "horizon": p.Horizon, "shares_per_pallet": p.SharesPerPallet,
			"same_day_cutoff": p.SameDayCutoff.String(), "mobile_households_per_pallet": p.MobileHouseholdsPerPallet,
		},
		"summary": map[string]int{
			"offered_cases": s.OfferedCases, "offered_pallets": s.OfferedPallets, "split_pallets": s.SplitPallets,
			"need_call": s.NeedCall, "move_today_pallets": s.MoveTodayPallets, "move_today_cases": s.MoveTodayCases,
			"rerun_pallets": s.RerunPallets, "rerun_cases": s.RerunCases, "check": s.Check,
			"at_risk_pallets": s.AtRiskPallets, "at_risk_cases": s.AtRiskCases, "at_risk_act_today": s.AtRiskActToday,
			"greedy_placed_cases": g.Placed, "greedy_overflow_cases": g.Overflow,
		},
	}
	for _, name := range csvLists() {
		var buf bytes.Buffer
		if err := findOutput(name+".csv").write(&buf, r); err != nil {
			return err
		}
		recs, err := csv.NewReader(&buf).ReadAll()
		if err != nil {
			return err
		}
		rows := []map[string]string{}
		for _, rec := range recs[1:] {
			m := map[string]string{}
			for i, h := range recs[0] {
				m[h] = rec[i]
			}
			rows = append(rows, m)
		}
		doc[name] = rows
	}
	drafts := map[string]string{}
	for _, d := range match.Drafts(r) {
		drafts[d.PartnerID] = d.Text
	}
	doc["drafts"] = drafts
	return json.NewEncoder(w).Encode(doc)
}

func fail(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}
