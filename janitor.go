package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Entry is one candidate directory found under the scan root.
type Entry struct {
	Path    string    `json:"path"`
	ModTime time.Time `json:"mod_time"`
	AgeSecs int64     `json:"age_seconds"`
	Size    int64     `json:"size_bytes"`
	Stale   bool      `json:"stale"`
}

// Options controls a single janitor pass.
type Options struct {
	Root   string
	TTL    time.Duration
	DryRun bool
	Now    time.Time
}

// ErrBadTTL reports a TTL that is missing, unparsable, or not positive.
var ErrBadTTL = errors.New("ttl must be a positive duration")

// ParseTTL accepts duration strings such as "24h", "90m", or "30s".
func ParseTTL(raw string) (time.Duration, error) {
	if raw == "" {
		return 0, ErrBadTTL
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("parse ttl %q: %w", raw, err)
	}
	if d <= 0 {
		return 0, ErrBadTTL
	}
	return d, nil
}

// Plan lists direct child directories of opts.Root and flags the stale ones.
func Plan(opts Options) ([]Entry, error) {
	root := filepath.Clean(opts.Root)
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", root)
	}
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	children, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(children))
	for _, child := range children {
		if !child.IsDir() {
			continue
		}
		full := filepath.Join(root, child.Name())
		fi, err := child.Info()
		if err != nil {
			continue
		}
		size, err := dirSize(full)
		if err != nil {
			size = 0
		}
		age := now.Sub(fi.ModTime())
		entries = append(entries, Entry{
			Path:    full,
			ModTime: fi.ModTime(),
			AgeSecs: int64(age.Seconds()),
			Size:    size,
			Stale:   age > opts.TTL,
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].ModTime.Before(entries[j].ModTime)
	})
	return entries, nil
}

// dirSize totals the regular files below root.
func dirSize(root string) (int64, error) {
	var total int64
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		total += info.Size()
		return nil
	})
	return total, err
}

// Apply deletes stale entries unless dryRun is set and reports the totals.
func Apply(entries []Entry, dryRun bool) (int, int64, error) {
	removed := 0
	var freed int64
	for _, e := range entries {
		if !e.Stale {
			continue
		}
		if !dryRun {
			if err := os.RemoveAll(e.Path); err != nil {
				return removed, freed, fmt.Errorf("remove %s: %w", e.Path, err)
			}
		}
		removed++
		freed += e.Size
	}
	return removed, freed, nil
}

// HumanBytes renders a byte count with a single unit suffix.
func HumanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}
