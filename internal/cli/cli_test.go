package cli

import (
	"bytes"
	"maps"
	"slices"
	"strings"
	"testing"
)

func run(args ...string) (code int, out, errOut string) {
	var o, e bytes.Buffer
	code = Run(args, &o, &e)
	return code, o.String(), e.String()
}

func TestVersion(t *testing.T) {
	code, out, _ := run("version")
	if code != 0 || !strings.HasPrefix(out, "peergate ") {
		t.Fatalf("code=%d out=%q", code, out)
	}
}

func TestHelpListsCommands(t *testing.T) {
	for _, args := range [][]string{nil, {"help"}, {"--help"}} {
		code, out, _ := run(args...)
		if code != 0 {
			t.Fatalf("args=%v code=%d", args, code)
		}
		names := slices.Concat(slices.Collect(maps.Keys(planned)), slices.Collect(maps.Keys(commands)))
		for _, name := range names {
			if !strings.Contains(out, name) {
				t.Errorf("args=%v: help does not list %q", args, name)
			}
		}
	}
}

func TestPlannedCommandsFailClearly(t *testing.T) {
	for name := range planned {
		code, _, errOut := run(name)
		if code == 0 || !strings.Contains(errOut, "not implemented yet") {
			t.Errorf("%s: code=%d stderr=%q", name, code, errOut)
		}
	}
}

func TestUnknownCommand(t *testing.T) {
	code, _, errOut := run("nope")
	if code == 0 || !strings.Contains(errOut, "unknown command") {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
}
