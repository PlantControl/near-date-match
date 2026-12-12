// Command neardate drafts where near-date pallets go, from CSV exports.
// Output is for staff approval; nothing is sent.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/PlantControl/near-date-match/internal/match"
)

type command struct {
	help string
	run  func(args []string, stdout, stderr io.Writer) error
}

var commands = map[string]command{
	"run":   {"match near-date pallets to partner events; write CSVs, printout and drafts", runCmd},
	"serve": {"serve the same match over HTTP (POST /v1/match)", serveCmd},
}

func main() { os.Exit(cli(os.Args[1:], os.Stdout, os.Stderr)) }

func cli(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || commands[args[0]].run == nil {
		fmt.Fprintln(stderr, "usage: neardate <command> [flags]\n\ncommands:")
		for _, name := range slices.Sorted(maps.Keys(commands)) {
			fmt.Fprintf(stderr, "  %-6s %s\n", name, commands[name].help)
		}
		return 2
	}
	err := commands[args[0]].run(args[1:], stdout, stderr)
	switch {
	case errors.Is(err, flag.ErrHelp):
		return 0
	case err != nil:
		fmt.Fprintln(stderr, "neardate:", plain(err))
		return 1
	}
	return 0
}

func plain(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) && errors.Is(err, fs.ErrNotExist) {
		return fmt.Sprintf("missing file %s (check the -data folder)", pe.Path)
	}
	return err.Error()
}

// output is one file written from a result; later outputs append here.
type output struct {
	name  string
	write func(io.Writer, match.Result) error
}

var outputs = []output{
	{"offers.csv", func(w io.Writer, r match.Result) error { return match.WriteOffersCSV(w, r.Offers) }},
	{"overflow.csv", func(w io.Writer, r match.Result) error { return match.WriteOverflowCSV(w, r.Overflow) }},
	{"check.csv", func(w io.Writer, r match.Result) error { return match.WriteFlaggedCSV(w, r.Check) }},
	{"at_risk.csv", func(w io.Writer, r match.Result) error { return match.WriteAtRiskCSV(w, r.AtRisk) }},
	{"printout.html", match.WritePrintoutHTML},
	{"fifo_flags.csv", func(w io.Writer, r match.Result) error { return match.WriteFIFOFlagsCSV(w, r.FIFO) }},
}

// dirOutputs are folders of files written from a result.
var dirOutputs = []struct {
	name  string
	write func(dir string, r match.Result) error
}{
	{"drafts", match.WriteDrafts},
}

func runCmd(args []string, stdout, stderr io.Writer) error {
	def := match.DefaultParams()
	p := def
	fl := flag.NewFlagSet("neardate run", flag.ContinueOnError)
	fl.SetOutput(stderr)
	data := fl.String("data", "data/sample", "folder with the CSV exports")
	out := fl.String("out", "out", "folder for the output files")
	date := fl.String("date", def.Date.Format(time.DateOnly), "run date, YYYY-MM-DD")
	cutoff := fl.String("same-day-cutoff", def.SameDayCutoff.String(), "earliest opening time for a same-day offer, HH:MM (assumption)")
	fl.IntVar(&p.Horizon, "horizon", def.Horizon, "days ahead to look")
	fl.IntVar(&p.SharesPerPallet, "shares-per-pallet", def.SharesPerPallet, "planning shares per pallet")
	fl.IntVar(&p.MobileHouseholdsPerPallet, "mobile-households-per-pallet", def.MobileHouseholdsPerPallet, "mobile market households served per pallet, about 1 case each (assumption)")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if fl.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fl.Arg(0))
	}
	var err error
	if p.Date, err = time.Parse(time.DateOnly, *date); err != nil {
		return fmt.Errorf("-date %q: want YYYY-MM-DD", *date)
	}
	if p.SameDayCutoff, err = match.ParseClock(*cutoff); err != nil {
		return fmt.Errorf("-same-day-cutoff: %w", err)
	}
	in, err := match.LoadDir(*data)
	if err != nil {
		return err
	}
	r, err := match.Run(in, p)
	if err != nil {
		return err
	}
	g, err := match.GreedyBaseline(in, p)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}
	for _, o := range outputs {
		if err := writeFile(filepath.Join(*out, o.name), func(w io.Writer) error { return o.write(w, r) }); err != nil {
			return err
		}
	}
	for _, o := range dirOutputs {
		if err := o.write(filepath.Join(*out, o.name), r); err != nil {
			return err
		}
	}
	printSummary(stdout, r, g, len(in.Stops) > 0, *out)
	return nil
}

func writeFile(path string, write func(io.Writer) error) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := write(f); err != nil {
		f.Close()
		return fmt.Errorf("%s: %w", path, err)
	}
	return f.Close()
}

func printSummary(w io.Writer, r match.Result, g match.Baseline, sheets bool, out string) {
	p, s := r.Params, r.Summary()
	fmt.Fprintf(w, "Run %s, horizon %d days, %d shares/pallet, same-day cutoff %s (assumption), mobile market 1 pallet per %d households (assumption)\n",
		p.Date.Format(time.DateOnly), p.Horizon, p.SharesPerPallet, p.SameDayCutoff, p.MobileHouseholdsPerPallet)
	fmt.Fprintln(w, "Today: dock pickups only (nothing is added to a confirmed truck).")
	if sheets {
		fmt.Fprintln(w, "Delivery sheet read but not used.")
	}
	fmt.Fprintf(w, "Offered: %d cases from %d pallets (%d split), %d offers need a call\n", s.OfferedCases, s.OfferedPallets, s.SplitPallets, s.NeedCall)
	fmt.Fprintf(w, "Overflow: move today %d pallets / %d cases; re-run tomorrow %d pallets / %d cases\n", s.MoveTodayPallets, s.MoveTodayCases, s.RerunPallets, s.RerunCases)
	fmt.Fprintf(w, "Food-safety check: %d pallets\n", s.Check)
	fmt.Fprintf(w, "At risk (open orders): %d pallets / %d cases, %d act today (no delivery day left)\n", s.AtRiskPallets, s.AtRiskCases, s.AtRiskActToday)
	fmt.Fprintf(w, "Versus by hand (closest date first): optimizer placed %d cases, greedy %d; overflow %d vs %d cases\n",
		s.OfferedCases, g.Placed, s.MoveTodayCases+s.RerunCases, g.Overflow)
	fmt.Fprintf(w, "Wrote %d files and %d drafts to %s. Staff approve every offer; nothing was sent.\n", len(outputs), len(match.Drafts(r)), out)
}
