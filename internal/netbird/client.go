// Package netbird is the only way peergate talks to NetBird. It is a typed
// client for the subset of the public REST API that peergate needs.
//
// Every state-changing method is announced to the Auditor before it is sent.
// PUT requests replace the whole object: start from the current one with its
// Request method instead of filling in a request from scratch.
package netbird

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	defaultTimeout  = 30 * time.Second
	defaultBackoff  = 500 * time.Millisecond
	maxAttempts     = 4
	maxRetryWait    = 30 * time.Second
	maxResponseSize = 64 << 20
)

// Config configures a Client.
type Config struct {
	// BaseURL is the server root, for example https://netbird.example.com (without /api).
	BaseURL string
	// Token is a NetBird personal access token.
	Token string
	// Auditor is told about every state-changing call. Without one the client is read-only.
	Auditor Auditor
	// Timeout limits each HTTP attempt; 0 means 30 seconds.
	Timeout time.Duration
}

// Client calls the NetBird REST API. It is safe for concurrent use.
type Client struct {
	base    string
	token   string
	auditor Auditor
	http    *http.Client
	backoff time.Duration
}

// New checks the configuration and returns a client. It makes no request.
func New(cfg Config) (*Client, error) {
	u, err := url.Parse(cfg.BaseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		// The value is not repeated: it may hold credentials.
		return nil, errors.New("netbird: base URL must look like https://host[:port]")
	}
	if cfg.Token == "" {
		return nil, errors.New("netbird: API token is empty")
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = defaultTimeout
	}
	return &Client{
		base:    strings.TrimRight(cfg.BaseURL, "/"),
		token:   cfg.Token,
		auditor: cfg.Auditor,
		backoff: defaultBackoff,
		http: &http.Client{
			Timeout: cfg.Timeout,
			// Following a redirect could turn a write into a GET; report it instead.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

// APIError is an answer from NetBird with a status other than 2xx.
type APIError struct {
	Method  string
	Path    string
	Status  int
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("netbird: %s %s: %d %s", e.Method, e.Path, e.Status, e.Message)
}

// IsNotFound reports whether err is a 404 answer from NetBird. Version 0.86.0
// answers 400, not 404, when a group to be deleted does not exist.
func IsNotFound(err error) bool {
	var e *APIError
	return errors.As(err, &e) && e.Status == http.StatusNotFound
}

// apiPath joins path segments below /api and escapes them.
func apiPath(segments ...string) (string, error) {
	var b strings.Builder
	b.WriteString("/api")
	for _, s := range segments {
		// An empty ID would address the whole collection.
		if s == "" || s == "." || s == ".." {
			return "", fmt.Errorf("netbird: invalid ID %q", s)
		}
		b.WriteString("/" + url.PathEscape(s))
	}
	return b.String(), nil
}

func get[T any](ctx context.Context, c *Client, segments ...string) (T, error) {
	var out T
	path, err := apiPath(segments...)
	if err != nil {
		return out, err
	}
	err = c.do(ctx, http.MethodGet, path, nil, &out)
	return out, err
}

// write announces a state-changing call to the auditor, sends it and reports
// the result. out may be nil.
func (c *Client) write(ctx context.Context, action, method string, body, out any, segments ...string) error {
	path, err := apiPath(segments...)
	if err != nil {
		return err
	}
	if c.auditor == nil {
		return ErrNoAuditor
	}
	change := Change{Action: action, Method: method, Path: path}
	if body != nil {
		if change.Request, err = json.Marshal(body); err != nil {
			return fmt.Errorf("netbird: %s: encode request: %w", action, err)
		}
	}
	done, err := c.auditor.Begin(ctx, change)
	if err != nil {
		return fmt.Errorf("netbird: %s not sent, audit log failed: %w", action, err)
	}
	err = c.do(ctx, method, path, change.Request, out)
	result := Result{Err: err}
	if o, ok := out.(identified); ok && err == nil {
		result.ID = o.objectID()
	}
	done(result)
	return err
}

func send[T any](ctx context.Context, c *Client, action, method string, body any, segments ...string) (T, error) {
	var out T
	err := c.write(ctx, action, method, body, &out, segments...)
	return out, err
}

func (c *Client) delete(ctx context.Context, action string, segments ...string) error {
	return c.write(ctx, action, http.MethodDelete, nil, nil, segments...)
}

// do sends the request, retrying transient failures. A read is repeated after
// network errors and 429, 502, 503 or 504. A write is repeated only after 429:
// after any other failure NetBird may already have applied it.
func (c *Client) do(ctx context.Context, method, path string, body []byte, out any) error {
	wait := c.backoff
	for attempt := 1; ; attempt++ {
		retryAfter, retry, err := c.attempt(ctx, method, path, body, out)
		if err == nil || !retry || attempt == maxAttempts || ctx.Err() != nil {
			return err
		}
		timer := time.NewTimer(min(max(wait, retryAfter), maxRetryWait))
		select {
		case <-ctx.Done():
			timer.Stop()
			return fmt.Errorf("%w (while waiting to retry: %w)", err, ctx.Err())
		case <-timer.C:
		}
		wait *= 2
	}
}

func (c *Client) attempt(ctx context.Context, method, path string, body []byte, out any) (retryAfter time.Duration, retry bool, err error) {
	read := method == http.MethodGet
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(body))
	if err != nil {
		return 0, false, fmt.Errorf("netbird: %s %s: %w", method, path, err)
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Token "+c.token)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, read, fmt.Errorf("netbird: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize+1))
	if err != nil {
		return 0, read, fmt.Errorf("netbird: %s %s: read response: %w", method, path, err)
	}
	if len(data) > maxResponseSize {
		return 0, false, fmt.Errorf("netbird: %s %s: response is larger than %d bytes", method, path, maxResponseSize)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		switch resp.StatusCode {
		case http.StatusTooManyRequests:
			retry = true
		case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
			retry = read
		}
		if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 {
			retryAfter = time.Duration(min(s, int(maxRetryWait/time.Second))) * time.Second
		}
		return retryAfter, retry, &APIError{Method: method, Path: path, Status: resp.StatusCode, Message: errorMessage(resp, data)}
	}
	if out == nil {
		return 0, false, nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return 0, false, fmt.Errorf("netbird: %s %s: decode response: %w", method, path, err)
	}
	return 0, false, nil
}

func errorMessage(resp *http.Response, data []byte) string {
	var body struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(data, &body) == nil && body.Message != "" {
		return body.Message
	}
	if loc := resp.Header.Get("Location"); loc != "" {
		return "redirect to " + loc + " (check the base URL)"
	}
	// Probably a proxy's HTML page; its text is of no use to the caller.
	return http.StatusText(resp.StatusCode)
}
