package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlanCheck(t *testing.T) {
	code, out, errOut := run("plan", "check", "../../examples/plan")
	if code != 0 || out != "Example Energy: 2 sites, 3 LANs, 3 devices, 3 roles, 3 access rules\n" {
		t.Errorf("example: code=%d out=%q stderr=%q", code, out, errOut)
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "main.tf.json")
	if code, out, errOut := run("plan", "export", "../../examples/plan", file); code != 0 || out+errOut != "" {
		t.Errorf("export: code=%d out=%q stderr=%q", code, out, errOut)
	}
	if data, err := os.ReadFile(file); err != nil || !strings.Contains(string(data), "netbird_policy") {
		t.Errorf("exported file: %v", err)
	}
	if code, _, errOut := run("plan", "check", dir); code != 1 || errOut == "" {
		t.Errorf("empty directory: code=%d stderr=%q", code, errOut)
	}
	if err := os.WriteFile(filepath.Join(dir, "organization.yaml"), []byte("version: 3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out, _ := run("plan", "check", dir); code != 1 || !strings.Contains(out, "organization.yaml:1: error: version") {
		t.Errorf("bad plan: code=%d out=%q", code, out)
	}
	for _, args := range [][]string{{"plan"}, {"plan", "check"}, {"plan", "apply", dir}} {
		if code, _, errOut := run(args...); code != 2 || errOut == "" {
			t.Errorf("%v: code=%d", args, code)
		}
	}
}
