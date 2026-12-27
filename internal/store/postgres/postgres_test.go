//go:build integration

// Integration tests against the real Postgres primary and replica.
//
//	make up && make migrate-up
//	make test-integration
//
// They read TERN_PG_PRIMARY_URL and TERN_PG_REPLICA_URL and skip if those
// are not set. Each test uses fresh IDs from the sequence and deletes its
// rows afterwards, so tests never collide.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"

	"github.com/nitintf/tern/internal/events"
	eventsv1 "github.com/nitintf/tern/internal/events/v1"
	"github.com/nitintf/tern/internal/link"
	"github.com/nitintf/tern/internal/store"
)

func openStore(t *testing.T) (*Store, *pgxpool.Pool) {
	t.Helper()
	primaryURL, replicaURL := os.Getenv("TERN_PG_PRIMARY_URL"), os.Getenv("TERN_PG_REPLICA_URL")
	if primaryURL == "" || replicaURL == "" {
		t.Skip("TERN_PG_PRIMARY_URL and TERN_PG_REPLICA_URL not set")
	}
	ctx := context.Background()
	primary, err := NewPool(ctx, primaryURL, 4, "tern-test")
	if err != nil {
		t.Fatal(err)
	}
	replica, err := NewPool(ctx, replicaURL, 4, "tern-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		primary.Close()
		replica.Close()
	})

	// Delete the users this test made with uniqueEmail, once it is done.
	// Tests run one at a time, so these are all its own.
	var start time.Time
	if err := primary.QueryRow(ctx, "SELECT now()").Scan(&start); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, err := primary.Exec(context.Background(),
			`DELETE FROM users WHERE created_at >= $1 AND email ~ '^[a-z2-7]{26}@example\.com$'`, start)
		if err != nil {
			t.Errorf("deleting test users: %v", err)
		}
	})
	return New(primary, replica), primary
}

// newLink builds a link with a fresh ID and a code unique to this test run.
func newLink(t *testing.T, s *Store, pool *pgxpool.Pool) link.Link {
	t.Helper()
	ctx := context.Background()
	id, err := s.NextCodeBlock(ctx)
	if err != nil {
		t.Fatal(err)
	}
	l := link.Link{
		ID:        id,
		Code:      fmt.Sprintf("test-%d", id),
		Custom:    true,
		URL:       "https://example.com/" + t.Name(),
		CreatedAt: time.Now().UTC().Truncate(time.Microsecond), // Postgres keeps microseconds
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "DELETE FROM links WHERE code = $1", l.Code)
		_, _ = pool.Exec(ctx, "DELETE FROM outbox WHERE aggregateid = $1", l.Code)
	})
	return l
}

