package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInit(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "primary")
	code, out, errOut := run("init", "--role", "primary", "--domain", "netbird.example.com", "--acme-email", "admin@example.com", "--out", dir)
	if code != 0 || errOut != "" || !strings.Contains(out, "Set CF_DNS_API_TOKEN") {
		t.Fatalf("code=%d out=%q stderr=%q", code, out, errOut)
	}
	secrets, err := os.ReadFile(filepath.Join(dir, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(secrets)) {
		if _, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok && value != "" && strings.Contains(out, value) {
			t.Error("a secret was printed")
		}
	}
}

func TestInitUsage(t *testing.T) {
	if code, out, _ := run("init", "--help"); code != 0 || !strings.Contains(out, "--role") {
		t.Errorf("--help: code=%d out=%q", code, out)
	}
	for _, args := range [][]string{
		{"init"},
		{"init", "--role", "primary"},
		{"init", "--nope"},
		{"init", "--role", "primary", "--domain", "netbird.example.com", "--out", "x", "extra"},
	} {
		if code, _, errOut := run(args...); code != 2 || errOut == "" {
			t.Errorf("%v: code=%d stderr=%q", args, code, errOut)
		}
	}
}
