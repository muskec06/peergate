package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"filippo.io/age"

	"github.com/muskec06/peergate/internal/compose"
	"github.com/muskec06/peergate/internal/deploy"
)

// RestoreOptions describes a restore, or a check of a backup without one.
type RestoreOptions struct {
	File    string
	KeyFile string
	Dir     string // deployment directory to create
	Project string // Compose project name
	// Replace allows Restore to replace an existing deployment. It must be the
	// domain of that deployment.
	Replace string

	Docker compose.Docker   // nil means the docker command
	Now    func() time.Time // nil means time.Now
}

// Content is what a backup holds, as counted in a real database.
type Content struct {
	Manifest Manifest
	Peers    int
	// Replaced is where the files of a replaced deployment were moved to.
	Replaced string
}

// unpacked is a verified backup, decrypted into a private directory.
type unpacked struct {
	manifest Manifest
	dir      string
	files    map[string]string // part name to path
	unlock   func()            // while it is locked, a run is using dir
}

func (u unpacked) remove() {
	os.RemoveAll(u.dir)
	if u.unlock != nil {
		u.unlock()
	}
}

const unpackPattern = ".peergate-restore-*"

// verifyLabel marks a temporary database. Its value is the directory of the run.
const verifyLabel = "peergate.verify"

// abandoned tells whether dir belongs to a run that was killed.
func abandoned(dir string) bool {
	unlock, ok, err := deploy.TryLock(dir)
	if ok {
		unlock()
	}
	return ok && err == nil
}

// removeAbandoned deletes what killed runs have left: a copy of the network in a
// temporary database, and the decrypted files in parent. Docker may still be making
// that database, so the empty directory stays for an hour: by it the next look, for
// example at the end of this run, knows whose the database is.
func (o RestoreOptions) removeAbandoned(ctx context.Context, parent string) {
	var out strings.Builder
	// If this fails, so will the run itself.
	_ = o.Docker(ctx, nil, &out, "ps", "--all", "--filter=label="+verifyLabel, "--format={{.ID}} {{.State}} {{.Label \""+verifyLabel+"\"}}")
	for line := range strings.Lines(out.String()) {
		id, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
		state, dir, _ := strings.Cut(rest, " ")
		if state == "exited" || (filepath.IsAbs(dir) && abandoned(dir)) {
			_ = o.Docker(ctx, nil, io.Discard, "rm", "--force", "--volumes", id)
		}
	}
	dirs, _ := filepath.Glob(filepath.Join(parent, unpackPattern))
	for _, dir := range dirs {
		if !abandoned(dir) {
			continue
		}
		removeLeftovers(dir, "*")
		if st, err := os.Stat(dir); err == nil && time.Since(st.ModTime()) > time.Hour {
			os.Remove(dir)
		}
	}
}

// unpack decrypts the backup below parent. It returns only if everything in it
// is intact and has an expected name.
func unpack(file string, key age.Identity, parent string) (u unpacked, err error) {
	u.files = map[string]string{}
	if u.dir, err = os.MkdirTemp(parent, unpackPattern); err != nil { // mode 0700
		return u, err
	}
	defer func() {
		if err != nil {
			u.remove()
		}
	}()
	if u.unlock, _, err = deploy.TryLock(u.dir); err != nil {
		return u, err
	}
	u.manifest, err = Read(file, key, func(_ Manifest, p Part, r io.Reader) error {
		if !knownPart(p.Name) || u.files[p.Name] != "" {
			return errors.New("unexpected part")
		}
		path := filepath.Join(u.dir, fmt.Sprintf("%03d", len(u.files)))
		u.files[p.Name] = path
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, r)
		return errors.Join(err, f.Close())
	})
	if err != nil {
		return u, err
	}
	required := []string{volumeName}
	for _, db := range databases {
		required = append(required, dumpName(db))
	}
	for _, name := range deploy.RequiredFiles() {
		required = append(required, deployPrefix+name)
	}
	for _, name := range required {
		if u.files[name] == "" {
			return u, fmt.Errorf("the backup has no %s", name)
		}
	}
	return u, nil
}

