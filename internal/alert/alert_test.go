package alert

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/muskec06/peergate/internal/health"
)

var (
	begin = time.Date(2026, 12, 28, 9, 10, 0, 0, time.UTC)
	end   = begin.Add(time.Hour)
	down  = health.Problem{ID: 1, Finding: health.Finding{Code: "site_down", Object: "konya", Name: "Konya", Severity: health.Critical, Detail: "/secret/path"}, Since: begin}
	over  = health.Problem{ID: 2, Finding: health.Finding{Code: "backup_old", Severity: health.Critical}, Since: begin, Closed: &end}
)

func TestTexts(t *testing.T) {
	subject, text := languages["tr"].write("Örnek Enerji", Message{Opened: []health.Problem{down}, Closed: []health.Problem{over}})
	if subject != "peergate Örnek Enerji: 1 yeni sorun, 1 sorun çözüldü" {
		t.Error(subject)
	}
	for _, want := range []string{"- [Kritik] Konya: Sahaya erişilemiyor, hiçbir ağ geçidi bağlı değil. Oradaki", "(2026-12-28 12:10)", "En yeni yedek 13 saatten eski (2026-12-28 12:10 – 2026-12-28 13:10)"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is not in\n%s", want, text)
		}
	}
	if strings.Contains(text, "/secret/path") {
		t.Error("the detail is in the text")
	}
	bad := down
	bad.Name = "a\r\nBcc: x@example.com\x1b[2J\u202e" + strings.Repeat("ş", 200)
	if _, text := languages["en"].write("", Message{Opened: []health.Problem{bad}}); strings.Contains(text, "\nBcc") || strings.ContainsAny(text, "\x1b\r\u202e") || strings.Contains(text, strings.Repeat("ş", 90)) {
		t.Errorf("a name was not cleaned:\n%q", text)
	}
	if _, text := languages["en"].write("", Message{Opened: slices.Repeat([]health.Problem{down}, 50)}); !strings.Contains(text, "… and 30 more") {
		t.Error("a long list is not cut")
	}
}

// Every code that can become a problem has a text in both languages.
func TestCodesHaveTexts(t *testing.T) {
	en, tr := languages["en"].problems, languages["tr"].problems
	for code := range en {
		if tr[code] == "" {
			t.Errorf("%s has no Turkish text", code)
		}
	}
	if len(en) != len(tr) {
		t.Error("the languages have different codes")
	}
	// The console knows them all; its type check makes sure of that.
	data, err := os.ReadFile("../../web/src/i18n/en.ts")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if code, _, ok := strings.Cut(strings.TrimPrefix(line, `  "problem.`), `"`); ok && strings.HasPrefix(line, `  "problem.`) && en[code] == "" {
			t.Errorf("%s has no text", code)
		}
	}
}

// memory is a Keeper with one open problem at a time.
type memory struct {
	mu     sync.Mutex
	opened []health.Problem
	sent   int
}

func (m *memory) PendingAlerts(context.Context, string, time.Time) (_, _, _ []health.Problem, _ error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.opened, nil, nil, nil
}

func (m *memory) AlertsSent(context.Context, string, Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.opened, m.sent = nil, m.sent+1
	return nil
}

type fakeChannel struct {
	mu    sync.Mutex
	tries []time.Time
	err   error
}

func (c *fakeChannel) Name() string { return "fake" }
func (c *fakeChannel) Send(context.Context, Message) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tries = append(c.tries, time.Now())
	return c.err
}

func TestSenderRetries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		k := &memory{opened: []health.Problem{down}}
		c := &fakeChannel{err: errors.New("refused")}
		s := &Sender{Keeper: k, Channels: []Channel{c}, Log: slog.New(slog.DiscardHandler)}
		began := time.Now()
		go s.Run(ctx, 10*time.Second)
		time.Sleep(10 * time.Minute)
		synctest.Wait()
		c.mu.Lock()
		var at []time.Duration
		for _, x := range c.tries {
			at = append(at, x.Sub(began))
		}
		if want := []time.Duration{0, time.Minute, 3 * time.Minute, 7 * time.Minute}; !reflect.DeepEqual(at, want) {
			t.Errorf("tried at %v", at)
		}
		if !reflect.DeepEqual(s.Failing(), map[string]string{"fake": "refused"}) || k.sent != 0 {
			t.Errorf("failing %v, sent %d", s.Failing(), k.sent)
		}
		if s.alive() {
			t.Error("the heartbeat goes on although nobody is reached")
		}
		c.err = nil
		c.mu.Unlock()
		time.Sleep(6 * time.Minute)
		synctest.Wait()
		c.mu.Lock()
		defer c.mu.Unlock()
		if len(s.Failing()) != 0 || k.sent != 1 || len(c.tries) != 5 || !s.alive() {
			t.Errorf("failing %v, sent %d, tries %d", s.Failing(), k.sent, len(c.tries))
		}
		cancel()
		synctest.Wait()
	})
}

