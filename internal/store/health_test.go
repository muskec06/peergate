package store

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/muskec06/peergate/internal/health"
)

func TestFindingsBecomeProblems(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db")
	s, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { s.Close() }()
	begin := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	down := health.Finding{Source: "network", Code: "site_down", Object: "konya", Name: "Konya", Severity: health.Critical}
	disk := health.Finding{Source: "disk", Code: "disk_low", Object: "/", Severity: health.Warning}
	// look saves what is seen a number of minutes after the begin and returns
	// the codes of the open and of the closed problems.
	look := func(minute int, looked string, found ...health.Finding) string {
		t.Helper()
		var sources []health.Source
		for _, s := range strings.Fields(looked) {
			sources = append(sources, health.Source(s))
		}
		if err := s.SaveFindings(t.Context(), begin.Add(time.Duration(minute)*time.Minute), 2*time.Minute, sources, found); err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, open := range []bool{true, false} {
			problems, err := s.Problems(t.Context(), open, 10)
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range problems {
				if open {
					out = append(out, p.Code+" since "+p.Since.Format("15:04"))
				} else {
					out = append(out, p.Code+" "+p.Since.Format("15:04")+"-"+p.Closed.Format("15:04"))
				}
			}
		}
		return strings.Join(out, ", ")
	}
	expect := func(got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	expect(look(0, "network disk", down), "")
	expect(look(1, "network disk"), "") // too short
	expect(look(10, "network disk", down), "")
	expect(look(12, "network disk", down, disk), "site_down since 12:10")
	expect(look(13, "network disk", disk), "site_down since 12:10")
	expect(look(14, "network disk", down, disk), "site_down since 12:10, disk_low since 12:12") // back for a moment only
	expect(look(20, "disk"), "site_down since 12:10, disk_low since 12:12")                     // the network was not looked at
	s.Close()
	if s, err = Open(t.Context(), path); err != nil { // a restart changes nothing
		t.Fatal(err)
	}
	expect(look(30, "network disk"), "site_down since 12:10, disk_low 12:12-12:20")
	expect(look(32, "network disk"), "site_down 12:10-12:30, disk_low 12:12-12:20")
	expect(look(40, "network", down), "site_down 12:10-12:30, disk_low 12:12-12:20")
	expect(look(42, "network", down), "site_down since 12:40, site_down 12:10-12:30, disk_low 12:12-12:20")
	expect(look(60*24*91, "disk"), "site_down since 12:40") // old ones are forgotten
}