func knownPart(name string) bool {
	if file, ok := strings.CutPrefix(name, deployPrefix); ok {
		return slices.Contains(deploy.RequiredFiles(), file) ||
			file == path.Join(deploy.CertDir, deploy.CertFile) || file == path.Join(deploy.CertDir, deploy.KeyFile)
	}
	return name == volumeName || slices.ContainsFunc(databases, func(db string) bool { return name == dumpName(db) })
}

func (o *RestoreOptions) defaults() {
	if o.Docker == nil {
		o.Docker = compose.Command
	}
	if o.Now == nil {
		o.Now = time.Now
	}
}

var postgresImage = regexp.MustCompile(`^postgres:[A-Za-z0-9._-]+(@sha256:[0-9a-f]{64})?$`)

// Verify proves that a backup can be restored: it loads the databases into a
// temporary PostgreSQL container without network and removes it again. Nothing
// else on the host is touched.
func Verify(ctx context.Context, o RestoreOptions) (Content, error) {
	o.defaults()
	key, err := LoadKey(o.KeyFile)
	if err != nil {
		return Content{}, err
	}
	o.removeAbandoned(ctx, os.TempDir())
	defer o.removeAbandoned(context.WithoutCancel(ctx), os.TempDir())
	u, err := unpack(o.File, key, os.TempDir())
	if err != nil {
		return Content{}, err
	}
	defer u.remove()
	return o.tryLoad(ctx, u)
}

// tryLoad loads a backup into a temporary container.
func (o RestoreOptions) tryLoad(ctx context.Context, u unpacked) (c Content, err error) {
	image := u.manifest.Images["postgres"]
	if !postgresImage.MatchString(image) {
		return c, fmt.Errorf("the backup names an unexpected PostgreSQL image %q", image)
	}
	var out strings.Builder
	err = o.Docker(ctx, nil, &out, "run", "--detach", "--network=none", "--label="+verifyLabel+"="+u.dir,
		"--env=POSTGRES_USER=netbird", "--env=POSTGRES_HOST_AUTH_METHOD=trust", image)
	if err != nil {
		return c, err
	}
	id := strings.TrimSpace(out.String())
	defer func() {
		// Also after an interrupt.
		rmErr := o.Docker(context.WithoutCancel(ctx), nil, io.Discard, "rm", "--force", "--volumes", id)
		err = errors.Join(err, rmErr)
	}()
	if err := o.waitForPostgres(ctx, id); err != nil {
		return c, err
	}
	for _, db := range databases[1:] { // the first one is made by the image
		if err := o.Docker(ctx, nil, io.Discard, "exec", id, "createdb", "--username=netbird", db); err != nil {
			return c, err
		}
	}
	return o.load(ctx, id, u, "")
}

