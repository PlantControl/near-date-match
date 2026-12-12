# Sample data

Prepared by the Montgomery County Food Bank (MCFB) for the Impact Lab. Problem 1 brief: [docs/brief.md](../../docs/brief.md).

**Everything in these files is invented.** No real partner agency, store, donor or neighbor appears. The columns, categories, statuses and timings follow what MCFB's Claude Corps fellows saw and were told during discovery (Nov to Dec 2026). Figures are approximate and made up.

## The four problems

1. Getting food that's close to its date to the right place while it's still good.
2. Knowing which donors to call next.
3. Making it easier for partner agencies to order.
4. Putting AI to work on sensitive records, responsibly (A: monthly partner reports; B: mailed checks).

## Make it plug in

- Start from an export that exists; there is no live feed from the warehouse (Primarius) or donor (Raiser's Edge) systems.
- Hand back something usable on Monday: a spreadsheet, an email draft, a printed sheet, a file another system accepts.
- Acknowledge the constraints: every problem comes with hard limits MCFB set, listed in its brief. You can't build just anything. For example, nothing writes into Primarius, Raiser's Edge, Airtable or Link2Feed.
- A person approves anything that reaches a partner, donor or neighbor.
- Most office staff have Claude; warehouse staff and drivers don't.
- Work on IDs and totals, not names. Records about neighbors stay out entirely.
- A tool counts as done at MCFB only when a named staff member owns it.
- Show input and output: demo on these files, with what went in, what came out, and what a person still decides.

## What can go into Claude, and what stays out

Where MCFB draws the line today. It matters most for problems 2 and 4.

Can go in:

- Public information and MCFB's published reports.
- Operations data with no personal details: inventory, pounds, order totals, schedules.
- Partner agency business records, by partner ID.
- Totals and de-identified records, where a random code stands in for each person.

Stays out:

- Anything that identifies a neighbor or a household: intake records, route lists, rosters.
- Anything from benefits applications, and any health information.
- Check images, bank and card numbers, Social Security and ID numbers.
- Donor names, addresses and contact details. Work on donor IDs and giving patterns.

The names in the sample donor and check files are invented so you can test matching. MCFB is still setting its rules for real donor data in AI.

## Files

### Problem 1

**shared_partners.csv** (95 rows). 95 invented partner agencies. Types, sizes and habits follow MCFB's real mix; no real partner is in here.

- `partner_id`: Stable ID used in every other file.
- `label`: Display name. Real names are left out on purpose.
- `type`: Church pantry, community pantry, school pantry, senior housing site, shelter, meal site or mobile market host.
- `zip`: ZIP code of the site.
- `town`
- `orders_placed_by`: Who places its orders: the partner on the portal, a school counselor, or MCFB Programs staff.
- `gets_food_by`: Delivery by MCFB truck, or pickup at MCFB's dock.
- `usual_order_days`: Days it usually orders.
- `distribution_days`: Days it hands out food.
- `families_per_week`: Rough families served a week.
- `has_cooler`: Refrigerated storage on site.
- `has_freezer`: Freezer on site.
- `cold_storage_pallets`: About how many pallets of cold food it can hold.
- `dry_storage_pallets`: About how many pallets of dry food it can hold.
- `pantry_software`: Link2Feed, other pantry software, or paper.
- `reports_monthly_by`: How its monthly numbers reach MCFB.
- `can_take_same_day_offer`: Invented: whether it could take an unplanned load today. Blank means nobody knows, which is the real situation.

**shared_distribution_calendar.csv** (437 rows). Every partner distribution from Fri, Dec 11 to Thu, Dec 31, in the shape of MCFB's Airtable schedule.

- `date`: Distribution date.
- `weekday`
- `partner_id`: Who is distributing.
- `distribution_type`: Pantry day, mobile market, school pantry day, senior box day or meal service.
- `zip`
- `start_time`: When the doors open.
- `food_drop_time`: Mobile markets only: when the truck drops pallets.
- `expected_households`: Households expected.
- `pallets_planned`: Mobile markets only: pallets dropped (8 to 10 is typical).
- `cancelled`: yes if cancelled.
- `cancel_reason`: Holiday, school break and so on.

**p1_inventory_on_hand.csv** (309 rows). 309 pallets in the warehouse at 6:30 AM on Fri, Dec 11, as a Primarius inventory export might show them.

- `pallet_id`: The pallet ID (PID) tag printed at receiving.
- `item_code`: Warehouse item code. M5500 to M3000 (mixed pallet to sorted box) is a real example of sorting into a new item.
- `item_description`: The short name partners see.
- `category`: Food category.
- `storage`: Dry, refrigerated or frozen.
- `source`: Retail rescue, Houston Food Bank, TEFAP / USDA, purchased, food drive, produce co-op or distribution-center surplus.
- `received_date`: Date it was received, or sorted into this item.
- `donation_date_on_record`: Original donation date. Sorted items keep the original date, which is why 'oldest first' can pick the wrong pallet.
- `sorted_on`: Date it was sorted into a new item, if it was.
- `date_on_label`: Best-by or use-by date when one was recorded. Often blank.
- `est_days_left`: Our estimate of days left, from the label or the category's typical shelf life. Not an MCFB rule.
- `est_basis`: Where the estimate came from.
- `cases_on_hand`: Cases on the pallet.
- `lbs`: Weight.
- `location`: Rack location (D dry, C cooler, F freezer) or DOCK if not put away yet.
- `posted_to_portal`: Whether partners can see and order it.
- `cases_on_open_orders`: Cases already promised to orders.

**p1_store_pickups_week.csv** (1,242 rows). A week of grocery-store pickups (Mon, Nov 30 to Sat, Dec 5): 70 invented stores, by category.

- `pickup_date`
- `weekday`
- `store_id`: Invented store ID.
- `chain`: Invented chain letter.
- `store_type`: Large grocery, discount grocery, supercenter, drugstore, warehouse club or bakery-cafe.
- `store_zip`
- `collected_by`: MCFB's retail truck, or a partner agency that collects directly.
- `category_as_entered`: Category as entered at MCFB.
- `pounds`: Pounds. 0 means the pickup was skipped.
- `how_it_reached_mcfb`: Driver's sheet, or a partner's email, text, call or paper slip (partner methods are illustrative).
- `entered_in_primarius_on`: When the pounds were logged.
- `days_late`: Days between pickup and logging. Partner pickups arrive late.
- `note`: Handwritten-style notes.
- `in_meal_connect`: Whether the pounds have been retyped into Houston Food Bank's system yet.

**p1_category_map_ILLUSTRATIVE.csv** (7 rows). How MCFB's categories might map to Houston Food Bank's. Illustrative only: the real match isn't written down.

- `category_as_entered`: MCFB category.
- `category_in_houston_system`: Category Houston's system expects (illustrative).
- `note`: Caveats.

**p3_delivery_sheets.csv** (141 rows). The printed delivery sheets for Mon, Dec 7 to Fri, Dec 11, as data.

- `date`
- `driver`: Invented driver letter. One driver does only store pickups.
- `stop_type`: Delivery or store pickup.
- `who`: Partner or store.
- `order_no`
- `time_partner_chose`: Time picked at checkout.
- `window_given`: The two-hour window the driver actually works to.
- `pallets_dry`: Pallets to load.
- `pallets_refrigerated`: Pallets to load.
- `pallets_frozen`: Pallets to load.
- `stop_order`: Blank: the order of stops isn't written down today.
- `truck`: Blank: the sheet doesn't name the truck.
- `handwritten_note`: Changes written on the day.

Copied from problem 3 for problem 1: Dec 11 partner deliveries show which partners already have an MCFB truck coming today.

**shared_zip_codes.csv** (21 rows). The 21 ZIP codes in MCFB's service area, with the town each mostly covers.

- `zip`: ZIP code.
- `town`: Main town (approximate).
- `in_mcfb_service_area`: Always yes here. 77339, 77328, 77358 and 77447 sit on some maps but are not MCFB's.

## If you need more

Generate it. Describe the fields and a few realistic examples to Claude and ask for as many records as you need. Keep it made-up: no real names, addresses, or donor details.
