package security

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

var (
	// ErrEmptyAllowlist indicates no roots were configured, failing closed.
	ErrEmptyAllowlist = errors.New("sandbox allowlist is empty: refusing filesystem access")
	// ErrPathNotAllowed indicates a path escapes all configured allowlist roots.
	ErrPathNotAllowed = errors.New("path is outside allowed sandbox roots")
	// ErrInvalidPath indicates malformed input such as empty path, NUL bytes, or relative path.
	ErrInvalidPath = errors.New("invalid filesystem path")
	// ErrPrivacyBlocked indicates a path matched the configured privacy blacklist.
	ErrPrivacyBlocked = errors.New("path matches privacy blacklist policy")
)

// Sandbox enforces strict realpath allowlisting and privacy blacklist checks.
type Sandbox struct {
	roots           []string
	protectedRoots  []string
	privacyPatterns []*regexp.Regexp
}

// NewSandbox builds a Sandbox from absolute allowlist roots, optional protected primary roots,
// and optional regex patterns for privacy-sensitive directories/files.
func NewSandbox(allowlistRoots, protectedRoots, privacyPatterns []string) (*Sandbox, error) {
	resolvedRoots := make([]string, 0, len(allowlistRoots))
	for _, r := range allowlistRoots {
		norm, err := normalizeExistingOrClean(r)
		if err != nil {
			return nil, fmt.Errorf("invalid allowlist root %q: %w", r, err)
		}
		resolvedRoots = append(resolvedRoots, norm)
	}

	resolvedProtected := make([]string, 0, len(protectedRoots))
	for _, r := range protectedRoots {
		norm, err := normalizeExistingOrClean(r)
		if err != nil {
			return nil, fmt.Errorf("invalid protected root %q: %w", r, err)
		}
		resolvedProtected = append(resolvedProtected, norm)
	}

	compiled := make([]*regexp.Regexp, 0, len(privacyPatterns))
	for _, pat := range privacyPatterns {
		if strings.TrimSpace(pat) == "" {
			continue
		}
		re, err := regexp.Compile(pat)
		if err != nil {
			return nil, fmt.Errorf("invalid privacy regex %q: %w", pat, err)
		}
		compiled = append(compiled, re)
	}

	return &Sandbox{
		roots:           resolvedRoots,
		protectedRoots:  resolvedProtected,
		privacyPatterns: compiled,
	}, nil
}

// Roots returns a copy of the normalized allowlist roots.
func (s *Sandbox) Roots() []string {
	out := make([]string, len(s.roots))
	copy(out, s.roots)
	return out
}

// ResolveExisting validates that rawPath exists, resolves all symlinks to its canonical realpath,
// and confirms the realpath resides within at least one configured allowlist root.
func (s *Sandbox) ResolveExisting(rawPath string) (string, error) {
	if len(s.roots) == 0 {
		return "", ErrEmptyAllowlist
	}
	cleaned, err := sanitizeInputPath(rawPath)
	if err != nil {
		return "", err
	}
	realPath, err := filepath.EvalSymlinks(cleaned)
	if err != nil {
		return "", fmt.Errorf("resolve path %q: %w", rawPath, err)
	}
	realPath = filepath.Clean(realPath)
	if !s.isWithinAny(realPath, s.roots) {
		return "", fmt.Errorf("%w: %s", ErrPathNotAllowed, rawPath)
	}
	return realPath, nil
}

// ResolveTarget validates a target path that may not exist yet (e.g., new hard-link destination
// or new bind-mount target directory). It resolves symlinks on the deepest existing ancestor
// and verifies both the resolved ancestor and final joined path stay strictly inside an allowlist root.
func (s *Sandbox) ResolveTarget(rawPath string) (string, error) {
	if len(s.roots) == 0 {
		return "", ErrEmptyAllowlist
	}
	cleaned, err := sanitizeInputPath(rawPath)
	if err != nil {
		return "", err
	}
	resolved, err := resolveDeepestAncestor(cleaned)
	if err != nil {
		return "", err
	}
	if !s.isWithinAny(resolved, s.roots) {
		return "", fmt.Errorf("%w: %s", ErrPathNotAllowed, rawPath)
	}
	return resolved, nil
}

