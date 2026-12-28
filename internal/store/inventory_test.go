package store

import (
	"reflect"
	"testing"
	"time"

	"github.com/muskec06/peergate/internal/inventory"
)

func TestSnapshot(t *testing.T) {
	s, ctx := newStore(t), t.Context()
	if got, err := s.LoadSnapshot(ctx); got != nil || err != nil {
		t.Fatalf("empty store: %v %v", got, err)
	}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	save := func(after time.Duration, a, b bool) *inventory.Snapshot {
		t.Helper()
		snapshot := &inventory.Snapshot{Time: start.Add(after), Sites: []inventory.Site{}, Devices: []inventory.Device{{ID: "a", Connected: a}, {ID: "b", Connected: b}}}
		must(t, s.SaveSnapshot(ctx, snapshot))
		return snapshot
	}
	history := func(id string) (out []bool) {
		t.Helper()
		list, err := s.Connections(ctx, id, 10)
		must(t, err)
		for _, c := range list {
			out = append(out, c.Connected)
		}
		return out
	}
	save(0, true, true)
	save(time.Minute, true, false)
	save(2*time.Minute, true, false)
	last := save(3*time.Minute, true, true)
	if got, err := s.LoadSnapshot(ctx); err != nil || !reflect.DeepEqual(got, last) {
		t.Errorf("loaded %+v, %v", got, err)
	}
	if a, b := history("a"), history("b"); !reflect.DeepEqual(a, []bool{true}) || !reflect.DeepEqual(b, []bool{true, false, true}) {
		t.Errorf("history a %v, b %v", a, b)
	}
	// Old changes go, but it stays known since when a device is connected.
	save(historyAge+time.Hour, true, true)
	if a, b := history("a"), history("b"); !reflect.DeepEqual(a, []bool{true}) || !reflect.DeepEqual(b, []bool{true}) {
		t.Errorf("after the cleanup: a %v, b %v", a, b)
	}
}

func TestMissing(t *testing.T) {
	const day = 24 * time.Hour
	type change struct {
		after     time.Duration
		connected bool
	}
	for name, tc := range map[string]struct {
		changes []change
		want    bool
	}{
		"always on until now":       {[]change{{0, true}, {3 * day, false}}, true},
		"still away much later":     {[]change{{0, true}, {3 * day, false}, {20 * day, false}}, true},
		"known for an hour":         {[]change{{0, true}, {time.Hour, false}}, false},
		"never connected":           {[]change{{0, false}, {3 * day, false}}, false},
		"a short loss before":       {[]change{{0, true}, {2 * day, false}, {2*day + time.Hour, true}, {4 * day, false}}, true},
		"on by day only":            {[]change{{0, true}, {day / 2, false}, {day, true}, {3 * day / 2, false}, {2 * day, true}, {5 * day / 2, false}}, false},
		"off long ago, on for days": {[]change{{0, false}, {30 * day, true}, {40 * day, false}}, true},
		"connected":                 {[]change{{0, true}, {3 * day, true}}, false},
	} {
		s, ctx := newStore(t), t.Context()
		var last *inventory.Snapshot
		for _, c := range tc.changes {
			last = &inventory.Snapshot{Time: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Add(c.after), Devices: []inventory.Device{{ID: "a", Connected: c.connected}}}
			must(t, s.SaveSnapshot(ctx, last))
		}
		if got := last.Devices[0].Missing; got != tc.want {
			t.Errorf("%s: %v", name, got)
		}
		if loaded, err := s.LoadSnapshot(ctx); err != nil || loaded.Devices[0].Missing != tc.want {
			t.Errorf("%s: loaded %+v, %v", name, loaded, err)
		}
	}
	s, ctx := newStore(t), t.Context()
	snapshot := &inventory.Snapshot{Time: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Devices: []inventory.Device{{ID: "a"}}}
	must(t, s.SaveSnapshot(ctx, snapshot))
	_, err := s.db.Exec("DELETE FROM connections")
	must(t, err)
	must(t, s.SaveSnapshot(ctx, snapshot)) // a lost history must not stop the sync
}
