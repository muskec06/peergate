package plan

import (
	"bytes"
	"flag"
	"os"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden file")

func TestExportExample(t *testing.T) {
	const golden = "testdata/example.tf.json"
	export := func() []byte {
		p, problems, err := Load("../../examples/plan")
		if err != nil || len(problems) > 0 {
			t.Fatal(problems, err)
		}
		if problems := p.CheckAddresses(); len(problems) > 0 {
			t.Fatal(problems)
		}
		out, err := p.Export()
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	got := export()
	for range 5 {
		if !bytes.Equal(got, export()) {
			t.Fatal("the same plan gives different output")
		}
	}
	if *update {
		if err := os.WriteFile(golden, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("output differs from %s; check the difference, then run go test -update", golden)
	}
}

func TestExportText(t *testing.T) {
	p, problems := load(t, map[string]string{
		orgFile:        strings.Replace(goodOrg, "    from:", "    description: \"${x} %{y} <b>\"\n    from:", 1),
		"sites/a.yaml": goodSite,
	})
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	out, err := p.Export()
	if err != nil || !strings.Contains(string(out), `"description": "$${x} %%{y} <b>"`) {
		t.Errorf("text of the user is not protected: %s, %v", out, err)
	}
}
