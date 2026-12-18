package hardlink

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/HXHXXYXH/zerolink-nas/internal/audit"
	"github.com/HXHXXYXH/zerolink-nas/internal/fsutil"
	"github.com/HXHXXYXH/zerolink-nas/internal/security"
)

var (
	// ErrLastRemainingLink prevents unlinking the sole surviving hard link (would delete the data).
	ErrLastRemainingLink = errors.New("refusing to unlink: nlink < 2 (this is the last remaining copy of the file)")
	// ErrProtectedSource prevents unlinking files inside configured protected master source roots.
	ErrProtectedSource = errors.New("refusing to unlink: path resides inside a protected primary source root")
	// ErrInsideBindMount prevents attempting to unlink inside an active read-only bind-mount view.
	ErrInsideBindMount = errors.New("refusing to unlink: path resides inside an active bind-mount target")
	// ErrInodeMismatch guards against TOCTOU races if a file was replaced between inspect and unlink.
	ErrInodeMismatch = errors.New("refusing to unlink: file inode/device changed since inspection")
)

// PeerLink describes one path pointing to the same physical inode.
type PeerLink struct {
	Path        string `json:"path"`
	IsSource    bool   `json:"is_source"`
	IsProtected bool   `json:"is_protected"`
	CanUnlink   bool   `json:"can_unlink"`
	Reason      string `json:"reason,omitempty"`
}

// InspectResult holds all discovered hard-link peers for a file's inode.
type InspectResult struct {
	SourcePath        string     `json:"source_path"`
	DevID             uint64     `json:"dev_id"`
	Inode             uint64     `json:"inode"`
	Size              int64      `json:"size"`
	Nlink             uint64     `json:"nlink"`
	ScannedRoots      []string   `json:"scanned_roots"`
	SkippedBindMounts []string   `json:"skipped_bind_mounts,omitempty"`
	Truncated         bool       `json:"truncated,omitempty"`
	Peers             []PeerLink `json:"peers"`
}

// UnlinkRequest specifies parameters for safely removing a secondary hard link.
type UnlinkRequest struct {
	TargetPath        string   `json:"target_path"`
	ExpectedDevID     uint64   `json:"expected_dev_id,omitempty"`
	ExpectedInode     uint64   `json:"expected_inode,omitempty"`
	ActiveBindTargets []string `json:"-"`
	Actor             string   `json:"-"`
}

// UnlinkResult reports the outcome of a safe unlink operation.
type UnlinkResult struct {
	UnlinkedPath   string `json:"unlinked_path"`
	RemainingNlink uint64 `json:"remaining_nlink"`
	Message        string `json:"message"`
}

// Inspector performs on-demand same-inode peer discovery and safe secondary-link removal.
type Inspector struct {
	sandbox    *security.Sandbox
	stat       fsutil.StatProvider
	audit      *audit.Logger
	maxEntries int
}

// NewInspector creates an Inode Inspector.
func NewInspector(sandbox *security.Sandbox, stat fsutil.StatProvider, logger *audit.Logger) *Inspector {
	if stat == nil {
		stat = fsutil.OSStatProvider{}
	}
	return &Inspector{
		sandbox:    sandbox,
		stat:       stat,
		audit:      logger,
		maxEntries: 500000,
	}
}

