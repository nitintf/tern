// Package email sends Tern's transactional email: one of a fixed set of
// templates, filled with typed data, through a driver. The drivers are
// Resend's HTTP API and a log driver for local development, which
// writes the email to the log instead of sending it.
//
// The templates are written in React Email (tools/emails) and rendered
// at build time, by `make emails`, to HTML and plain text with Go
// template actions in place of values. They are embedded here, so the
// API needs no Node at run time, and html/template escapes the values.
package email

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/mail"
	"time"
)

// Template is one email Tern sends. The set is fixed: use the variables
// below.
type Template struct {
	name    string // its file name in templates/, without the extension
	subject string // a text/template over the same data
}

func (t Template) String() string { return t.name }

// The templates. Both take MagicLinkData.
var (
	// SignIn carries a sign-in link and code for an existing account.
	SignIn = Template{"sign-in", "{{.Code}} is your Tern sign-in code"}
	// SignUp carries a link and code that confirm a new account's email.
	SignUp = Template{"sign-up", "{{.Code}} is your Tern code"}
)

// Templates lists every template.
func Templates() []Template { return []Template{SignIn, SignUp} }

// MagicLinkData fills SignIn and SignUp.
type MagicLinkData struct {
	Email        string // the address it is sent to
	URL          string // the one-time sign-in link
	Code         string // the same sign-in as a 6-digit code
	ValidMinutes int
}

// Message is one email to one address.
type Message struct {
	To       string
	Template Template
	Data     MagicLinkData
	// IdempotencyKey makes a retried send deliver once. Resend keeps
	// keys for 24 hours.
	IdempotencyKey string
}

// Sender sends email.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

// Drivers.
const (
	DriverLog    = "log"
	DriverResend = "resend"
)

// Config picks and sets up the driver.
type Config struct {
	// Driver is DriverLog or DriverResend.
	Driver string
	// From is the sender, such as "Tern <hello@tern.li>". With Resend
	// its domain must be verified there.
	From         string
	ResendAPIKey string
	ResendURL    string // default https://api.resend.com
}

// New returns the Sender cfg describes.
func New(cfg Config, log *slog.Logger) (Sender, error) {
	switch cfg.Driver {
	case DriverLog, "":
		return logSender{log: log}, nil
	case DriverResend:
		if cfg.ResendAPIKey == "" {
			return nil, fmt.Errorf("email: the resend driver needs an API key")
		}
		if _, err := mail.ParseAddress(cfg.From); err != nil {
			return nil, fmt.Errorf("email: from address %q: %w", cfg.From, err)
		}
		base := cfg.ResendURL
		if base == "" {
			base = "https://api.resend.com"
		}
		return &resend{
			url:      base + "/emails",
			key:      cfg.ResendAPIKey,
			from:     cfg.From,
			client:   &http.Client{Timeout: 10 * time.Second},
			attempts: 3,
			backoff:  300 * time.Millisecond,
		}, nil
	default:
		return nil, fmt.Errorf("email: driver must be %q or %q, not %q", DriverLog, DriverResend, cfg.Driver)
	}
}

// logSender writes each email to the log, for local development: the
// sign-in link is right there in the API's output.
type logSender struct{ log *slog.Logger }

func (s logSender) Send(ctx context.Context, m Message) error {
	r, err := Render(m.Template, m.Data)
	if err != nil {
		return err
	}
	s.log.InfoContext(ctx, "email not sent (log driver)",
		"to", m.To, "template", m.Template.String(), "subject", r.Subject, "url", m.Data.URL, "code", m.Data.Code)
	return nil
}
