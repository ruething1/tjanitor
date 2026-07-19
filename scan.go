package main

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ReadCandidates reads candidate paths from r, one per line. Blank lines and
// lines starting with # are skipped, duplicates collapse, and relative paths
// resolve against root.
func ReadCandidates(r io.Reader, root string) ([]string, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	seen := make(map[string]struct{})
	out := make([]string, 0, 16)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		path := line
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, path)
		}
		path = filepath.Clean(path)
		if _, ok := seen[path]; ok {
			continue
		}
		seen[path] = struct{}{}
		out = append(out, path)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// EntriesFromPaths stats each candidate and flags the stale ones.
func EntriesFromPaths(paths []string, ttl time.Duration, now time.Time) []Entry {
	entries := make([]Entry, 0, len(paths))
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() {
			continue
		}
		size, err := dirSize(path)
		if err != nil {
			size = 0
		}
		age := now.Sub(info.ModTime())
		entries = append(entries, Entry{
			Path:    path,
			ModTime: info.ModTime(),
			AgeSecs: int64(age.Seconds()),
			Size:    size,
			Stale:   age > ttl,
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].ModTime.Before(entries[j].ModTime)
	})
	return entries
}
