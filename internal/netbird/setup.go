package netbird

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
)

// ErrSetupDone means that the server has its first administrator already.
var ErrSetupDone = errors.New("netbird: the first administrator exists already")

// FirstAdmin is the owner of a new server.
type FirstAdmin struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	Password string `json:"password"`
	// WithToken also makes an API token for one day. The server must run with
	// NB_SETUP_PAT_ENABLED=true.
	WithToken   bool `json:"create_pat"`
	TokenExpire int  `json:"pat_expire_in,omitempty"` // days, set by SetUp
}

// SetUp creates the first administrator of a new server. It is the only call
// without a token, so cfg.Token is not used. The auditor never sees the password.
// The result is the API token, if one was wanted.
func SetUp(ctx context.Context, cfg Config, admin FirstAdmin) (token string, err error) {
	cfg.Token = "none"
	c, err := New(cfg)
	if err != nil {
		return "", err
	}
	c.token = ""
	if c.auditor == nil {
		return "", ErrNoAuditor
	}
	state, err := get[struct {
		Required *bool `json:"setup_required"`
	}](ctx, c, "instance")
	if err != nil {
		return "", err
	}
	if state.Required == nil {
		return "", errors.New("netbird: the server does not say whether it is set up")
	}
	if !*state.Required {
		return "", ErrSetupDone
	}
	if admin.WithToken {
		admin.TokenExpire = 1
	}
	body, err := json.Marshal(admin)
	if err != nil {
		return "", err
	}
	admin.Password = "(hidden)"
	shown, err := json.Marshal(admin)
	if err != nil {
		return "", err
	}
	const path = "/api/setup"
	done, err := c.auditor.Begin(ctx, Change{Action: "instance.setup", Method: http.MethodPost, Path: path, Request: shown})
	if err != nil {
		return "", err
	}
	var out struct {
		UserID string `json:"user_id"`
		Token  string `json:"personal_access_token"`
	}
	err = c.do(ctx, http.MethodPost, path, body, &out)
	done(Result{ID: out.UserID, Err: err})
	if err == nil && admin.WithToken && out.Token == "" {
		err = errors.New("netbird: the administrator was created, but without a token: the server runs without NB_SETUP_PAT_ENABLED=true")
	}
	return out.Token, err
}
