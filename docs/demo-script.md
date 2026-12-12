# Demo video script (about 110 s)

Record the screen with voice over. Before recording, run `go run ./cmd/neardate run -data data/sample -out out` once. Open `out/offers.csv` (spreadsheet), `out/drafts/P-039.txt` and `out/printout.html` in tabs.

| Time | Show | Say |
|---|---|---|
| 0:00–0:08 | README title | "This is a solo build for problem 1, near-date food, for Montgomery County Food Bank." |
| 0:08–0:21 | Brief, "How it works today" | "About 40% of short-life retail food ends up in the trash. Bread and produce have days, not weeks, and the Warehouse & Operations team places them from memory and phone calls." |
| 0:21–0:45 | Terminal: `go run ./cmd/neardate run -data data/sample` | "In go this morning's three exports: inventory, partners, calendar. Out come all 1,883 short-life cases from 56 pallets, each offered before its estimated date. 22 pallets go to a food-safety check, and 2 at-risk pallets are flagged to check today." |
| 0:45–1:03 | offers.csv, top rows | "Each row: pallet, cases, partner, event, and why. Cold food goes only where there's refrigeration, or to a later mobile market. Today is dock pickup only: nothing is added to a confirmed truck." |
| 1:03–1:13 | drafts/P-039.txt, then printout.html | "A message draft per partner: staff edit it and send it themselves. The warehouse lead gets a one-page pull sheet, no screen needed." |
| 1:13–1:31 | Diagram; "4.7 ms on the sample morning · checked optimal every run"; "On the sample, greedy also places all 1,883"; built test case 40 vs 20 | "Under the hood, an exact optimizer fits every offer inside that event's storage. On this sample, closest-date-first places everything too. The optimizer matters when coolers run short: in a test case we built, it placed forty cases, not twenty." |
| 1:31–1:48 | README "What a person still decides" | "Staff still decide food safety, every destination, the calls and the sending. Next: open-order delivery dates in the export, so at-risk becomes a forecast. The team starts the day with a plan instead of a phone list." |

Built with Claude Code: say it while the terminal shows, if time allows.
