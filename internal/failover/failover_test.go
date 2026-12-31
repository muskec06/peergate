package failover

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/muskec06/peergate/internal/compose"
	"github.com/muskec06/peergate/internal/deploy"
)

const domain = "netbird.example.com"

var now = time.Date(2027, 1, 15, 3, 0, 0, 0, time.UTC)

// world is a fake of this host and of what answers on the network.
type world struct {
	running []string // services
	answers []string // addresses where NetBird answers
	badCert []string // the same, with a certificate that is not valid
	calls   []string // commands that change something
}

func (w *world) docker(_ context.Context, _ io.Reader, out io.Writer, args ...string) error {
	line := strings.Join(args, " ")
	if args[0] == "ps" {
		for _, s := range w.running {
			if strings.Contains(line, "service="+s+" ") {
				io.WriteString(out, s+" image\n")
			}
		}
		return nil
	}
	w.calls = append(w.calls, line)
	return nil
}

func (w *world) probe(_ context.Context, addr, _ string) error {
	if slices.Contains(w.answers, addr) {
		return nil
	}
	if slices.Contains(w.badCert, addr) {
		return certError{errors.New("expired")}
	}
	return errors.New("connection refused")
}

func server(t *testing.T, role deploy.Role, w *world) *Server {
	t.Helper()
	dir := t.TempDir()
	o := deploy.Options{Role: deploy.Primary, Domain: domain, Dir: dir, TLS: deploy.TLSFiles, Relays: []string{"r1.example.com", "r2.example.com"}}
	if _, err := deploy.Init(o); err != nil {
		t.Fatal(err)
	}
	if role == deploy.Standby {
		o.Role, o.SecretsFile, o.Dir = role, filepath.Join(dir, deploy.SecretsName), t.TempDir()
		if _, err := deploy.Init(o); err != nil {
			t.Fatal(err)
		}
	}
	s, err := Open(o.Dir, "test")
	if err != nil {
		t.Fatal(err)
	}
	s.Docker, s.Probe, s.Now = compose.Docker(w.docker), w.probe, func() time.Time { return now }
	return s
}

// A certificate that is not valid proves nothing: this server stays off, but it
// does not give the service away, and starts once nobody answers any more.
func TestStartBesideABadCertificate(t *testing.T) {
	w := world{badCert: []string{"r2.example.com:443"}}
	s := server(t, deploy.Primary, &w)
	if started, err := s.Start(t.Context(), StartOptions{IfDown: true}); started || err == nil || len(w.calls) > 0 {
		t.Errorf("started %v, calls %v, %v", started, w.calls, err)
	}
	if err := s.CheckReady(t.Context(), false); err == nil {
		t.Error("a failover was allowed")
	}
	w.badCert = nil
	if started, err := s.Start(t.Context(), StartOptions{IfDown: true}); !started || err != nil {
		t.Errorf("afterwards: started %v, %v", started, err)
	}
}