// Inspect finds all hard-link peers sharing the exact same (DevID, Inode) across searchRoots.
// Active bind-mount target subtrees are explicitly skipped so read-only bind-mount views are
// never confused with independent hard links.
func (ins *Inspector) Inspect(
	ctx context.Context,
	sourcePath string,
	searchRoots []string,
	activeBindTargets []string,
) (*InspectResult, error) {
	resolvedSrc, err := ins.sandbox.ResolveExisting(sourcePath)
	if err != nil {
		return nil, err
	}
	srcMeta, err := ins.stat.LstatMeta(resolvedSrc)
	if err != nil {
		return nil, fmt.Errorf("stat source %q: %w", resolvedSrc, err)
	}
	if srcMeta.IsDir {
		return nil, errors.New("inode inspection applies to regular files, not directories")
	}
	if srcMeta.IsSymlink {
		return nil, ErrSymlinkSource
	}

	res := &InspectResult{
		SourcePath:   resolvedSrc,
		DevID:        srcMeta.DevID,
		Inode:        srcMeta.Inode,
		Size:         srcMeta.Size,
		Nlink:        srcMeta.Nlink,
		ScannedRoots: []string{},
		Peers:        []PeerLink{},
	}

	seen := map[string]struct{}{
		normalizeKey(resolvedSrc): {},
	}
	res.Peers = append(res.Peers, ins.buildPeer(resolvedSrc, true, srcMeta.Nlink))

	// Fast path: if nlink <= 1, no other hard links exist — return immediately without spinning up disks.
	if srcMeta.Nlink <= 1 {
		return res, nil
	}

	if len(searchRoots) == 0 {
		searchRoots = ins.sandbox.Roots()
	}

	bindSet := make(map[string]string, len(activeBindTargets))
	for _, bt := range activeBindTargets {
		if resolvedBT, err := ins.sandbox.ResolveExisting(bt); err == nil {
			bindSet[normalizeKey(resolvedBT)] = resolvedBT
		} else if bt != "" {
			bindSet[normalizeKey(bt)] = filepath.Clean(bt)
		}
	}
	skippedBindSeen := make(map[string]struct{})
	visitedCount := 0

	for _, rawRoot := range searchRoots {
		resolvedRoot, err := ins.sandbox.ResolveExisting(rawRoot)
		if err != nil {
			continue
		}
		rootMeta, err := ins.stat.StatMeta(resolvedRoot)
		if err != nil || !rootMeta.IsDir || rootMeta.DevID != srcMeta.DevID {
			continue
		}
		res.ScannedRoots = append(res.ScannedRoots, resolvedRoot)

		walkErr := filepath.WalkDir(resolvedRoot, func(walkPath string, d fs.DirEntry, wErr error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if wErr != nil {
				return nil
			}
			visitedCount++
			if ins.maxEntries > 0 && visitedCount > ins.maxEntries {
				res.Truncated = true
				return fs.SkipAll
			}

			key := normalizeKey(walkPath)
			if d.IsDir() {
				if origBT, isBind := bindSet[key]; isBind {
					if _, logged := skippedBindSeen[key]; !logged {
						skippedBindSeen[key] = struct{}{}
						res.SkippedBindMounts = append(res.SkippedBindMounts, origBT)
					}
					return filepath.SkipDir
				}
				if walkPath != resolvedRoot {
					if dm, err := ins.stat.LstatMeta(walkPath); err == nil && dm.DevID != srcMeta.DevID {
						return filepath.SkipDir
					}
				}
				return nil
			}

			if _, dup := seen[key]; dup {
				return nil
			}
			meta, err := ins.stat.LstatMeta(walkPath)
			if err != nil || meta.IsSymlink || meta.IsDir {
				return nil
			}
			if meta.DevID == srcMeta.DevID && meta.Inode == srcMeta.Inode {
				seen[key] = struct{}{}
				res.Peers = append(res.Peers, ins.buildPeer(walkPath, false, srcMeta.Nlink))
				// Optimization: once we found all nlink peers, we can stop scanning early!
				if uint64(len(res.Peers)) >= srcMeta.Nlink {
					return fs.SkipAll
				}
			}
			return nil
		})
		if walkErr != nil && !errors.Is(walkErr, fs.SkipAll) {
			return nil, walkErr
		}
		if uint64(len(res.Peers)) >= srcMeta.Nlink || res.Truncated {
			break
		}
	}

	sort.Slice(res.Peers, func(i, j int) bool {
		if res.Peers[i].IsSource != res.Peers[j].IsSource {
			return res.Peers[i].IsSource
		}
		if res.Peers[i].IsProtected != res.Peers[j].IsProtected {
			return res.Peers[i].IsProtected
		}
		return res.Peers[i].Path < res.Peers[j].Path
	})

	return res, nil
}

