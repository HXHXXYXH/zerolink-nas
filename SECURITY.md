# Security Policy

## Reporting a Vulnerability

ZeroLink-NAS manages filesystem links, bind mounts, and NAS path boundaries, so security is a first-class priority.

If you discover a security vulnerability (such as a sandbox traversal bypass, symlink escape, authentication flaw, or unintended writable mount exposure):

1. **Please do NOT open a public Issue with exploit details.**
2. Report it privately using GitHub **Security Advisories** (*Security → Report a vulnerability*) on this repository.
3. Include affected version, deployment mode (Docker / Native `.qpkg`), and reproduction steps with redacted paths.

## Built-In Security Boundaries

- **Authentication**: First-boot admin setup required; passwords hashed with Argon2id (`m=64MiB, t=3, p=4`), stored with `0600` permissions; `HttpOnly` + `SameSite=Lax` session cookies; per-IP failed login lockout.
- **Filesystem Sandbox**: Fail-closed empty allowlist; canonical `realpath` / symlink resolution checks on both existing paths and non-existent target ancestors; strict directory-boundary matching immune to sibling prefix collisions.
- **Least-Privilege Docker Mode**: Default `docker-compose.yml` drops all Linux capabilities and avoids `privileged: true` by delegating host namespace mounts to `scripts/zerolink-host-helper.sh`.
- **Safe Unlink**: Refuses to unlink any file with `nlink < 2`, inside protected source roots, or inside active bind mounts.
