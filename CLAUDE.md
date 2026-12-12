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

Scope: **morning list + match** first. Then message drafts, then printout. Partner yes-reply system is out of scope.

`cmd/neardate`: CSV in, CSV out. Logic in `internal/match` (or similar), solver in `internal/flow` (vendored from or-solver-kit d876045; don't modify unless needed).

Inputs (`data/sample/`): `p1_inventory_on_hand.csv`, `shared_partners.csv`, `shared_distribution_calendar.csv`. Run date Fri 2026-12-11 (export taken 6:30 AM).

Model as min-cost flow (`flow.MinCostFlow`, integer units, e.g. pallets or cases):
- Supply: pallets with `est_days_left` ≤ horizon (e.g. 5) that still have free cases (`cases_on_hand - cases_on_open_orders`).
- Demand: non-cancelled distribution events (partner × date) before each pallet's last good day.
- Arc allowed only if storage fits (Refrigerated → `has_cooler`, Frozen → `has_freezer`) and `can_take_same_day_offer != no`. "call first" and blank → allowed but costlier, flagged for a staff call.
- Capacity: partner `cold_storage_pallets` / `dry_storage_pallets`; scale by `expected_households`.
- Cost: favor pallets nearest their date, earlier events, partners already getting an MCFB truck or doing dock pickup that day, known yes over unknown.
- Overflow node with high cost → "offer to Houston Food Bank / phone round" list.
- Check every result with `flow.Verify`.

Outputs: `offers.csv` ranked (pallet_id, item, storage, days_left, partner_id, event date, reason, needs_call), message draft per partner (text), one-page printout (HTML/markdown for print).

Extras if time: flag sorted pallets (`sorted_on` set) where `donation_date_on_record` makes "oldest first" wrong; show optimizer vs greedy "closest date first" on a cooler-short case.

Data facts (Dec 11): 309 pallets; 37 ≤2 days, 73 ≤5 days (40 refrigerated, 5 frozen); 14 sorted pallets; 47 distributions Dec 11–13; 58/95 partners have a cooler; same-day offer: 27 yes, 23 call first, 13 no, 32 blank.

Open questions for staff: how much short-life food is wasted today; which date fields real pallet records hold; how partners report self-collected pounds.

## Dev

`go vet ./... && go test ./...`. Changed behavior needs tests; use small hand-built CSV fixtures in `testdata/` beside the package.
