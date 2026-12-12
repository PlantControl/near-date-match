# near-date-match

**Team:** to be named
**Problem:** Near-date food
**Built at:** Houston Claude Code Impact Lab, December 12, 2026

## In one line

For MCFB's Warehouse & Operations team: each morning, turn the inventory export into a ranked list of which short-life pallets to offer to which partner distribution, before the food spoils.

## Who it's for

The MCFB Warehouse & Operations team, which runs retail food day to day. A named person is still to be confirmed by MCFB. Today, about 40% of short-life retail food goes to the trash (org-wide waste is about 3.5–4% on average, with a high of 7.5% in a recent month). With this tool the team starts the day with a draft list, partner messages and a pull sheet. The warehouse lead gets the one-page printout and doesn't need Claude.

## What it does

Reads the morning CSV exports and finds the best placement for every pallet with 0–5 days left, using an exact min-cost-flow solver. Each partner event gets only what its storage fits. The most urgent pallets are placed first. Today's food goes only to partners who pick up at the MCFB dock, because nothing is added to a truck once its order is confirmed. Nothing writes into Primarius and nothing is sent.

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
- **Building it.** We built it with Claude Code. Claude turned the brief and MCFB staff's answers into rules. A second Claude model (Fable) reviewed the rules against the sample data and caught problems: the first rule set would have sent 1,537 lb to a 6-household pantry.
- **Parallel work.** Parallel Claude subagents built each piece in its own branch, and we reviewed and merged them.
- **Running it.** Office staff run it with Claude.
- **No guessing.** Placement is an exact optimization, not an LLM guess, so the same exports always give the same, checkable list.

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

## What we'd build next

- Open-order delivery dates in the export, so at-risk becomes a real forecast.
- A partner yes/no reply loop (out of scope today).

## Team

- To be named.

## Dev

`go vet ./... && go test ./...`