// CheckPrivacy returns (true, matchedPattern) if any segment or normalized slash path
// matches a configured privacy blacklist regex.
func (s *Sandbox) CheckPrivacy(path string) (bool, string) {
	if len(s.privacyPatterns) == 0 {
		return false, ""
	}
	slashed := filepath.ToSlash(filepath.Clean(path))
	for _, re := range s.privacyPatterns {
		if re.MatchString(slashed) {
			return true, re.String()
		}
	}
	return false, ""
}

// IsProtectedSource returns true if the given resolved path lies inside any configured
// protected_source_roots (used by Inode Inspector SafeUnlink to prevent deleting master copies).
func (s *Sandbox) IsProtectedSource(resolvedPath string) bool {
	if len(s.protectedRoots) == 0 {
		return false
	}
	return s.isWithinAny(filepath.Clean(resolvedPath), s.protectedRoots)
}

func (s *Sandbox) isWithinAny(candidate string, roots []string) bool {
	for _, root := range roots {
		if isWithinRoot(candidate, root) {
			return true
		}
	}
	return false
}

// isWithinRoot performs a strict directory-boundary containment check.
// e.g., "/share/CACHEDEV1_DATA_EVIL" is NOT inside "/share/CACHEDEV1_DATA".
func isWithinRoot(candidate, root string) bool {
	cand := filepath.Clean(candidate)
	rt := filepath.Clean(root)

	if runtime.GOOS == "windows" {
		cand = strings.ToLower(cand)
		rt = strings.ToLower(rt)
	}

	if cand == rt {
		return true
	}

	sep := string(os.PathSeparator)
	prefix := rt
	if !strings.HasSuffix(prefix, sep) {
		prefix += sep
	}
	return strings.HasPrefix(cand, prefix)
}

func sanitizeInputPath(rawPath string) (string, error) {
	if strings.TrimSpace(rawPath) == "" {
		return "", fmt.Errorf("%w: empty path", ErrInvalidPath)
	}
	if strings.ContainsRune(rawPath, 0) {
		return "", fmt.Errorf("%w: contains NUL byte", ErrInvalidPath)
	}
	if !filepath.IsAbs(rawPath) {
		return "", fmt.Errorf("%w: must be absolute: %s", ErrInvalidPath, rawPath)
	}
	return filepath.Clean(rawPath), nil
}

func normalizeExistingOrClean(rawPath string) (string, error) {
	cleaned, err := sanitizeInputPath(rawPath)
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(cleaned); err == nil {
		return filepath.Clean(real), nil
	}
	return cleaned, nil
}

// resolveDeepestAncestor walks upwards until it finds an existing path, evaluates its symlinks,
// and re-attaches the non-existent tail components cleanly.
func resolveDeepestAncestor(cleaned string) (string, error) {
	if real, err := filepath.EvalSymlinks(cleaned); err == nil {
		return filepath.Clean(real), nil
	}

	var tail []string
	cur := cleaned
	for {
		parent := filepath.Dir(cur)
		base := filepath.Base(cur)
		if parent == cur {
			// Reached filesystem root without finding an existing path
			return cleaned, nil
		}
		tail = append(tail, base)
		cur = parent

		if _, err := os.Lstat(cur); err == nil {
			realBase, err := filepath.EvalSymlinks(cur)
			if err != nil {
				return "", fmt.Errorf("resolve ancestor %q: %w", cur, err)
			}
			// Reverse tail and join onto realBase
			parts := make([]string, 0, len(tail)+1)
			parts = append(parts, filepath.Clean(realBase))
			for i := len(tail) - 1; i >= 0; i-- {
				parts = append(parts, tail[i])
			}
			return filepath.Clean(filepath.Join(parts...)), nil
		}
	}
}
