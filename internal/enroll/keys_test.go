package enroll

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/muskec06/peergate/internal/audit"
	"github.com/muskec06/peergate/internal/netbird"
)

// fake is a NetBird with three groups and the setup keys that a test makes.
type fake struct {
	keys map[string]netbird.SetupKey
	sent []netbird.CreateSetupKeyRequest
	log  []audit.Entry
}

func (f *fake) WriteAudit(_ context.Context, e audit.Entry) error {
	f.log = append(f.log, e)
	return nil
}

func newFake(t *testing.T) (*fake, *netbird.Client) {
	t.Helper()
	f := &fake{keys: map[string]netbird.SetupKey{"hand": {ID: "hand", Name: "by hand", AutoGroups: []string{}}}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/api/")
		id := strings.TrimPrefix(path, "setup-keys/")
		var out any
		switch {
		case path == "groups":
			out = []netbird.Group{{ID: "g1", Name: "pg/gateway/konya"}, {ID: "g2", Name: "pg/role/engineers"}, {ID: "g3", Name: "pg/role/twice"}, {ID: "g4", Name: "pg/role/twice"}, {ID: "g5", Name: "konya"}}
		case path == "setup-keys" && r.Method == http.MethodPost:
			var in netbird.CreateSetupKeyRequest
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
				t.Error(err)
			}
			f.sent = append(f.sent, in)
			k := netbird.SetupKey{ID: "new", Name: in.Name, State: "valid", UsageLimit: in.UsageLimit, AutoGroups: in.AutoGroups}
			f.keys["new"] = k
			k.Key = "SECRET"
			out = k
		case path == "setup-keys":
			list := []netbird.SetupKey{}
			for _, k := range f.keys {
				list = append(list, k)
			}
			out = list
		case r.Method == http.MethodPut:
			var in netbird.SetupKeyRequest
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
				t.Error(err)
			}
			k := f.keys[id]
			k.Revoked, k.AutoGroups = in.Revoked, in.AutoGroups
			f.keys[id] = k
			out = k
		default:
			out = f.keys[id]
		}
		if err := json.NewEncoder(w).Encode(out); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(srv.Close)
	c, err := netbird.New(netbird.Config{BaseURL: srv.URL, Token: "t", Auditor: &audit.Log{Sink: f, Actor: "ayse"}})
	if err != nil {
		t.Fatal(err)
	}
	return f, c
}

func TestKeys(t *testing.T) {
	f, c := newFake(t)
	secret, k, err := NewKey(t.Context(), c, Gateway, "konya", "ayse", 2, 1)
	if err != nil || secret != "SECRET" || !k.Own || !reflect.DeepEqual(k.Groups, []string{"pg/gateway/konya"}) {
		t.Fatalf("%q %+v %v", secret, k, err)
	}
	want := netbird.CreateSetupKeyRequest{Name: "peergate gateway konya by ayse", Type: "one-off", ExpiresIn: 172800, AutoGroups: []string{"g1"}, UsageLimit: 1}
	if !reflect.DeepEqual(f.sent[0], want) {
		t.Errorf("sent %+v", f.sent[0])
	}
	if data, err := json.Marshal(f.log); err != nil || len(f.log) != 2 || f.log[1].Object != "new" || !strings.Contains(string(data), "g1") || strings.Contains(string(data), "SECRET") {
		t.Errorf("audit log %s, %v", data, err)
	}
	list, err := Keys(t.Context(), c)
	if err != nil || len(list) != 2 || list[0].Own || !list[1].Own || list[1].Groups[0] != "pg/gateway/konya" {
		t.Errorf("list %+v, %v", list, err)
	}
	if _, err := Revoke(t.Context(), c, "new"); err != nil || !f.keys["new"].Revoked || f.keys["new"].AutoGroups[0] != "g1" {
		t.Errorf("revoked %+v, %v", f.keys["new"], err)
	}
	if _, err := Revoke(t.Context(), c, "hand"); err == nil || f.keys["hand"].Revoked {
		t.Error("a key made by hand was revoked")
	}
	if _, _, err := NewKey(t.Context(), c, Role, "engineers", "ayse", 1, 5); err != nil || f.sent[1].Type != "reusable" || f.sent[1].UsageLimit != 5 {
		t.Errorf("for 5 devices: %+v, %v", f.sent[1], err)
	}
}

func TestNewKeyRefuses(t *testing.T) {
	f, c := newFake(t)
	for name, tc := range map[string]struct {
		kind       Kind
		id         string
		days, uses int
	}{
		"unknown site":      {Gateway, "ankara", 1, 1},
		"role, not a site":  {Gateway, "engineers", 1, 1},
		"group without pg/": {"", "konya", 1, 1},
		"two groups":        {Role, "twice", 1, 1},
		"no end":            {Role, "engineers", 0, 1},
		"too long":          {Role, "engineers", 31, 1},
		"unlimited":         {Role, "engineers", 1, 0},
	} {
		if _, _, err := NewKey(t.Context(), c, tc.kind, tc.id, "ayse", tc.days, tc.uses); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if len(f.sent) != 0 {
		t.Errorf("sent %+v", f.sent)
	}
}
