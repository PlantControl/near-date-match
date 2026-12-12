// Package match proposes where short-life pallets go, from CSV exports.
// Every result is a draft for staff approval; nothing is sent or written back.
package match

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Standard export file names inside a data directory.
const (
	InventoryFile = "p1_inventory_on_hand.csv"
	PartnersFile  = "shared_partners.csv"
	CalendarFile  = "shared_distribution_calendar.csv"
	DeliveryFile  = "p3_delivery_sheets.csv"
)

const dateLayout = "2006-01-02"

// Storage is a pallet's storage class.
type Storage string

const (
	Dry          Storage = "Dry"
	Refrigerated Storage = "Refrigerated"
	Frozen       Storage = "Frozen"
)

// SameDay is a partner's can_take_same_day_offer answer; Unknown is blank.
type SameDay string

const (
	SameDayYes       SameDay = "yes"
	SameDayCallFirst SameDay = "call first"
	SameDayNo        SameDay = "no"
	SameDayUnknown   SameDay = ""
)

// Distribution types and gets_food_by values the model reads.
const (
	MobileMarket    = "Mobile market"
	SchoolPantryDay = "School pantry day"
	DockPickup      = "Pickup at MCFB dock"
	Delivery        = "Delivery"
)

// Clock is minutes after midnight; NoClock means blank.
type Clock int

const NoClock Clock = -1

func (c Clock) String() string {
	if c < 0 {
		return ""
	}
	return fmt.Sprintf("%02d:%02d", c/60, c%60)
}

// ParseClock parses "HH:MM".
func ParseClock(s string) (Clock, error) {
	h, m, ok := strings.Cut(strings.TrimSpace(s), ":")
	hh, err1 := strconv.Atoi(h)
	mm, err2 := strconv.Atoi(m)
	if !ok || err1 != nil || err2 != nil || hh < 0 || hh > 23 || mm < 0 || mm > 59 {
		return NoClock, fmt.Errorf("bad time %q, want HH:MM", s)
	}
	return Clock(hh*60 + mm), nil
}

// Pallet is one inventory row. Zero dates and nil EstDaysLeft mean blank.
type Pallet struct {
	ID, ItemCode, Item, Category string
	Storage                      Storage
	Received, Donated            time.Time
	SortedOn, LabelDate          time.Time
	EstDaysLeft                  *int
	EstBasis                     string
	CasesOnHand                  int
	Lbs                          float64
	Location                     string
	PostedToPortal               bool
	OpenOrderCases               int
}

// Free is cases on hand not promised to open orders.
func (p Pallet) Free() int { return p.CasesOnHand - p.OpenOrderCases }

// Partner is one partner agency. Storage pallet counts are kept as given.
type Partner struct {
	ID, Type, Zip, GetsFoodBy string
	HasCooler, HasFreezer     bool
	ColdPallets, DryPallets   float64
	SameDay                   SameDay
}

// Event is one distribution on the calendar. Nil PalletsPlanned means blank.
type Event struct {
	Date               time.Time
	PartnerID, Type    string
	Start, FoodDrop    Clock
	ExpectedHouseholds int
	PalletsPlanned     *float64
	Cancelled          bool
}

// Opens is when food must be there: food_drop_time for a mobile market, else start_time.
func (e Event) Opens() Clock {
	if e.Type == MobileMarket && e.FoodDrop != NoClock {
		return e.FoodDrop
	}
	return e.Start
}

// Stop is one delivery-sheet row; Window is the raw window_given text.
type Stop struct {
	Date          time.Time
	StopType, Who string
	Window        string
}

// WindowStart parses the start of a "09:00-11:00" window.
func (s Stop) WindowStart() (Clock, error) {
	start, _, _ := strings.Cut(s.Window, "-")
	return ParseClock(start)
}

// Input is everything Run reads. Stops may be empty.
type Input struct {
	Pallets  []Pallet
	Partners []Partner
	Events   []Event
	Stops    []Stop
}

// LoadDir loads the standard files from dir; the delivery sheet is optional.
func LoadDir(dir string) (Input, error) {
	var in Input
	var err error
	if in.Pallets, err = loadFile(dir, InventoryFile, LoadPallets); err != nil {
		return in, err
	}
	if in.Partners, err = loadFile(dir, PartnersFile, LoadPartners); err != nil {
		return in, err
	}
	if in.Events, err = loadFile(dir, CalendarFile, LoadEvents); err != nil {
		return in, err
	}
	in.Stops, err = loadFile(dir, DeliveryFile, LoadStops)
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return in, err
}

func loadFile[T any](dir, name string, load func(io.Reader, string) ([]T, error)) ([]T, error) {
	path := filepath.Join(dir, name)
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return load(f, path)
}