func TestStart(t *testing.T) {
	const (
		other   = "r2.example.com:443" // the other server, seen from the primary
		here    = "r1.example.com:443" // and the other way round
		service = "netbird-server"
	)
	yes, no := true, false
	cases := map[string]struct {
		role    deploy.Role
		decided *bool
		world   world
		options StartOptions
		started bool
		err     string // "" means none
	}{
		"primary, first start":        {role: deploy.Primary, started: true},
		"primary, started again":      {role: deploy.Primary, world: world{running: []string{service}, answers: []string{domain + ":443"}}, started: true},
		"timer, all is well":          {role: deploy.Primary, world: world{running: []string{service}, answers: []string{domain + ":443"}}, options: StartOptions{IfDown: true}},
		"timer, after a reboot":       {role: deploy.Primary, options: StartOptions{IfDown: true}, started: true},
		"old primary comes back":      {role: deploy.Primary, world: world{answers: []string{other}}, options: StartOptions{IfDown: true}, err: "not started"},
		"the same, by hand":           {role: deploy.Primary, world: world{answers: []string{other}}, err: "not started"},
		"the domain leads elsewhere":  {role: deploy.Primary, world: world{answers: []string{domain + ":443"}}, err: "not started"},
		"both run":                    {role: deploy.Primary, world: world{running: []string{service}, answers: []string{other}}, options: StartOptions{IfDown: true}, err: "TWO ACTIVE SERVERS"},
		"standby":                     {role: deploy.Standby, err: "not the active one"},
		"standby, timer":              {role: deploy.Standby, options: StartOptions{IfDown: true}},
		"standby, empty":              {role: deploy.Standby, options: StartOptions{Activate: true}, err: "never active"},
		"standby in service, reboot":  {role: deploy.Standby, decided: &yes, options: StartOptions{IfDown: true}, started: true},
		"standby back after failback": {role: deploy.Standby, decided: &yes, world: world{answers: []string{here}}, options: StartOptions{IfDown: true}, err: "not started"},
		"stopped":                     {role: deploy.Primary, decided: &no, err: "not the active one"},
		"stopped, timer":              {role: deploy.Primary, decided: &no, options: StartOptions{IfDown: true}},
		"stopped, taken back":         {role: deploy.Primary, decided: &no, options: StartOptions{Activate: true}, started: true},
		"taken back too late":         {role: deploy.Primary, decided: &no, world: world{answers: []string{other}}, options: StartOptions{Activate: true}, err: "not started"},
		"started around peergate":     {role: deploy.Primary, decided: &no, world: world{running: []string{service}}, options: StartOptions{IfDown: true}, err: "not the active one"},
	}
	for name, tc := range cases {
		s := server(t, tc.role, &tc.world)
		if tc.decided != nil {
			if err := deploy.SaveActivation(s.Dir, *tc.decided, now); err != nil {
				t.Fatal(err)
			}
		}
		started, err := s.Start(t.Context(), tc.options)
		if started != tc.started || (err == nil) != (tc.err == "") || (err != nil && !strings.Contains(err.Error(), tc.err)) {
			t.Errorf("%s: started %v, err %v", name, started, err)
		}
		if up := len(tc.world.calls) > 0; up != tc.started {
			t.Errorf("%s: calls %v", name, tc.world.calls)
		}
		stepsBack := tc.err == "not started"
		if a, _, err := deploy.LoadActivation(s.Dir); err != nil || (tc.started && !a.Active) || (stepsBack && a.Active) {
			t.Errorf("%s: activation %+v, err %v", name, a, err)
		}
	}
}

// The timer looks while a failover or a restore starts NetBird here: it did not run
// yet at the beginning, and at the end this server itself answers for the domain.
func TestStartWhileNetBirdStarts(t *testing.T) {
	for _, role := range []deploy.Role{deploy.Primary, deploy.Standby} {
		var w world
		s := server(t, role, &w)
		if err := deploy.SaveActivation(s.Dir, true, now); err != nil {
			t.Fatal(err)
		}
		s.Probe = func(ctx context.Context, addr, domain string) error {
			if addr == s.Info.OtherRelay()+":443" { // off, which takes some seconds
				w.running, w.answers = []string{"netbird-server"}, []string{domain + ":443"}
				return errors.New("timeout")
			}
			return w.probe(ctx, addr, domain)
		}
		if started, err := s.Start(t.Context(), StartOptions{IfDown: true}); started || err != nil || len(w.calls) > 0 {
			t.Errorf("%s: started %v, calls %v, %v", role, started, w.calls, err)
		}
		if a, _, err := deploy.LoadActivation(s.Dir); err != nil || !a.Active {
			t.Errorf("%s: the server took itself for the other one: %+v, %v", role, a, err)
		}
	}
}