func (o RestoreOptions) waitForPostgres(ctx context.Context, id string) error {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	for {
		// Over TCP: the temporary server that runs the init scripts has no TCP listener.
		err := o.Docker(ctx, nil, io.Discard, "exec", id, "pg_isready", "--quiet", "--host=127.0.0.1", "--username=netbird")
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("PostgreSQL did not start: %w", err)
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// load fills the three empty databases in container id, whose names may have a
// suffix, and looks at the result.
func (o RestoreOptions) load(ctx context.Context, id string, u unpacked, suffix string) (Content, error) {
	c := Content{Manifest: u.manifest}
	for _, db := range databases {
		f, err := os.Open(u.files[dumpName(db)])
		if err != nil {
			return c, err
		}
		err = o.Docker(ctx, f, io.Discard, "exec", "--interactive", id,
			"pg_restore", "--username=netbird", "--dbname="+db+suffix, "--exit-on-error", "--single-transaction", "--no-owner")
		f.Close()
		if err != nil {
			return c, fmt.Errorf("load database %s: %w", db, err)
		}
	}
	accounts, err := o.count(ctx, id, "netbird"+suffix, "accounts")
	if err != nil {
		return c, err
	}
	if accounts > 1 {
		return c, fmt.Errorf("the backup holds %d NetBird accounts, expected one", accounts)
	}
	if accounts == 0 {
		return c, errors.New("the backup holds no NetBird account: it was made before the first admin was created")
	}
	c.Peers, err = o.count(ctx, id, "netbird"+suffix, "peers")
	return c, err
}

func (o RestoreOptions) count(ctx context.Context, id, database, table string) (int, error) {
	var out strings.Builder
	err := o.Docker(ctx, nil, &out, "exec", id,
		"psql", "--username=netbird", "--dbname="+database, "--no-align", "--tuples-only", "--command=SELECT count(*) FROM "+table)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(out.String()))
}

// Restore rebuilds a deployment from a backup. NetBird itself is not started.
// If it fails after it began to write, it removes what it made.
func Restore(ctx context.Context, o RestoreOptions) (c Content, err error) {
	o.defaults()
	key, err := LoadKey(o.KeyFile)
	if err != nil {
		return c, err
	}
	o.Dir, err = filepath.Abs(o.Dir)
	if err != nil {
		return c, err
	}
	if _, err := os.Stat(o.Dir); err == nil {
		unlock, err := deploy.Lock(ctx, o.Dir)
		if err != nil {
			return c, err
		}
		defer unlock()
	}
	existing, err := o.existing(ctx)
	if err != nil {
		return c, err
	}
	if existing != "" && o.Replace == "" {
		return c, fmt.Errorf("there is a deployment already: %s. Restoring deletes its databases; to do that, add --replace with its domain", existing)
	}
	if err := os.MkdirAll(filepath.Dir(o.Dir), 0o755); err != nil {
		return c, err
	}
	o.removeAbandoned(ctx, filepath.Dir(o.Dir))
	defer o.removeAbandoned(context.WithoutCancel(ctx), filepath.Dir(o.Dir))
	u, err := unpack(o.File, key, filepath.Dir(o.Dir))
	if err != nil {
		return c, err
	}
	defer u.remove()
	// The other way round NetBird updates the data itself.
	if theirs, ours := imageVersion(u.manifest.Images["netbird-server"]), deploy.NetBirdVersion(); deploy.OlderVersion(ours, theirs) {
		return c, fmt.Errorf("the backup is from NetBird %s, but this peergate deploys %s; use the peergate version that made it, or a newer one", theirs, ours)
	}

	if existing != "" {
		domain := u.manifest.Domain // if only volumes are left
		if info, err := deploy.Load(o.Dir); err == nil {
			domain = info.Domain
		}
		if o.Replace != domain {
			return c, fmt.Errorf("--replace says %q, but the existing deployment is for %q", o.Replace, domain)
		}
		// Nothing is deleted before the backup has proven to work.
		if _, err = o.tryLoad(ctx, u); err != nil {
			return c, err
		}
		if c.Replaced, err = o.removeExisting(ctx); err != nil {
			return c, err
		}
	}
	replaced := c.Replaced

	// From here on everything in o.Dir and in the project is made by this run.
	defer func() {
		if err != nil {
			clean := context.WithoutCancel(ctx)
			rmErr := o.removeProject(clean)
			err = errors.Join(err, rmErr, os.RemoveAll(o.Dir))
		}
	}()
	if err := writeDeployment(o.Dir, u); err != nil {
		return c, err
	}
	if _, err := o.project().Compose(ctx, "up", "--detach", "--wait", "postgres"); err != nil {
		return c, err
	}
	postgres, err := o.project().One(ctx, "postgres", false)
	if err != nil {
		return c, err
	}
	if c, err = o.load(ctx, postgres.ID, u, ""); err != nil {
		return c, err
	}
	c.Replaced = replaced
	if err := o.fillVolume(ctx, u); err != nil {
		return c, err
	}
	if _, err := o.project().Compose(ctx, "stop", "postgres"); err != nil {
		return c, err
	}
	// It has the data now, also if it is a standby.
	return c, deploy.SaveActivation(o.Dir, true, o.Now())
}

// fillVolume unpacks the data volume. The container of NetBird is created for
// it, but not started.
func (o RestoreOptions) fillVolume(ctx context.Context, u unpacked) error {
	if _, err := o.project().Compose(ctx, "create", "netbird-server"); err != nil {
		return err
	}
	server, err := o.project().One(ctx, "netbird-server", true)
	if err != nil {
		return err
	}
	volume, err := os.Open(u.files[volumeName])
	if err != nil {
		return err
	}
	defer volume.Close()
	return o.Docker(ctx, volume, io.Discard, "cp", "--archive", "-", server.ID+":/var/lib")
}

// existing describes what a restore would replace, or returns "". A directory
// with anything but a deployment is an error, whatever the user allows.
func (o RestoreOptions) existing(ctx context.Context) (string, error) {
	var found []string
	entries, err := os.ReadDir(o.Dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	// Unfinished files of a killed run.
	entries = slices.DeleteFunc(entries, func(e fs.DirEntry) bool { return strings.HasPrefix(e.Name(), ".peergate-") })
	if len(entries) > 0 {
		info, err := deploy.Load(o.Dir)
		if a, decided, _ := deploy.LoadActivation(o.Dir); decided && a.Unfinished {
			found = append(found, "an interrupted restore in "+o.Dir)
		} else if err != nil {
			return "", fmt.Errorf("%s is not empty and %w", o.Dir, err)
		} else {
			found = append(found, fmt.Sprintf("%s for %s in %s", info.Role, info.Domain, o.Dir))
		}
	}
	containers, volumes, err := o.projectObjects(ctx)
	if err != nil {
		return "", err
	}
	if len(containers) > 0 {
		found = append(found, fmt.Sprintf("%d containers of project %s", len(containers), o.Project))
	}
	if len(volumes) > 0 {
		found = append(found, "volumes "+strings.Join(volumes, ", "))
	}
	return strings.Join(found, "; "), nil
}

func (o RestoreOptions) projectObjects(ctx context.Context) (containers, volumes []string, err error) {
	filter := "--filter=label=com.docker.compose.project=" + o.Project
	var c, v strings.Builder
	err = errors.Join(
		o.Docker(ctx, nil, &c, "ps", "--all", "--quiet", filter),
		o.Docker(ctx, nil, &v, "volume", "ls", "--quiet", filter))
	return strings.Fields(c.String()), strings.Fields(v.String()), err
}

// removeExisting moves the deployment directory aside, because it may hold files
// of the user, and deletes the containers and volumes of the project. In this
// order, or the timer for "peergate start" could make them again meanwhile.
func (o RestoreOptions) removeExisting(ctx context.Context) (movedTo string, err error) {
	if _, err := os.Stat(o.Dir); err == nil {
		movedTo = o.Dir + ".replaced-" + o.Now().UTC().Format(timeLayout)
		if err := os.Rename(o.Dir, movedTo); err != nil {
			return "", err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	return movedTo, o.removeProject(ctx)
}

// removeProject works by label, so it needs no Compose file. Networks stay;
// Compose uses them again.
func (o RestoreOptions) removeProject(ctx context.Context) error {
	containers, volumes, err := o.projectObjects(ctx)
	if err != nil {
		return err
	}
	if len(containers) > 0 {
		if err := o.Docker(ctx, nil, io.Discard, append([]string{"rm", "--force"}, containers...)...); err != nil {
			return err
		}
	}
	if len(volumes) > 0 {
		if err := o.Docker(ctx, nil, io.Discard, append([]string{"volume", "rm"}, volumes...)...); err != nil {
			return err
		}
	}
	return nil
}

func (o RestoreOptions) project() compose.Project {
	return compose.Project{Name: o.Project, Dir: o.Dir, Docker: o.Docker}
}

// writeDeployment makes the deployment of the backup in dir, which is empty or
// does not exist.
func writeDeployment(dir string, u unpacked) error {
	files := map[string][]byte{}
	for part, src := range u.files {
		name, ok := strings.CutPrefix(part, deployPrefix)
		if !ok {
			continue
		}
		data, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		files[name] = data
	}
	return deploy.Rebuild(dir, files)
}

// Suffixes of the databases while ReplaceData runs and of the ones it replaced.
const (
	incoming = "_incoming"
	replaced = "_replaced"
)

// ReplaceData loads a backup into the existing deployment in o.Dir, whose
// PostgreSQL runs and whose NetBird does not. The files of the deployment stay.
// The databases change in one moment at the end or not at all; the old ones are
// kept under other names until the next time.
func ReplaceData(ctx context.Context, o RestoreOptions) (c Content, err error) {
	o.defaults()
	key, err := LoadKey(o.KeyFile)
	if err != nil {
		return c, err
	}
	info, err := deploy.Load(o.Dir)
	if err != nil {
		return c, err
	}
	postgres, err := o.project().One(ctx, "postgres", false)
	if err != nil {
		return c, err
	}
	o.removeAbandoned(ctx, o.Dir)
	u, err := unpack(o.File, key, o.Dir)
	if err != nil {
		return c, err
	}
	defer u.remove()
	if u.manifest.Domain != info.Domain {
		return c, fmt.Errorf("the backup is for %s, this deployment for %s", u.manifest.Domain, info.Domain)
	}
	if err := o.checkVersion(ctx, u.manifest); err != nil {
		return c, err
	}
	same, err := deploy.SameSecrets(u.files[deployPrefix+deploy.SecretsName], filepath.Join(o.Dir, deploy.SecretsName))
	if err != nil {
		return c, err
	}
	if !same {
		return c, fmt.Errorf("this server has other secrets than the backup and could not read its data; it was not set up with the %s of the other server", deploy.SecretsName)
	}

	sql := func(ctx context.Context, statements ...string) error {
		args := []string{"exec", postgres.ID, "psql", "--username=netbird", "--dbname=postgres", "--quiet", "--set=ON_ERROR_STOP=1"}
		for _, s := range statements {
			args = append(args, "--command="+s)
		}
		return o.Docker(ctx, nil, io.Discard, args...)
	}
	// By force, because a pg_restore of a killed run may go on for a moment.
	dropAll := func(suffix string) (drop []string) {
		for _, db := range databases {
			drop = append(drop, "DROP DATABASE IF EXISTS "+db+suffix+" WITH (FORCE)")
		}
		return drop
	}
	prepare := dropAll(incoming)
	var swap []string
	for _, db := range databases {
		prepare = append(prepare, "CREATE DATABASE "+db+incoming)
		swap = append(swap,
			fmt.Sprintf("ALTER DATABASE %s RENAME TO %s", db, db+replaced),
			fmt.Sprintf("ALTER DATABASE %s RENAME TO %s", db+incoming, db))
	}
	defer func() {
		if err != nil {
			// They can be large, and a full disk may be the reason.
			_ = sql(context.WithoutCancel(ctx), dropAll(incoming)...)
		}
	}()
	if err := sql(ctx, prepare...); err != nil {
		return c, err
	}
	if c, err = o.load(ctx, postgres.ID, u, incoming); err != nil {
		return c, err
	}
	if err := o.fillVolume(ctx, u); err != nil {
		return c, err
	}
	// Only now the copies of the time before last go.
	if err := sql(ctx, dropAll(replaced)...); err != nil {
		return c, err
	}
	// One command string is one transaction.
	// PostgreSQL would go on after an interrupt, and nobody would know the result.
	return c, sql(context.WithoutCancel(ctx), strings.Join(swap, "; "))
}

// checkVersion refuses to give the data of a newer NetBird to an older one. The
// other way round NetBird updates the data itself.
func (o RestoreOptions) checkVersion(ctx context.Context, m Manifest) error {
	const service = "netbird-server"
	out, err := o.project().Compose(ctx, "config", "--images")
	if err != nil {
		return err
	}
	theirs := imageVersion(m.Images[service])
	for image := range strings.Lines(out) {
		image = strings.TrimSpace(image)
		name, _, _ := strings.Cut(image, ":")
		ours := imageVersion(image)
		if strings.HasSuffix(name, service) && deploy.OlderVersion(ours, theirs) {
			return fmt.Errorf("the backup is from NetBird %s, this server has %s; run \"peergate init --force\" here with the peergate version of the other server first", theirs, ours)
		}
	}
	return nil
}

// imageVersion returns the tag of an image without its digest.
func imageVersion(image string) string {
	image, _, _ = strings.Cut(image, "@")
	_, version, _ := strings.Cut(image, ":")
	return version
}
