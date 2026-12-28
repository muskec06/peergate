// Package health collects everything that is wrong with the network right now.
package health

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"sync/atomic"
	"time"

	"github.com/muskec06/peergate/internal/inventory"
	"github.com/muskec06/peergate/internal/readiness"
	"github.com/muskec06/peergate/internal/relay"
)

// Severity of a problem.
type Severity string

const (
	Critical Severity = "critical" // somebody cannot work, or would lose data
	Warning  Severity = "warning"
)

// Codes that are found here. Those of the readiness package come on top. The
// console has a text for each.
const (
	NetBirdProblem = "netbird_unreadable" // Detail is an inventory.Problem
	SiteDown       = "site_down"
	SiteDegraded   = "site_degraded"
	DeviceMissing  = "device_missing"
	DiskLow        = "disk_low"
	RelayDown      = "relay_down"
	AlertFailed    = "alert_failed"
)

// Source is a part of the world that is looked at as a whole. If it could not be
// looked at, its problems stay as they were.
type Source string

const (
	fromNetBird  Source = "netbird"  // whether NetBird can be read
	fromNetwork  Source = "network"  // what NetBird says
	fromReading  Source = "reading"  // whether the deployment can be read
	fromFailover Source = "failover" // what it says
	fromDisk     Source = "disk"
	fromRelay    Source = "relay"
	fromAlerts   Source = "alerts"
)

// Finding is something that is wrong at one time. Source, code and object
// identify it.
type Finding struct {
	Source   Source   `json:"-"`
	Code     string   `json:"code"`
	Object   string   `json:"object"` // ID of the site or device, path of the disk, or empty
	Name     string   `json:"name"`   // of the object
	Severity Severity `json:"severity"`
	Detail   string   `json:"detail"` // text of an error, only for operators
}

// Problem is a finding that has lasted.
type Problem struct {
	ID int64 `json:"id"`
	Finding
	Since  time.Time  `json:"since"`
	Closed *time.Time `json:"closed"`
}

// Keeper remembers problems.
type Keeper interface {
	// SaveFindings gets all findings of the sources that were looked at. A
	// finding becomes a problem once it has lasted for delay, and the problem is
	// closed once it was gone for delay.
	SaveFindings(ctx context.Context, now time.Time, delay time.Duration, looked []Source, found []Finding) error
}

// Checker looks at all sources. Those that are nil are left out.
type Checker struct {
	Keeper  Keeper
	Network interface {
		Current() (*inventory.Snapshot, inventory.Problem)
	}
	Readiness interface{ Current() *readiness.Report }
	Relay     interface{ Current() *relay.State }
	Alerts    interface{ Failing() map[string]string } // channel to error
	// Disks are directories whose file systems must not become full.
	Disks []string
	Delay time.Duration
	// MaxAge is when a snapshot of the network is too old to be judged.
	MaxAge time.Duration
	Log    *slog.Logger

	saved atomic.Int64 // Unix time of the last round that was saved

	now  func() time.Time
	free func(dir string) (float64, error)
}

// Saved returns when problems were last looked for and noted, zero for never.
func (c *Checker) Saved() time.Time { return time.Unix(c.saved.Load(), 0) }

// Run looks at every interval until ctx ends.
func (c *Checker) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := c.Look(ctx); err != nil && ctx.Err() == nil {
			c.Log.Error("the state of health was not saved", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Look checks everything once.
func (c *Checker) Look(ctx context.Context) error {
	now := time.Now
	if c.now != nil {
		now = c.now
	}
	var looked []Source
	var found []Finding
	if c.Network != nil {
		snapshot, problem := c.Network.Current()
		// After a start the last state is that of the last run.
		fresh := snapshot != nil && now().Sub(snapshot.Time) < c.MaxAge
		if problem != "" {
			looked = append(looked, fromNetBird)
			found = append(found, Finding{Source: fromNetBird, Code: NetBirdProblem, Severity: Critical, Detail: string(problem)})
		} else if fresh {
			looked = append(looked, fromNetBird, fromNetwork)
			found = append(found, network(snapshot)...)
		}
	}
	if c.Readiness != nil {
		if r := c.Readiness.Current(); r != nil {
			l, f := failover(r)
			looked, found = append(looked, l...), append(found, f...)
		}
	}
	if c.Relay != nil {
		if s := c.Relay.Current(); s != nil {
			looked = append(looked, fromRelay)
			if s.Error != "" {
				found = append(found, Finding{Source: fromRelay, Code: RelayDown, Severity: Critical, Detail: s.Error})
			}
		}
	}
	if c.Alerts != nil {
		looked = append(looked, fromAlerts)
		failing := c.Alerts.Failing()
		for _, name := range slices.Sorted(maps.Keys(failing)) {
			found = append(found, Finding{Source: fromAlerts, Code: AlertFailed, Object: name, Name: name, Severity: Warning, Detail: failing[name]})
		}
	}
	if len(c.Disks) > 0 {
		looked = append(looked, fromDisk)
		for _, dir := range c.Disks {
			if f, ok := c.disk(dir); ok {
				found = append(found, f)
			}
		}
	}
	at := now().UTC()
	err := c.Keeper.SaveFindings(ctx, at, c.Delay, looked, found)
	if err == nil {
		c.saved.Store(at.Unix())
	}
	return err
}

func network(s *inventory.Snapshot) []Finding {
	var out []Finding
	for _, site := range s.Sites {
		f := Finding{Source: fromNetwork, Object: site.ID, Name: site.Name}
		switch site.State {
		case inventory.StateDown:
			f.Code, f.Severity = SiteDown, Critical
		case inventory.StateDegraded:
			f.Code, f.Severity = SiteDegraded, Warning
		default:
			continue
		}
		out = append(out, f)
	}
	for _, d := range s.Devices {
		// A gateway is seen by its site.
		if d.Missing && len(d.GatewayOf) == 0 {
			out = append(out, Finding{Source: fromNetwork, Code: DeviceMissing, Object: d.ID, Name: d.Name, Severity: Warning})
		}
	}
	return out
}

var critical = []readiness.Problem{readiness.BackupNone, readiness.BackupOld, readiness.CertMissing, readiness.CertInvalid}

func failover(r *readiness.Report) ([]Source, []Finding) {
	var out []Finding
	for _, p := range r.Problems {
		f := Finding{Source: fromFailover, Code: string(p), Severity: Warning}
		if slices.Contains(critical, p) {
			f.Severity = Critical
		}
		switch p {
		case readiness.Unreadable:
			f.Source, f.Detail = fromReading, r.Error
			return []Source{fromReading}, []Finding{f} // nothing is known about the rest
		case readiness.BackupFailed:
			f.Detail = r.Backup.Error
		}
		out = append(out, f)
	}
	return []Source{fromReading, fromFailover}, out
}

// Shares of a disk that are free.
const (
	diskWarning  = 0.10
	diskCritical = 0.03
)

func (c *Checker) disk(dir string) (Finding, bool) {
	free := c.free
	if free == nil {
		free = freeShare
	}
	f := Finding{Source: fromDisk, Code: DiskLow, Object: dir, Name: dir, Severity: Warning}
	share, err := free(dir)
	if err != nil {
		// A directory that is not there yet is a matter of the backups.
		c.Log.Debug("free space is not known", "directory", dir, "error", err)
		return f, false
	}
	if share < diskCritical {
		f.Severity = Critical
	}
	return f, share < diskWarning
}
