package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/muskec06/peergate/internal/audit"
	"github.com/muskec06/peergate/internal/enroll"
	"github.com/muskec06/peergate/internal/netbird"
	"github.com/muskec06/peergate/internal/plan"
	"github.com/muskec06/peergate/internal/store"
)

const (
	codeConfirm  = "confirm_password" // the password was typed too long ago
	codePassword = "wrong_password"
	codeNetBird  = "netbird_failed"
	codeTarget   = "not_applied" // the site or role is not in NetBird
	codeForeign  = "foreign_key"
	codePlan     = "plan_broken"
	codeBusy     = "already_running"
	codeInactive = "not_active"
)

// confirmFor is how long a typed password is enough for actions.
const confirmFor = 15 * time.Minute

// Actions is what operators can do. What is not set is not offered.
type Actions struct {
	// NetBird returns a client that writes changes to the audit log as an actor.
	NetBird func(actor string) (*netbird.Client, error)
	Plan    string // directory of the network plan, for scripts of gateways
	Server  string // address of NetBird, for people and scripts
	// Backup makes a backup. ErrInactive tells that this server is not in service.
	Backup func(ctx context.Context) error
	// Run starts work that goes on after the answer. Its context ends with peergate.
	Run func(func(context.Context))
}

// ErrInactive is returned by Actions.Backup.
var ErrInactive = errors.New("this is not the active server")

// Names of actions, as the console gets them.
const (
	canKeys   = "keys"
	canScript = "gateway_script"
	canBackup = "backup"
)

func (a Actions) offered(u store.User) []string {
	out := []string{}
	if u.Role != store.Operator {
		return out
	}
	if a.NetBird != nil {
		out = append(out, canKeys)
	}
	if a.Plan != "" && a.Server != "" {
		out = append(out, canScript)
	}
	if a.Backup != nil {
		out = append(out, canBackup)
	}
	return out
}

func userOf(r *http.Request) store.User { return r.Context().Value(userKey{}).(store.User) }

// acting lets only operators through who have typed their password not long ago.
// An open browser alone must not be enough to change something.
func (s *Server) acting(next http.HandlerFunc) http.HandlerFunc {
	return s.as(store.Operator, func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(cookieName)
		if err != nil {
			s.broken(w, r, err)
			return
		}
		at, err := s.store.Confirmed(r.Context(), cookie.Value)
		if err != nil {
			s.broken(w, r, err)
			return
		}
		if age := s.now().Sub(at); age > confirmFor || age < -time.Minute {
			s.fail(w, http.StatusForbidden, codeConfirm, "type the password again")
			return
		}
		next(w, r)
	})
}

// confirm checks the password of the user of a session again.
func (s *Server) confirm(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Password string `json:"password"`
	}
	if !s.read(w, r, &in) {
		return
	}
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		s.broken(w, r, err)
		return
	}
	u, address := userOf(r), clientAddress(r)
	if !s.mayTry(w, confirmLimit(u.Name)) {
		return
	}
	err = s.store.Confirm(r.Context(), cookie.Value, in.Password)
	if err != nil && !errors.Is(err, store.ErrLogin) {
		s.broken(w, r, err)
		return
	}
	failure := ""
	if err != nil {
		failure = "wrong password"
	} else {
		s.logins.succeeded(confirmLimit(u.Name))
	}
	if err := audit.Record(r.Context(), s.store, u.Name, "confirm", address, failure); err != nil {
		s.broken(w, r, err)
		return
	}
	if failure != "" {
		s.fail(w, http.StatusForbidden, codePassword, failure)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// client returns a NetBird client for the user, or answers the request.
func (s *Server) client(w http.ResponseWriter, r *http.Request) *netbird.Client {
	if s.actions.NetBird == nil {
		s.fail(w, http.StatusNotFound, codeNotFound, "peergate has no token for changes in NetBird")
		return nil
	}
	c, err := s.actions.NetBird(userOf(r).Name)
	if err != nil {
		s.broken(w, r, err)
		return nil
	}
	return c
}

func (s *Server) netbirdFailed(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, enroll.ErrNoGroup):
		s.fail(w, http.StatusConflict, codeTarget, err.Error())
	case errors.Is(err, enroll.ErrForeign):
		s.fail(w, http.StatusConflict, codeForeign, err.Error())
	case netbird.IsNotFound(err):
		s.fail(w, http.StatusNotFound, codeNotFound, "NetBird does not know it")
	default:
		s.log.Error("an action in NetBird failed", "path", r.URL.Path, "user", userOf(r).Name, "error", err)
		s.fail(w, http.StatusBadGateway, codeNetBird, "NetBird did not do it, see the log of peergate")
	}
}

