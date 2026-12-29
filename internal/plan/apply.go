package plan

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/muskec06/peergate/internal/netbird"
)

// Files in the state directory.
const (
	configName = "main.tf.json"
	planName   = "apply.tfplan"
)

// Code stands for the changes on one server. Who confirms it has seen them.
func (d *Diff) Code(server string) string {
	h := sha256.New()
	// Changes hold only strings; this cannot fail.
	_ = json.NewEncoder(h).Encode([]any{server, d.Changes})
	return hex.EncodeToString(h.Sum(nil))[:8]
}

// ErrNotConfirmed is returned by Apply if the code is not that of the changes.
var ErrNotConfirmed = errors.New("the changes are not the ones that were confirmed")

// ApplyOptions configures Apply.
type ApplyOptions struct {
	Client *netbird.Client // with an Auditor
	Server string          // its URL, for the code
	Code   string          // of the diff that a person has seen
	Dir    string          // state of OpenTofu; must be kept between runs
	Tofu   string          // the program, tofu or terraform
	Log    io.Writer       // output of OpenTofu
}

// Apply makes NetBird match the plan. OpenTofu does it through a proxy that
// sends every change through the client, so that it is in the audit log.
func (p *Plan) Apply(ctx context.Context, o ApplyOptions) error {
	d, err := p.Compare(ctx, o.Client)
	if err != nil {
		return err
	}
	if len(d.Changes) == 0 {
		return nil
	}
	if d.Code(o.Server) != o.Code {
		return ErrNotConfirmed
	}
	config, err := p.Export()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(o.Dir, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(o.Dir, configName), config, 0o600); err != nil {
		return err
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	secret := rand.Text()
	server := &http.Server{Handler: o.Client.Proxy(secret, "groups", "networks", "policies")}
	go func() { _ = server.Serve(listener) }()
	defer server.Close()

	tofu := func(out io.Writer, args ...string) error {
		cmd := exec.CommandContext(ctx, o.Tofu, args...)
		cmd.Dir = o.Dir
		cmd.Stdout, cmd.Stderr = out, o.Log
		// The last value of a name counts.
		cmd.Env = append(os.Environ(), "TF_IN_AUTOMATION=1", "TF_INPUT=0", "NB_PAT="+secret, "NB_MANAGEMENT_URL=http://"+listener.Addr().String())
		// Interrupted, OpenTofu finishes the current change and saves its state.
		cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s %s: %w", filepath.Base(o.Tofu), args[0], err)
		}
		return nil
	}
	if err := tofu(o.Log, "init", "-no-color"); err != nil {
		return err
	}
	if err := tofu(o.Log, "plan", "-no-color", "-out="+planName); err != nil {
		return err
	}
	var shown bytes.Buffer
	if err := tofu(&shown, "show", "-json", planName); err != nil {
		return err
	}
	if err := sameChanges(d.Changes, shown.Bytes()); err != nil {
		return err
	}
	if err := deleteKeys(ctx, o.Client, d.Changes, o.Log); err != nil {
		return err
	}
	return tofu(o.Log, "apply", "-no-color", planName)
}

// deleteKeys deletes the setup keys that peergate has made for the groups that go.
// NetBird does not delete a group while a key names it, not even a key that is used
// up or revoked. The devices that joined with a key stay.
func deleteKeys(ctx context.Context, c *netbird.Client, changes []Change, log io.Writer) error {
	gone := func(name string) bool {
		return slices.ContainsFunc(changes, func(c Change) bool { return c.Action == Remove && c.Kind == kindGroup && c.Name == name })
	}
	groups, err := c.ListGroups(ctx)
	if err != nil {
		return err
	}
	var ids []string
	for _, g := range groups {
		if gone(g.Name) {
			ids = append(ids, g.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	keys, err := c.ListSetupKeys(ctx)
	if err != nil {
		return err
	}
	for _, k := range keys {
		// Keys of others are not ours to delete; NetBird then names them in its error.
		if !strings.HasPrefix(k.Name, KeyPrefix) || !slices.ContainsFunc(k.AutoGroups, func(id string) bool { return slices.Contains(ids, id) }) {
			continue
		}
		if err := c.DeleteSetupKey(ctx, k.ID); err != nil {
			return err
		}
		fmt.Fprintf(log, "deleted the setup key %q\n", k.Name)
	}
	return nil
}

// sameChanges checks that a plan of OpenTofu, as JSON, does what the diff says.
// It does not if the state file is lost or belongs to another server.
func sameChanges(changes []Change, tofuPlan []byte) error {
	var p struct {
		ResourceChanges []struct {
			Address string `json:"address"`
			Type    string `json:"type"`
			Change  struct {
				Actions []string                   `json:"actions"`
				Before  map[string]json.RawMessage `json:"before"`
				After   map[string]json.RawMessage `json:"after"`
			} `json:"change"`
		} `json:"resource_changes"`
	}
	if err := json.Unmarshal(tofuPlan, &p); err != nil {
		return fmt.Errorf("plan of OpenTofu: %w", err)
	}
	kinds := map[string]string{
		"netbird_group": kindGroup, "netbird_network": kindNetwork, "netbird_network_router": kindRouter,
		"netbird_network_resource": kindResource, "netbird_policy": kindPolicy,
	}
	// Routers have no name; they are only counted.
	describe := func(action, kind, name string) string {
		if kind == kindRouter {
			name = "of a site"
		}
		return action + " " + kind + " " + name
	}
	count := map[string]int{}
	for _, c := range changes {
		count[describe(c.Action, c.Kind, c.Name)]++
	}
	for _, r := range p.ResourceChanges {
		var action string
		from := r.Change.After
		switch strings.Join(r.Change.Actions, "+") {
		case "no-op", "read":
			continue
		case "create":
			action = Add
		case "delete":
			action, from = Remove, r.Change.Before
		default: // update, or delete and create
			action = Modify
		}
		kind, ok := kinds[r.Type]
		if !ok {
			return fmt.Errorf("OpenTofu wants to change %s, which is not part of a plan", r.Address)
		}
		var name string
		if kind != kindRouter {
			if err := json.Unmarshal(from["name"], &name); err != nil {
				return fmt.Errorf("plan of OpenTofu: name of %s: %w", r.Address, err)
			}
		}
		count[describe(action, kind, name)]--
	}
	var problems []string
	for _, what := range slices.Sorted(maps.Keys(count)) {
		if count[what] > 0 {
			problems = append(problems, "only in the diff: "+what)
		} else if count[what] < 0 {
			problems = append(problems, "only in OpenTofu: "+what)
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("nothing was applied, because OpenTofu would do something else than the diff says; is this the state directory of this server?\n  %s",
			strings.Join(problems, "\n  "))
	}
	return nil
}
