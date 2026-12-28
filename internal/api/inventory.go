package api

import (
	"cmp"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/muskec06/peergate/internal/inventory"
	"github.com/muskec06/peergate/internal/readiness"
	"github.com/muskec06/peergate/internal/store"
)

// notConfigured is the problem of a server that has no access to NetBird.
const notConfigured inventory.Problem = "not_configured"

const (
	defaultPage = 100
	maxPage     = 1000
	maxHistory  = 200
	maxSearch   = 200 // bytes
)

func (s *Server) current() (*inventory.Snapshot, inventory.Problem) {
	if s.netbird == nil {
		return nil, notConfigured
	}
	return s.netbird.Current()
}

// source tells how far the data of an answer can be trusted.
type source struct {
	// Synced is when NetBird was read; null if it never was.
	Synced  *time.Time        `json:"synced"`
	Problem inventory.Problem `json:"problem"` // of the newest try, empty if there is none
}

func newSource(snapshot *inventory.Snapshot, problem inventory.Problem) source {
	if snapshot == nil {
		return source{nil, problem}
	}
	return source{&snapshot.Time, problem}
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	snapshot, problem := s.current()
	open, err := s.store.Problems(r.Context(), true, maxOpen)
	if err != nil {
		s.broken(w, r, err)
		return
	}
	out := struct {
		Source  source                  `json:"source"`
		Devices map[string]int          `json:"devices"`
		Sites   map[inventory.State]int `json:"sites"`
		// Problems are all that are open, see /api/v1/health.
		Problems int `json:"problems"`
	}{
		newSource(snapshot, problem),
		map[string]int{"total": 0, "connected": 0, "missing": 0},
		map[inventory.State]int{inventory.StateUp: 0, inventory.StateDegraded: 0, inventory.StateDown: 0, inventory.StateEmpty: 0},
		len(open),
	}
	if snapshot != nil {
		out.Devices["total"] = len(snapshot.Devices)
		for _, d := range snapshot.Devices {
			if d.Connected {
				out.Devices["connected"]++
			}
			if d.Missing {
				out.Devices["missing"]++
			}
		}
		for _, site := range snapshot.Sites {
			out.Sites[site.State]++
		}
	}
	s.reply(w, http.StatusOK, out)
}

// failover answers whether the next failover would work.
func (s *Server) failover(w http.ResponseWriter, r *http.Request) {
	out := struct {
		Configured bool              `json:"configured"`
		Report     *readiness.Report `json:"report"` // null until the first look is done
		Run        *backupJSON       `json:"run"`    // the last backup that was started in the console
	}{Configured: s.ready != nil, Run: s.backups.current()}
	if s.ready != nil {
		out.Report = s.ready.Current()
		// The texts of errors may tell more about the server than a viewer needs.
		if u := userOf(r); out.Report != nil && u.Role != store.Operator {
			report := *out.Report
			report.Error, report.Backup.Error = "", ""
			out.Report = &report
		}
	}
	s.reply(w, http.StatusOK, out)
}

type page[T any] struct {
	Source source `json:"source"`
	Total  int    `json:"total"` // that match the filter
	Items  []T    `json:"items"`
}

// list answers with the items that match, sorted and cut to a page. It is false
// for a value in the query that makes no sense.
func list[T any](q url.Values, items []T, match func(T) bool, orders map[string]func(a, b T) int) (int, []T, bool) {
	number := func(name string, preset, least, most int) (int, bool) {
		if !q.Has(name) {
			return preset, true
		}
		n, err := strconv.Atoi(q.Get(name))
		return n, err == nil && n >= least && n <= most
	}
	offset, ok1 := number("offset", 0, 0, 1<<30)
	limit, ok2 := number("limit", defaultPage, 1, maxPage)
	key, descending := strings.CutPrefix(cmp.Or(q.Get("sort"), "name"), "-")
	order, ok3 := orders[key]
	if !ok1 || !ok2 || !ok3 || len(q.Get("q")) > maxSearch {
		return 0, nil, false
	}
	out := []T{}
	for _, item := range items {
		if match(item) {
			out = append(out, item)
		}
	}
	// Items come sorted by name; equal ones stay in this order.
	slices.SortStableFunc(out, func(a, b T) int {
		if descending {
			a, b = b, a
		}
		return order(a, b)
	})
	total := len(out)
	offset = min(offset, total)
	return total, out[offset:min(offset+limit, total)], true
}

// contains looks for a folded text without regard to case, also in Turkish: there
// "İzmir" and "izmir", "Iğdır" and "ığdır" belong together.
func contains(text, folded string) bool { return strings.Contains(fold(text), folded) }

func fold(s string) string {
	return strings.NewReplacer("i̇", "i", "ı", "i").Replace(strings.ToLower(strings.ReplaceAll(s, "İ", "i")))
}

