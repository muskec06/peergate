package store

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/muskec06/peergate/internal/alert"
	"github.com/muskec06/peergate/internal/health"
)

func TestAlerts(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "db"))
	begin := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	down := health.Finding{Source: "network", Code: "site_down", Object: "konya", Severity: health.Critical}
	late := health.Finding{Source: "network", Code: "standby_late", Severity: health.Warning}
	see := func(hour int, found ...health.Finding) {
		t.Helper()
		must(t, s.SaveFindings(t.Context(), begin.Add(time.Duration(hour)*time.Hour), 0, []health.Source{"network"}, found))
	}
	// tell sends what is pending and returns how much of each kind it was.
	tell := func(channel string, hour int) [3]int {
		t.Helper()
		m := alert.Message{Time: begin.Add(time.Duration(hour) * time.Hour)}
		var err error
		m.Opened, m.Closed, m.Reminded, err = s.PendingAlerts(t.Context(), channel, m.Time.Add(-24*time.Hour))
		must(t, err)
		must(t, s.AlertsSent(t.Context(), channel, m))
		return [3]int{len(m.Opened), len(m.Closed), len(m.Reminded)}
	}
	expect := func(got, want [3]int) {
		t.Helper()
		if got != want {
			t.Errorf("opened, closed, reminded: got %v, want %v", got, want)
		}
	}
	see(0, down, late)
	expect(tell("email", 0), [3]int{2, 0, 0})
	expect(tell("email", 1), [3]int{})
	expect(tell("webhook", 1), [3]int{2, 0, 0}) // it knows nothing of the other
	expect(tell("email", 25), [3]int{0, 0, 1})  // only the critical one
	expect(tell("email", 26), [3]int{})
	see(30, late)
	expect(tell("email", 30), [3]int{0, 1, 0})
	expect(tell("email", 31), [3]int{})
	see(32, down, late)
	see(33, late) // over before anybody was told
	expect(tell("email", 33), [3]int{})
	low := health.Finding{Source: "network", Code: "disk_low", Severity: health.Warning}
	see(40, late, low)
	expect(tell("email", 40), [3]int{1, 0, 0})
	low.Severity = health.Critical
	see(41, late, low)
	expect(tell("email", 41), [3]int{0, 0, 1}) // it has become worse
	expect(tell("email", 42), [3]int{})
	see(43, late)
	expect(tell("email", 43), [3]int{0, 1, 0})
	see(24*200, late) // old problems and what was told about them are forgotten
	var left int
	must(t, s.db.QueryRowContext(t.Context(), "SELECT count(*) FROM alerts").Scan(&left))
	if left != 2 {
		t.Errorf("%d rows are left, want one for each channel", left)
	}
}
