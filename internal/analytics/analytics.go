// Package analytics stores clicks in ClickHouse and answers the
// dashboard's questions about them.
//
// The worker reads click events from Kafka and writes them here in
// batches (Writer). The API reads them back as totals, a daily series and
// breakdowns (Stats). ClickHouse is a column store: it is built for
// exactly these queries, counting and grouping millions of rows in
// milliseconds, where Postgres would scan every row.
package analytics

import (
	"context"
	_ "embed"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
	"github.com/mileusna/useragent"

	"github.com/nitintf/tern/internal/clicks"
)

//go:embed schema.sql
var schema string

// Open connects to ClickHouse at url (clickhouse://user:pass@host:9000/db)
// and checks that it answers.
func Open(ctx context.Context, url string) (driver.Conn, error) {
	opts, err := clickhouse.ParseDSN(url)
	if err != nil {
		return nil, fmt.Errorf("clickhouse: invalid URL: %w", err)
	}
	opts.DialTimeout = 5 * time.Second
	opts.ClientInfo.Products = append(opts.ClientInfo.Products, struct{ Name, Version string }{"tern", "1"})
	conn, err := clickhouse.Open(opts)
	if err != nil {
		return nil, fmt.Errorf("clickhouse: open: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := conn.Ping(pingCtx); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("clickhouse: not reachable: %w", err)
	}
	return conn, nil
}

// EnsureSchema creates the clicks table if it does not exist.
func EnsureSchema(ctx context.Context, conn driver.Conn) error {
	if err := conn.Exec(ctx, schema); err != nil {
		return fmt.Errorf("clickhouse: create schema: %w", err)
	}
	return nil
}

// Row is a click as stored: the raw headers turned into the values the
// dashboard groups by.
type Row struct {
	clicks.Click
	ReferrerHost string
	Device       string
	Browser      string
	OS           string
	IsBot        bool
}

// Device names, as stored and shown.
const (
	DeviceDesktop = "Desktop"
	DeviceMobile  = "Mobile"
	DeviceTablet  = "Tablet"
	DeviceBot     = "Bot"
	DeviceOther   = "Other"
)

// RowOf parses c's user agent and referrer.
func RowOf(c clicks.Click) Row {
	r := Row{Click: c, ReferrerHost: referrerHost(c.Referrer), Device: DeviceOther}
	if c.UserAgent == "" {
		// Scripts and some bots send none; people's browsers always do.
		r.IsBot, r.Device = true, DeviceBot
		return r
	}
	ua := useragent.Parse(c.UserAgent)
	r.Browser, r.OS = ua.Name, ua.OS
	switch {
	case ua.Bot:
		r.IsBot, r.Device = true, DeviceBot
	case ua.Tablet:
		r.Device = DeviceTablet
	case ua.Mobile:
		r.Device = DeviceMobile
	case ua.Desktop:
		r.Device = DeviceDesktop
	}
	return r
}

// referrerHost keeps only the host of a referrer, without "www.":
// "https://www.news.ycombinator.com/item?id=1" is "news.ycombinator.com".
// Paths and queries can carry personal data and are not needed to say
// where traffic came from.
func referrerHost(ref string) string {
	if ref == "" {
		return ""
	}
	u, err := url.Parse(ref)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

// Writer inserts clicks into ClickHouse.
type Writer struct {
	conn driver.Conn
}

// NewWriter returns a Writer.
func NewWriter(conn driver.Conn) *Writer { return &Writer{conn: conn} }

// Insert writes rows in one batch. ClickHouse wants few large inserts,
// not many small ones: each insert makes a new part on disk that has to
// be merged later.
func (w *Writer) Insert(ctx context.Context, rows []Row) error {
	if len(rows) == 0 {
		return nil
	}
	batch, err := w.conn.PrepareBatch(ctx, "INSERT INTO clicks")
	if err != nil {
		return fmt.Errorf("clickhouse: prepare insert: %w", err)
	}
	defer func() { _ = batch.Abort() }()
	for _, r := range rows {
		visitor := make([]byte, 16)
		copy(visitor, r.Visitor)
		if err := batch.Append(
			r.ID, r.OccurredAt.UTC(), r.Code, r.LinkID, r.OwnerID,
			r.ReferrerHost, r.Country, r.Device, r.Browser, r.OS, r.IsBot, string(visitor),
		); err != nil {
			return fmt.Errorf("clickhouse: append: %w", err)
		}
	}
	if err := batch.Send(); err != nil {
		return fmt.Errorf("clickhouse: insert: %w", err)
	}
	return nil
}
