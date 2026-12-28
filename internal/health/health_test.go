package health

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"testing"
	"time"

	"github.com/muskec06/peergate/internal/inventory"
	"github.com/muskec06/peergate/internal/readiness"
	"github.com/muskec06/peergate/internal/relay"
)

var now = time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

// world is what a checker sees, and what it says about it.
type world struct {
	snapshot *inventory.Snapshot
	problem  inventory.Problem
	report   *readiness.Report
	relay    *relay.State
	looked   []Source
	found    []Finding
}

type ready struct{ *world }
type relays struct{ *world }

func (w *world) Current() (*inventory.Snapshot, inventory.Problem) { return w.snapshot, w.problem }
func (r ready) Current() *readiness.Report                         { return r.report }
func (r relays) Current() *relay.State                             { return r.relay }
func (w *world) SaveFindings(_ context.Context, _ time.Time, _ time.Duration, looked []Source, found []Finding) error {
	w.looked, w.found = looked, found
	return nil
}

func TestLook(t *testing.T) {
	site := func(id string, state inventory.State) inventory.Site { return inventory.Site{ID: id, State: state} }
	network := &inventory.Snapshot{Time: now.Add(-time.Minute), Sites: []inventory.Site{
		site("a", inventory.StateUp), site("b", inventory.StateDegraded), site("c", inventory.StateDown), site("d", inventory.StateEmpty),
	}, Devices: []inventory.Device{{ID: "plc", Missing: true}, {ID: "gw", Missing: true, GatewayOf: []string{"c"}}, {ID: "phone"}}}
	old := *network
	old.Time = now.Add(-time.Hour)
	for name, tc := range map[string]struct {
		w      world
		free   float64
		looked []Source
		codes  []string // with severity and object
	}{
		"network":        {world{snapshot: network}, 0.5, []Source{fromNetBird, fromNetwork, fromDisk}, []string{"warning site_degraded b", "critical site_down c", "warning device_missing plc"}},
		"NetBird is off": {world{snapshot: network, problem: "unreachable"}, 0.5, []Source{fromNetBird, fromDisk}, []string{"critical netbird_unreadable "}},
		"just started":   {world{snapshot: &old}, 0.5, []Source{fromDisk}, nil},
		"failover": {world{report: &readiness.Report{Problems: []readiness.Problem{readiness.BackupOld, readiness.StandbyLate}}}, 0.5,
			[]Source{fromReading, fromFailover, fromDisk}, []string{"critical backup_old ", "warning standby_late "}},
		"deployment unreadable": {world{report: &readiness.Report{Problems: []readiness.Problem{readiness.Unreadable}}}, 0.5, []Source{fromReading, fromDisk}, []string{"warning unreadable "}},
		"relay":                 {world{relay: &relay.State{Error: "refused"}}, 0.5, []Source{fromRelay, fromDisk}, []string{"critical relay_down "}},
		"disk":                  {world{}, 0.05, []Source{fromDisk}, []string{"warning disk_low /data"}},
		"disk full":             {world{}, 0.01, []Source{fromDisk}, []string{"critical disk_low /data"}},
	} {
		w := tc.w
		c := &Checker{Keeper: &w, Network: &w, Readiness: ready{&w}, Relay: relays{&w}, Disks: []string{"/data"}, MaxAge: 5 * time.Minute, Log: slog.New(slog.DiscardHandler),
			now: func() time.Time { return now }, free: func(string) (float64, error) { return tc.free, nil }}
		if err := c.Look(t.Context()); err != nil {
			t.Fatal(err)
		}
		var codes []string
		for _, f := range w.found {
			codes = append(codes, string(f.Severity)+" "+f.Code+" "+f.Object)
		}
		if !reflect.DeepEqual(w.looked, tc.looked) || !reflect.DeepEqual(codes, tc.codes) {
			t.Errorf("%s: looked at %v, found %v", name, w.looked, codes)
		}
	}
}

func TestFreeShare(t *testing.T) {
	share, err := freeShare(t.TempDir())
	if errors.Is(err, errors.ErrUnsupported) {
		t.Skip(err)
	}
	if err != nil || share < 0 || share > 1 {
		t.Errorf("%v, %v", share, err)
	}
	if _, err := freeShare("/does/not/exist"); err == nil {
		t.Error("no error for a directory that is not there")
	}
}
