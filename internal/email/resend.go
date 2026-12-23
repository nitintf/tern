package email

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// resend sends through Resend's API (https://resend.com/docs/api-reference/emails/send-email).
type resend struct {
	url, key, from string
	client         *http.Client
	attempts       int
	backoff        time.Duration // the first wait; doubles each retry
}

// APIError is a response from Resend that is not a success.
type APIError struct {
	Status  int
	Name    string // such as validation_error
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("email: resend %d %s: %s", e.Status, e.Name, e.Message)
}

// retryable: rate limits and server errors. Any other 4xx is a mistake
// in the request, and fails at once.
func (e *APIError) retryable() bool {
	return e.Status == http.StatusTooManyRequests || e.Status >= 500
}

func (s *resend) Send(ctx context.Context, m Message) error {
	r, err := Render(m.Template, m.Data)
	if err != nil {
		return err
	}
	body, err := json.Marshal(map[string]any{
		"from":    s.from,
		"to":      []string{m.To},
		"subject": r.Subject,
		"html":    r.HTML,
		"text":    r.Text,
	})
	if err != nil {
		return err
	}
	wait := s.backoff
	for attempt := 1; ; attempt++ {
		err = s.post(ctx, body, m.IdempotencyKey)
		var apiErr *APIError
		retry := err != nil && (!errors.As(err, &apiErr) || apiErr.retryable()) && ctx.Err() == nil
		if !retry || attempt == s.attempts {
			return err
		}
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return ctx.Err()
		}
		wait *= 2
	}
}

func (s *resend) post(ctx context.Context, body []byte, idempotencyKey string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.key)
	req.Header.Set("Content-Type", "application/json")
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("email: resend: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 300 {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	var e struct {
		Name    string `json:"name"`
		Message string `json:"message"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&e)
	return &APIError{Status: resp.StatusCode, Name: e.Name, Message: e.Message}
}
