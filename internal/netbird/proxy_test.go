package netbird

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProxy(t *testing.T) {
	rec := &recorder{}
	var sent []string
	c := testClient(t, rec, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Token test-token" {
			t.Errorf("token %q", r.Header.Get("Authorization"))
		}
		body, _ := io.ReadAll(r.Body)
		sent = append(sent, r.Method+" "+r.URL.EscapedPath()+" "+string(body))
		if r.URL.Path == "/api/groups/gone" {
			w.WriteHeader(http.StatusNotFound)
			io.WriteString(w, `{"message":"group not found","code":404}`)
			return
		}
		io.WriteString(w, `{"id":"g1","extra":[1]}`)
	})
	proxy := httptest.NewServer(c.Proxy("secret", "groups"))
	defer proxy.Close()

	cases := []struct {
		name, method, path, token, body string
		status                          int
		answer, sent                    string
		audited                         bool
	}{
		{"read", "GET", "/api/peers", "secret", "", 200, `{"id":"g1","extra":[1]}`, "GET /api/peers ", false},
		{"create", "POST", "/api/groups", "secret", `{"name":"x"}`, 200, `{"id":"g1","extra":[1]}`, `POST /api/groups {"name":"x"}`, true},
		{"update", "PUT", "/api/groups/a%2Fb", "secret", `{}`, 200, `{"id":"g1","extra":[1]}`, "PUT /api/groups/a%2Fb {}", true},
		{"delete", "DELETE", "/api/groups/g1", "secret", "", 200, "{}", "DELETE /api/groups/g1 ", true},
		{"error of NetBird", "DELETE", "/api/groups/gone", "secret", "", 404, `{"code":404,"message":"group not found"}`, "DELETE /api/groups/gone ", true},
		{"wrong secret", "GET", "/api/peers", "test-token", "", 401, "", "", false},
		{"no secret", "GET", "/api/peers", "", "", 401, "", "", false},
		{"other collection", "POST", "/api/setup-keys", "secret", `{}`, 403, "", "", false},
		{"way out", "POST", "/api/groups/..", "secret", `{}`, 502, "", "", false},
		{"not the API", "GET", "/metrics", "secret", "", 404, "", "", false},
		{"query", "GET", "/api/peers?name=x", "secret", "", 404, "", "", false},
		{"not JSON", "POST", "/api/groups", "secret", "{", 400, "", "", false},
		{"other method", "PATCH", "/api/groups", "secret", "{}", 405, "", "", false},
	}
	for _, tc := range cases {
		sent, rec.changes, rec.results = nil, nil, nil
		req, err := http.NewRequest(tc.method, proxy.URL+tc.path, strings.NewReader(tc.body))
		if err != nil {
			t.Fatal(err)
		}
		if tc.token != "" {
			req.Header.Set("Authorization", "Token "+tc.token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		answer, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != tc.status || tc.answer != "" && strings.TrimSpace(string(answer)) != tc.answer {
			t.Errorf("%s: %d %s", tc.name, resp.StatusCode, answer)
		}
		if got := strings.Join(sent, "|"); got != tc.sent {
			t.Errorf("%s: sent %q, want %q", tc.name, got, tc.sent)
		}
		if (len(rec.changes) == 1) != tc.audited || len(rec.changes) != len(rec.results) {
			t.Errorf("%s: audit %+v %+v", tc.name, rec.changes, rec.results)
		}
		if tc.name == "create" && rec.results[0].ID != "g1" {
			t.Errorf("the audit log misses the ID of the new object: %+v", rec.results)
		}
	}
	// Without a secret nobody gets in.
	w := httptest.NewRecorder()
	c.Proxy("").ServeHTTP(w, httptest.NewRequest("GET", "/api/peers", nil))
	if w.Code != http.StatusUnauthorized {
		t.Errorf("empty secret: %d", w.Code)
	}
}
