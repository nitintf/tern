package outbox

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/nitintf/tern/internal/store"
)

type fakeStore struct {
	rows    []time.Time // created_at of each remaining row
	batches int
	status  store.SlotStatus
	lagErr  error
	delErr  error
}

func (f *fakeStore) DeleteOutboxBefore(_ context.Context, cutoff time.Time, batch int32) (int64, error) {
	if f.delErr != nil {
		return 0, f.delErr
	}
	f.batches++
	var kept []time.Time
	var n int64
	for _, t := range f.rows {
		if t.Before(cutoff) && n < int64(batch) {
			n++
			continue
		}
		kept = append(kept, t)
	}
	f.rows = kept
	return n, nil
}

func (f *fakeStore) ReplicationSlotStatus(context.Context, string) (store.SlotStatus, error) {
	return f.status, f.lagErr
}

var now = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func newCleaner(st Store, logs *bytes.Buffer) *Cleaner {
	return &Cleaner{
		Store: st, Log: slog.New(slog.NewTextHandler(logs, nil)),
		Retention: 24 * time.Hour, Slot: "debezium", BatchSize: 2,
		Now: func() time.Time { return now },
	}
}

func TestRunOnceDeletesOnlyOldRowsInBatches(t *testing.T) {
	old, recent := now.Add(-48*time.Hour), now.Add(-time.Hour)
	st := &fakeStore{rows: []time.Time{old, old, old, old, old, recent}, status: store.SlotStatus{Active: true, LagBytes: 42}}
	var logs bytes.Buffer

	if err := newCleaner(st, &logs).RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(st.rows) != 1 || !st.rows[0].Equal(recent) {
		t.Errorf("rows left = %v, want only the recent one", st.rows)
	}
	if st.batches != 3 { // 2 + 2 + 1
		t.Errorf("ran %d deletes, want 3 batches", st.batches)
	}
	if !strings.Contains(logs.String(), "deleted=5") || !strings.Contains(logs.String(), "debezium_lag_bytes=42") {
		t.Errorf("logs = %s", logs.String())
	}
}

func TestRunOnceWarnsWhenSlotMissing(t *testing.T) {
	var logs bytes.Buffer
	st := &fakeStore{lagErr: store.ErrNotFound}
	if err := newCleaner(st, &logs).RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logs.String(), "level=WARN") {
		t.Errorf("missing slot not warned about: %s", logs.String())
	}
}

func TestRunOnceWarnsWhenDebeziumDisconnected(t *testing.T) {
	var logs bytes.Buffer
	st := &fakeStore{status: store.SlotStatus{Active: false, LagBytes: 199168}}
	if err := newCleaner(st, &logs).RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logs.String(), "level=WARN") || !strings.Contains(logs.String(), "not connected") {
		t.Errorf("disconnected Debezium not warned about: %s", logs.String())
	}
}

func TestRunOnceReturnsErrors(t *testing.T) {
	boom := errors.New("database down")
	var logs bytes.Buffer
	if err := newCleaner(&fakeStore{delErr: boom}, &logs).RunOnce(context.Background()); !errors.Is(err, boom) {
		t.Errorf("error = %v, want %v", err, boom)
	}
}
