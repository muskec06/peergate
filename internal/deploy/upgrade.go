package deploy

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ImageChange is an image that an upgrade replaces.
type ImageChange struct{ Name, From, To string }

var imageLine = regexp.MustCompile(`(?m)^\s*image:\s*([^:\s]+):([^@\s]+)`)

func imageVersions(composeFile []byte) map[string]string {
	out := map[string]string{}
	for _, m := range imageLine.FindAllSubmatch(composeFile, -1) {
		out[string(m[1])] = string(m[2])
	}
	return out
}

// PlanUpgrade says what Upgrade would change in dir: the images and the rendered
// files. It fails if this peergate must not upgrade the deployment.
func PlanUpgrade(dir string) (images []ImageChange, files []string, err error) {
	images, changed, _, err := planUpgrade(dir)
	return images, changed, err
}

func planUpgrade(dir string) ([]ImageChange, []string, Options, error) {
	fail := func(err error) ([]ImageChange, []string, Options, error) { return nil, nil, Options{}, err }
	info, err := Load(dir)
	if err != nil {
		return fail(err)
	}
	o := Options{Role: info.Role, Domain: info.Domain, Dir: dir, TLS: info.TLS, ACMEEmail: info.ACMEEmail, Relays: info.Relays, Force: true}
	if err := o.validate(); err != nil {
		return fail(fmt.Errorf("%s: %w", infoName, err))
	}
	a, decided, err := LoadActivation(dir)
	if err != nil {
		return fail(err)
	}
	wanted, err := render(o, a.Active || (!decided && o.Role == Primary))
	if err != nil {
		return fail(err)
	}
	var files []string
	var composeFile []byte
	for _, name := range fileOrder {
		old, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return fail(err)
		}
		if name == "docker-compose.yml" {
			composeFile = old
		}
		if string(old) != string(wanted[name]) {
			files = append(files, name)
		}
	}
	var images []ImageChange
	old, now := imageVersions(composeFile), imageVersions(wanted["docker-compose.yml"])
	for name, to := range now {
		from, ok := old[name]
		if !ok || from == to {
			continue
		}
		switch name {
		case "netbirdio/netbird-server":
			if OlderVersion(to, from) {
				return fail(fmt.Errorf("the deployment runs NetBird %s and this peergate has %s; NetBird cannot go back with its data, use a restore", from, to))
			}
		case "postgres":
			if major(from) != major(to) {
				return fail(fmt.Errorf("PostgreSQL %s cannot read the data of %s; restore a backup into a new deployment instead", to, from))
			}
		}
		images = append(images, ImageChange{name, from, to})
	}
	slices.SortFunc(images, func(a, b ImageChange) int { return strings.Compare(a.Name, b.Name) })
	return images, files, o, nil
}

func major(version string) string {
	m, _, _ := strings.Cut(version, ".")
	return m
}

// Upgrade renders the deployment in dir with the versions of this peergate, with
// the choices that were made at init. The files it replaces are kept in the
// directory it returns. Nothing is started.
func Upgrade(dir string, now time.Time) (kept string, err error) {
	_, files, o, err := planUpgrade(dir)
	if err != nil || len(files) == 0 {
		return "", err
	}
	kept = filepath.Join(dir, "before-upgrade-"+now.UTC().Format("20060102T150405Z"))
	if err := os.Mkdir(kept, 0o700); err != nil {
		return "", err
	}
	for _, name := range files {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return kept, err
		}
		if err := WriteFile(kept, name, data); err != nil {
			return kept, err
		}
	}
	_, err = Init(o)
	return kept, err
}

// OlderVersion compares versions such as 0.86.0. What is not a version is not older.
func OlderVersion(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range min(len(x), len(y)) {
		m, errM := strconv.Atoi(x[i])
		n, errN := strconv.Atoi(y[i])
		if errM != nil || errN != nil {
			return false
		}
		if m != n {
			return m < n
		}
	}
	return false
}
