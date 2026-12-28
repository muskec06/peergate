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
