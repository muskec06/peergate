// Package enroll makes the keys and scripts with which devices join the network.
package enroll

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/muskec06/peergate/internal/netbird"
	"github.com/muskec06/peergate/internal/plan"
)

// Kind says what a key is for.
type Kind string

const (
	Gateway Kind = "gateway" // the ID is a site
	Role    Kind = "role"
)

// ownKey begins the names of all keys that peergate made.
const ownKey = plan.KeyPrefix

var (
	ErrNoGroup = errors.New("NetBird has no such group; is the network plan applied?")
	ErrForeign = errors.New("the key was not made by peergate; revoke it in the dashboard")
)

// Limits of a key. NetBird does not accept less than a day.
const (
	MaxDays = 30
	MaxUses = 100
)

// Key is a setup key without its secret.
type Key struct {
	ID      string
	Name    string
	Own     bool // made by peergate
	State   string
	Used    int
	Limit   int // 0: unlimited
	Expires time.Time
	Groups  []string // names
}

// NewKey creates a key that puts devices into the group of a site's gateways or
// of a role, and into no other. The secret is returned only here.
func NewKey(ctx context.Context, c *netbird.Client, kind Kind, id, actor string, days, uses int) (secret string, key Key, err error) {
	if days < 1 || days > MaxDays || uses < 1 || uses > MaxUses {
		return "", Key{}, fmt.Errorf("a key is valid for 1 to %d days and 1 to %d devices", MaxDays, MaxUses)
	}
	prefix, ok := map[Kind]string{Gateway: plan.GatewayPrefix, Role: plan.RolePrefix}[kind]
	if !ok {
		return "", Key{}, fmt.Errorf("unknown kind of key %q", kind)
	}
	name := prefix + id
	groups, err := c.ListGroups(ctx)
	if err != nil {
		return "", Key{}, err
	}
	var ids []string
	for _, g := range groups {
		if g.Name == name {
			ids = append(ids, g.ID)
		}
	}
	if len(ids) != 1 {
		return "", Key{}, fmt.Errorf("%d groups %q: %w", len(ids), name, ErrNoGroup)
	}
	req := netbird.CreateSetupKeyRequest{
		Name: fmt.Sprintf("%s%s %s by %s", ownKey, kind, id, actor), Type: netbird.SetupKeyReusable,
		ExpiresIn: days * 24 * 60 * 60, AutoGroups: ids, UsageLimit: uses,
	}
	if uses == 1 {
		req.Type = netbird.SetupKeyOneOff
	}
	made, err := c.CreateSetupKey(ctx, req)
	if err != nil {
		return "", Key{}, err
	}
	if made.Key == "" || strings.Contains(made.Key, "*") {
		return "", Key{}, errors.New("NetBird did not return the key")
	}
	return made.Key, newKey(made, map[string]string{ids[0]: name}), nil
}

func newKey(k netbird.SetupKey, groupNames map[string]string) Key {
	out := Key{ID: k.ID, Name: k.Name, Own: strings.HasPrefix(k.Name, ownKey), State: k.State, Used: k.UsedTimes, Limit: k.UsageLimit, Expires: k.Expires.UTC()}
	for _, id := range k.AutoGroups {
		out.Groups = append(out.Groups, cmp.Or(groupNames[id], id))
	}
	slices.Sort(out.Groups)
	return out
}

// Keys returns all setup keys, the one that ends last first.
func Keys(ctx context.Context, c *netbird.Client) ([]Key, error) {
	groups, err := c.ListGroups(ctx)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, g := range groups {
		names[g.ID] = g.Name
	}
	keys, err := c.ListSetupKeys(ctx)
	if err != nil {
		return nil, err
	}
	var out []Key
	for _, k := range keys {
		out = append(out, newKey(k, names))
	}
	slices.SortFunc(out, func(a, b Key) int { return cmp.Or(b.Expires.Compare(a.Expires), cmp.Compare(a.ID, b.ID)) })
	return out, nil
}

// Targets returns for which sites and roles a key can be made.
func Targets(ctx context.Context, c *netbird.Client) (sites, roles []string, err error) {
	groups, err := c.ListGroups(ctx)
	if err != nil {
		return nil, nil, err
	}
	sites, roles = []string{}, []string{}
	for _, g := range groups {
		if id, ok := strings.CutPrefix(g.Name, plan.GatewayPrefix); ok {
			sites = append(sites, id)
		} else if id, ok := strings.CutPrefix(g.Name, plan.RolePrefix); ok {
			roles = append(roles, id)
		}
	}
	slices.Sort(sites)
	slices.Sort(roles)
	return sites, roles, nil
}

// Revoke ends a key that peergate made. Devices that used it stay.
func Revoke(ctx context.Context, c *netbird.Client, id string) (Key, error) {
	k, err := c.GetSetupKey(ctx, id)
	if err != nil {
		return Key{}, err
	}
	if !strings.HasPrefix(k.Name, ownKey) {
		return Key{}, fmt.Errorf("%q: %w", k.Name, ErrForeign)
	}
	req := k.Request()
	req.Revoked = true
	if k, err = c.UpdateSetupKey(ctx, id, req); err != nil {
		return Key{}, err
	}
	if !k.Revoked {
		return Key{}, errors.New("NetBird did not revoke the key")
	}
	return newKey(k, nil), nil
}
