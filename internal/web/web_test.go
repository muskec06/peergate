package web

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestHandler(t *testing.T) {
	built := handler(fstest.MapFS{
		"index.html": {Data: []byte("<title>peergate</title>")}, "favicon.svg": {Data: []byte("<svg/>")}, "assets/a-1.js": {Data: []byte("x")},
	})
	for path, want := range map[string]struct {
		status int
		body   string
		cached bool
	}{
		"/":              {200, "<title>", false},
		"/index.html":    {200, "<title>", false},
		"/sites/konya":   {200, "<title>", false},
		"/assets":        {200, "<title>", false},
		"/favicon.svg":   {200, "<svg/>", false},
		"/assets/a-1.js": {200, "x", true},
		"/assets/old.js": {404, "", false},
		"/../secret":     {200, "<title>", false},
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/", nil)
		r.URL.Path = path
		built.ServeHTTP(w, r)
		body, _ := io.ReadAll(w.Result().Body)
		if w.Code != want.status || !strings.Contains(string(body), want.body) || strings.Contains(w.Header().Get("Cache-Control"), "immutable") != want.cached {
			t.Errorf("%s: %d %q %q", path, w.Code, body, w.Header().Get("Cache-Control"))
		}
		if csp := w.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'none'") || strings.Contains(csp, "unsafe") {
			t.Errorf("%s: policy %q", path, csp)
		}
	}
	w := httptest.NewRecorder()
	handler(fstest.MapFS{}).ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 404 || !strings.Contains(w.Body.String(), "npm run build") {
		t.Errorf("not built: %d %s", w.Code, w.Body)
	}
}
