package backup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Retention tells which backups to keep: everything from the last 24 hours, and
// the newest of each of the last Daily days, Weekly weeks and Monthly months
// that have one. All boundaries are in UTC.
type Retention struct {
	Daily, Weekly, Monthly int
}

// DefaultRetention is about half a year.
var DefaultRetention = Retention{Daily: 7, Weekly: 4, Monthly: 6}

func (r Retention) validate() error {
	if r.Daily < 1 || r.Weekly < 0 || r.Monthly < 0 {
		return errors.New("retention: keep at least 1 daily backup, and 0 or more weekly and monthly ones")
	}
	return nil
}

const (
	filePrefix = "peergate-backup-"
	fileSuffix = ".tar.age"
	timeLayout = "20060102T150405Z"
)

func fileName(domain string, t time.Time) string {
	return filePrefix + domain + "-" + t.UTC().Format(timeLayout) + fileSuffix
}

// parseName returns the time in the name of a backup of domain. It accepts
// only names that fileName makes.
func parseName(name, domain string) (time.Time, bool) {
	stamp, ok := strings.CutPrefix(name, filePrefix+domain+"-")
	if !ok {
		return time.Time{}, false
	}
	stamp, ok = strings.CutSuffix(stamp, fileSuffix)
	if !ok {
		return time.Time{}, false
	}
	t, err := time.Parse(timeLayout, stamp)
	return t, err == nil && fileName(domain, t) == name
}

// Created returns the time in the name of a backup of domain, if it is one.
func Created(name, domain string) (time.Time, bool) { return parseName(name, domain) }

// expired returns the times that r does not keep. The newest is always kept.
func (r Retention) expired(times []time.Time) []time.Time {
	times = slices.Clone(times)
	slices.SortFunc(times, func(a, b time.Time) int { return b.Compare(a) }) // newest first
	keep := map[time.Time]bool{}
	for _, t := range times {
		if times[0].Sub(t) < 24*time.Hour {
			keep[t] = true
		}
	}
	periods := []struct {
		count int
		key   func(time.Time) string
	}{
		{r.Daily, func(t time.Time) string { return t.Format(time.DateOnly) }},
		{r.Weekly, func(t time.Time) string { y, w := t.ISOWeek(); return fmt.Sprint(y, w) }},
		{r.Monthly, func(t time.Time) string { return t.Format("2006-01") }},
	}
	for _, p := range periods {
		seen := map[string]bool{}
		for _, t := range times {
			if k := p.key(t); !seen[k] && len(seen) < p.count {
				seen[k] = true
				keep[t] = true
			}
		}
	}
	return slices.DeleteFunc(times, func(t time.Time) bool { return keep[t] })
}

// prune deletes expired backups of domain in dir and returns their names.
// Files with any other name are left alone, and so is the backup made at
// current, which is not the newest by name if the clock was wrong before.
func prune(dir, domain string, r Retention, current time.Time) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var times []time.Time
	for _, e := range entries {
		if t, ok := parseName(e.Name(), domain); ok && e.Type().IsRegular() {
			times = append(times, t)
		}
	}
	var removed []string
	for _, t := range r.expired(times) {
		if t.Equal(current) {
			continue
		}
		name := fileName(domain, t)
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			return removed, err
		}
		removed = append(removed, name)
	}
	return removed, nil
}