func (ins *Inspector) buildPeer(path string, isSource bool, nlink uint64) PeerLink {
	isProtected := ins.sandbox.IsProtectedSource(path)
	canUnlink := nlink >= 2 && !isProtected
	reason := ""
	switch {
	case nlink < 2:
		reason = "sole remaining copy (nlink=1)"
	case isProtected:
		reason = "protected primary source root"
	}
	return PeerLink{
		Path:        path,
		IsSource:    isSource,
		IsProtected: isProtected,
		CanUnlink:   canUnlink,
		Reason:      reason,
	}
}

// SafeUnlink removes a secondary hard link ONLY after proving:
// 1. Path is inside Sandbox Allowlist;
// 2. Path is NOT inside any protected primary source root;
// 3. Path is NOT inside an active read-only bind-mount target;
// 4. Live Lstat confirms regular file, matching expected (DevID, Inode) if supplied, and Nlink >= 2.
func (ins *Inspector) SafeUnlink(req UnlinkRequest) (*UnlinkResult, error) {
	resolved, err := ins.sandbox.ResolveExisting(req.TargetPath)
	if err != nil {
		return nil, err
	}
	if ins.sandbox.IsProtectedSource(resolved) {
		return nil, fmt.Errorf("%w: %s", ErrProtectedSource, resolved)
	}
	for _, bt := range req.ActiveBindTargets {
		if bt == "" {
			continue
		}
		resolvedBT := filepath.Clean(bt)
		if r, err := ins.sandbox.ResolveExisting(bt); err == nil {
			resolvedBT = r
		}
		if isSameOrSubpath(resolved, resolvedBT) {
			return nil, fmt.Errorf("%w: %s", ErrInsideBindMount, resolved)
		}
	}

	meta, err := ins.stat.LstatMeta(resolved)
	if err != nil {
		return nil, fmt.Errorf("stat target %q: %w", resolved, err)
	}
	if meta.IsDir || meta.IsSymlink {
		return nil, errors.New("safe unlink only permits regular files")
	}
	if req.ExpectedDevID != 0 && meta.DevID != req.ExpectedDevID {
		return nil, fmt.Errorf("%w (expected dev=%d, got=%d)", ErrInodeMismatch, req.ExpectedDevID, meta.DevID)
	}
	if req.ExpectedInode != 0 && meta.Inode != req.ExpectedInode {
		return nil, fmt.Errorf("%w (expected inode=%d, got=%d)", ErrInodeMismatch, req.ExpectedInode, meta.Inode)
	}
	if meta.Nlink < 2 {
		return nil, fmt.Errorf("%w: %s (nlink=%d)", ErrLastRemainingLink, resolved, meta.Nlink)
	}

	if err := removeHardLinkFile(resolved); err != nil {
		if ins.audit != nil {
			_ = ins.audit.Record(audit.Event{
				Action:     "hardlink.unlink",
				Actor:      req.Actor,
				TargetPath: resolved,
				Status:     "error",
				Message:    err.Error(),
			})
		}
		return nil, fmt.Errorf("remove hard link %q: %w", resolved, err)
	}

	remaining := meta.Nlink - 1
	if ins.audit != nil {
		_ = ins.audit.Record(audit.Event{
			Action:     "hardlink.unlink",
			Actor:      req.Actor,
			TargetPath: resolved,
			Status:     "ok",
			Message:    fmt.Sprintf("unlinked secondary hard link (inode=%d, remaining_nlink=%d)", meta.Inode, remaining),
		})
	}

	return &UnlinkResult{
		UnlinkedPath:   resolved,
		RemainingNlink: remaining,
		Message:        "secondary hard link removed safely; original data preserved",
	}, nil
}

func removeHardLinkFile(path string) error {
	err := os.Remove(path)
	if err == nil {
		return nil
	}
	// On Windows NTFS, os.Remove rejects files with FILE_ATTRIBUTE_READONLY (e.g. after chmod a-w).
	// On Unix, unlink depends on parent directory permissions, not the file's mode bits.
	if os.PathSeparator == '\\' && os.IsPermission(err) {
		if chErr := fsutil.ClearReadOnly(path); chErr == nil {
			return os.Remove(path)
		}
	}
	return err
}
