package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

type report struct {
	Root    string  `json:"root"`
	TTL     string  `json:"ttl"`
	DryRun  bool    `json:"dry_run"`
	Entries []Entry `json:"entries"`
	Removed int     `json:"removed"`
	Freed   int64   `json:"freed_bytes"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, os.Stdin))
}

func run(args []string, stdout, stderr io.Writer, stdin io.Reader) int {
	fs := flag.NewFlagSet("tjanitor", flag.ContinueOnError)
	fs.SetOutput(stderr)
	ttlRaw := fs.String("ttl", "24h", "minimum age before a directory is stale")
	dryRun := fs.Bool("dry-run", false, "print the plan without deleting")
	asJSON := fs.Bool("json", false, "emit a JSON report")
	fromStdin := fs.Bool("from-stdin", false, "read candidate paths from stdin")
	if err := fs.Parse(reorder(args)); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(stderr, "usage: tjanitor <root> --ttl 24h [--dry-run] [--json] [--from-stdin]")
		return 2
	}
	root := fs.Arg(0)
	ttl, err := ParseTTL(*ttlRaw)
	if err != nil {
		fmt.Fprintf(stderr, "tjanitor: %v\n", err)
		return 2
	}
	now := time.Now()
	var entries []Entry
	if *fromStdin {
		paths, readErr := ReadCandidates(stdin, root)
		if readErr != nil {
			fmt.Fprintf(stderr, "tjanitor: %v\n", readErr)
			return 1
		}
		entries = EntriesFromPaths(paths, ttl, now)
	} else {
		entries, err = Plan(Options{Root: root, TTL: ttl, DryRun: *dryRun, Now: now})
		if err != nil {
			fmt.Fprintf(stderr, "tjanitor: %v\n", err)
			return 1
		}
	}
	removed, freed, err := Apply(entries, *dryRun)
	if err != nil {
		fmt.Fprintf(stderr, "tjanitor: %v\n", err)
		return 1
	}
	rep := report{Root: root, TTL: ttl.String(), DryRun: *dryRun, Entries: entries, Removed: removed, Freed: freed}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(rep); err != nil {
			return 1
		}
		return 0
	}
	for _, e := range entries {
		mark := "keep"
		if e.Stale {
			mark = "stale"
		}
		fmt.Fprintf(stdout, "%-5s %-9s %7s  %s\n", mark, HumanBytes(e.Size), shortAge(e.AgeSecs), e.Path)
	}
	fmt.Fprintf(stdout, "%d removed, %s freed\n", removed, HumanBytes(freed))
	return 0
}

// reorder moves positional arguments behind the flags so the root can lead.
func reorder(args []string) []string {
	flags := make([]string, 0, len(args))
	positional := make([]string, 0, 2)
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			positional = append(positional, arg)
			continue
		}
		flags = append(flags, arg)
		if strings.Contains(arg, "=") || !takesValue(arg) {
			continue
		}
		if i+1 < len(args) {
			i++
			flags = append(flags, args[i])
		}
	}
	return append(flags, positional...)
}

func takesValue(arg string) bool {
	return arg == "-ttl" || arg == "--ttl"
}

// shortAge compresses a second count into a compact age label.
func shortAge(seconds int64) string {
	if seconds < 60 {
		return fmt.Sprintf("%ds", seconds)
	}
	minutes := seconds / 60
	if minutes < 60 {
		return fmt.Sprintf("%dm", minutes)
	}
	hours := minutes / 60
	if hours < 48 {
		return fmt.Sprintf("%dh%dm", hours, minutes%60)
	}
	days := hours / 24
	return fmt.Sprintf("%dd%dh", days, hours%24)
}