// The old primary has booted and its timer looks for the other server, which takes
// seconds. "peergate stop" in this moment must have the last word.
func TestStopWhileTheTimerStarts(t *testing.T) {
	var w world
	s := server(t, deploy.Primary, &w)
	stopped := make(chan error, 1)
	var once sync.Once
	s.Probe = func(context.Context, string, string) error {
		once.Do(func() {
			go func() { stopped <- s.Stop(t.Context()) }()
			time.Sleep(300 * time.Millisecond) // it has decided, or is done already
		})
		return errors.New("timeout")
	}
	started, err := s.Start(t.Context(), StartOptions{IfDown: true})
	if started || err != nil || slices.ContainsFunc(w.calls, func(c string) bool { return strings.Contains(c, " up ") }) {
		t.Errorf("started %v, calls %v, %v", started, w.calls, err)
	}
	if err := <-stopped; err != nil {
		t.Error(err)
	}
	if a, _, err := deploy.LoadActivation(s.Dir); err != nil || a.Active {
		t.Errorf("active after a stop: %+v, %v", a, err)
	}
}

func TestOneAtATime(t *testing.T) {
	var w world
	s := server(t, deploy.Primary, &w)
	unlock, err := deploy.Lock(t.Context(), s.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if started, err := s.Start(t.Context(), StartOptions{IfDown: true}); started || err != nil || len(w.calls) > 0 {
		t.Errorf("the timer beside another command: started %v, calls %v, %v", started, w.calls, err)
	}
	short, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := s.Start(short, StartOptions{}); err == nil || !strings.Contains(err.Error(), "another peergate command") {
		t.Errorf("a person beside another command: %v", err)
	}
	unlock()
	if started, err := s.Start(t.Context(), StartOptions{IfDown: true}); !started || err != nil {
		t.Errorf("afterwards: started %v, %v", started, err)
	}
}

// The database may be empty: NetBird would begin a new network with it.
func TestUnfinishedRestore(t *testing.T) {
	var w world
	s := server(t, deploy.Primary, &w)
	if err := deploy.WriteFile(s.Dir, "activation.json", []byte(`{"active":false,"unfinished":true}`)); err != nil {
		t.Fatal(err)
	}
	if err := s.Stop(t.Context()); err != nil { // does not make it better
		t.Fatal(err)
	}
	for _, o := range []StartOptions{{}, {Activate: true}} {
		if started, err := s.Start(t.Context(), o); started || !errors.Is(err, errUnfinished) {
			t.Errorf("%+v: started %v, %v", o, started, err)
		}
	}
	if started, err := s.Start(t.Context(), StartOptions{IfDown: true}); started || err != nil {
		t.Errorf("timer: started %v, %v", started, err)
	}
	if _, err := s.Failover(t.Context(), Plan{}, "", true); !errors.Is(err, errUnfinished) {
		t.Errorf("failover: %v", err)
	}
	if len(w.calls) > 0 {
		t.Errorf("calls %v", w.calls)
	}
}

func TestStop(t *testing.T) {
	w := &world{running: []string{"netbird-server", "dashboard", "relay", "postgres", "traefik"}}
	s := server(t, deploy.Primary, w)
	if err := s.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(w.calls, []string{"stop netbird-server dashboard", "restart traefik"}) {
		t.Errorf("calls %v", w.calls)
	}
	if a, decided, err := deploy.LoadActivation(s.Dir); a.Active || !decided || err != nil || !a.Since.Equal(now) {
		t.Errorf("activation %+v, %v", a, err)
	}
	// Works when nothing runs, too: an old primary that came back.
	w.running, w.calls = nil, nil
	if err := s.Stop(t.Context()); err != nil || len(w.calls) != 0 {
		t.Errorf("err %v, calls %v", err, w.calls)
	}
}

func TestFailoverRefuses(t *testing.T) {
	cases := map[string]struct {
		world world
		isOff bool
		err   string
	}{
		"primary answers":         {world{answers: []string{"r1.example.com:443"}}, false, "other server is active"},
		"domain answers":          {world{answers: []string{domain + ":443"}}, false, "other server is active"},
		"active already":          {world{running: []string{"netbird-server"}}, true, "already"},
		"no key, nothing changed": {world{answers: []string{"r1.example.com:443"}}, true, "nothing has changed"},
	}
	for name, tc := range cases {
		s := server(t, deploy.Standby, &tc.world)
		_, err := s.Failover(t.Context(), Plan{Backup: "none"}, "none", tc.isOff)
		if err == nil || !strings.Contains(err.Error(), tc.err) {
			t.Errorf("%s: err = %v", name, err)
		}
		if a, _, err := deploy.LoadActivation(s.Dir); a.Active || err != nil {
			t.Errorf("%s: activation %+v, err %v", name, a, err)
		}
	}
}

// The message names the last reason, not only that the time is over, and says if
// NetBird is not there any more.
func TestNoAnswerSaysWhy(t *testing.T) {
	for _, tc := range []struct {
		running []string
		ended   bool
	}{{[]string{"netbird-server"}, false}, {nil, true}} {
		w := world{running: tc.running}
		s := server(t, deploy.Standby, &w)
		docker := s.Docker
		s.Docker = func(ctx context.Context, in io.Reader, out io.Writer, args ...string) error {
			if slices.Contains(args, "port") {
				io.WriteString(out, "127.0.0.1:443\n")
				return nil
			}
			return docker(ctx, in, out, args...)
		}
		s.StartTimeout = 50 * time.Millisecond
		_, _, err := s.waitForAPI(t.Context())
		if err == nil || !strings.Contains(err.Error(), "connection refused") || strings.Contains(err.Error(), "ended by itself") != tc.ended {
			t.Errorf("running %v: %v", tc.running, err)
		}
	}
}

// NetBird ends while it starts: it is started again, but not against a stop.
func TestNetBirdEndsWhileItStarts(t *testing.T) {
	for _, active := range []bool{true, false} {
		w := world{}
		s := server(t, deploy.Standby, &w)
		if err := deploy.SaveActivation(s.Dir, active, now); err != nil {
			t.Fatal(err)
		}
		s.Docker = func(ctx context.Context, in io.Reader, out io.Writer, args ...string) error {
			switch {
			case slices.Contains(args, "port"):
				io.WriteString(out, "127.0.0.1:443\n")
				return nil
			case slices.Contains(args, "up"):
				w.running, w.answers = []string{"netbird-server"}, []string{"127.0.0.1:443"}
			}
			return w.docker(ctx, in, out, args...)
		}
		s.StartTimeout = 3 * time.Second
		_, again, err := s.waitForAPI(t.Context())
		if active && (again != 1 || err != nil) || !active && (again != 0 || err == nil) {
			t.Errorf("active %v: started again %d times, %v", active, again, err)
		}
	}
}

func TestPlan(t *testing.T) {
	s := server(t, deploy.Standby, &world{})
	dir := t.TempDir()
	if _, err := s.Plan(dir, ""); err == nil {
		t.Error("no backups: no error")
	}
	const name = "peergate-backup-" + domain + "-20270115T010000Z.tar.age"
	if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"", filepath.Join(dir, name)} {
		if p, err := s.Plan(dir, file); err != nil || p.Backup != filepath.Join(dir, name) || p.Age != 2*time.Hour {
			t.Errorf("%q: plan %+v, err %v", file, p, err)
		}
	}
	for _, file := range []string{filepath.Join(dir, "x"), "peergate-backup-" + domain + "-20260115T010000Z.tar.age"} {
		if _, err := s.Plan("", file); err == nil {
			t.Errorf("%q: no error", file)
		}
	}
}

func TestProbe(t *testing.T) {
	answer := `{"setup_required":false}`
	var host, path string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, path = r.Host, r.URL.Path
		io.WriteString(w, answer)
	}))
	defer srv.Close()
	addr := srv.Listener.Addr().String()

	// The certificate of httptest is for example.com, by a CA nobody knows.
	var cert certError
	if err := probeHTTPS(t.Context(), addr, "example.com"); !errors.As(err, &cert) {
		t.Errorf("unknown CA: err = %v", err)
	}
	if host != "example.com" || path != "/api/instance" {
		t.Errorf("asked for %s%s", host, path)
	}
	for _, other := range []string{"404 page not found", "{}", "<html>"} {
		answer = other
		if err := probeHTTPS(t.Context(), addr, "example.com"); err == nil || errors.As(err, &cert) {
			t.Errorf("%q: err = %v", other, err)
		}
	}
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	free.Close()
	if err := probeHTTPS(t.Context(), free.Addr().String(), "example.com"); err == nil {
		t.Error("nobody there: no error")
	}
}