type keyJSON struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Own     bool      `json:"own"`
	State   string    `json:"state"`
	Used    int       `json:"used"`
	Limit   int       `json:"limit"`
	Expires time.Time `json:"expires"`
	Groups  []string  `json:"groups"`
}

func newKeyJSON(k enroll.Key) keyJSON {
	if k.Groups == nil {
		k.Groups = []string{}
	}
	return keyJSON(k)
}

// keys lists the setup keys and for what new ones can be made.
func (s *Server) keys(w http.ResponseWriter, r *http.Request) {
	c := s.client(w, r)
	if c == nil {
		return
	}
	keys, err := enroll.Keys(r.Context(), c)
	if err != nil {
		s.netbirdFailed(w, r, err)
		return
	}
	sites, roles, err := enroll.Targets(r.Context(), c)
	if err != nil {
		s.netbirdFailed(w, r, err)
		return
	}
	out := struct {
		Server string    `json:"server"`
		Sites  []string  `json:"sites"`
		Roles  []string  `json:"roles"`
		Keys   []keyJSON `json:"keys"`
	}{s.actions.Server, sites, roles, []keyJSON{}}
	for _, k := range keys {
		out.Keys = append(out.Keys, newKeyJSON(k))
	}
	s.reply(w, http.StatusOK, out)
}

// finish gives a change time to end also if the browser has gone away.
func finish(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(r.Context()), 50*time.Second)
}

func (s *Server) newKey(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind enroll.Kind `json:"kind"`
		ID   string      `json:"id"`
		Days int         `json:"days"`
		Uses int         `json:"uses"`
	}
	if !s.read(w, r, &in) {
		return
	}
	if in.Kind != enroll.Gateway && in.Kind != enroll.Role || in.ID == "" ||
		in.Days < 1 || in.Days > enroll.MaxDays || in.Uses < 1 || in.Uses > enroll.MaxUses {
		s.fail(w, http.StatusBadRequest, codeBadRequest, fmt.Sprintf("kind is gateway or role, days 1 to %d, uses 1 to %d", enroll.MaxDays, enroll.MaxUses))
		return
	}
	c := s.client(w, r)
	if c == nil {
		return
	}
	ctx, cancel := finish(r)
	defer cancel()
	secret, key, err := enroll.NewKey(ctx, c, in.Kind, in.ID, userOf(r).Name, in.Days, in.Uses)
	if err != nil {
		s.netbirdFailed(w, r, err)
		return
	}
	s.reply(w, http.StatusCreated, struct {
		Secret string  `json:"secret"` // nowhere else, never again
		Key    keyJSON `json:"key"`
	}{secret, newKeyJSON(key)})
}

func (s *Server) revokeKey(w http.ResponseWriter, r *http.Request) {
	c := s.client(w, r)
	if c == nil {
		return
	}
	ctx, cancel := finish(r)
	defer cancel()
	key, err := enroll.Revoke(ctx, c, r.PathValue("id"))
	if err != nil {
		s.netbirdFailed(w, r, err)
		return
	}
	s.reply(w, http.StatusOK, newKeyJSON(key))
}

