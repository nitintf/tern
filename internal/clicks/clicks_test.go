package clicks

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestEncodeDecode(t *testing.T) {
	c := Click{
		ID:         uuid.Must(uuid.NewV7()),
		OccurredAt: time.Date(2026, 6, 1, 12, 0, 0, 123_000_000, time.UTC),
		Code:       "abc1234",
		LinkID:     42,
		OwnerID:    7,
		Referrer:   "https://news.example/item",
		UserAgent:  strings.Repeat("u", 600),
		Country:    "IN",
		Visitor:    bytes.Repeat([]byte{1}, 16),
	}
	b, err := Encode(c)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.UserAgent) != maxUserAgent {
		t.Errorf("user agent kept %d bytes, want %d", len(got.UserAgent), maxUserAgent)
	}
	got.UserAgent, c.UserAgent = "", ""
	if got.ID != c.ID || !got.OccurredAt.Equal(c.OccurredAt) || got.Code != c.Code || got.LinkID != c.LinkID ||
		got.OwnerID != c.OwnerID || got.Referrer != c.Referrer || got.Country != c.Country || !bytes.Equal(got.Visitor, c.Visitor) {
		t.Errorf("round trip changed the click:\n got %+v\nwant %+v", got, c)
	}
	if _, err := Decode([]byte("\xff\xff")); err == nil {
		t.Error("garbage decoded")
	}
}

func TestVisitor(t *testing.T) {
	key := []byte("key")
	day := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	a := Visitor(key, day, "1.2.3.4", "Firefox")
	if len(a) != 16 {
		t.Fatalf("len = %d, want 16", len(a))
	}
	if !bytes.Equal(a, Visitor(key, day.Add(10*time.Hour), "1.2.3.4", "Firefox")) {
		t.Error("same visitor, same day, different hash")
	}
	for name, b := range map[string][]byte{
		"next day":  Visitor(key, day.AddDate(0, 0, 1), "1.2.3.4", "Firefox"),
		"other ip":  Visitor(key, day, "1.2.3.5", "Firefox"),
		"other ua":  Visitor(key, day, "1.2.3.4", "Chrome"),
		"other key": Visitor([]byte("other"), day, "1.2.3.4", "Firefox"),
		// The separator keeps "1.2.3.4"+"5x" apart from "1.2.3.45"+"x".
		"shifted": Visitor(key, day, "1.2.3.45", "irefox"),
	} {
		if bytes.Equal(a, b) {
			t.Errorf("%s: same hash", name)
		}
	}
}
