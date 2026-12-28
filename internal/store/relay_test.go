package store

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/muskec06/peergate/internal/relay"
)

func TestRelayTraffic(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "db"))
	day := func(month time.Month, day int) time.Time { return time.Date(2026, month, day, 12, 0, 0, 0, time.UTC) }
	for _, r := range []struct {
		time           time.Time
		sent, received int64
	}{
		{day(11, 29), 1000, 500}, // from before peergate looked
		{day(11, 30), 1010, 505},
		{day(12, 1), 1110, 555},
		{day(12, 1), 1110, 555},
		{day(12, 2), 7, 3}, // the relay was restarted
		{day(12, 3), 8, 4},
	} {
		must(t, s.SaveRelay(t.Context(), r.time, relay.Reading{Sent: r.sent, Received: r.received}))
	}
	got, err := s.RelayMonths(t.Context(), 12)
	must(t, err)
	if want := []relay.Month{{Month: "2026-12", Sent: 108, Received: 54}, {Month: "2026-11", Sent: 10, Received: 5}}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}
