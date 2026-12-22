package shortcode

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
)

// BlockSource reserves blocks of IDs. The Postgres store implements it
// with a sequence, so every block is unique across all API instances.
type BlockSource interface {
	// NextCodeBlock returns the first ID of a newly reserved block.
	NextCodeBlock(ctx context.Context) (uint64, error)
}

// Allocator hands out link IDs from a block it reserved, and reserves a
// new block when the current one runs out. With blocks of 1,000, the
// database is asked once per thousand links.
//
// IDs left in a block when the process stops are never used. That is
// fine: there are about a trillion of them.
type Allocator struct {
	src  BlockSource
	size uint64
	log  *slog.Logger

	mu   sync.Mutex // guards next and end
	next uint64     // the next ID to hand out
	end  uint64     // one past the last ID of the current block
}

// NewAllocator returns an Allocator that reserves blocks of size IDs from
// src. size must equal the sequence's increment, or two blocks overlap.
func NewAllocator(src BlockSource, size uint64, log *slog.Logger) (*Allocator, error) {
	if size == 0 {
		return nil, errors.New("shortcode: block size must be greater than 0")
	}
	return &Allocator{src: src, size: size, log: log}, nil
}

// Next returns an ID that no other call, in this process or any other,
// has returned. It is safe to call from many goroutines.
//
// While one call reserves a new block, the others wait for it. That
// happens once per block, and costs one database round trip.
func (a *Allocator) Next(ctx context.Context) (uint64, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.next == a.end {
		start, err := a.src.NextCodeBlock(ctx)
		if err != nil {
			return 0, err
		}
		if start == 0 || start > Max-a.size {
			return 0, fmt.Errorf("%w: block starting at %d", ErrOutOfRange, start)
		}
		a.next, a.end = start, start+a.size
		a.log.DebugContext(ctx, "reserved ID block", "first", start, "last", a.end-1)
	}

	id := a.next
	a.next++
	return id, nil
}
