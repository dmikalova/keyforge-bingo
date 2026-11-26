// Package discord posts suggestions to a Discord channel webhook.
//
// It is a trimmed port of den's internal/notify. The webhook URL is a bearer
// credential, so it never appears in an error.
package discord

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Discord's documented embed limits. Going over one fails the whole request.
const (
	maxTitle       = 256
	maxDescription = 4096
	maxFieldName   = 256
	maxFieldValue  = 1024
)

// suggestionColor is the KeyForge orange of the site theme.
const suggestionColor = 0xF5A623

const (
	timeout  = 10 * time.Second
	attempts = 3
)

// Field is one labelled value in the embed.
type Field struct {
	Name  string
	Value string
}

// Message is one post.
type Message struct {
	Title  string
	Body   string
	Fields []Field
}

// Client posts to one webhook. A zero Client, or one with an empty URL, does
// nothing.
type Client struct {
	URL  string
	HTTP *http.Client
	// Backoff is the wait before retry n. Nil means n seconds.
	Backoff func(n int) time.Duration
}

// Enabled reports whether the client has a webhook to post to.
func (c *Client) Enabled() bool { return c != nil && c.URL != "" }

type payload struct {
	Embeds          []embed         `json:"embeds"`
	AllowedMentions allowedMentions `json:"allowed_mentions"`
}

// allowedMentions with an empty Parse stops Discord acting on an @everyone
// in a suggestion. Suggestions are untrusted text.
type allowedMentions struct {
	Parse []string `json:"parse"`
}

type embed struct {
	Title       string       `json:"title"`
	Description string       `json:"description,omitempty"`
	Color       int          `json:"color"`
	Timestamp   string       `json:"timestamp"`
	Fields      []embedField `json:"fields,omitempty"`
}

type embedField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline"`
}

// Send posts m. It retries on a timeout, a 429 or a 5xx.
func (c *Client) Send(ctx context.Context, m Message) error {
	if !c.Enabled() {
		return errors.New("no Discord webhook configured")
	}

	body, err := json.Marshal(build(m, time.Now()))
	if err != nil {
		return fmt.Errorf("encode the Discord payload: %w", err)
	}

	var last error

	for attempt := range attempts {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(c.backoff(attempt)):
			}
		}

		retryable, err := c.post(ctx, body)
		if err == nil {
			return nil
		}

		last = err
		if !retryable {
			return err
		}
	}

	return last
}

func (c *Client) backoff(n int) time.Duration {
	if c.Backoff != nil {
		return c.Backoff(n)
	}

	return time.Duration(n) * time.Second
}

func (c *Client) post(ctx context.Context, body []byte) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
	if err != nil {
		return false, scrub(err, c.URL)
	}

	req.Header.Set("Content-Type", "application/json")

	client := c.HTTP
	if client == nil {
		client = http.DefaultClient
	}

	resp, err := client.Do(req)
	if err != nil {
		return true, scrub(err, c.URL)
	}

	defer func() { _ = resp.Body.Close() }()

	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return false, nil
	case resp.StatusCode == http.StatusTooManyRequests, resp.StatusCode >= 500:
		return true, fmt.Errorf("the webhook host returned %s", resp.Status)
	default:
		return false, fmt.Errorf("the webhook host returned %s", resp.Status)
	}
}

func build(m Message, now time.Time) payload {
	e := embed{
		Title:       truncate(m.Title, maxTitle),
		Description: truncate(m.Body, maxDescription),
		Color:       suggestionColor,
		Timestamp:   now.UTC().Format(time.RFC3339),
	}

	for _, f := range m.Fields {
		// Discord rejects an empty field value.
		value := truncate(f.Value, maxFieldValue)
		if value == "" {
			value = "-"
		}

		e.Fields = append(
			e.Fields,
			embedField{Name: truncate(f.Name, maxFieldName), Value: value, Inline: true},
		)
	}

	return payload{Embeds: []embed{e}, AllowedMentions: allowedMentions{Parse: []string{}}}
}

// scrub removes the webhook URL from an error. net/http puts the full URL in
// every transport error, and the path carries the token.
func scrub(err error, secret string) error {
	return errors.New(strings.ReplaceAll(err.Error(), secret, "<webhook>"))
}

// truncate cuts s to at most n characters, counting the way Discord counts.
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}

	return string(r[:n-3]) + "..."
}
