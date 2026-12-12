package match

import (
	"html/template"
	"io"
	"slices"
	"strconv"
	"time"
)

type printRow struct {
	Offer
	Split, How string
}

type printGroup struct {
	Date        time.Time
	Today, Ship bool
	Rows        []printRow
	Cases       int
}

type printPage struct {
	Date   time.Time
	Groups []printGroup
	Sum    Summary
}

// WritePrintoutHTML writes a one-page warehouse pull sheet for Letter
// landscape: offers grouped by event date, ship-today rows first.
func WritePrintoutHTML(w io.Writer, r Result) error {
	pg := printPage{Date: r.Params.Date, Sum: r.Summary()}
	seen := map[string]int{}
	group := map[string]int{}
	for _, o := range r.Offers {
		seen[o.Pallet.ID]++
		row := printRow{Offer: o, How: how(o, r.Params.Date)}
		if o.Destinations > 1 {
			row.Split = strconv.Itoa(seen[o.Pallet.ID]) + "/" + strconv.Itoa(o.Destinations)
		}
		ship := slices.Contains(o.Flags, "ship today")
		key := o.Event.Date.Format(dateLayout) + strconv.FormatBool(ship)
		gi, ok := group[key]
		if !ok {
			gi = len(pg.Groups)
			group[key] = gi
			pg.Groups = append(pg.Groups, printGroup{Date: o.Event.Date, Today: SameDate(o.Event.Date, r.Params.Date), Ship: ship})
		}
		pg.Groups[gi].Rows = append(pg.Groups[gi].Rows, row)
		pg.Groups[gi].Cases += o.Cases
	}
	slices.SortStableFunc(pg.Groups, func(a, b printGroup) int {
		if c := a.Date.Compare(b.Date); c != 0 {
			return c
		}
		switch {
		case a.Ship == b.Ship:
			return 0
		case a.Ship:
			return -1
		}
		return 1
	})
	return printTmpl.Execute(w, pg)
}

func how(o Offer, today time.Time) string {
	switch {
	case o.Partner.GetsFoodBy == DockPickup:
		return "dock"
	case SameDate(o.Event.Date, today) && slices.Contains(o.Flags, "needs added stop"):
		return "add stop"
	}
	return "truck"
}

var printTmpl = template.Must(template.New("printout").Funcs(template.FuncMap{
	"day": func(t time.Time) string { return t.Format("Mon Jan 2") },
	"storage": func(s Storage) string {
		if s == Refrigerated {
			return "Refrig"
		}
		return string(s)
	},
}).Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>Near-date pull sheet {{.Date.Format "2006-01-02"}}</title>
<style>
@page { size: letter landscape; margin: 0.25in; }
* { box-sizing: border-box; }
body { margin: 0; font: 8pt/1.1 Arial, Helvetica, sans-serif; color: #000; background: #fff; }
header { display: flex; justify-content: space-between; align-items: baseline; border-bottom: 1.5pt solid #000; padding-bottom: 2pt; margin-bottom: 2pt; }
h1 { font-size: 12pt; margin: 0; }
.sign { font-size: 9pt; }
.note { margin: 0 0 2pt; }
main { column-count: 2; column-gap: 10pt; column-rule: 0.5pt solid #000; }
h2 { font-size: 9pt; margin: 2pt 0 1pt; padding: 1pt 2pt; border: 1pt solid #000; break-after: avoid; }
h2.ship { background: #000; color: #fff; -webkit-print-color-adjust: exact; print-color-adjust: exact; }
table { width: 100%; table-layout: fixed; border-collapse: collapse; }
th, td { padding: 0.5pt 1.5pt; white-space: nowrap; overflow: hidden; text-align: left; }
th { border-bottom: 0.75pt solid #000; }
td { border-bottom: 0.25pt solid #999; }
tr { break-inside: avoid; }
.n { text-align: right; }
td.item { white-space: normal; }
.box { display: inline-block; width: 7pt; height: 7pt; border: 0.75pt solid #000; vertical-align: middle; }
.mark { font-weight: bold; }
footer { margin-top: 3pt; border-top: 1.5pt solid #000; padding-top: 2pt; }
</style>
</head>
<body>
<header>
<h1>Near-date pull sheet, {{day .Date}}, {{.Date.Year}}</h1>
<span class="sign">Approved by ____________________ time ________</span>
</header>
<p class="note">Draft: pull only after the office approves. Food-safety calls stay with staff. <b>CALL</b>: office calls the partner first.
How: dock = partner picks up at our dock; add stop = add to today's truck; truck = scheduled delivery. Split 1/2 = first of 2 partners for that pallet.</p>
<main>
{{- range .Groups}}
<h2{{if .Ship}} class="ship"{{end}}>{{day .Date}}{{if .Today}} (today){{end}}{{if .Ship}}: SHIP TODAY, last good day{{end}}: {{len .Rows}} rows, {{.Cases}} cases</h2>
<table>
<colgroup><col style="width:11pt"><col style="width:47pt"><col style="width:33pt"><col><col style="width:34pt"><col style="width:25pt"><col style="width:20pt"><col style="width:30pt"><col style="width:35pt"><col style="width:23pt"></colgroup>
<thead><tr><th></th><th>Pallet</th><th>Loc</th><th>Item</th><th>Storage</th><th class="n">Cases</th><th>Split</th><th>Partner</th><th>How</th><th></th></tr></thead>
<tbody>
{{- range .Rows}}
<tr><td><span class="box"></span></td><td>{{.Pallet.ID}}</td><td>{{.Pallet.Location}}</td><td class="item">{{.Pallet.Item}}</td><td>{{storage .Pallet.Storage}}</td><td class="n">{{.Cases}}</td><td>{{.Split}}</td><td>{{.Partner.ID}}</td><td>{{.How}}</td><td class="mark">{{if .NeedsCall}}CALL{{end}}</td></tr>
{{- end}}
</tbody>
</table>
{{- else}}
<p>No offers today.</p>
{{- end}}
</main>
<footer>
See office, do not pull without them: overflow move today {{.Sum.MoveTodayPallets}} pallets / {{.Sum.MoveTodayCases}} cases, re-run tomorrow {{.Sum.RerunPallets}} pallets / {{.Sum.RerunCases}} cases;
food-safety check {{.Sum.Check}} pallets; at risk (open orders) {{.Sum.AtRiskPallets}} pallets / {{.Sum.AtRiskCases}} cases.
</footer>
</body>
</html>
`))
