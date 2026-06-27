# tjanitor

Deletes stale directories under a temp root once they pass a TTL.

```
tjanitor /tmp --ttl 24h --dry-run
```

Tests: `go test ./...`
