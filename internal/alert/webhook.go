package alert

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/muskec06/peergate/internal/health"
)

// SignatureHeader is "t=<unix time>,v1=<HMAC-SHA256 of "<t>.<body>" in hex>".
const SignatureHeader = "Peergate-Signature"

type webhook struct {
	url    string
	secret []byte
	texts  texts
	label  string
}

func (w *webhook) Name() string { return "webhook" }

// body is what a webhook gets. Many chat services show "text".
type body struct {
	Text     string    `json:"text"`
	Time     time.Time `json:"time"`
	Name     string    `json:"name"`
	Test     bool      `json:"test"`
	Opened   []item    `json:"opened"`
	Closed   []item    `json:"closed"`
	Reminded []item    `json:"reminded"`
}

// item is a problem without its detail, which may tell about the server.
type item struct {
	ID       int64           `json:"id"`
	Code     string          `json:"code"`
	Object   string          `json:"object"`
	Name     string          `json:"name"`
	Severity health.Severity `json:"severity"`
	Since    time.Time       `json:"since"`
	Closed   *time.Time      `json:"closed"`
}

func items(problems []health.Problem) []item {
	out := []item{}
	for _, p := range problems {
		out = append(out, item{p.ID, p.Code, p.Object, p.Name, p.Severity, p.Since, p.Closed})
	}
	return out
}

// noMarkup takes away what chat services make links and mentions of. The owner
// of a device may choose its name.
var noMarkup = strings.NewReplacer("<", "‹", ">", "›", "&", "+", "@", "(at)", "[", "(", "]", ")", "://", ": ", "`", "'")

func plain(problems []health.Problem) []health.Problem {
	out := slices.Clone(problems)
	for i := range out {
		out[i].Name = noMarkup.Replace(out[i].Name)
	}
	return out
}

func (w *webhook) Send(ctx context.Context, m Message) error {
	shown := m
	shown.Opened, shown.Closed, shown.Reminded = plain(m.Opened), plain(m.Closed), plain(m.Reminded)
	subject, text := w.texts.write(w.label, shown)
	data, err := json.Marshal(body{subject + "\n\n" + text, m.Time, w.label, m.Test, items(m.Opened), items(m.Closed), items(m.Reminded)})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.url, bytes.NewReader(data))
	if err != nil {
		return hideURL(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if len(w.secret) > 0 {
		req.Header.Set(SignatureHeader, sign(w.secret, time.Now(), data))
	}
	return do(req)
}

func sign(secret []byte, now time.Time, data []byte) string {
	t := strconv.FormatInt(now.Unix(), 10)
	mac := hmac.New(sha256.New, secret)
	io.WriteString(mac, t+".")
	mac.Write(data)
	return "t=" + t + ",v1=" + hex.EncodeToString(mac.Sum(nil))
}

// A redirect would lead somewhere else than what is configured.
var client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func do(req *http.Request) error {
	resp, err := client.Do(req)
	if err != nil {
		return hideURL(err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("%s answers %s", req.URL.Host, resp.Status)
	}
	return nil
}

// hideURL takes the address out of an error: for many services it is the secret.
func hideURL(err error) error {
	var e *url.Error
	if errors.As(err, &e) {
		return e.Err
	}
	return err
}
