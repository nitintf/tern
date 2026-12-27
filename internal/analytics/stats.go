package analytics

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/twmb/franz-go/pkg/kgo"
	"golang.org/x/sync/errgroup"

	"github.com/nitintf/tern/internal/clicks"
)

// Interval is the period stats cover, ending now.
type Interval string

// The periods the dashboard offers.
const (
	Last24Hours Interval = "24h"
	Last7Days   Interval = "7d"
	Last30Days  Interval = "30d"
	Last90Days  Interval = "90d"
	LastYear    Interval = "1y"
	AllTime     Interval = "all"
)

// Intervals lists every Interval, shortest first.
var Intervals = []Interval{Last24Hours, Last7Days, Last30Days, Last90Days, LastYear, AllTime}

// Granularity is the size of one point in the time series.
type Granularity string

// The sizes a time series point can have.
const (
	Hour  Granularity = "hour"
	Day   Granularity = "day"
	Month Granularity = "month"
)

// None is the filter value that matches clicks with no value for a
// dimension: no referrer, unknown country.
const None = "(none)"

// Dimension is something clicks can be grouped and filtered by.
type Dimension string

// The dimensions, each one column of the clicks table.
const (
	DimReferrer    Dimension = "referrer"
	DimCountry     Dimension = "country"
	DimContinent   Dimension = "continent"
	DimRegion      Dimension = "region"
	DimCity        Dimension = "city"
	DimDevice      Dimension = "device"
	DimBrowser     Dimension = "browser"
	DimOS          Dimension = "os"
	DimTrigger     Dimension = "trigger"
	DimDestination Dimension = "destination"
	DimLink        Dimension = "link"
)

// Dimensions lists every Dimension in the order breakdowns are returned.
var Dimensions = []Dimension{
	DimReferrer, DimCountry, DimContinent, DimRegion, DimCity,
	DimDevice, DimBrowser, DimOS, DimTrigger, DimDestination, DimLink,
}

// columns maps each dimension to its column, or the expression that
// computes it. Only these reach SQL; filter values go in as parameters.
// Region and city values are "IN|Maharashtra": see placeExpr.
var columns = map[Dimension]string{
	DimReferrer:    "referrer_host",
	DimCountry:     "country",
	DimContinent:   continentExpr,
	DimRegion:      placeExpr("region"),
	DimCity:        placeExpr("city"),
	DimDevice:      "device",
	DimBrowser:     "browser",
	DimOS:          "os",
	DimTrigger:     "trigger",
	DimDestination: "destination",
	DimLink:        "code",
}

// Query is which clicks to count and how to slice them.
type Query struct {
	OwnerID int64
	// LinkID 0 means all of the owner's links.
	LinkID   uint64
	Interval Interval
	// Location sets where days and months start. Nil means UTC.
	Location *time.Location
	// Filters keeps only clicks whose dimension has the value; None
	// matches an empty value.
	Filters map[Dimension]string
	// Limit is how many rows each breakdown has; 0 means 10.
	Limit int
}

// Bucket is one row of a breakdown, such as a referrer and its clicks.
// Name is the stored value: a country code, a host, a link's code. It is
// empty for clicks without one, such as direct visits.
type Bucket struct {
	Name   string `json:"name"`
	Clicks uint64 `json:"clicks"`
}

// Point is one step of the time series.
type Point struct {
	Start  time.Time `json:"start"`
	Clicks uint64    `json:"clicks"`
	Unique uint64    `json:"unique"`
}

// Totals are the headline numbers of a period.
type Totals struct {
	Clicks uint64 `json:"clicks"`
	// Unique counts distinct visitors per day, added up over the period:
	// the visitor hash changes daily, so one person on two days counts
	// twice. That is the price of never storing who they are.
	Unique uint64 `json:"unique"`
}

// Stats is what the dashboard shows for a query. Bots are left out.
type Stats struct {
	Interval    Interval    `json:"interval"`
	Granularity Granularity `json:"granularity"`
	Start       time.Time   `json:"start"`
	End         time.Time   `json:"end"`
	Timezone    string      `json:"timezone"`
	Totals
	// Previous covers the same length of time just before Start, to
	// compare with. Nil for AllTime.
	Previous   *Totals `json:"previous"`
	Timeseries []Point `json:"timeseries"` // oldest first, empty steps included
	// PreviousTimeseries has as many steps as Timeseries, from the same
	// number of steps before Start: the dashboard draws it under the
	// current one. Nil for AllTime.
	PreviousTimeseries []Point                `json:"previous_timeseries"`
	Breakdowns         map[Dimension][]Bucket `json:"breakdowns"`
}

const defaultLimit = 10

// Reader answers stats queries.
type Reader struct {
	conn driver.Conn
	now  func() time.Time
}

