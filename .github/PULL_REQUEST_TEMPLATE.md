## Summary

- What does this PR change?

## Checklist

- [ ] `go vet ./...` passes with zero warnings
- [ ] `go test -race ./...` passes on Linux (and `go test ./...` on Windows if applicable)
- [ ] No external CDN links introduced in `web/static/*`
- [ ] No background HDD-waking directory scans introduced
- [ ] No real IPs, personal NAS directory names, passwords, or tokens committed
