# Demo video script (about 110 s)

Record the screen with voice over. Before recording, run `go run ./cmd/neardate run -data data/sample -out out` once. Open `out/offers.csv` (spreadsheet), `out/drafts/P-039.txt` and `out/printout.html` in tabs.

| Time | Show | Say |
|---|---|---|
| 0:00–0:10 | README title | "We're [team], on problem 1, near-date food for Montgomery County Food Bank." |
| 0:10–0:30 | Brief, "How it works today" | "About 40% of short-life retail food ends up in the trash. Bread and produce have days, not weeks, and the Warehouse & Operations team places them from memory and phone calls." |
| 0:30–0:45 | Terminal: `go run ./cmd/neardate run -data data/sample` | "In go this morning's three exports: inventory, partners, calendar. Out come all 1,883 short-life cases from 56 pallets, placed before their date. 22 pallets go to a food-safety check, and 2 at-risk pallets must move today." |
| 0:45–1:00 | offers.csv, top rows | "Each row: pallet, cases, partner, event, and why. Cold food goes only where there's refrigeration, or to a later mobile market. Today is dock pickup only: nothing is added to a confirmed truck." |
| 1:00–1:10 | drafts/P-039.txt, then printout.html | "A message draft per partner: staff edit it and send it themselves. The warehouse lead gets a one-page pull sheet, no screen needed." |
| 1:10–1:36 | Diagram, size and speed table, 40 vs 20 | "Under the hood, it's a min-cost flow: pallets to partner storage, with seven hard rules and four ranked priorities. This morning that's 187 nodes and about 2,100 arcs, solved and proven optimal in under 5 ms. It scales to 2,500 pallets in about two seconds. And where coolers are short, it places twice what 'closest date first' does." |
| 1:36–1:49 | README "What a person still decides" | "Staff still decide food safety, every destination, the calls and the sending. Next: open-order delivery dates in the export, so at-risk becomes a forecast. The team starts the day with a plan instead of a phone list." |

Built with Claude Code: say it while the terminal shows, if time allows.
