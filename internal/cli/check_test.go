package cli

import (
	"strings"
	"testing"
)

func TestCheckHost(t *testing.T) {
	// The outcome depends on the machine, the report must always be there.
	code, out, _ := run("check", "host")
	if code > 1 || !strings.Contains(out, "platform") || !strings.Contains(out, "port 3478/udp") {
		t.Errorf("code=%d out=%q", code, out)
	}
	if (code == 1) != strings.Contains(out, "fail ") {
		t.Errorf("code=%d does not match the report:\n%s", code, out)
	}
	if code, out, _ := run("check", "--help"); code != 0 || !strings.Contains(out, "check host") {
		t.Errorf("--help: code=%d out=%q", code, out)
	}
	for _, args := range [][]string{{"check"}, {"check", "dns"}, {"check", "host", "--nope"}, {"check", "host", "extra"}} {
		if code, _, errOut := run(args...); code != 2 || errOut == "" {
			t.Errorf("%v: code=%d stderr=%q", args, code, errOut)
		}
	}
}
