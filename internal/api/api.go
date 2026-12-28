// Package api is the HTTP API of the console.
package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/muskec06/peergate/internal/audit"
	"github.com/muskec06/peergate/internal/inventory"
	"github.com/muskec06/peergate/internal/readiness"
	"github.com/muskec06/peergate/internal/relay"
	"github.com/muskec06/peergate/internal/store"
	"github.com/muskec06/peergate/internal/version"
	"github.com/muskec06/peergate/internal/web"
)

// Codes of errors. The console translates them; the message is for developers.
const (
	codeBadRequest = "bad_request"
	codeLogin      = "login_failed"
	codeTooMany    = "too_many_attempts"
	codeNoSession  = "not_logged_in"
	codeForbidden  = "forbidden"
	codeCrossSite  = "cross_site"
	codeWrongHost  = "wrong_host"
	codeNotFound   = "not_found"
	codeInternal   = "internal"
)

// The prefix makes browsers insist on Secure, Path=/ and no Domain.
const cookieName = "__Host-peergate"

// pollHeader marks requests that the console makes by itself. They do not keep a
// session alive, or an open tab would.
const pollHeader = "Peergate-Poll"

const maxBody = 1 << 20

// Server answers the API.
type Server struct {
	store   *store.Store
	log     *slog.Logger
	logins  *limiter
	netbird *inventory.Syncer  // nil without access to NetBird
	relay   *relay.Watcher     // nil without a relay on this machine
	ready   *readiness.Watcher // nil without a deployment on this machine
	actions Actions
	backups backupRun
	now     func() time.Time
	handler http.Handler
}

// New returns the API on top of a store. Without netbird it has no devices,
// without ready it knows nothing about backups and the standby, without relay
// nothing about its traffic.
func New(s *store.Store, netbird *inventory.Syncer, ready *readiness.Watcher, relay *relay.Watcher, actions Actions, log *slog.Logger) *Server {
	srv := &Server{store: s, log: log, logins: newLimiter(), netbird: netbird, ready: ready, relay: relay, actions: actions, now: time.Now}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "ok\n") })
	mux.HandleFunc("POST /api/v1/login", srv.login)
	mux.HandleFunc("POST /api/v1/logout", srv.logout)
	mux.HandleFunc("GET /api/v1/me", srv.as(store.Viewer, srv.me))
	mux.HandleFunc("GET /api/v1/audit", srv.as(store.Operator, srv.audit))
	mux.HandleFunc("GET /api/v1/status", srv.as(store.Viewer, srv.status))
	mux.HandleFunc("GET /api/v1/health", srv.as(store.Viewer, srv.health))
	mux.HandleFunc("GET /api/v1/relay", srv.as(store.Viewer, srv.relayTraffic))
	mux.HandleFunc("GET /api/v1/failover", srv.as(store.Viewer, srv.failover))
	mux.HandleFunc("GET /api/v1/devices", srv.as(store.Viewer, srv.devices))
	mux.HandleFunc("GET /api/v1/devices/{id}", srv.as(store.Viewer, srv.device))
	mux.HandleFunc("GET /api/v1/sites", srv.as(store.Viewer, srv.sites))
	mux.HandleFunc("GET /api/v1/sites/{id}", srv.as(store.Viewer, srv.site))
	mux.HandleFunc("POST /api/v1/confirm", srv.as(store.Operator, srv.confirm))
	mux.HandleFunc("GET /api/v1/keys", srv.as(store.Operator, srv.keys))
	mux.HandleFunc("POST /api/v1/keys", srv.acting(srv.newKey))
	mux.HandleFunc("POST /api/v1/keys/{id}/revoke", srv.acting(srv.revokeKey))
	mux.HandleFunc("GET /api/v1/sites/{id}/gateway-script", srv.as(store.Operator, srv.gatewayScript))
	mux.HandleFunc("POST /api/v1/backup", srv.acting(srv.startBackup))
	mux.Handle("/", web.Handler())
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		srv.fail(w, http.StatusNotFound, codeNotFound, "there is nothing here")
	})
	// Browsers send the cookie also with requests that other sites cause.
	crossSite := http.NewCrossOriginProtection()
	crossSite.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		srv.fail(w, http.StatusForbidden, codeCrossSite, "requests from other sites are not allowed")
	}))
	srv.handler = headers(srv.onlyLocal(crossSite.Handler(mux)))
	return srv
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.handler.ServeHTTP(w, r) }

func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		s.log.Debug("answer not sent", "error", err)
	}
}

