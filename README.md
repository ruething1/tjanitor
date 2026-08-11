# tjanitor

Deletes stale directories under a temp root once they pass a TTL. A dry run
prints the plan and touches nothing.

```
tjanitor /tmp --ttl 24h --dry-run
```

Output is one line per candidate with state, size, age, and path, then a
removed/freed summary. `--json` emits the same report as one object, and
`--from-stdin` reads candidate paths from a list instead of scanning the root.

Tests: `go test ./...`
