# near-date-match

**Team:** solo, James Joseph
**Problem:** Near-date food
**Built at:** Houston Claude Code Impact Lab, December 12, 2026
**Demo video (1:48):** https://github.com/PlantControl/near-date-match/releases/download/demo-video/near-date-match-demo.mp4

## In one line

For MCFB's Warehouse & Operations team: each morning, turn the inventory export into a ranked list of which short-life pallets to offer to which partner distribution, before the food spoils.

**Limits:** On the sample, a simple closest-date-first rule also places every case; the optimizer matters when storage runs short (shown on a hand-built test case). Days left are category estimates, not real dates. No staff member has reviewed an output, and we haven't shown it cuts waste: that needs real date fields and a pilot week comparing what gets trashed.

## Who it's for

The MCFB Warehouse & Operations team, which runs retail food day to day. A named person is still to be confirmed by MCFB. Today, about 40% of short-life retail food goes to the trash (org-wide waste is about 3.5–4% on average, with a high of 7.5% in a recent month). With this tool the team starts the day with a draft list, partner messages and a pull sheet. The warehouse lead gets the one-page printout and doesn't need Claude.

## What it does

Reads the morning CSV exports and finds the best placement, under the rules below, for every pallet with 0–5 days left, using an exact min-cost-flow solver. Each partner event gets only what its storage fits. The most urgent pallets are placed first. Today's food goes only to partners who pick up at the MCFB dock, because nothing is added to a truck once its order is confirmed. Nothing writes into Primarius and nothing is sent.

**What goes in** (CSV exports, columns in `data/sample/README.md`):
- `p1_inventory_on_hand.csv`: pallets on hand (required)
- `shared_partners.csv`: partner storage and same-day answers (required)
- `shared_distribution_calendar.csv`: partner distribution events (required)
- `p3_delivery_sheets.csv`: today's truck stops (optional; accepted for compatibility but not used)

**What comes out:**
- `offers.csv`: ranked offers (pallet, cases, partner, event, reason, needs_call, flags)
- `overflow.csv`: cases no partner can take ("move today" or "re-run tomorrow")
- `check.csv`: pallets with no days-left estimate or a passed one, for a food-safety call
- `at_risk.csv`: short-life cases held on open orders; `act_today` = no delivery day (Mon–Sat) left before it spoils
- `fifo_flags.csv`: sorted pallets where "oldest first" is wrong
- `drafts/<partner_id>.txt`: one message draft per partner
- `printout.html`: one-page pull sheet for the warehouse

