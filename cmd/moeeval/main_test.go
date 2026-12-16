package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAPIKeyFromSecretsFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "moeeval.secrets")
	if err := os.WriteFile(path, []byte("MOONSHOT_API_KEY=k3-test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := apiKey([]string{path}); got != "k3-test" {
		t.Fatalf("apiKey(secrets file) = %q, want %q", got, "k3-test")
	}

	missing := []string{filepath.Join(dir, "absent.secrets"), filepath.Join(dir, "nope", "moeeval.secrets")}
	if got := apiKey(missing); got != "" {
		t.Fatalf("apiKey(nonexistent paths) = %q, want \"\"", got)
	}
}
