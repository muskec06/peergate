package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestBackupKeygen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "key")
	code, out, errOut := run("backup", "keygen", "--out", path)
	if code != 0 || !strings.Contains(out, "age1") || strings.Contains(out, "AGE-SECRET-KEY") {
		t.Errorf("code=%d out=%q stderr=%q", code, out, errOut)
	}
	if code, _, _ := run("backup", "keygen", "--out", path); code != 1 {
		t.Errorf("existing key: code=%d", code)
	}
}

func TestBackupUsage(t *testing.T) {
	if code, out, _ := run("backup", "--help"); code != 0 || !strings.Contains(out, "--recipient") {
		t.Errorf("--help: code=%d out=%q", code, out)
	}
	for _, args := range [][]string{{"backup"}, {"backup", "--nope"}, {"backup", "keygen"}, {"backup", "keygen", "x"}} {
		if code, _, errOut := run(args...); code != 2 || errOut == "" {
			t.Errorf("%v: code=%d stderr=%q", args, code, errOut)
		}
	}
	code, _, errOut := run("backup", "--dir", t.TempDir(), "--out", t.TempDir(), "--recipient", "nope")
	if code != 1 || !strings.Contains(errOut, "keygen") {
		t.Errorf("bad recipient: code=%d stderr=%q", code, errOut)
	}
}

func TestRestoreUsage(t *testing.T) {
	if code, out, _ := run("restore", "--help"); code != 0 || !strings.Contains(out, "--verify") {
		t.Errorf("--help: code=%d out=%q", code, out)
	}
	for _, args := range [][]string{
		{"restore"},
		{"restore", "--file", "f", "--key", "k"},
		{"restore", "--file", "f", "--key", "k", "--out", "o", "--verify"},
		{"restore", "--file", "f", "--key", "k", "--verify", "--replace", "d"},
	} {
		if code, _, errOut := run(args...); code != 2 || errOut == "" {
			t.Errorf("%v: code=%d stderr=%q", args, code, errOut)
		}
	}
}