func (s *Server) fail(w http.ResponseWriter, status int, code, message string) {
	s.reply(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

// broken reports an error that is not the fault of the caller.
func (s *Server) broken(w http.ResponseWriter, r *http.Request, err error) {
	s.log.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	s.fail(w, http.StatusInternalServerError, codeInternal, "internal error, see the log of peergate")
}

// read decodes a JSON body. It answers the request and returns false if it
// cannot.
func (s *Server) read(w http.ResponseWriter, r *http.Request, v any) bool {
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if kind != "application/json" || dec.Decode(v) != nil || dec.Decode(new(any)) != io.EOF {
		s.fail(w, http.StatusBadRequest, codeBadRequest, "the body must be one JSON object with known fields")
		return false
	}
	return true
}

type userKey struct{}

// as lets only users with a role through; an operator may do all a viewer may.
func (s *Server) as(role store.Role, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(cookieName)
		if err != nil {
			s.fail(w, http.StatusUnauthorized, codeNoSession, "log in first")
			return
		}
		u, err := s.store.SessionUser(r.Context(), cookie.Value, r.Header.Get(pollHeader) == "")
		switch {
		case errors.Is(err, store.ErrNotFound):
			s.fail(w, http.StatusUnauthorized, codeNoSession, "the session has ended")
		case err != nil:
			s.broken(w, r, err)
		case role == store.Operator && u.Role != store.Operator:
			s.fail(w, http.StatusForbidden, codeForbidden, "only operators may do this")
		default:
			next(w, r.WithContext(context.WithValue(r.Context(), userKey{}, u)))
		}
	}
}

type userJSON struct {
	Name    string     `json:"name"`
	Role    store.Role `json:"role"`
	Version string     `json:"version"` // of peergate
	Can     []string   `json:"can"`     // actions
}

func (s *Server) toJSON(u store.User) userJSON {
	return userJSON{u.Name, u.Role, version.String(), s.actions.offered(u)}
}

// mayTry answers the request if there were too many wrong passwords.
func (s *Server) mayTry(w http.ResponseWriter, limits map[string]int) bool {
	wait := s.logins.try(limits)
	if wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait/time.Second)+1))
		s.fail(w, http.StatusTooManyRequests, codeTooMany, "too many logins; wait")
	}
	return wait <= 0
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	s.reply(w, http.StatusOK, s.toJSON(userOf(r)))
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if !s.read(w, r, &in) {
		return
	}
	// Anything may be typed as name; it goes into the log and the limiter.
	in.Name = short(strings.ToLower(strings.TrimSpace(in.Name)))
	address := clientAddress(r)
	if !s.mayTry(w, limits(in.Name, address)) {
		return
	}
	u, token, err := s.store.Login(r.Context(), in.Name, in.Password)
	if err != nil && !errors.Is(err, store.ErrLogin) {
		s.broken(w, r, err)
		return
	}
	// A password typed into the wrong field must not stay in the log for ever.
	actor := cmp.Or(u.Name, "unknown user")
	failure := ""
	if err != nil {
		failure = err.Error()
	} else {
		s.logins.succeeded(limits(in.Name, address))
		// Checked only with the right password: nobody else can use this up.
		if !s.mayTry(w, goodLimit(in.Name)) {
			if err := s.store.Logout(r.Context(), token); err != nil {
				s.log.Error("a session was not ended", "error", err)
			}
			return
		}
	}
	if err := audit.Record(r.Context(), s.store, actor, "login", address, failure); err != nil {
		s.broken(w, r, err)
		return
	}
	if failure != "" {
		s.fail(w, http.StatusUnauthorized, codeLogin, failure)
		return
	}
	setCookie(w, token, 0)
	s.reply(w, http.StatusOK, s.toJSON(u))
}

func short(name string) string {
	if len(name) > 64 {
		return strings.ToValidUTF8(name[:64], "") + "..."
	}
	return name
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(cookieName); err == nil {
		if err := s.store.Logout(r.Context(), cookie.Value); err != nil {
			s.broken(w, r, err)
			return
		}
	}
	setCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func setCookie(w http.ResponseWriter, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: token, Path: "/", MaxAge: maxAge, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
}

func (s *Server) audit(w http.ResponseWriter, r *http.Request) {
	before, limit := int64(0), 100
	var err1, err2 error
	if v := r.URL.Query().Get("before"); v != "" {
		before, err1 = strconv.ParseInt(v, 10, 64)
	}
	if v := r.URL.Query().Get("limit"); v != "" {
		limit, err2 = strconv.Atoi(v)
	}
	if err1 != nil || err2 != nil || before < 0 || limit < 1 || limit > 500 {
		s.fail(w, http.StatusBadRequest, codeBadRequest, "before is a number, limit is 1 to 500")
		return
	}
	entries, numbers, err := s.store.Audit(r.Context(), before, limit)
	if err != nil {
		s.broken(w, r, err)
		return
	}
	out := struct {
		Entries []audit.Entry `json:"entries"`
		// Next is the value of before for the next page, 0 at the end.
		Next int64 `json:"next"`
	}{Entries: entries}
	if entries == nil {
		out.Entries = []audit.Entry{}
	}
	if len(numbers) == limit {
		out.Next = numbers[limit-1]
	}
	s.reply(w, http.StatusOK, out)
}

// clientAddress returns the address of the client. X-Forwarded-For is not
// believed, because the console is not behind a proxy (D-032).
func clientAddress(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// onlyLocal refuses requests for other names than that of this machine. A web
// site could let its own name lead to 127.0.0.1 and then talk to the console
// from the browser of somebody with an open tunnel.
func (s *Server) onlyLocal(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		switch strings.ToLower(host) {
		case "localhost", "127.0.0.1", "::1", "[::1]":
			next.ServeHTTP(w, r)
		default:
			s.fail(w, http.StatusMisdirectedRequest, codeWrongHost, "open the console as localhost")
		}
	})
}
