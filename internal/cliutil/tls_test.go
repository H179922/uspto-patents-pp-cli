// Copyright 2026 h179922. Licensed under Apache-2.0. See LICENSE.
// PATCH: tests for the local TLS 1.3 + hybrid ML-KEM policy (tls.go).

package cliutil

import (
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// newPolicyTLSServer starts an HTTPS test server restricted to the given
// key-exchange groups and maximum TLS version (0 = library default).
func newPolicyTLSServer(t *testing.T, curves []tls.CurveID, maxVersion uint16) *httptest.Server {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	srv.TLS = &tls.Config{CurvePreferences: curves, MaxVersion: maxVersion}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv
}

// secureClientTrusting returns NewSecureHTTPClient with only the test
// server's certificate added to its roots; the TLS policy is untouched.
func secureClientTrusting(srv *httptest.Server) *http.Client {
	c := NewSecureHTTPClient(5 * time.Second)
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	c.Transport.(*http.Transport).TLSClientConfig.RootCAs = pool
	return c
}

func TestSecureTransportPolicy(t *testing.T) {
	cfg := NewSecureTransport().TLSClientConfig
	if cfg.MinVersion != tls.VersionTLS13 {
		t.Fatalf("MinVersion = %x, want TLS 1.3", cfg.MinVersion)
	}
	want := []tls.CurveID{tls.X25519MLKEM768, tls.SecP384r1MLKEM1024, tls.CurveP384}
	if len(cfg.CurvePreferences) != len(want) {
		t.Fatalf("CurvePreferences = %v, want %v", cfg.CurvePreferences, want)
	}
	for i := range want {
		if cfg.CurvePreferences[i] != want[i] {
			t.Fatalf("CurvePreferences = %v, want %v", cfg.CurvePreferences, want)
		}
	}
	// Mutating one transport's config must not leak into the shared policy.
	cfg.CurvePreferences[0] = tls.X25519
	if secureCurvePreferences[0] != tls.X25519MLKEM768 {
		t.Fatal("NewSecureTransport shares the secureCurvePreferences backing array")
	}
}

func TestSecureClientNegotiatesHybridMLKEM(t *testing.T) {
	srv := newPolicyTLSServer(t, []tls.CurveID{tls.X25519MLKEM768, tls.X25519}, 0)
	resp, err := secureClientTrusting(srv).Get(srv.URL)
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	resp.Body.Close()
	if resp.TLS.Version != tls.VersionTLS13 {
		t.Errorf("version = %s, want TLS 1.3", tls.VersionName(resp.TLS.Version))
	}
	if resp.TLS.CurveID != tls.X25519MLKEM768 {
		t.Errorf("curve = %s, want X25519MLKEM768", resp.TLS.CurveID)
	}
}

func TestSecureClientNegotiatesSecP384r1MLKEM1024(t *testing.T) {
	srv := newPolicyTLSServer(t, []tls.CurveID{tls.SecP384r1MLKEM1024}, 0)
	resp, err := secureClientTrusting(srv).Get(srv.URL)
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	resp.Body.Close()
	if resp.TLS.CurveID != tls.SecP384r1MLKEM1024 {
		t.Errorf("curve = %s, want SecP384r1MLKEM1024", resp.TLS.CurveID)
	}
}

// api.uspto.gov offers no ML-KEM group (probed 2026-12-05); it must keep
// working through the CurveP384 fallback.
func TestSecureClientFallsBackToP384(t *testing.T) {
	srv := newPolicyTLSServer(t, []tls.CurveID{tls.CurveP384, tls.X25519, tls.CurveP256}, 0)
	resp, err := secureClientTrusting(srv).Get(srv.URL)
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	resp.Body.Close()
	if resp.TLS.CurveID != tls.CurveP384 {
		t.Errorf("curve = %s, want CurveP384", resp.TLS.CurveID)
	}
}

func TestSecureClientRejectsWeakServers(t *testing.T) {
	cases := []struct {
		name       string
		curves     []tls.CurveID
		maxVersion uint16
	}{
		{"tls12-only", nil, tls.VersionTLS12},
		{"classical-x25519-only", []tls.CurveID{tls.X25519}, 0},
		{"p256-only", []tls.CurveID{tls.CurveP256}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := newPolicyTLSServer(t, tc.curves, tc.maxVersion)
			resp, err := secureClientTrusting(srv).Get(srv.URL)
			if err == nil {
				resp.Body.Close()
				t.Fatalf("handshake succeeded (version=%s curve=%s), want failure",
					tls.VersionName(resp.TLS.Version), resp.TLS.CurveID)
			}
		})
	}
}

func TestSecureClientAllowsLoopbackHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	resp, err := NewSecureHTTPClient(5 * time.Second).Get(srv.URL)
	if err != nil {
		t.Fatalf("loopback http GET: %v", err)
	}
	resp.Body.Close()
}

func TestSecureClientRefusesRedirectToPlaintextRemote(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.com/steal", http.StatusFound)
	}))
	srv.StartTLS()
	defer srv.Close()
	_, err := secureClientTrusting(srv).Get(srv.URL)
	if err == nil || !strings.Contains(err.Error(), "refusing plaintext") {
		t.Fatalf("err = %v, want plaintext refusal", err)
	}
}

func TestCheckSecureURL(t *testing.T) {
	ok := []string{
		"https://api.uspto.gov",
		"https://api.uspto.gov/api/v1/patent",
		"HTTPS://example.com",
		"http://localhost:8080/mock",
		"http://LOCALHOST",
		"http://127.0.0.1:9999",
		"http://127.4.5.6/x",
		"http://[::1]:8080/",
	}
	for _, raw := range ok {
		if err := CheckSecureURL(raw); err != nil {
			t.Errorf("CheckSecureURL(%q) = %v, want nil", raw, err)
		}
	}
	bad := []string{
		"http://api.uspto.gov",
		"http://example.com/hook",
		"http://10.0.0.5",
		"http://128.0.0.1",
		"http://localhost.evil.com",
		"http://127.0.0.1.nip.io",
		"http://[::2]/",
		"ftp://example.com",
		"api.uspto.gov",
		"https://",
		"",
	}
	for _, raw := range bad {
		if err := CheckSecureURL(raw); err == nil {
			t.Errorf("CheckSecureURL(%q) = nil, want error", raw)
		}
	}
}
