# near-date-match

Houston Claude Code Impact Lab, Sat Dec 12, 2026, for the Montgomery County Food Bank (MCFB). Problem 1, near-date food: get short-life pallets to partners who can hand them out before they spoil. ~6 hours to build. Handed to MCFB at end of day.

- Brief: `docs/brief.md`. Data and every column: `data/sample/README.md`.
- Submission, judging, team README template: `docs/hackathon/`.
- Food bank staff are in the room: ask them about how MCFB works instead of guessing.

## Rules (MCFB's, non-negotiable)

- Sample/made-up data only. No real people, no outside data about individuals. Work on IDs and totals.
- Nothing writes into Primarius. Input is exports (CSV), never live.
- Output is a list/draft a staff member approves. Food-safety calls and final "where does it go" stay with staff. No automatic sends.
- Runs by Sourcing and Operations office staff, who have Claude. Warehouse leads don't: their part is a printout.
- Handed over Monday-usable: short README, clear setup, no secrets in code. API keys only via env vars; local secrets gitignored.
- Demo shows what went in, what came out, and what a person still decides. Name one real user and one staff owner (likely Retail Sourcing Coordinator; confirm in the room).
- Small and working beats large and unfinished.

## Plan

Owner/user: MCFB Warehouse & Operations team (staff interview); named person to confirm before handoff. Warehouse lead gets the printout. Partner yes-reply system out of scope.

Order: offers.csv + overflow → per-partner message drafts → one-page printout → extras (sorted-pallet "oldest first" flags; optimizer vs greedy on a cooler-short case).