func TestNextCodeBlock(t *testing.T) {
	s, _ := openStore(t)
	ctx := context.Background()
	a, err := s.NextCodeBlock(ctx)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.NextCodeBlock(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if a%1000 != 1 || b < a+1000 {
		t.Errorf("blocks %d then %d, want starts of 1,000-number blocks in order", a, b)
	}
}

func TestCodeBlockSize(t *testing.T) {
	s, _ := openStore(t)
	size, err := s.CodeBlockSize(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if size != 1000 {
		t.Errorf("block size = %d, want 1000 from migrations/00001", size)
	}
}

func TestCreateAndGetLink(t *testing.T) {
	s, pool := openStore(t)
	ctx := context.Background()
	want := newLink(t, s, pool)
	exp := want.CreatedAt.Add(24 * time.Hour)
	want.ExpiresAt = &exp

	created, err := s.CreateLink(ctx, want)
	if err != nil {
		t.Fatalf("CreateLink: %v", err)
	}
	assertSameLink(t, created, want)

	// The replica may be a few milliseconds behind: this is replication lag.
	got, waited := getEventually(t, s, want.Code)
	t.Logf("replica had the link after %v", waited)
	assertSameLink(t, got, want)
}

func TestCreateLinkCodeTaken(t *testing.T) {
	s, pool := openStore(t)
	ctx := context.Background()
	first := newLink(t, s, pool)
	if _, err := s.CreateLink(ctx, first); err != nil {
		t.Fatal(err)
	}

	second := newLink(t, s, pool)
	second.Code = first.Code
	if _, err := s.CreateLink(ctx, second); !errors.Is(err, store.ErrCodeTaken) {
		t.Fatalf("CreateLink with a used code: error = %v, want ErrCodeTaken", err)
	}
	// The failed transaction must not leave an event behind.
	if n := countEvents(t, pool, first.Code, events.TypeLinkCreated); n != 1 {
		t.Errorf("%d link.created events, want 1", n)
	}
}

func TestCreateLinkWritesEvent(t *testing.T) {
	s, pool := openStore(t)
	ctx := context.Background()
	l := newLink(t, s, pool)
	l.CreatedAt = time.Now() // nanoseconds and local time, as callers send it
	if _, err := s.CreateLink(ctx, l); err != nil {
		t.Fatal(err)
	}

	var payload []byte
	err := pool.QueryRow(ctx,
		"SELECT payload FROM outbox WHERE aggregateid = $1 AND type = $2",
		l.Code, events.TypeLinkCreated).Scan(&payload)
	if err != nil {
		t.Fatalf("reading outbox: %v", err)
	}
	var ev eventsv1.LinkEvent
	if err := proto.Unmarshal(payload, &ev); err != nil {
		t.Fatal(err)
	}
	got := ev.GetCreated().GetLink()
	if got.GetId() != l.ID || got.GetCode() != l.Code || got.GetUrl() != l.URL {
		t.Errorf("event = %v, want it to describe %+v", &ev, l)
	}
	// The event is built before the insert; it must match the saved row.
	saved, err := s.GetLinkByCode(ctx, l.Code)
	for errors.Is(err, store.ErrNotFound) {
		saved, err = s.GetLinkByCode(ctx, l.Code)
	}
	if err != nil {
		t.Fatal(err)
	}
	if !got.GetCreatedAt().AsTime().Equal(saved.CreatedAt) {
		t.Errorf("event created_at = %v, saved row has %v", got.GetCreatedAt().AsTime(), saved.CreatedAt)
	}
}

func TestGetLinkNotFound(t *testing.T) {
	s, _ := openStore(t)
	if _, err := s.GetLinkByCode(context.Background(), "no-such-code"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestDisableLink(t *testing.T) {
	s, pool := openStore(t)
	ctx := context.Background()
	owner := newUser(t, s)
	l := newLink(t, s, pool)
	l.OwnerID = owner.ID
	if _, err := s.CreateLink(ctx, l); err != nil {
		t.Fatal(err)
	}

	// Someone else cannot disable it, and learns nothing: not found.
	other := newUser(t, s)
	if _, err := s.DisableLink(ctx, l.Code, other.ID, time.Now()); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("DisableLink by another user: error = %v, want ErrNotFound", err)
	}

	first := time.Now().UTC().Truncate(time.Microsecond)
	got, err := s.DisableLink(ctx, l.Code, owner.ID, first)
	if err != nil {
		t.Fatalf("DisableLink: %v", err)
	}
	if got.DisabledAt == nil || !got.DisabledAt.Equal(first) {
		t.Fatalf("DisabledAt = %v, want %v", got.DisabledAt, first)
	}

	// Disabling again keeps the first time and publishes nothing new.
	again, err := s.DisableLink(ctx, l.Code, owner.ID, first.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if !again.DisabledAt.Equal(first) {
		t.Errorf("second DisableLink changed DisabledAt to %v", again.DisabledAt)
	}
	if n := countEvents(t, pool, l.Code, events.TypeLinkDisabled); n != 1 {
		t.Errorf("%d link.disabled events, want 1", n)
	}
}

func TestDisableLinkNotFound(t *testing.T) {
	s, _ := openStore(t)
	if _, err := s.DisableLink(context.Background(), "no-such-code", 1, time.Now()); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func getEventually(t *testing.T, s *Store, code string) (link.Link, time.Duration) {
	t.Helper()
	start := time.Now()
	for time.Since(start) < 2*time.Second {
		l, err := s.GetLinkByCode(context.Background(), code)
		if err == nil {
			return l, time.Since(start)
		}
		if !errors.Is(err, store.ErrNotFound) {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("replica did not have %q after 2s", code)
	return link.Link{}, 0
}

func countEvents(t *testing.T, pool *pgxpool.Pool, code, eventType string) int {
	t.Helper()
	var n int
	err := pool.QueryRow(context.Background(),
		"SELECT count(*) FROM outbox WHERE aggregateid = $1 AND type = $2", code, eventType).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// assertSameLink compares every field. cmp uses time.Time's Equal method,
// so the same instant in different time zones counts as equal.
func assertSameLink(t *testing.T, got, want link.Link) {
	t.Helper()
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("link mismatch (-want +got):\n%s", diff)
	}
}

func TestDeleteOutboxBefore(t *testing.T) {
	s, pool := openStore(t)
	ctx := context.Background()
	l := newLink(t, s, pool)
	if _, err := s.CreateLink(ctx, l); err != nil {
		t.Fatal(err)
	}

	// A cutoff in the past keeps the new row.
	if _, err := s.DeleteOutboxBefore(ctx, time.Now().Add(-time.Hour), 1000); err != nil {
		t.Fatal(err)
	}
	if n := countEvents(t, pool, l.Code, events.TypeLinkCreated); n != 1 {
		t.Fatalf("recent row deleted: %d left", n)
	}

	// A cutoff in the future deletes it. Batches of 1 exercise the LIMIT.
	for {
		n, err := s.DeleteOutboxBefore(ctx, time.Now().Add(time.Minute), 1)
		if err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			break
		}
	}
	if n := countEvents(t, pool, l.Code, events.TypeLinkCreated); n != 0 {
		t.Errorf("%d rows left after deleting everything", n)
	}
}

func TestReplicationSlotStatusMissingSlot(t *testing.T) {
	s, _ := openStore(t)
	if _, err := s.ReplicationSlotStatus(context.Background(), "no-such-slot"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("error = %v, want ErrNotFound", err)
	}
}

func TestBlockLinkAndRescanQueue(t *testing.T) {
	s, pool := openStore(t)
	ctx := context.Background()
	owner := newUser(t, s)
	keep, block := newLink(t, s, pool), newLink(t, s, pool)
	for _, l := range []*link.Link{&keep, &block} {
		l.OwnerID = owner.ID
		if _, err := s.CreateLink(ctx, *l); err != nil {
			t.Fatal(err)
		}
	}
	due := func() map[uint64]bool {
		t.Helper()
		links, err := s.LinksToCheck(ctx, time.Now(), 100_000)
		if err != nil {
			t.Fatal(err)
		}
		ids := map[uint64]bool{}
		for _, l := range links {
			ids[l.ID] = true
		}
		return ids
	}

	// New links are due at once: the worker checks them soon after the API.
	if d := due(); !d[keep.ID] || !d[block.ID] {
		t.Fatalf("new links not due for a check: %v", d)
	}

	// Checked links wait until RecheckAfter has passed.
	checked := time.Now()
	if err := s.MarkLinksChecked(ctx, []uint64{keep.ID}, checked); err != nil {
		t.Fatal(err)
	}
	if links, err := s.LinksToCheck(ctx, checked.Add(-time.Hour), 100_000); err != nil {
		t.Fatal(err)
	} else {
		for _, l := range links {
			if l.ID == keep.ID {
				t.Fatal("a link checked just now is due again")
			}
		}
	}

	// Blocking disables the link whoever owns it, with the reason, and
	// takes it off the queue.
	got, err := s.BlockLink(ctx, block.Code, link.ReasonPhishing, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got.DisabledAt == nil || got.DisabledReason != link.ReasonPhishing {
		t.Fatalf("BlockLink returned %+v", got)
	}
	var saved string
	if err := pool.QueryRow(ctx, "SELECT disabled_reason FROM links WHERE id = $1", block.ID).Scan(&saved); err != nil || saved != "phishing" {
		t.Fatalf("disabled_reason = %q, %v; want phishing", saved, err)
	}
	if due()[block.ID] {
		t.Error("a blocked link is still due for checks")
	}

	// Owner-disabled links carry their reason too.
	off, err := s.DisableLink(ctx, keep.Code, owner.ID, time.Now())
	if err != nil || off.DisabledReason != link.ReasonOwner {
		t.Fatalf("DisableLink: %+v, %v", off, err)
	}

	if err := s.ForgetLinkChecks(ctx, []uint64{keep.ID}); err != nil {
		t.Fatal(err)
	}
}