// gatewayScript answers the script for a site. It changes nothing and has no
// secret in it, so it does not ask for the password.
func (s *Server) gatewayScript(w http.ResponseWriter, r *http.Request) {
	if s.actions.Plan == "" || s.actions.Server == "" {
		s.fail(w, http.StatusNotFound, codeNotFound, "peergate does not know the network plan")
		return
	}
	// The plan may have changed since the start.
	p, problems, err := plan.Load(s.actions.Plan)
	if err == nil && (plan.HasErrors(problems) || plan.HasErrors(p.CheckAddresses())) {
		err = errors.New("the plan has errors, see: peergate plan check")
	}
	if err != nil {
		s.log.Error("the network plan cannot be used", "error", err)
		s.fail(w, http.StatusConflict, codePlan, "the network plan cannot be used, see the log of peergate")
		return
	}
	site := r.PathValue("id")
	if _, ok := p.Sites[site]; !ok {
		s.fail(w, http.StatusNotFound, codeNotFound, "the plan has no such site")
		return
	}
	script, err := enroll.GatewayScript(p, site, s.actions.Server)
	if err != nil {
		s.broken(w, r, err)
		return
	}
	if err := audit.Record(r.Context(), s.store, userOf(r).Name, "gateway.script", site, ""); err != nil {
		s.broken(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
	// The IDs of sites are lower case letters, digits and hyphens.
	w.Header().Set("Content-Disposition", `attachment; filename="gateway-`+site+`.sh"`)
	if _, err := w.Write(script); err != nil {
		s.log.Debug("answer not sent", "error", err)
	}
}

// backupRun is the last backup that was started here.
type backupRun struct {
	mu   sync.Mutex
	last *backupJSON
}

type backupJSON struct {
	By       string     `json:"by"`
	Started  time.Time  `json:"started"`
	Finished *time.Time `json:"finished"` // null while it runs
	Failed   bool       `json:"failed"`
}

func (b *backupRun) current() *backupJSON {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.last == nil {
		return nil
	}
	out := *b.last
	return &out
}

// begin returns false if one is running.
func (b *backupRun) begin(by string, now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.last != nil && b.last.Finished == nil {
		return false
	}
	b.last = &backupJSON{By: by, Started: now.UTC()}
	return true
}

func (b *backupRun) end(failed bool, now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now = now.UTC()
	b.last.Finished, b.last.Failed = &now, failed
}

// startBackup answers at once; a backup of a large server takes minutes.
func (s *Server) startBackup(w http.ResponseWriter, r *http.Request) {
	if s.actions.Backup == nil {
		s.fail(w, http.StatusNotFound, codeNotFound, "peergate has no key for backups")
		return
	}
	if s.ready != nil {
		if report := s.ready.Current(); report != nil && !report.Active {
			s.fail(w, http.StatusConflict, codeInactive, ErrInactive.Error())
			return
		}
	}
	name := userOf(r).Name
	if !s.backups.begin(name, s.now()) {
		s.fail(w, http.StatusConflict, codeBusy, "a backup is running")
		return
	}
	if err := audit.Record(r.Context(), s.store, name, "backup.start", "", ""); err != nil {
		s.backups.end(true, s.now())
		s.broken(w, r, err)
		return
	}
	s.actions.Run(func(ctx context.Context) {
		err := s.actions.Backup(ctx)
		s.backups.end(err != nil, s.now())
		failure := ""
		if err != nil {
			s.log.Error("the backup failed", "user", name, "error", err)
			failure = strings.ToValidUTF8(err.Error(), "")
		}
		if err := audit.Record(context.WithoutCancel(ctx), s.store, name, "backup.end", "", failure); err != nil {
			s.log.Error("the end of the backup is not in the audit log", "error", err)
		}
		if s.ready != nil {
			s.ready.Update(ctx)
		}
	})
	s.reply(w, http.StatusAccepted, s.backups.current())
}
