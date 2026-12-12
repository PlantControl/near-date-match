# near-date-match

Matches short-life pallets to partner distributions for the Montgomery County Food Bank (Impact Lab problem 1). Reads exports, writes a ranked offer list for staff to approve. Nothing writes into Primarius.

## Layout

- `cmd/neardate`: command-line tool
- `internal/flow`: exact min-cost flow and assignment solver
- `internal/int128`: 128-bit integer arithmetic used by the solver
- `data/sample`: invented sample exports from MCFB, columns in its README
- `docs/brief.md`: the problem brief; `docs/hackathon`: submitting and judging

`internal/flow` and `internal/int128` are copied from `or-solver-kit` (commit d876045) with their tests and fixtures.

## Setup

Go 1.27 or later. No cgo.

```sh
go test ./...
go build ./cmd/neardate
```
