package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseTTLAcceptsDurations(t *testing.T) {
	got, err := ParseTTL("36h")
	if err != nil {
		t.Fatalf("ParseTTL returned %v", err)
	}
	if got != 36*time.Hour {
		t.Fatalf("want 36h, got %v", got)
	}
}

func TestParseTTLRejectsBadValues(t *testing.T) {
	for _, raw := range []string{"", "0s", "-5m", "soon"} {
		if _, err := ParseTTL(raw); err == nil {
			t.Fatalf("ParseTTL(%q) should fail", raw)
		}
	}
}

func TestPlanMarksOldDirectoriesStale(t *testing.T) {
	root := t.TempDir()
	old := filepath.Join(root, "session-old")
	fresh := filepath.Join(root, "session-fresh")
	for _, dir := range []string{old, fresh} {
		if err := os.MkdirAll(filepath.Join(dir, "cache"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(old, "cache", "blob"), []byte("0123456789"), 0o644); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	entries, err := Plan(Options{Root: root, TTL: 24 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("want 2 entries, got %d", len(entries))
	}
	if entries[0].Path != old || !entries[0].Stale {
		t.Fatalf("oldest entry should be the stale one: %+v", entries[0])
	}
	if entries[0].Size != 10 {
		t.Fatalf("want 10 bytes, got %d", entries[0].Size)
	}
	if entries[1].Stale {
		t.Fatalf("fresh directory flagged stale: %+v", entries[1])
	}
}

func TestApplyDryRunKeepsTree(t *testing.T) {
	root := t.TempDir()
	victim := filepath.Join(root, "stale")
	if err := os.MkdirAll(victim, 0o755); err != nil {
		t.Fatal(err)
	}
	entries := []Entry{{Path: victim, Size: 4, Stale: true}}
	removed, freed, err := Apply(entries, true)
	if err != nil {
		t.Fatal(err)
	}
	if removed != 1 || freed != 4 {
		t.Fatalf("want 1 entry and 4 bytes, got %d and %d", removed, freed)
	}
	if _, err := os.Stat(victim); err != nil {
		t.Fatalf("dry run removed the directory: %v", err)
	}
}

func TestReadCandidatesDedupesAndResolves(t *testing.T) {
	input := strings.Join([]string{"# comment", "", "alpha", "./alpha", "/abs/beta"}, "\n")
	paths, err := ReadCandidates(strings.NewReader(input), "/tmp/root")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/tmp/root/alpha", "/abs/beta"}
	if len(paths) != len(want) {
		t.Fatalf("want %v, got %v", want, paths)
	}
	for i := range want {
		if paths[i] != want[i] {
			t.Fatalf("want %v, got %v", want, paths)
		}
	}
}

func TestRunDryRunJSONReport(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "build-cache")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-72 * time.Hour)
	if err := os.Chtimes(target, past, past); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := run([]string{root, "--ttl", "24h", "--dry-run", "--json"}, &stdout, &stderr, strings.NewReader(""))
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "\"stale\": true") {
		t.Fatalf("report missing stale entry: %s", stdout.String())
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("dry run removed the directory: %v", err)
	}
}
