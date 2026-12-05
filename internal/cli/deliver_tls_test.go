// Copyright 2026 h179922. Licensed under Apache-2.0. See LICENSE.
// PATCH: tests for the plaintext-URL guard on --deliver webhooks and feedback.

package cli

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseDeliverSinkWebhookURLPolicy(t *testing.T) {
	for _, spec := range []string{
		"webhook:https://hooks.example.com/x",
		"webhook:http://localhost:9000/hook",
		"webhook:http://127.0.0.1:9000/hook",
	} {
		if _, err := ParseDeliverSink(spec); err != nil {
			t.Errorf("ParseDeliverSink(%q) = %v, want nil", spec, err)
		}
	}
	for _, spec := range []string{
		"webhook:http://hooks.example.com/x",
		"webhook:ftp://hooks.example.com/x",
		"webhook:hooks.example.com",
	} {
		if _, err := ParseDeliverSink(spec); err == nil {
			t.Errorf("ParseDeliverSink(%q) = nil, want error", spec)
		}
	}
}

func TestDeliverWebhookRefusesRemotePlaintext(t *testing.T) {
	if err := deliverWebhook("http://hooks.example.com/x", []byte("{}"), false); err == nil {
		t.Fatal("deliverWebhook posted to remote http://")
	}
}

func TestDeliverWebhookAndFeedbackLoopback(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	if err := deliverWebhook(srv.URL, []byte("{}"), false); err != nil {
		t.Fatalf("deliverWebhook loopback: %v", err)
	}
	if err := postFeedback(srv.URL, FeedbackEntry{}); err != nil {
		t.Fatalf("postFeedback loopback: %v", err)
	}
	if err := postFeedback("http://feedback.example.com/x", FeedbackEntry{}); err == nil {
		t.Fatal("postFeedback posted to remote http://")
	}
	if hits != 2 {
		t.Fatalf("server hits = %d, want 2", hits)
	}
}
