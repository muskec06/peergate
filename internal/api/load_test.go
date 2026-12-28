//go:build load

package api

import (
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/muskec06/peergate/internal/health"
	"github.com/muskec06/peergate/internal/inventory"
	"github.com/muskec06/peergate/internal/netbird"
	"github.com/muskec06/peergate/internal/store"
)

// TestLoad measures peergate against the NetBird server of scripts/load-test.sh,
// with 90 days of history in its database. It prints one line for each number.
func TestLoad(t *testing.T) {
	url, file := os.Getenv("LOAD_URL"), os.Getenv("LOAD_DB")
	if url == "" || file == "" {
		t.Fatal("run scripts/load-test.sh")
	}
	c, err := netbird.New(netbird.Config{BaseURL: url, Token: os.Getenv("LOAD_TOKEN")})
	if err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(t.Context(), file)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	measure := func(what string, limit time.Duration, f func()) {
		t.Helper()
		times := make([]time.Duration, 5)
		for i := range times {
			start := time.Now()
			f()
			times[i] = time.Since(start)
		}
		slices.Sort(times)
		fmt.Printf("peergate %-34s %6.1f ms\n", what, float64(times[2].Microseconds())/1000)
		if times[2] > limit {
			t.Errorf("%s took %v, more than %v", what, times[2], limit)
		}
	}

	var snapshot *inventory.Snapshot
	measure("read NetBird", 10*time.Second, func() {
		snapshot, err = inventory.Fetch(t.Context(), c)
		must(err)
	})
	rows := history(t, file, snapshot)
	measure("save what was read", time.Second, func() {
		snapshot.Time = time.Now().UTC()
		must(s.SaveSnapshot(t.Context(), snapshot))
	})

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	syncer, err := inventory.NewSyncer(t.Context(), c, s, log)
	must(err)
	checker := &health.Checker{Keeper: s, Network: syncer, MaxAge: time.Hour, Log: log}
	measure("look for problems", time.Second, func() { must(checker.Look(t.Context())) })

	must(s.AddUser(t.Context(), "viewer", password, store.Viewer))
	srv := New(s, syncer, nil, nil, Actions{}, log)
	cookie := login(t, srv, "viewer")
	for _, path := range []string{
		"status", "health", "devices", "devices?q=load-99&sort=last_seen", "devices?limit=1000", "devices/" + snapshot.Devices[0].ID,
		"sites", "sites?limit=1000", "sites/" + snapshot.Sites[0].ID,
	} {
		size := 0
		name, _, _ := cutID(path)
		measure("GET "+name, 200*time.Millisecond, func() {
			resp := srv.do(call{method: "GET", path: "/api/v1/" + path, cookie: cookie})
			body, err := io.ReadAll(resp.Body)
			must(err)
			if resp.StatusCode != 200 {
				t.Fatalf("%s: %d", path, resp.StatusCode)
			}
			size = len(body)
		})
		fmt.Printf("peergate %-34s %6.1f kB\n", "GET "+name, float64(size)/1000)
	}
	info, err := os.Stat(file)
	must(err)
	fmt.Printf("peergate %d devices, %d sites, %d changes in 90 days, database %d MB\n", len(snapshot.Devices), len(snapshot.Sites), rows, info.Size()>>20)
}

// cutID shortens the path of one object.
func cutID(path string) (string, string, bool) {
	dir, id := filepath.Split(path)
	if dir == "" {
		return path, "", false
	}
	return dir + "{id}", id, true
}

// history gives every device ten short losses a day for 90 days, as on a bad
// mobile connection. It returns the number of rows.
func history(t *testing.T, file string, snapshot *inventory.Snapshot) int {
	t.Helper()
	db, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const losses = 10
	// The last change agrees with the state now.
	for _, d := range snapshot.Devices {
		if _, err := db.ExecContext(t.Context(), `INSERT INTO connections (device, time, connected)
			WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?1)
			SELECT ?2, ?3 - i * 4320 - (i % 2) * 4000 + abs(random() % 100), (i + ?4) % 2 FROM n`,
			90*losses*2, d.ID, snapshot.Time.Unix()-3600, d.Connected); err != nil {
			t.Fatal(err)
		}
	}
	return len(snapshot.Devices) * 90 * losses * 2
}