// NewReader returns a Reader.
func NewReader(conn driver.Conn) *Reader { return &Reader{conn: conn, now: time.Now} }

// window returns the period q covers and its step size, in loc.
func window(iv Interval, now time.Time, first time.Time) (time.Time, time.Time, Granularity) {
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	switch iv {
	case Last24Hours:
		// Local hours: Truncate would cut at UTC hours, which are half
		// past in India.
		hour := time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), 0, 0, 0, now.Location())
		return hour.Add(-23 * time.Hour), now, Hour
	case Last7Days:
		return day.AddDate(0, 0, -6), now, Day
	case Last90Days:
		return day.AddDate(0, 0, -89), now, Day
	case LastYear:
		return time.Date(now.Year(), now.Month()-11, 1, 0, 0, 0, 0, now.Location()), now, Month
	case AllTime:
		f := first.In(now.Location())
		if first.IsZero() || f.After(now) {
			f = now
		}
		start := time.Date(f.Year(), f.Month(), 1, 0, 0, 0, 0, now.Location())
		if day.Sub(start) <= 90*24*time.Hour {
			return time.Date(f.Year(), f.Month(), f.Day(), 0, 0, 0, 0, now.Location()), now, Day
		}
		return start, now, Month
	default: // Last30Days
		return day.AddDate(0, 0, -29), now, Day
	}
}

// back returns t moved n steps earlier.
func back(t time.Time, g Granularity, n int) time.Time {
	switch g {
	case Hour:
		return t.Add(-time.Duration(n) * time.Hour)
	case Month:
		return t.AddDate(0, -n, 0)
	default:
		return t.AddDate(0, 0, -n)
	}
}

func step(t time.Time, g Granularity) time.Time {
	switch g {
	case Hour:
		return t.Add(time.Hour)
	case Month:
		return t.AddDate(0, 1, 0)
	default:
		return t.AddDate(0, 0, 1)
	}
}

// Stats runs q's queries in parallel: they are independent, and each
// reads only a few columns of the rows in range.
func (r *Reader) Stats(ctx context.Context, q Query) (Stats, error) {
	loc := q.Location
	if loc == nil {
		loc = time.UTC
	}
	limit := q.Limit
	if limit <= 0 {
		limit = defaultLimit
	}
	now := r.now().In(loc)

	scope, scopeArgs := "owner_id = ? AND NOT is_bot", []any{q.OwnerID}
	if q.LinkID != 0 {
		scope += " AND link_id = ?"
		scopeArgs = append(scopeArgs, q.LinkID)
	}
	for _, d := range Dimensions { // a fixed order, so the SQL is stable
		v, ok := q.Filters[d]
		if !ok {
			continue
		}
		if v == None {
			v = ""
		}
		scope += " AND " + columns[d] + " = ?"
		scopeArgs = append(scopeArgs, v)
	}

	var first time.Time
	if q.Interval == AllTime {
		var n uint64
		row := r.conn.QueryRow(ctx, "SELECT min(occurred_at), count() FROM clicks WHERE "+scope, scopeArgs...)
		if err := row.Scan(&first, &n); err != nil {
			return Stats{}, fmt.Errorf("clickhouse: first click: %w", err)
		}
		if n == 0 {
			first = time.Time{}
		}
	}
	from, to, gran := window(q.Interval, now, first)
	where := scope + " AND occurred_at >= ? AND occurred_at < ?"
	args := append(append([]any{}, scopeArgs...), from.UTC(), to.UTC().Add(time.Millisecond))

	st := Stats{
		Interval: q.Interval, Granularity: gran, Start: from, End: to, Timezone: loc.String(),
		Breakdowns: map[Dimension][]Bucket{},
	}
	var steps int
	for t := from; t.Before(to); t = step(t, gran) {
		steps++
	}
	var series, prevSeries map[string]Point
	var prevFrom time.Time
	var mu sync.Mutex
	g, ctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		row := r.conn.QueryRow(ctx, "SELECT count(), uniqExact(toDate(occurred_at), visitor) FROM clicks WHERE "+where, args...)
		return row.Scan(&st.Clicks, &st.Unique)
	})
	if q.Interval != AllTime {
		// The same length of time just before, so a period still in
		// progress compares with one of equal length.
		before := from.Add(-to.Sub(from))
		prevArgs := append(append([]any{}, scopeArgs...), before.UTC(), from.UTC())
		g.Go(func() error {
			var p Totals
			row := r.conn.QueryRow(ctx,
				"SELECT count(), uniqExact(toDate(occurred_at), visitor) FROM clicks WHERE "+scope+" AND occurred_at >= ? AND occurred_at < ?",
				prevArgs...)
			if err := row.Scan(&p.Clicks, &p.Unique); err != nil {
				return err
			}
			st.Previous = &p
			return nil
		})
		// The series goes back whole steps, so step i lines up with
		// step i of the current one: Monday under Monday.
		prevFrom = back(from, gran, steps)
		seriesArgs := append(append([]any{}, scopeArgs...), prevFrom.UTC(), from.UTC())
		g.Go(func() (err error) {
			prevSeries, err = r.series(ctx, gran, loc, scope+" AND occurred_at >= ? AND occurred_at < ?", seriesArgs)
			return err
		})
	}
	g.Go(func() (err error) {
		series, err = r.series(ctx, gran, loc, where, args)
		return err
	})
	for _, d := range Dimensions {
		if d == DimLink && q.LinkID != 0 {
			continue // one link: nothing to break down
		}
		g.Go(func() error {
			b, err := r.breakdown(ctx, columns[d], limit, where, args)
			mu.Lock()
			st.Breakdowns[d] = b
			mu.Unlock()
			return err
		})
	}
	if err := g.Wait(); err != nil {
		return Stats{}, fmt.Errorf("clickhouse: stats: %w", err)
	}

	for t := from; t.Before(to); t = step(t, gran) {
		p := series[bucketKey(t, gran)]
		p.Start = t
		st.Timeseries = append(st.Timeseries, p)
	}
	if prevSeries != nil {
		st.PreviousTimeseries = make([]Point, 0, steps)
		for t := prevFrom; len(st.PreviousTimeseries) < steps; t = step(t, gran) {
			p := prevSeries[bucketKey(t, gran)]
			p.Start = t
			st.PreviousTimeseries = append(st.PreviousTimeseries, p)
		}
	}
	return st, nil
}