func boolOrder(a, b bool) int {
	switch {
	case a == b:
		return 0
	case b:
		return -1
	}
	return 1
}

func (s *Server) devices(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	snapshot, problem := s.current()
	var all []inventory.Device
	if snapshot != nil {
		all = snapshot.Devices
	}
	text, state, site, role := fold(q.Get("q")), q.Get("state"), q.Get("site"), q.Get("role")
	type device = inventory.Device
	total, items, ok := list(q, all, func(d device) bool {
		return (text == "" || contains(d.Name, text) || contains(d.Hostname, text) || strings.Contains(d.IP, text)) &&
			(state == "" || state == "connected" && d.Connected || state == "offline" && !d.Connected || state == "missing" && d.Missing) &&
			(site == "" || slices.Contains(d.GatewayOf, site)) &&
			(role == "" || slices.Contains(d.Roles, role))
	}, map[string]func(a, b device) int{
		"name": func(a, b device) int { return cmp.Compare(fold(a.Name), fold(b.Name)) },
		// Those that are missing first.
		"state": func(a, b device) int {
			return cmp.Or(boolOrder(b.Missing, a.Missing), boolOrder(a.Connected, b.Connected))
		},
		"last_seen": func(a, b device) int { return a.LastSeen.Compare(b.LastSeen) },
		"version":   func(a, b device) int { return cmp.Compare(a.Version, b.Version) },
		"os":        func(a, b device) int { return cmp.Compare(a.OS, b.OS) },
	})
	if !ok || !slices.Contains([]string{"", "connected", "offline", "missing"}, state) {
		s.fail(w, http.StatusBadRequest, codeBadRequest, "unknown value in the query")
		return
	}
	s.reply(w, http.StatusOK, page[device]{newSource(snapshot, problem), total, items})
}

func (s *Server) sites(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	snapshot, problem := s.current()
	var all []inventory.Site
	if snapshot != nil {
		all = snapshot.Sites
	}
	text, state := fold(q.Get("q")), inventory.State(q.Get("state"))
	// The worst first.
	severity := []inventory.State{inventory.StateDown, inventory.StateDegraded, inventory.StateEmpty, inventory.StateUp}
	type site = inventory.Site
	total, items, ok := list(q, all, func(x site) bool {
		return (text == "" || contains(x.ID, text) || contains(x.Name, text)) && (state == "" || x.State == state)
	}, map[string]func(a, b site) int{
		"name": func(a, b site) int { return cmp.Compare(fold(a.Name), fold(b.Name)) },
		"state": func(a, b site) int {
			return cmp.Compare(slices.Index(severity, a.State), slices.Index(severity, b.State))
		},
	})
	if !ok || state != "" && !slices.Contains(severity, state) {
		s.fail(w, http.StatusBadRequest, codeBadRequest, "unknown value in the query")
		return
	}
	s.reply(w, http.StatusOK, page[site]{newSource(snapshot, problem), total, items})
}

func (s *Server) device(w http.ResponseWriter, r *http.Request) {
	snapshot, problem := s.current()
	id := r.PathValue("id")
	if snapshot != nil {
		if i := slices.IndexFunc(snapshot.Devices, func(d inventory.Device) bool { return d.ID == id }); i >= 0 {
			history, err := s.store.Connections(r.Context(), id, maxHistory)
			if err != nil {
				s.broken(w, r, err)
				return
			}
			device := snapshot.Devices[i]
			from, to := snapshot.DeviceAccess(device)
			s.reply(w, http.StatusOK, struct {
				Source  source                   `json:"source"`
				Device  inventory.Device         `json:"device"`
				Reaches []inventory.Rule         `json:"reaches"`
				Reached []inventory.Rule         `json:"reached_by"`
				History []store.ConnectionChange `json:"history"`
			}{newSource(snapshot, problem), device, from, to, history})
			return
		}
	}
	s.fail(w, http.StatusNotFound, codeNotFound, "there is no such device")
}

func (s *Server) site(w http.ResponseWriter, r *http.Request) {
	snapshot, problem := s.current()
	id := r.PathValue("id")
	if snapshot != nil {
		if i := slices.IndexFunc(snapshot.Sites, func(x inventory.Site) bool { return x.ID == id }); i >= 0 {
			s.reply(w, http.StatusOK, struct {
				Source source           `json:"source"`
				Site   inventory.Site   `json:"site"`
				Access []inventory.Rule `json:"access"`
			}{newSource(snapshot, problem), snapshot.Sites[i], snapshot.SiteAccess(id)})
			return
		}
	}
	s.fail(w, http.StatusNotFound, codeNotFound, "there is no such site")
}
