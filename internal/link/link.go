// Package link defines a short link and the rules for a valid one.
//
// It does no I/O: no database, no network, no clock. Callers pass the
// current time in, so every rule is quick and easy to test.
package link

import (
	"errors"
	"fmt"
	"time"
)

var (
	// ErrInvalidURL means a destination URL failed one of ParseURL's checks.
	// The wrapped message says which one.
	ErrInvalidURL = errors.New("link: invalid URL")

	// ErrInvalidAlias means a custom alias failed one of ParseAlias's checks.
	// The wrapped message says which one.
	ErrInvalidAlias = errors.New("link: invalid alias")

	// ErrInvalidExpiry means an expiry time was not in the future.
	ErrInvalidExpiry = errors.New("link: invalid expiry")
)

// Link is one short link.
type Link struct {
	// ID is the link's unique number from the Postgres sequence. For
	// generated links, Code is made from it by internal/shortcode.
	ID uint64

	// Code is the path after the domain: "ejQ3f0S", or a custom alias.
	Code string

	// Custom is true when the user chose Code instead of it being generated.
	Custom bool

	// URL is where the link redirects. Always a value ParseURL accepted.
	URL string

	// CreatedAt is when the link was made, in UTC.
	CreatedAt time.Time

	// ExpiresAt is when the link stops working. Nil means never.
	ExpiresAt *time.Time

	// DisabledAt is when the link was turned off, by its owner or because
	// it was flagged as malicious. Nil means it is enabled.
	DisabledAt *time.Time

	// DisabledReason says why the link is off. Empty while it is enabled.
	DisabledReason Reason

	// Targets send visitors on some devices or in some countries to other
	// URLs. The zero value sends everyone to URL.
	Targets Targets

	// OwnerID is the ID of the user who created the link. 0 means no
	// owner: links made before accounts existed.
	OwnerID int64
}

// Reason is why a link was disabled.
type Reason string

// The reasons a link can be disabled for. Every reason but ReasonOwner
// means Tern blocked the link because its destination is unsafe.
const (
	ReasonOwner    Reason = "owner"             // its owner turned it off
	ReasonMalware  Reason = "malware"           // the destination serves malware
	ReasonPhishing Reason = "phishing"          // the destination is a phishing page
	ReasonUnwanted Reason = "unwanted_software" // the destination pushes unwanted software
)

// Blocked reports whether r means Tern took the link down, rather than
// its owner.
func (r Reason) Blocked() bool {
	return r != "" && r != ReasonOwner
}

// Status says whether a link redirects.
type Status int

// The statuses a link can be in.
const (
	StatusActive   Status = iota // redirects
	StatusExpired                // ExpiresAt has passed
	StatusDisabled               // turned off by its owner or for abuse
)

// String makes a Status print as a word in logs and errors.
func (s Status) String() string {
	switch s {
	case StatusActive:
		return "active"
	case StatusExpired:
		return "expired"
	case StatusDisabled:
		return "disabled"
	default:
		return fmt.Sprintf("Status(%d)", int(s))
	}
}

// Status reports whether the link redirects at time now.
// A disabled link reports StatusDisabled even if it has also expired.
func (l *Link) Status(now time.Time) Status {
	switch {
	case l.DisabledAt != nil:
		return StatusDisabled
	case l.ExpiresAt != nil && !now.Before(*l.ExpiresAt):
		return StatusExpired
	default:
		return StatusActive
	}
}

// IsActive reports whether the link redirects at time now.
func (l *Link) IsActive(now time.Time) bool {
	return l.Status(now) == StatusActive
}

// Disable turns the link off for reason. Disabling an already disabled
// link keeps the original time and reason, so the record shows when and
// why it first went off.
func (l *Link) Disable(now time.Time, reason Reason) {
	if l.DisabledAt != nil {
		return
	}
	t := now.UTC()
	l.DisabledAt = &t
	l.DisabledReason = reason
}

// Enable turns a disabled link back on.
func (l *Link) Enable() {
	l.DisabledAt = nil
	l.DisabledReason = ""
}

// SetExpiry makes the link stop working at time at, which must be after now.
func (l *Link) SetExpiry(at, now time.Time) error {
	if !at.After(now) {
		return fmt.Errorf("%w: must be in the future", ErrInvalidExpiry)
	}
	t := at.UTC()
	l.ExpiresAt = &t
	return nil
}

// ClearExpiry makes the link work forever again.
func (l *Link) ClearExpiry() {
	l.ExpiresAt = nil
}