**What a person still decides:**
- Food safety: everything on `check.csv`, and whether any pallet still goes out at all.
- Final destination: every offer is a suggestion. Staff approve, change or drop it.
- Calls: offers marked `needs_call` (the partner answered "call first", or nothing, to same-day offers; today's events only).
- Splits: approve any pallet split across partners.
- Overflow: phone round to partners who can pick up, then Houston Food Bank.
- Sending: drafts are text only. Staff edit and send them; the tool sends nothing.

## How to try it

No Go? See the outputs from the sample morning in [`docs/sample-output/`](docs/sample-output/): [offers.csv](docs/sample-output/offers.csv), a [draft](docs/sample-output/drafts/P-039.txt) and the [printout](docs/sample-output/printout.html).

### Command line (Go 1.27+)

```sh
go run ./cmd/neardate run -data data/sample -out out
```

Writes everything above to `out/`. On the sample (run date Fri 2026-12-11) it prints (excerpt):

```
Today: dock pickups only (nothing is added to a confirmed truck).
Delivery sheet read but not used.
Offered: 1883 cases from 56 pallets (18 split), 0 offers need a call
Overflow: move today 0 pallets / 0 cases; re-run tomorrow 0 pallets / 0 cases
Food-safety check: 22 pallets
At risk (open orders): 37 pallets / 145 cases, 2 act today (no delivery day left)
Versus by hand (closest date first): optimizer placed 1883 cases, greedy 1883; overflow 0 vs 0 cases
Wrote 6 files and 14 drafts to out.
```

For the morning run, put today's exports in a folder and pass `-data <folder> -date YYYY-MM-DD`.

### HTTP service (Docker)

```sh
docker build -t neardate .
docker run -p 8080:8080 neardate
```

Without Docker: `go run ./cmd/neardate serve -addr :8080`.

```sh
cd data/sample
curl -s http://localhost:8080/healthz
curl -s -F inventory=@p1_inventory_on_hand.csv -F partners=@shared_partners.csv \
  -F calendar=@shared_distribution_calendar.csv \
  -F date=2026-12-11 http://localhost:8080/v1/match | jq .summary
curl -s -F inventory=@p1_inventory_on_hand.csv -F partners=@shared_partners.csv \
  -F calendar=@shared_distribution_calendar.csv \
  -o offers.csv "http://localhost:8080/v1/match?format=csv&list=offers"
```

- `POST /v1/match`, a multipart form. Files: `inventory`, `partners`, `calendar`, and optionally `deliveries` (accepted, not used). It returns JSON: `params`, `offers`, `overflow`, `check`, `at_risk`, `fifo_flags`, `drafts` (partner_id → text) and `summary`. List rows are keyed by the CSV column names, and every value is a string, as in the CSV.
- `?format=csv&list=offers|overflow|check|at_risk|fifo_flags` returns that CSV.
- `?format=html` returns the printout.
- Bad input comes back as 400 with `{"error": "inventory:3: column est_days_left: ..."}`. A request over 10 MB gets 413.
- `GET /healthz` returns 200.

The service keeps nothing and calls nothing outside. It needs no secrets or env vars.

### Settings

CLI flags (`-same-day-cutoff`) or form fields (`same_day_cutoff`):

| Setting | Default | Meaning |
|---|---|---|
| `date` | 2026-12-11 | run date |
| `horizon` | 5 | days ahead to look |
| `shares_per_pallet` | 20 | planning shares per pallet (how finely pallets split) |
| `same_day_cutoff` | 13:00 | **assumption, not confirmed by MCFB**: today's events must open at or after this time |
| `mobile_households_per_pallet` | 35 | **assumption, not confirmed by MCFB**: a later-day mobile market gets 1 pallet per this many expected households (about 1 case each) |

## What's real and what's faked

**Works today:**
- The full match, CSVs, drafts, printout, the HTTP API and the Docker image definition.
- Rules confirmed by staff: retail pallets may split with no minimum; there is no per-household limit; food can go out on its label date; category shelf-life estimates are fine; cold food goes only to partners with refrigeration, capped at their storage pallets; nothing is added to a truck once its order is confirmed, so today's food is dock pickup only; mobile markets take refrigerated food, are sized to attendance and take no frozen; Saturday counts (6 days a week); school pantries don't take short-notice perishables.

**Faked or stubbed for the demo:**
- Same-day cutoff and households per pallet at mobile markets (assumptions above).

**Data:** made-up sample exports in `data/sample/`, from MCFB's builder pack. `p3_delivery_sheets.csv` comes from problem 3's pack; it is accepted but no longer used. They contain no real people.

**Known limits:**
- No auth. Run it on MCFB's network only, never exposed to the internet.
- Open orders have no delivery dates in the export, so `at_risk.csv` is a list to check, not a forecast.
- Storage is counted per event. Two events of one partner don't share one cooler limit.
- Days left are estimates from the item category, not lab dates. `est_basis` is on every row.

## How it works

Go, standard library only. `internal/match` builds a min-cost flow: pallets (in shares) → partner events whose storage fits → sink, plus an overflow arc that costs more for the most urgent pallets. `internal/flow` (copied from or-solver-kit d876045) solves it exactly, and `flow.Verify` checks every result. Costs, highest weight first: urgency, needs a call (today only), earlier event, more households. `cmd/neardate` holds the CLI and HTTP service.

**Where Claude comes in:**
- **Building it.** I built it with Claude Code. Claude turned the brief and MCFB staff's answers into rules. A second Claude model (Fable) reviewed the rules against the sample data and caught problems: the first rule set would have sent 1,537 lb to a 6-household pantry.
- **Parallel work.** Parallel Claude subagents built each piece in its own branch, and I reviewed and merged them.
- **Running it.** Office staff would run it with Claude.
- **No guessing.** Placement is an exact optimization, not an LLM guess, so the same exports always give the same, checkable list.

## The optimization

A capacitated transportation problem, solved exactly as a lexicographic min-cost flow.

```
pallet (shares) ──allowed link, cost──> event storage pool ──capacity──> sink
      └────────────── overflow arc, cost grows with urgency ──────────────┘
```

- **Supply.** Each short-life pallet, in 1/20-pallet shares, so a pallet can split across partners.
- **Allowed links.** A link exists only if every hard rule holds: the food is still good on the event date; today's events open at 13:00 or later and go to dock pickup only; cooler for refrigerated, freezer for frozen; no frozen at mobile markets; no school pantry days; no same-day food for partners who said "no".
- **Capacity.** The partner's cold and dry storage per event, in pallets. A mobile market is sized to attendance.
- **Overflow.** Every pallet also has a costly escape arc, so the model is always solvable. What lands there is the phone-round list.
- **Objective, strictly ranked:** urgent food first, then avoiding same-day calls, then earlier events, then events with more households. All four tiers are folded into one integer cost. A residual-cycle bound proves that no amount of a lower tier can outweigh a higher one, and keeps the weights small enough to scale.
- **Whole shares without integer programming.** The network is totally unimodular, so the optimum comes out in whole shares.
- **Proof of optimality on every run.** `flow.Verify` re-checks each solution independently of the solver, with big-integer arithmetic: capacities, balances, the reported cost, and the reduced-cost condition on every arc. A failed check stops the run.

**Size and speed** (`go test ./internal/match -run '^$' -bench BenchmarkRun`, Apple M1 Pro; time covers build, solve and verify, with the CSVs already loaded):

| Input | Pallets | Flow units (shares) | Nodes | Arcs | Time |
|---|---|---|---|---|---|
| MCFB sample morning | 56 | 1,033 | 187 | 2,106 | 4.7 ms |
| Synthetic | 250 | 5,000 | 360 | 7,998 | 11 ms |
| Synthetic | 1,000 | 20,000 | 1,439 | 123,160 | 0.18 s |
| Synthetic | 2,500 | 50,000 | 3,593 | 761,648 | 2.2 s |

The synthetic inputs are deliberately dense: most pallets can go to most events. A real morning has about 60 short-life pallets.

**Rigor beyond the solver:**
- A fixture test for every rule.
- Invariant checks on every run: every case is placed or listed, and every capacity holds.
- A greedy baseline: on a hand-built cooler-short test case, "closest date first" places 20 cases and the optimizer 40. On the sample both place all 1,883.
- Rules revised in three rounds: an independent Fable review against the data, staff answers in the room, and a recorded staff interview.

## What the food bank would need to use this

- A daily morning Primarius export of inventory on hand, plus the partner list and the distribution calendar.
- A Warehouse & Operations team member runs it each morning, reviews the offers and calls, sends the drafts, and prints the pull sheet for the warehouse lead.
- Staff confirm the same-day cutoff and households per pallet at mobile markets.

## Open questions for MCFB (not answered on the day)

- Who, by name, on the Warehouse & Operations team owns it?
- Can staff hold offered cases off the portal so they aren't ordered twice?
- Which date fields do real Primarius pallet records hold? Is there a label or use-by date?
- Can short-life food be added to a partner's order before it is processed (48 h ahead), for next-day delivery partners? The brief says staff do this by hand today; the tool doesn't model it yet.
- Should "call first" partners get same-day food? Right now the call penalty pushes it to the next day.

## What I'd build next

- Open-order delivery dates in the export, so at-risk becomes a real forecast.
- A partner yes/no reply loop (out of scope today).

## Team

- James Joseph (solo), building with Claude Code.

## Dev

`go vet ./... && go test ./...`