func TestWebhook(t *testing.T) {
	secret := []byte("0123456789abcdef")
	var got body
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		sent, _, _ := strings.Cut(strings.TrimPrefix(r.Header.Get(SignatureHeader), "t="), ",")
		var unix int64
		json.Unmarshal([]byte(sent), &unix)
		if r.Header.Get(SignatureHeader) != sign(secret, time.Unix(unix, 0), data) {
			t.Error("wrong signature")
		}
		if err := json.Unmarshal(data, &got); err != nil {
			t.Error(err)
		}
		if strings.Contains(string(data), "/secret/path") {
			t.Error("the detail was sent")
		}
		w.Header().Set("Location", "/elsewhere")
		w.WriteHeader(status)
	}))
	defer srv.Close()
	w := &webhook{url: srv.URL + "/token-123", secret: secret, texts: languages["en"]}
	if err := w.Send(t.Context(), Message{Time: begin, Opened: []health.Problem{down}}); err != nil {
		t.Fatal(err)
	}
	if len(got.Opened) != 1 || got.Opened[0].Object != "konya" || got.Closed == nil || !strings.HasPrefix(got.Text, "peergate: new problems: 1") {
		t.Errorf("got %+v", got)
	}
	bad := down
	bad.Name = "<!channel> [x](https://evil.example)"
	if err := w.Send(t.Context(), Message{Time: begin, Opened: []health.Problem{bad}}); err != nil || strings.ContainsAny(got.Text, "<>") || strings.Contains(got.Text, "[x]") || strings.Contains(got.Text, "https://") || got.Opened[0].Name != bad.Name {
		t.Errorf("%q, %v", got.Text, err)
	}
	for _, status = range []int{http.StatusFound, http.StatusInternalServerError} {
		if err := w.Send(t.Context(), Message{Test: true}); err == nil {
			t.Errorf("no error for %d", status)
		}
	}
	srv.Close()
	if err := w.Send(t.Context(), Message{Test: true}); err == nil || strings.Contains(err.Error(), "token-123") {
		t.Errorf("the error is %v", err)
	}
}

// mailServer accepts one conversation and returns what it was told.
func mailServer(t *testing.T, cert tls.Certificate, offerTLS bool) (address string, said func() []string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	lines := make(chan []string, 1)
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		in := bufio.NewReader(conn)
		var all []string
		defer func() { lines <- all }()
		say := func(s string) { io.WriteString(conn, s+"\r\n") }
		say("220 test")
		data, secure := false, false
		for {
			line, err := in.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			all = append(all, line)
			switch {
			case data:
				if line == "." {
					data = false
					say("250 ok")
				}
			case strings.HasPrefix(line, "EHLO"):
				if secure {
					say("250-test\r\n250 AUTH PLAIN")
				} else if offerTLS {
					say("250-test\r\n250 STARTTLS")
				} else {
					say("250 test")
				}
			case line == "STARTTLS":
				say("220 go")
				conn = tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{cert}})
				in, secure = bufio.NewReader(conn), true
			case strings.HasPrefix(line, "AUTH"):
				say("235 ok")
			case line == "DATA":
				data = true
				say("354 go")
			case line == "QUIT":
				say("221 bye")
				return
			case strings.HasPrefix(line, "RCPT TO:<gone"):
				say("550 no such mailbox")
			default:
				say("250 ok")
			}
		}
	}()
	return l.Addr().String(), func() []string { return <-lines }
}

