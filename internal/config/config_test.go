// Copyright 2026 h179922. Licensed under Apache-2.0. See LICENSE.
// PATCH: tests for the plaintext base-URL guard in Load.

package config

import (
	"os"
	"path/filepath"
	"testing"
)

func isolate(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	t.Setenv("USPTO_PATENTS_CONFIG", path)
	t.Setenv("USPTO_PATENTS_BASE_URL", "")
	return path
}

func TestLoadDefaultBaseURLIsHTTPS(t *testing.T) {
	isolate(t)
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.BaseURL != "https://api.uspto.gov" {
		t.Fatalf("BaseURL = %q", cfg.BaseURL)
	}
}

func TestLoadRejectsRemotePlaintextEnvBaseURL(t *testing.T) {
	isolate(t)
	t.Setenv("USPTO_PATENTS_BASE_URL", "http://api.uspto.gov")
	if _, err := Load(""); err == nil {
		t.Fatal("Load accepted http://api.uspto.gov")
	}
}

func TestLoadRejectsRemotePlaintextConfigBaseURL(t *testing.T) {
	path := isolate(t)
	if err := os.WriteFile(path, []byte("base_url = \"http://example.com\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(""); err == nil {
		t.Fatal("Load accepted base_url = http://example.com")
	}
}

func TestLoadAllowsLoopbackMockBaseURL(t *testing.T) {
	isolate(t)
	t.Setenv("USPTO_PATENTS_BASE_URL", "http://127.0.0.1:18080")
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.BaseURL != "http://127.0.0.1:18080" {
		t.Fatalf("BaseURL = %q", cfg.BaseURL)
	}
}
