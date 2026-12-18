# Contributing to ZeroLink-NAS

Thank you for your interest in contributing to **ZeroLink-NAS**!

## Engineering Guardrails

Before submitting a Pull Request, please make sure your changes uphold these core invariants:

1. **Zero HDD Wake-Ups**: Never add background timers or goroutines that traverse data volumes (`filepath.WalkDir`, `os.ReadDir`, `os.Stat` on user shares). All self-healing must inspect pure-memory `/proc/mounts` first, and directory/inode operations must be strictly on-demand.
2. **Zero External CDNs**: All frontend assets under `web/static/` must be 100% local and pass `TestEmbeddedStaticAssetsExistAndHaveZeroExternalCDN`.
3. **Strict Path Sandbox**: Every API path parameter must pass `Sandbox.ResolveExisting` or `Sandbox.ResolveTarget` before touching the filesystem.
4. **Data-Loss Prevention**: `SafeUnlink` must always verify `nlink >= 2`, protected master roots, and active bind-mount exclusions. Read-only bind mounts must roll back (`umount`) if `remount,ro,bind` fails.
5. **QTS Compatibility**: Shell scripts in `scripts/` and `packaging/qpkg/shared/` must remain POSIX `/bin/sh` BusyBox-compatible and pass `shellcheck`. Never modify QTS `autorun.sh`.
6. **Zero Privacy Leaks**: Use generic placeholders (`MainLibrary`, `Shared`, `MediaTV`, `/share/CACHEDEV1_DATA`) in all tests, configs, and docs. Never commit personal IPs, hostnames, private directory names, passwords, or tokens.

## Local Development Workflow

```bash
go vet ./...
go test -v -count=1 ./...
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o bin/zerolink ./cmd/zerolink
```