// bucketKey formats t the way series's SQL formats its bucket.
func bucketKey(t time.Time, g Granularity) string {
	if g == Hour {
		return t.Format(time.DateTime)
	}
	return t.Format(time.DateOnly)
}

func (r *Reader) series(ctx context.Context, g Granularity, loc *time.Location, where string, args []any) (map[string]Point, error) {
	bucket := map[Granularity]string{
		Hour:  "toString(toStartOfHour(occurred_at, ?))",
		Day:   "toString(toDate(occurred_at, ?))",
		Month: "toString(toStartOfMonth(occurred_at, ?))",
	}[g]
	q := "SELECT " + bucket + " AS b, count(), uniqExact(toDate(occurred_at), visitor) FROM clicks WHERE " + where + " GROUP BY b"
	rows, err := r.conn.Query(ctx, q, append([]any{loc.String()}, args...)...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make(map[string]Point)
	for rows.Next() {
		var key string
		var p Point
		if err := rows.Scan(&key, &p.Clicks, &p.Unique); err != nil {
			return nil, err
		}
		out[key] = p
	}
	return out, rows.Err()
}

// breakdown counts clicks per value of column, most first. column comes
// from the fixed columns map, never from a request.
func (r *Reader) breakdown(ctx context.Context, column string, limit int, where string, args []any) ([]Bucket, error) {
	q := fmt.Sprintf("SELECT %s AS name, count() AS c FROM clicks WHERE %s GROUP BY name ORDER BY c DESC, name LIMIT %d",
		column, where, limit)
	rows, err := r.conn.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []Bucket{}
	for rows.Next() {
		var b Bucket
		if err := rows.Scan(&b.Name, &b.Clicks); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// Inserter is what Consumer writes to. *Writer has it.
type Inserter interface {
	Insert(ctx context.Context, rows []Row) error
}

// Consumer loads click events from Kafka into ClickHouse.
type Consumer struct {
	out Inserter
	log interface {
		Error(msg string, args ...any)
	}
}

// NewConsumer returns a Consumer that writes to out.
func NewConsumer(out Inserter, log interface{ Error(string, ...any) }) *Consumer {
	return &Consumer{out: out, log: log}
}

// Handle is a kafkax.Handler for tern.clicks: one ClickHouse insert per
// Kafka batch. If the insert fails the batch is retried, so after a crash
// between inserting and committing, a batch can be stored twice. Counts
// can then run slightly high; with a few lost clicks on the redirect side
// that is accepted for analytics. ReplacingMergeTree on id would remove
// the duplicates, at the cost of FINAL in every query.
func (c *Consumer) Handle(ctx context.Context, records []*kgo.Record) error {
	rows := make([]Row, 0, len(records))
	for _, rec := range records {
		click, err := clicks.Decode(rec.Value)
		if err != nil {
			c.log.Error("click skipped", "offset", rec.Offset, "err", err)
			continue
		}
		rows = append(rows, RowOf(click))
	}
	return c.out.Insert(ctx, rows)
}
