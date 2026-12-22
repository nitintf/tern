package shortcode

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
)

// fakeBlocks behaves like the Postgres sequence: 1, 1+size, 1+2*size...
type fakeBlocks struct {
	mu    sync.Mutex
	size  uint64
	next  uint64
	calls int
	err   error
}

func (f *fakeBlocks) NextCodeBlock(context.Context) (uint64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.err != nil {
		return 0, f.err
	}
	if f.next == 0 {
		f.next = 1
	}
	start := f.next
	f.next += f.size
	return start, nil
}

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

func newTestAllocator(t *testing.T, src *fakeBlocks) *Allocator {
	t.Helper()
	a, err := NewAllocator(src, src.size, discard)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestAllocatorHandsOutBlocksInOrder(t *testing.T) {
	src := &fakeBlocks{size: 3}
	a := newTestAllocator(t, src)

	for want := uint64(1); want <= 7; want++ {
		got, err := a.Next(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("Next = %d, want %d", got, want)
		}
	}
	if src.calls != 3 { // blocks 1-3, 4-6, 7-9
		t.Errorf("reserved %d blocks, want 3", src.calls)
	}
}

func TestAllocatorConcurrentIDsAreUnique(t *testing.T) {
	a := newTestAllocator(t, &fakeBlocks{size: 10})
	const goroutines, each = 50, 200

	var mu sync.Mutex
	seen := make(map[uint64]bool, goroutines*each)
	var wg sync.WaitGroup
	for range goroutines {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range each {
				id, err := a.Next(context.Background())
				if err != nil {
					t.Error(err)
					return
				}
				mu.Lock()
				if seen[id] {
					t.Errorf("ID %d handed out twice", id)
				}
				seen[id] = true
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if len(seen) != goroutines*each {
		t.Errorf("got %d unique IDs, want %d", len(seen), goroutines*each)
	}
}

func TestAllocatorReturnsSourceErrorAndRetries(t *testing.T) {
	boom := errors.New("database down")
	src := &fakeBlocks{size: 5, err: boom}
	a := newTestAllocator(t, src)

	if _, err := a.Next(context.Background()); !errors.Is(err, boom) {
		t.Fatalf("error = %v, want %v", err, boom)
	}
	src.err = nil // the database is back
	if id, err := a.Next(context.Background()); err != nil || id != 1 {
		t.Fatalf("Next after recovery = %d, %v, want 1, nil", id, err)
	}
}

func TestAllocatorRejectsBlocksPastMax(t *testing.T) {
	src := &fakeBlocks{size: 1000, next: Max - 10}
	a := newTestAllocator(t, src)
	if _, err := a.Next(context.Background()); !errors.Is(err, ErrOutOfRange) {
		t.Fatalf("error = %v, want ErrOutOfRange", err)
	}
}

func TestNewAllocatorRejectsZeroSize(t *testing.T) {
	if _, err := NewAllocator(&fakeBlocks{}, 0, discard); err == nil {
		t.Fatal("size 0 accepted")
	}
}