func TestEmail(t *testing.T) {
	// The certificate of httptest is valid for 127.0.0.1.
	web := httptest.NewTLSServer(nil)
	defer web.Close()
	roots := x509.NewCertPool()
	roots.AddCert(web.Certificate())
	channel := func(address string) *email {
		host, port, _ := net.SplitHostPort(address)
		return &email{host: host, port: port, user: "u", password: "p", from: &mail.Address{Name: "peergate", Address: "peergate@example.com"},
			to: []*mail.Address{{Address: "a@example.com"}, {Address: "b@example.com"}}, texts: languages["tr"], roots: roots}
	}
	address, said := mailServer(t, web.TLS.Certificates[0], true)
	if err := channel(address).Send(t.Context(), Message{Time: begin, Opened: []health.Problem{down}}); err != nil {
		t.Fatal(err)
	}
	all := said()
	first := slices.IndexFunc(all, func(s string) bool { return s == "DATA" })
	if !slices.Contains(all, "RCPT TO:<a@example.com>") || !slices.Contains(all, "RCPT TO:<b@example.com>") || slices.Index(all, "STARTTLS") > slices.IndexFunc(all, func(s string) bool { return strings.HasPrefix(s, "AUTH") }) {
		t.Errorf("said %q", all)
	}
	m, err := mail.ReadMessage(strings.NewReader(strings.Join(all[first+1:], "\r\n")))
	if err != nil {
		t.Fatal(err)
	}
	if s, err := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject")); err != nil || s != "peergate: 1 yeni sorun" {
		t.Errorf("subject %q, %v", s, err)
	}
	encoded, _ := io.ReadAll(m.Body)
	text, err := base64.StdEncoding.DecodeString(strings.NewReplacer("\r\n", "", ".", "", "QUIT", "").Replace(string(encoded)))
	if err != nil || !strings.Contains(string(text), "Konya: Sahaya erişilemiyor") {
		t.Errorf("text %q, %v", text, err)
	}

	address, said = mailServer(t, web.TLS.Certificates[0], true)
	some := channel(address)
	some.to = []*mail.Address{{Address: "gone@example.com"}, {Address: "b@example.com"}}
	var refused *RefusedError
	if err := some.Send(t.Context(), Message{Test: true}); !errors.As(err, &refused) || !strings.Contains(err.Error(), "gone@example.com") || !slices.Contains(said(), "DATA") {
		t.Errorf("one of two mailboxes is gone: %v", err)
	}
	address, said = mailServer(t, web.TLS.Certificates[0], true)
	some = channel(address)
	some.to = []*mail.Address{{Address: "gone@example.com"}}
	if err := some.Send(t.Context(), Message{Test: true}); err == nil || errors.As(err, &refused) {
		t.Errorf("the only mailbox is gone: %v", err)
	}
	said()

	address, said = mailServer(t, web.TLS.Certificates[0], false)
	if err := channel(address).Send(t.Context(), Message{Test: true}); err == nil {
		t.Error("sent without TLS")
	}
	if all := said(); slices.ContainsFunc(all, func(s string) bool { return strings.HasPrefix(s, "AUTH") }) {
		t.Errorf("the password went over the open line: %q", all)
	}
	address, said = mailServer(t, web.TLS.Certificates[0], true)
	c := channel(address)
	c.roots = x509.NewCertPool()
	if err := c.Send(t.Context(), Message{Test: true}); err == nil {
		t.Error("an unknown certificate was accepted")
	}
	said()
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	read := func(path string) (string, error) {
		text, ok := map[string]string{"url": "https://hooks.example.com/x", "http": "http://hooks.example.com/x", "secret": "0123456789abcdef", "short": "x"}[path]
		if !ok {
			return "", os.ErrNotExist
		}
		return text, nil
	}
	load := func(text string) (*Sender, error) {
		path := filepath.Join(dir, "alerts.yaml")
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return Load(path, read, slog.New(slog.DiscardHandler))
	}
	good := `
name: Example Energy
language: en
email: {server: "smtp.example.com:587", user: u, password_file: secret, from: peergate@example.com, to: [a@example.com, "B <b@example.com>"]}
webhook: {url_file: url, secret_file: secret}
heartbeat_file: url
`
	if s, err := load(good); err != nil || len(s.Channels) != 2 || s.Heartbeat != "https://hooks.example.com/x" {
		t.Fatalf("%+v, %v", s, err)
	}
	for name, change := range map[string][2]string{
		"unknown field": {"name:", "nam:"}, "language": {": en", ": de"}, "no port": {":587", ""}, "no recipient": {`to: [a@example.com, "B <b@example.com>"]`, "to: []"},
		"password missing": {"password_file: secret, ", ""}, "without TLS": {"url_file: url", "url_file: http"}, "short secret": {"secret_file: secret", "secret_file: short"},
	} {
		text := strings.Replace(good, change[0], change[1], 1)
		if text == good {
			t.Fatal(name)
		}
		if _, err := load(text); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := load("language: en\n"); err == nil {
		t.Error("no channel: no error")
	}
}
