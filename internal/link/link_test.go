package link

import (
	"errors"
	"testing"
	"time"
)

// now is a fixed moment, so tests never depend on the real clock.
var now = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func ptr(t time.Time) *time.Time { return &t }

func TestStatus(t *testing.T) {
	tests := []struct {
		name string
		link Link
		want Status
	}{
		{"no expiry", Link{}, StatusActive},
		{"expires later", Link{ExpiresAt: ptr(now.Add(time.Hour))}, StatusActive},
		{"one nanosecond before expiry", Link{ExpiresAt: ptr(now.Add(time.Nanosecond))}, StatusActive},
		{"exactly at expiry", Link{ExpiresAt: ptr(now)}, StatusExpired},
		{"after expiry", Link{ExpiresAt: ptr(now.Add(-time.Hour))}, StatusExpired},
		{"disabled", Link{DisabledAt: ptr(now.Add(-time.Minute))}, StatusDisabled},
		{"disabled and expired", Link{
			ExpiresAt:  ptr(now.Add(-time.Hour)),
			DisabledAt: ptr(now.Add(-time.Minute)),
		}, StatusDisabled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.link.Status(now); got != tt.want {
				t.Errorf("Status() = %v, want %v", got, tt.want)
			}
			if got, want := tt.link.IsActive(now), tt.want == StatusActive; got != want {
				t.Errorf("IsActive() = %v, want %v", got, want)
			}
		})
	}
}

func TestStatusString(t *testing.T) {
	tests := map[Status]string{
		StatusActive:   "active",
		StatusExpired:  "expired",
		StatusDisabled: "disabled",
		Status(7):      "Status(7)",
	}
	for s, want := range tests {
		if got := s.String(); got != want {
			t.Errorf("Status(%d).String() = %q, want %q", int(s), got, want)
		}
	}
}

func TestDisableAndEnable(t *testing.T) {
	var l Link
	l.Disable(now, ReasonOwner)
	if l.DisabledAt == nil || !l.DisabledAt.Equal(now) {
		t.Fatalf("DisabledAt = %v, want %v", l.DisabledAt, now)
	}

	// Disabling again keeps the first time.
	l.Disable(now.Add(time.Hour), ReasonOwner)
	if !l.DisabledAt.Equal(now) {
		t.Errorf("second Disable changed DisabledAt to %v", l.DisabledAt)
	}

	l.Enable()
	if l.DisabledAt != nil || !l.IsActive(now) {
		t.Errorf("after Enable, DisabledAt = %v, want nil", l.DisabledAt)
	}
}

func TestDisableStoresUTC(t *testing.T) {
	india := time.FixedZone("IST", 5*60*60+30*60)
	var l Link
	l.Disable(now.In(india), ReasonOwner)
	if l.DisabledAt.Location() != time.UTC {
		t.Errorf("DisabledAt location = %v, want UTC", l.DisabledAt.Location())
	}
	if !l.DisabledAt.Equal(now) {
		t.Errorf("DisabledAt = %v, want the same instant as %v", l.DisabledAt, now)
	}
}

func TestSetExpiry(t *testing.T) {
	var l Link
	at := now.Add(24 * time.Hour)
	if err := l.SetExpiry(at, now); err != nil {
		t.Fatalf("SetExpiry: %v", err)
	}
	if l.ExpiresAt == nil || !l.ExpiresAt.Equal(at) || l.ExpiresAt.Location() != time.UTC {
		t.Errorf("ExpiresAt = %v, want %v in UTC", l.ExpiresAt, at)
	}
	if l.Status(at) != StatusExpired {
		t.Errorf("link should be expired at its expiry time")
	}

	l.ClearExpiry()
	if l.ExpiresAt != nil || !l.IsActive(at.Add(time.Hour)) {
		t.Errorf("after ClearExpiry the link should never expire")
	}
}

func TestSetExpiryRejectsPast(t *testing.T) {
	for name, at := range map[string]time.Time{
		"now":  now,
		"past": now.Add(-time.Second),
	} {
		t.Run(name, func(t *testing.T) {
			var l Link
			if err := l.SetExpiry(at, now); !errors.Is(err, ErrInvalidExpiry) {
				t.Errorf("SetExpiry(%v) error = %v, want ErrInvalidExpiry", at, err)
			}
			if l.ExpiresAt != nil {
				t.Errorf("a rejected expiry was still set")
			}
		})
	}
}