Shape: one engine, two front doors, stateless, no DB, writes nowhere but its output:
- `internal/match`: load CSVs, build model, solve, rank, reasons. Solver `internal/flow` (vendored or-solver-kit d876045; don't modify unless needed).
- `cmd/neardate`: CLI, CSVs in → files in `out/`.
- `neardate serve`: HTTP API (calculation engine for MCFB systems). POST the 3 CSVs (multipart) → offers/overflow as JSON or CSV, drafts, printout HTML.
- Docker image for MCFB IT. No secrets needed.

Inputs (`data/sample/`): `p1_inventory_on_hand.csv`, `shared_partners.csv`, `shared_distribution_calendar.csv`; optional `p3_delivery_sheets.csv` (MCFB truck stops Dec 7–11), accepted for compatibility, not used (interview: nothing added to a confirmed truck). Run date Fri 2026-12-11 (export 6:30 AM); run date is a flag.

Staff answers (in the room, Dec 12; raw notes in `Q-A.md`):
- Owner: superseded by interview below (Warehouse & Operations).
- Retail pallets may be split with no minimum lot. No per-household limit (households pass food on).
- Food can go out on its label date; category shelf-life estimates are fine.
- A partner needs refrigeration to take cold food; storage pallet figures are the cap. Mobile markets take refrigerated food.
- Retail pickup and distribution run 6 days a week (Saturday moves).
- School pantries do not accept short-notice perishables.
- Baseline: about 40% of short-life retail food goes to trash today. Org-wide waste reported 3.5–4% average, 7.5% max in a recent month. No visibility into partner waste.
- Interview with MCFB staff (Dec 12, recording; transcript kept out of git): daily owner = **Warehouse & Operations team** ("air traffic controller" for retail food; HEB picked up 5×/week). Partner deliveries run 6 AM–noon, done by 13:30 latest; mobile market drops after. **Nothing is added to a truck once its order is confirmed**; emergencies are partner pickups. Mobile markets: no pallet limit, food sized to attendance; no frozen (outdoors). All trucks are big: no small-truck overflow. Call first = same-day "for the most part"; goal is partner gets retail food same day or next day.
- Research on sample data (Fable, Dec 12; invented data, so medium confidence at best): `call first` means same-day only (README: "unplanned load today"); mobile market drop (16:00) is an MCFB truck already going; Sunday is the only day off (user); order exports carry delivery dates per item, not per pallet, and don't reconcile with `cases_on_open_orders`; 2 extra pallets per mobile market fits `pallets_planned` 8–10; no data on small-truck overflow, frozen at markets, or a same-day cutoff.
- Unanswered: same-day cutoff, overflow local vs Houston Food Bank, holding cases off the portal, open-order delivery dates, real date fields.

Model (staff-confirmed where noted): min-cost flow (`flow.MinCostFlow`). Output is in **cases**; the flow counts in pallet shares (1/`shares_per_pallet` of a pallet) so storage pallets cap exactly, then converts back to whole cases.

Params: `date` 2026-12-11, `horizon` 5, `shares_per_pallet` 20, `same_day_cutoff` 13:00, `mobile_households_per_pallet` 35 (about 1 case per household) (both assumptions, unconfirmed).

Pallet lists (free cases = `cases_on_hand - cases_on_open_orders`, blank = 0):
- Supply: free cases > 0 and `est_days_left` 0..horizon, any `posted_to_portal`. Shares = round(shares_per_pallet × free / cases_on_hand), min 1. Any pallet may split across partners (staff: no limit) → `split` flag. Sample: 56 pallets (34 refrigerated, 22 dry, 0 frozen), 1,883 free cases.
- Check (staff food-safety call, never matched/overflow): free cases > 0 and `est_days_left` < 0 or blank. Sample: 22.
- At risk (shown only; operating days Mon–Sat, Sunday off): `act_today` when no operating day remains after the run date up to the last good day. Rule: `est_days_left` 0..horizon and `cases_on_open_orders` > 0; export has no order delivery date. Sample: 37 pallets, 145 cases.

Arc pallet → event only if:
- Event not cancelled, not `School pantry day` (staff), and run date ≤ event date ≤ run date + `est_days_left` (label date OK, staff). Saturday counts.
- Run-date events: opens (`start_time`; mobile market `food_drop_time`) ≥ `same_day_cutoff`, and dock pickup only: partner `gets_food_by` = `Pickup at MCFB dock`, never a mobile market (interview: nothing added to a confirmed truck). Later days unchanged.
- Storage: Refrigerated → `has_cooler` or Mobile market (staff). Frozen → `has_freezer`, never a mobile market (outdoors). Dry → `dry_storage_pallets` > 0 or Mobile market.
- `can_take_same_day_offer = no` blocks run-date events only. "call first"/blank → allowed; `needs_call` (flag + penalty) on run-date events only.
- Sample: 86 eligible-type events Dec 11–16 (11 today after removing school days; 4 of them dock pickup opening ≥ 13:00).

Capacity (shares, per event; storage not shared across a partner's events): no household cap (staff). Cold (refrigerated + frozen) ≤ round(cold_storage_pallets × shares_per_pallet); dry ≤ round(dry_storage_pallets × shares_per_pallet); parse as float. Mobile markets list 0 storage; food is sized to attendance (interview): cap = round(expected_households / `mobile_households_per_pallet` × shares_per_pallet), min 0 (assumption).

Cost (highest weight first):
1. Overflow cost × (horizon + 1 − days_left): urgent pallets placed first.
2. `needs_call` penalty > one day of event offset.
3. Earlier event.
4. Weakest: more expected households (more people to hand out); fewer splits are not modeled.

Flags: "partner pickup today" (reason: "pickup at the MCFB dock today"), "ship today", `est_basis` on every row.

Overflow: "move today" (days_left ≤ 1) vs "re-run tomorrow". Staff route it: phone round to partners who can pick up, then Houston Food Bank (interview: no small truck). Check every result with `flow.Verify`.

Outputs: `offers.csv` (pallet_id, item_description, storage, location, est_days_left, est_basis, cases, approx_lbs, destinations (split count), partner_id, event_date, distribution_type, start_time, gets_food_by, flags, needs_call, reason), `overflow.csv`, `check.csv`, `at_risk.csv`, one text draft per partner (staff send; nothing auto-sent), one-page printout HTML.

Data facts (Dec 11): 309 pallets; 14 sorted pallets; 31 events today, 20 of them school pantry days (excluded); 7 mobile market hosts list 0 storage; 58/95 partners have a cooler, 45 a freezer; same-day offer: 27 yes, 23 call first, 13 no, 32 blank.

Open questions for staff: tracked in ergo task H2MTUY.

## Dev

`go vet ./... && go test ./...`. Changed behavior needs tests; use small hand-built CSV fixtures in `testdata/` beside the package.
