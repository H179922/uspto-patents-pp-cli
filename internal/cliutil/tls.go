// Copyright 2026 h179922. Licensed under Apache-2.0. See LICENSE.
// PATCH: local customization (not generated). Central TLS 1.3 + hybrid
// ML-KEM transport policy and plaintext-URL guard for every outbound HTTP
// client in this CLI. See .printing-press-patches.json id "pqc-tls13-hybrid-kex".

package cliutil

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// secureCurvePreferences is the key-exchange policy for all outbound TLS.
// Hybrid post-quantum groups come first; CurveP384 is the classical
// fallback for servers without ML-KEM. As of 2026-12-05, api.uspto.gov
// offers no ML-KEM group and negotiates CurveP384 under this policy.
// Classical X25519 and P-256 are deliberately absent.
var secureCurvePreferences = []tls.CurveID{
	tls.X25519MLKEM768,
	tls.SecP384r1MLKEM1024,
	tls.CurveP384,
}

// NewSecureTransport clones http.DefaultTransport (keeping its proxy,
// dial, keep-alive and HTTP/2 settings) and sets a TLS 1.3-only client
// config with secureCurvePreferences.
func NewSecureTransport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.TLSClientConfig = &tls.Config{
		MinVersion:       tls.VersionTLS13,
		CurvePreferences: append([]tls.CurveID(nil), secureCurvePreferences...),
	}
	return t
}

// NewSecureHTTPClient returns an *http.Client using NewSecureTransport and
// the given timeout. Redirects are re-checked with CheckSecureURL so an
// https endpoint cannot bounce the request to a plaintext remote host.
func NewSecureHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:       timeout,
		Transport:     NewSecureTransport(),
		CheckRedirect: secureCheckRedirect,
	}
}

func secureCheckRedirect(req *http.Request, via []*http.Request) error {
	// Same limit as net/http's default redirect policy.
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	return CheckSecureURL(req.URL.String())
}

// CheckSecureURL returns nil when raw is an https:// URL with a host, or an
// http:// URL whose host is loopback (localhost, 127.0.0.0/8, ::1). Every
// other URL is rejected, so credentials and payloads never cross the
// network in plaintext.
func CheckSecureURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid URL %q: %w", raw, err)
	}
	if u.Host == "" {
		return fmt.Errorf("URL %q has no host", raw)
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return nil
	case "http":
		if isLoopbackHost(u.Hostname()) {
			return nil
		}
		return fmt.Errorf("refusing plaintext http:// URL %q: use https:// (http:// is allowed only for localhost, 127.0.0.0/8 and ::1)", raw)
	default:
		return fmt.Errorf("unsupported URL scheme in %q: use https://", raw)
	}
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