// LoadPallets reads p1_inventory_on_hand.csv; name labels errors.
func LoadPallets(r io.Reader, name string) ([]Pallet, error) {
	return readRows(r, name, func(t *row) Pallet {
		p := Pallet{
			ID: t.str("pallet_id"), ItemCode: t.str("item_code"), Item: t.str("item_description"),
			Category: t.str("category"), Received: t.date("received_date"),
			Donated: t.date("donation_date_on_record"), SortedOn: t.date("sorted_on"),
			LabelDate: t.date("date_on_label"), EstDaysLeft: t.optInt("est_days_left"),
			EstBasis: t.str("est_basis"), CasesOnHand: t.int("cases_on_hand"), Lbs: t.float("lbs"),
			Location: t.str("location"), PostedToPortal: t.yesNo("posted_to_portal"),
			OpenOrderCases: t.int("cases_on_open_orders"),
		}
		switch s := Storage(t.str("storage")); s {
		case Dry, Refrigerated, Frozen:
			p.Storage = s
		default:
			t.fail("storage", fmt.Errorf("unknown storage %q", s))
		}
		return p
	})
}

// LoadPartners reads shared_partners.csv.
func LoadPartners(r io.Reader, name string) ([]Partner, error) {
	return readRows(r, name, func(t *row) Partner {
		p := Partner{
			ID: t.str("partner_id"), Type: t.str("type"), Zip: t.str("zip"), GetsFoodBy: t.str("gets_food_by"),
			HasCooler: t.yesNo("has_cooler"), HasFreezer: t.yesNo("has_freezer"),
			ColdPallets: t.float("cold_storage_pallets"), DryPallets: t.float("dry_storage_pallets"),
		}
		switch s := SameDay(strings.ToLower(t.str("can_take_same_day_offer"))); s {
		case SameDayYes, SameDayCallFirst, SameDayNo, SameDayUnknown:
			p.SameDay = s
		default:
			t.fail("can_take_same_day_offer", fmt.Errorf("unknown answer %q", s))
		}
		return p
	})
}

// LoadEvents reads shared_distribution_calendar.csv.
func LoadEvents(r io.Reader, name string) ([]Event, error) {
	return readRows(r, name, func(t *row) Event {
		e := Event{
			Date: t.reqDate("date"), PartnerID: t.str("partner_id"), Type: t.str("distribution_type"),
			Start: t.clock("start_time"), FoodDrop: t.clock("food_drop_time"),
			ExpectedHouseholds: t.int("expected_households"), Cancelled: t.yesNo("cancelled"),
		}
		if s := t.str("pallets_planned"); s != "" {
			v := t.float("pallets_planned")
			e.PalletsPlanned = &v
		}
		return e
	})
}

// LoadStops reads p3_delivery_sheets.csv.
func LoadStops(r io.Reader, name string) ([]Stop, error) {
	return readRows(r, name, func(t *row) Stop {
		return Stop{Date: t.reqDate("date"), StopType: t.str("stop_type"), Who: t.str("who"), Window: t.str("window_given")}
	})
}

type row struct {
	name string
	cols map[string]int
	rec  []string
	line int
	err  error
}

func readRows[T any](r io.Reader, name string, parse func(*row) T) ([]T, error) {
	cr := csv.NewReader(r)
	head, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("%s: reading header: %w", name, err)
	}
	t := &row{name: name, cols: map[string]int{}}
	for i, h := range head {
		t.cols[strings.TrimSpace(strings.TrimPrefix(h, string(rune(0xFEFF))))] = i
	}
	var out []T
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		t.rec, t.line, t.err = rec, 0, nil
		t.line, _ = cr.FieldPos(0)
		v := parse(t)
		if t.err != nil {
			return nil, t.err
		}
		out = append(out, v)
	}
}

func (t *row) fail(col string, err error) {
	if t.err == nil {
		t.err = fmt.Errorf("%s:%d: column %s: %w", t.name, t.line, col, err)
	}
}

func (t *row) str(col string) string {
	i, ok := t.cols[col]
	if !ok {
		t.fail(col, errors.New("missing from header"))
		return ""
	}
	return strings.TrimSpace(t.rec[i])
}

func (t *row) optInt(col string) *int {
	s := t.str(col)
	if s == "" {
		return nil
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		t.fail(col, fmt.Errorf("bad number %q", s))
		return nil
	}
	return &v
}

func (t *row) int(col string) int {
	if v := t.optInt(col); v != nil {
		return *v
	}
	return 0
}

func (t *row) float(col string) float64 {
	s := t.str(col)
	if s == "" {
		return 0
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		t.fail(col, fmt.Errorf("bad number %q", s))
	}
	return v
}

func (t *row) date(col string) time.Time {
	s := t.str(col)
	if s == "" {
		return time.Time{}
	}
	d, err := time.Parse(dateLayout, s)
	if err != nil {
		t.fail(col, fmt.Errorf("bad date %q, want YYYY-MM-DD", s))
	}
	return d
}

func (t *row) reqDate(col string) time.Time {
	d := t.date(col)
	if d.IsZero() {
		t.fail(col, errors.New("blank date"))
	}
	return d
}

func (t *row) clock(col string) Clock {
	s := t.str(col)
	if s == "" {
		return NoClock
	}
	c, err := ParseClock(s)
	if err != nil {
		t.fail(col, err)
	}
	return c
}

func (t *row) yesNo(col string) bool {
	switch s := strings.ToLower(t.str(col)); s {
	case "yes":
		return true
	case "no", "":
		return false
	default:
		t.fail(col, fmt.Errorf("want yes or no, got %q", s))
		return false
	}
}
