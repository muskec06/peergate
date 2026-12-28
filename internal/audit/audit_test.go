package audit

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/muskec06/peergate/internal/netbird"
)

func TestLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	results := []netbird.Result{
		{ID: "g1"},
		{Err: &netbird.APIError{Status: 400, Message: "no"}},
		{Err: errors.New("connection lost")},
	}
	for _, r := range results { // opened again for each, as by separate runs
		f, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		l := &Log{Sink: f, Actor: "ayse", Server: "https://nb.example"}
		done, err := l.Begin(t.Context(), netbird.Change{Action: "group.create", Method: "POST", Path: "/api/groups", Request: json.RawMessage(`{"name":"x"}`)})
		if err != nil {
			t.Fatal(err)
		}
		done(r)
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := l.Begin(t.Context(), netbird.Change{}); err == nil {
			t.Error("Begin on a closed file: no error")
		}
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v, err %v", info.Mode(), err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var entries []Entry
	for line := range bytes.Lines(data) {
		var e Entry
		if err := json.Unmarshal(line, &e); err != nil {
			t.Fatal(err)
		}
		if e.Actor != "ayse" || e.Server != "https://nb.example" || e.Time.Location() != time.UTC || time.Since(e.Time) > time.Minute {
			t.Errorf("entry %+v", e)
		}
		entries = append(entries, e)
	}
	if len(entries) != 6 {
		t.Fatalf("%d entries", len(entries))
	}
	for i, want := range []Entry{{Event: "done", Object: "g1"}, {Event: "failed"}, {Event: "failed", Unclear: true}} {
		begin, end := entries[2*i], entries[2*i+1]
		if begin.Event != "begin" || string(begin.Request) != `{"name":"x"}` || begin.ID == "" || begin.ID != end.ID {
			t.Errorf("begin %+v, end %+v", begin, end)
		}
		if end.Event != want.Event || end.Object != want.Object || end.Unclear != want.Unclear || (end.Error == "") != (want.Event == "done") {
			t.Errorf("end %+v, want %+v", end, want)
		}
	}
}
