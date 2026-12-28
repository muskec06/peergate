package cli

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

func TestServe(t *testing.T) {
	db := filepath.Join(t.TempDir(), "peergate.db")
	users := func(stdin string, args ...string) (int, string) {
		var out bytes.Buffer
		code := manageUsers(append([]string{"--db", db}, args...), strings.NewReader(stdin), &out, &out)
		return code, out.String()
	}
	for _, tc := range []struct {
		stdin string
		args  []string
		code  int
		want  string
	}{
		{"correct horse battery\n", []string{"add", "ayse", "operator"}, 0, ""},
		{"short\n", []string{"add", "x", "viewer"}, 1, "at least 12"},
		{"", []string{"add", "x", "viewer"}, 1, "read the password"},
		{"another good password", []string{"passwd", "ayse"}, 0, ""},
		{"", []string{"disable", "ayse"}, 0, ""},
		{"", []string{"list"}, 0, "disabled"},
		{"", []string{"enable", "ayse"}, 0, ""},
		{"", []string{"disable", "nobody"}, 1, "not found"},
		{"", []string{"add", "x"}, 2, "Usage"},
		{"", []string{"remove", "ayse"}, 2, "Usage"},
	} {
		if code, out := users(tc.stdin, tc.args...); code != tc.code || !strings.Contains(out, tc.want) {
			t.Errorf("user %v: code %d, output %q", tc.args, code, out)
		}
	}

	for _, listen := range []string{"0.0.0.0:0", ":8480", "192.0.2.1:80", "x"} {
		if code := serve(t.Context(), []string{"--db", db, "--listen", listen}, io.Discard, io.Discard); code != 2 {
			t.Errorf("listens on %s", listen)
		}
	}
	ctx, stop := context.WithCancel(t.Context())
	r, w := io.Pipe()
	exit := make(chan int)
	var stderr bytes.Buffer
	go func() { exit <- serve(ctx, []string{"--db", db, "--listen", "127.0.0.1:0"}, w, &stderr) }()
	line := make([]byte, 200)
	n, err := r.Read(line)
	if err != nil {
		t.Fatal(err)
	}
	address := strings.TrimSpace(strings.TrimPrefix(string(line[:n]), "peergate listens on "))
	resp, err := http.Post(address+"/api/v1/login", "application/json", strings.NewReader(`{"name":"ayse","password":"another good password"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Errorf("login: %d", resp.StatusCode)
	}
	stop()
	if code := <-exit; code != 0 {
		t.Errorf("exit code %d, %s", code, &stderr)
	}
}
