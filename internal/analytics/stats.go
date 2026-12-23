package analytics

import (
	"context"
	"fmt"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/twmb/franz-go/pkg/kgo"
	"golang.org/x/sync/errgroup"

	"github.com/nitintf/tern/internal/clicks"
)

// Scope is whose clicks to count: an owner's, or one of their links', over
// the last Days days (today included, in UTC).
type Scope struct {
	OwnerID int64
	// LinkID 0 means all of the owner's links.
	LinkID uint64
	Days   int
}

// Bucket is one row of a breakdown, such as a referrer and its clicks.
type Bucket struct {
	Name   string `json:"name"`
	Clicks uint64 `json:"clicks"`
}

// Day is one day's clicks.
type Day struct {
	Date   string `json:"date"` // 2026-06-01
	Clicks uint64 `json:"clicks"`
}

// Stats is what the dashboard shows for a scope. Bots are left out.
type Stats struct {
	Total uint64 `json:"total"`
	// Unique counts distinct visitors per day, added up over the period:
	// the visitor hash changes daily, so one person on two days counts
	// twice. That is the price of never storing who they are.
	Unique    uint64   `json:"unique"`
	Daily     []Day    `json:"daily"` // oldest first, days without clicks included
	Referrers []Bucket `json:"referrers"`
	Countries []Bucket `json:"countries"`
	Devices   []Bucket `json:"devices"`
	Browsers  []Bucket `json:"browsers"`
}

// breakdownLimit is how many rows each breakdown has.
const breakdownLimit = 10

// Reader answers stats queries.
type Reader struct {
	conn driver.Conn
	now  func() time.Time
}

// NewReader returns a Reader.
func NewReader(conn driver.Conn) *Reader { return &Reader{conn: conn, now: time.Now} }

// Stats runs the scope's queries in parallel: they are independent, and
// each reads only a few columns.
func (r *Reader) Stats(ctx context.Context, s Scope) (Stats, error) {
	today := r.now().UTC().Truncate(24 * time.Hour)
	from := today.AddDate(0, 0, -(s.Days - 1))
	where := "owner_id = ? AND occurred_at >= ? AND NOT is_bot"
	args := []any{s.OwnerID, from}
	if s.LinkID != 0 {
		where += " AND link_id = ?"
		args = append(args, s.LinkID)
	}

	var st Stats
	var daily map[string]uint64
	g, ctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		row := r.conn.QueryRow(ctx, "SELECT count(), uniqExact(visitor) FROM clicks WHERE "+where, args...)
		return row.Scan(&st.Total, &st.Unique)
	})
	g.Go(func() (err error) {
		daily, err = r.daily(ctx, where, args)
		return err
	})
	breakdowns := []struct {
		column, empty string
		into          *[]Bucket
	}{
		{"referrer_host", "Direct", &st.Referrers},
		{"country", "Unknown", &st.Countries},
		{"device", "Other", &st.Devices},
		{"browser", "Other", &st.Browsers},
	}
	for _, b := range breakdowns {
		g.Go(func() (err error) {
			*b.into, err = r.breakdown(ctx, b.column, b.empty, where, args)
			return err
		})
	}
	if err := g.Wait(); err != nil {
		return Stats{}, fmt.Errorf("clickhouse: stats: %w", err)
	}

	st.Daily = make([]Day, 0, s.Days)
	for d := from; !d.After(today); d = d.AddDate(0, 0, 1) {
		key := d.Format(time.DateOnly)
		st.Daily = append(st.Daily, Day{Date: key, Clicks: daily[key]})
	}
	return st, nil
}

func (r *Reader) daily(ctx context.Context, where string, args []any) (map[string]uint64, error) {
	rows, err := r.conn.Query(ctx, "SELECT toString(toDate(occurred_at)), count() FROM clicks WHERE "+where+" GROUP BY 1", args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make(map[string]uint64)
	for rows.Next() {
		var day string
		var n uint64
		if err := rows.Scan(&day, &n); err != nil {
			return nil, err
		}
		out[day] = n
	}
	return out, rows.Err()
}

// breakdown counts clicks per value of column, most first. column comes
// from the fixed list in Stats, never from a request.
func (r *Reader) breakdown(ctx context.Context, column, empty, where string, args []any) ([]Bucket, error) {
	q := fmt.Sprintf("SELECT %s AS name, count() AS c FROM clicks WHERE %s GROUP BY name ORDER BY c DESC, name LIMIT %d",
		column, where, breakdownLimit)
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
		if b.Name == "" {
			b.Name = empty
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
