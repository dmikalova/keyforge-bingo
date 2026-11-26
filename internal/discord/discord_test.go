package discord

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func noWait(int) time.Duration { return 0 }

func TestSend(t *testing.T) {
	var got payload

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &got); err != nil {
			t.Errorf("bad payload: %v", err)
		}

		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	c := &Client{URL: srv.URL, Backoff: noWait}

	err := c.Send(context.Background(), Message{
		Title:  "Suggestion",
		Body:   "@everyone play a deck",
		Fields: []Field{{Name: "Board", Value: ""}},
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Embeds) != 1 || got.Embeds[0].Description != "@everyone play a deck" {
		t.Fatalf("payload = %+v", got)
	}

	if got.Embeds[0].Fields[0].Value != "-" {
		t.Errorf("an empty field became %q, want -", got.Embeds[0].Fields[0].Value)
	}

	if got.AllowedMentions.Parse == nil || len(got.AllowedMentions.Parse) != 0 {
		t.Errorf("allowed mentions = %+v, want an empty list", got.AllowedMentions)
	}
}

func TestSendRetries(t *testing.T) {
	var calls atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusTooManyRequests)

			return
		}

		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	c := &Client{URL: srv.URL, Backoff: noWait}
	if err := c.Send(context.Background(), Message{Title: "x"}); err != nil {
		t.Fatal(err)
	}

	if calls.Load() != 3 {
		t.Errorf("%d calls, want 3", calls.Load())
	}
}

func TestSendGivesUp(t *testing.T) {
	var calls atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()

	c := &Client{URL: srv.URL, Backoff: noWait}
	if err := c.Send(context.Background(), Message{Title: "x"}); err == nil {
		t.Fatal("Send accepted a 400")
	}

	if calls.Load() != 1 {
		t.Errorf("%d calls, want 1: a 400 is not retried", calls.Load())
	}
}

func TestSendHidesTheWebhook(t *testing.T) {
	c := &Client{URL: "https://127.0.0.1:1/api/webhooks/1/secret-token", Backoff: noWait}

	err := c.Send(context.Background(), Message{Title: "x"})
	if err == nil {
		t.Fatal("Send reached a closed port")
	}

	if strings.Contains(err.Error(), "secret-token") {
		t.Errorf("error shows the webhook: %v", err)
	}
}

func TestDisabled(t *testing.T) {
	var c *Client
	if c.Enabled() {
		t.Error("a nil client is enabled")
	}

	if err := (&Client{}).Send(context.Background(), Message{}); err == nil {
		t.Error("an empty client sent")
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate("ÆÆÆÆÆ", 4); got != "Æ..." {
		t.Errorf("truncate = %q", got)
	}

	if got := truncate("abc", 4); got != "abc" {
		t.Errorf("truncate = %q", got)
	}
}
