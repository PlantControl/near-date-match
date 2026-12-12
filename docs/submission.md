# Submission form answers (draft)

Form: https://forms.gle/TWQzDJJZhM32Wtwo8. Closes 3:30 PM. Submit early, update later.

- **Team name:** TODO
- **Team members:** TODO (full names, up to five)
- **LinkedIn links:** optional, TODO
- **Problem:** 1. Near-date food
- **Project link:** https://github.com/PlantControl/near-date-match
- **Live link:** none (runs locally or in Docker on MCFB's network)
- **Demo video:** https://github.com/PlantControl/near-date-match/releases/download/demo-video/near-date-match-demo.mp4 (1:45)
- **OK to share publicly:** TODO

## What it does

The problem: staff told us about 40% of short-life retail food at MCFB goes to the trash. Today, placing bread and produce depends on which partners staff happen to know.

Each morning, the tool reads three exports MCFB already has: inventory on hand, partners and the distribution calendar. It returns:
- a ranked offer list matching each short-life case to a partner distribution before its estimated date, or listing it as overflow;
- a message draft per partner;
- a one-page pull sheet for the warehouse;
- separate lists for food-safety checks and for cases at risk on open orders.

On the sample morning it places all 1,883 short-life cases from 56 pallets. Today's food goes only to partners who pick up at the MCFB dock, because nothing is added to a truck once its order is confirmed. Staff approve everything; nothing is sent and nothing writes into Primarius.

**Limits:** On the sample, a simple closest-date-first rule also places every case; the optimizer matters when storage runs short (shown on a hand-built test case). Days left are category estimates, not real dates. No staff member has reviewed an output, and we haven't shown it cuts waste: that needs real date fields and a pilot week comparing what gets trashed.

How Claude powers it:
- **Building it.** We built it with Claude Code. Claude turned the brief and the staff's answers into matching rules, and a second Claude model (Fable) reviewed those rules against the sample data. The review found, for example, that the first rule set would send 1,537 lb to a 6-household pantry.
- **Parallel work.** Parallel Claude subagents built the loaders, the model, the drafts, the printout, the API and Docker in separate branches, and we reviewed and merged each one.
- **Running it.** MCFB office staff already have Claude, and they would run it with Claude, by command or through the HTTP API.
- **No guessing.** The placement itself is an exact min-cost-flow optimization, checked on every run, not a model guess. Food-bank rules need a repeatable, auditable answer.

## Who it's for

The MCFB Warehouse & Operations team, which runs retail food day to day. A named person is to be confirmed by MCFB.

Today they place near-date food by memory and phone calls. With this tool they start the day with a draft list:
- who gets which pallet;
- why;
- who needs a call first;
- what must move today.

The warehouse lead, who doesn't use Claude, works from the printout.

## What's real and what's faked

**Real:**
- The full matching engine, using rules MCFB staff confirmed in the room:
  - pallets can split with no minimum;
  - no per-household cap;
  - food can go out on its label date;
  - cold food only goes to partners with refrigeration, or to mobile markets;
  - nothing is added to a truck once its order is confirmed, so today's food is dock pickup only;
  - mobile markets are sized to attendance and take no frozen food;
  - no school pantries;
  - six days a week.
- The CSV, draft and printout outputs; the HTTP API; the Docker image (builds and serves); tests for every rule.

**Faked:**
- All data is MCFB's invented sample.
- Two numbers are our own assumptions, not MCFB's: the same-day cutoff (events opening 13:00 or later) and 1 pallet per 35 expected households at a mobile market.
- Open orders have no delivery dates in the export, so the at-risk list is a list to check, not a forecast.
- Nothing is sent to partners; there is no partner reply loop.
