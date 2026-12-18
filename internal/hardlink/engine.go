package hardlink

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/HXHXXYXH/zerolink-nas/internal/audit"
	"github.com/HXHXXYXH/zerolink-nas/internal/fsutil"
	"github.com/HXHXXYXH/zerolink-nas/internal/security"
)

var (
	// ErrCrossDevice indicates source and target reside on different filesystems (st_dev mismatch).
	ErrCrossDevice = errors.New("cross-device hard link not permitted: source and target must be on the same volume (st_dev)")
	// ErrSymlinkSource indicates a symlink was passed as hard-link source.
	ErrSymlinkSource = errors.New("symlinks cannot be used as hard-link sources")
	// ErrTargetInsideSource indicates recursive hard-link target lies inside source directory.
	ErrTargetInsideSource = errors.New("target directory cannot be inside source directory")
)

// ConflictPolicy controls behavior when the planned destination file already exists.
type ConflictPolicy string

const (
	ConflictSkip               ConflictPolicy = "skip"
	ConflictRename             ConflictPolicy = "rename"
	ConflictOverwriteSameInode ConflictPolicy = "overwrite_same_inode"
)

// StructureMode controls how target file paths are laid out inside TargetDir.
type StructureMode string

const (
	StructureFlat         StructureMode = "flat"
	StructurePreserveTree StructureMode = "preserve_tree"
)

// CreateRequest describes a single or batch hard-link operation.
type CreateRequest struct {
	Sources         []string       `json:"sources"`
	TargetDir       string         `json:"target_dir"`
	BaseRoot        string         `json:"base_root,omitempty"` // optional anchor for preserve_tree
	DryRun          bool           `json:"dry_run"`
	ProtectReadOnly bool           `json:"protect_readonly"`
	ConflictPolicy  ConflictPolicy `json:"conflict_policy"`
	StructureMode   StructureMode  `json:"structure_mode"`
	ConfirmPrivacy  bool           `json:"confirm_privacy"`
	Actor           string         `json:"-"`
}

// ItemResult records the outcome (or dry-run plan) for a single file.
type ItemResult struct {
	SourcePath        string `json:"source_path"`
	TargetPath        string `json:"target_path,omitempty"`
	Size              int64  `json:"size,omitempty"`
	Inode             uint64 `json:"inode,omitempty"`
	DevID             uint64 `json:"dev_id,omitempty"`
	Status            string `json:"status"` // planned, created, skipped, idempotent, privacy_blocked, error
	ReadOnlyApplied   bool   `json:"readonly_applied,omitempty"`
	PrivacyMatched    string `json:"privacy_matched,omitempty"`
	Message           string `json:"message,omitempty"`
}

// CreateResponse aggregates outcomes for a batch hard-link request.
type CreateResponse struct {
	DryRun              bool         `json:"dry_run"`
	SameDevice          bool         `json:"same_device"`
	SourceDevID         uint64       `json:"source_dev_id,omitempty"`
	TargetDevID         uint64       `json:"target_dev_id,omitempty"`
	CreatedCount        int          `json:"created_count"`
	PlannedCount        int          `json:"planned_count"`
	SkippedCount        int          `json:"skipped_count"`
	ErrorCount          int          `json:"error_count"`
	NeedsPrivacyConfirm bool         `json:"needs_privacy_confirm"`
	ReadOnlyCaveat      string       `json:"readonly_caveat,omitempty"`
	Items               []ItemResult `json:"items"`
}

// DirEntry represents a single-level directory listing entry for Hard Link Studio.
type DirEntry struct {
	Name              string `json:"name"`
	Path              string `json:"path"`
	IsDir             bool   `json:"is_dir"`
	IsSymlink         bool   `json:"is_symlink"`
	Size              int64  `json:"size"`
	ModTime           string `json:"mod_time"`
	DevID             uint64 `json:"dev_id"`
	Inode             uint64 `json:"inode"`
	Nlink             uint64 `json:"nlink"`
	IsShared          bool   `json:"is_shared"`
	IsPrivacyFlagged  bool   `json:"is_privacy_flagged"`
	PrivacyPattern    string `json:"privacy_pattern,omitempty"`
	IsBindMountTarget bool   `json:"is_bind_mount_target"`
}

// Engine implements Engine B: same-volume POSIX Hard Link operations.
type Engine struct {
	sandbox *security.Sandbox
	stat    fsutil.StatProvider
	audit   *audit.Logger
}

// NewEngine creates a Hard Link engine bound to a path Sandbox.
func NewEngine(sandbox *security.Sandbox, stat fsutil.StatProvider, logger *audit.Logger) *Engine {
	if stat == nil {
		stat = fsutil.OSStatProvider{}
	}
	return &Engine{
		sandbox: sandbox,
		stat:    stat,
		audit:   logger,
	}
}

// ListDirectory performs a strictly single-level, on-demand directory listing (never recursive,
// preserving HDD hibernation when idle).
func (e *Engine) ListDirectory(dirPath string, activeBindTargets []string) ([]DirEntry, fsutil.FileMeta, error) {
	resolved, err := e.sandbox.ResolveExisting(dirPath)
	if err != nil {
		return nil, fsutil.FileMeta{}, err
	}
	dirMeta, err := e.stat.StatMeta(resolved)
	if err != nil {
		return nil, fsutil.FileMeta{}, fmt.Errorf("stat directory %q: %w", resolved, err)
	}
	if !dirMeta.IsDir {
		return nil, fsutil.FileMeta{}, fmt.Errorf("path %q is not a directory", resolved)
	}

	bindSet := make(map[string]struct{}, len(activeBindTargets))
	for _, bt := range activeBindTargets {
		if strings.TrimSpace(bt) == "" {
			continue
		}
		if r, err := e.sandbox.ResolveExisting(bt); err == nil {
			bindSet[normalizeKey(r)] = struct{}{}
		}
		bindSet[normalizeKey(bt)] = struct{}{}
	}

	entries, err := os.ReadDir(resolved)
	if err != nil {
		return nil, fsutil.FileMeta{}, fmt.Errorf("read directory %q: %w", resolved, err)
	}

	result := make([]DirEntry, 0, len(entries))
	for _, entry := range entries {
		full := filepath.Join(resolved, entry.Name())
		meta, err := e.stat.LstatMeta(full)
		if err != nil {
			continue // skip vanished/unreadable entry cleanly
		}
		privHit, privPat := e.sandbox.CheckPrivacy(full)
		_, isBindTarget := bindSet[normalizeKey(full)]
		result = append(result, DirEntry{
			Name:              entry.Name(),
			Path:              full,
			IsDir:             meta.IsDir,
			IsSymlink:         meta.IsSymlink,
			Size:              meta.Size,
			ModTime:           meta.ModTime.Format("2006-01-02T15:04:05Z"),
			DevID:             meta.DevID,
			Inode:             meta.Inode,
			Nlink:             meta.Nlink,
			IsShared:          !meta.IsDir && !meta.IsSymlink && meta.Nlink > 1,
			IsPrivacyFlagged:  privHit,
			PrivacyPattern:    privPat,
			IsBindMountTarget: isBindTarget,
		})
	}

	sort.Slice(result, func(i, j int) bool {
		if result[i].IsDir != result[j].IsDir {
			return result[i].IsDir
		}
		return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
	})

	return result, dirMeta, nil
}

// CheckSameDevice verifies whether two sandboxed paths reside on the same filesystem (st_dev).
func (e *Engine) CheckSameDevice(sourcePath, targetDir string) (same bool, srcDev uint64, dstDev uint64, err error) {
	resolvedSrc, err := e.sandbox.ResolveExisting(sourcePath)
	if err != nil {
		return false, 0, 0, err
	}
	resolvedDst, err := e.sandbox.ResolveTarget(targetDir)
	if err != nil {
		return false, 0, 0, err
	}
	srcMeta, err := e.stat.LstatMeta(resolvedSrc)
	if err != nil {
		return false, 0, 0, err
	}
	dstExisting, err := deepestExistingDir(resolvedDst)
	if err != nil {
		return false, 0, 0, err
	}
	dstMeta, err := e.stat.StatMeta(dstExisting)
	if err != nil {
		return false, 0, 0, err
	}
	return srcMeta.DevID == dstMeta.DevID, srcMeta.DevID, dstMeta.DevID, nil
}

// Create executes (or previews via DryRun) single, batch, or recursive directory hard linking.
func (e *Engine) Create(req CreateRequest) (*CreateResponse, error) {
	if len(req.Sources) == 0 {
		return nil, errors.New("at least one source path is required")
	}
	if req.ConflictPolicy == "" {
		req.ConflictPolicy = ConflictSkip
	}
	switch req.ConflictPolicy {
	case ConflictSkip, ConflictRename, ConflictOverwriteSameInode:
	default:
		return nil, fmt.Errorf("invalid conflict_policy %q", req.ConflictPolicy)
	}
	if req.StructureMode == "" {
		req.StructureMode = StructureFlat
	}
	switch req.StructureMode {
	case StructureFlat, StructurePreserveTree:
	default:
		return nil, fmt.Errorf("invalid structure_mode %q", req.StructureMode)
	}

	resolvedTargetDir, err := e.sandbox.ResolveTarget(req.TargetDir)
	if err != nil {
		return nil, fmt.Errorf("target_dir validation failed: %w", err)
	}

	// Ensure target directory is not an existing regular file.
	if info, statErr := os.Lstat(resolvedTargetDir); statErr == nil && !info.IsDir() {
		return nil, fmt.Errorf("target_dir %q exists and is not a directory", resolvedTargetDir)
	}

	dstExistingAncestor, err := deepestExistingDir(resolvedTargetDir)
	if err != nil {
		return nil, fmt.Errorf("locate existing target ancestor: %w", err)
	}
	dstMeta, err := e.stat.StatMeta(dstExistingAncestor)
	if err != nil {
		return nil, fmt.Errorf("stat target ancestor %q: %w", dstExistingAncestor, err)
	}

	var resolvedBaseRoot string
	if strings.TrimSpace(req.BaseRoot) != "" {
		resolvedBaseRoot, err = e.sandbox.ResolveExisting(req.BaseRoot)
		if err != nil {
			return nil, fmt.Errorf("base_root validation failed: %w", err)
		}
	}

	resp := &CreateResponse{
		DryRun:      req.DryRun,
		SameDevice:  true,
		TargetDevID: dstMeta.DevID,
		Items:       make([]ItemResult, 0, len(req.Sources)),
	}
	if req.ProtectReadOnly {
		resp.ReadOnlyCaveat = "chmod a-w updates permissions on the shared inode (source and link share the same mode bits); if the destination SMB share is already read-only, you may leave this off."
	}

	type fileTask struct {
		srcPath string
		relDst  string
		srcMeta fsutil.FileMeta
	}
	var tasks []fileTask

	for _, rawSrc := range req.Sources {
		resolvedSrc, err := e.sandbox.ResolveExisting(rawSrc)
		if err != nil {
			resp.Items = append(resp.Items, ItemResult{
				SourcePath: rawSrc,
				Status:     "error",
				Message:    err.Error(),
			})
			resp.ErrorCount++
			continue
		}

		srcMeta, err := e.stat.LstatMeta(resolvedSrc)
		if err != nil {
			resp.Items = append(resp.Items, ItemResult{
				SourcePath: resolvedSrc,
				Status:     "error",
				Message:    err.Error(),
			})
			resp.ErrorCount++
			continue
		}

		if resp.SourceDevID == 0 {
			resp.SourceDevID = srcMeta.DevID
		}

		if srcMeta.IsSymlink {
			resp.Items = append(resp.Items, ItemResult{
				SourcePath: resolvedSrc,
				Status:     "error",
				Message:    ErrSymlinkSource.Error(),
			})
			resp.ErrorCount++
			continue
		}

		if srcMeta.DevID != dstMeta.DevID {
			resp.SameDevice = false
			resp.Items = append(resp.Items, ItemResult{
				SourcePath: resolvedSrc,
				DevID:      srcMeta.DevID,
				Inode:      srcMeta.Inode,
				Status:     "error",
				Message:    fmt.Sprintf("%s (src_dev=%d, dst_dev=%d)", ErrCrossDevice.Error(), srcMeta.DevID, dstMeta.DevID),
			})
			resp.ErrorCount++
			continue
		}

		if hit, pat := e.sandbox.CheckPrivacy(resolvedSrc); hit && !req.ConfirmPrivacy {
			resp.NeedsPrivacyConfirm = true
			resp.Items = append(resp.Items, ItemResult{
				SourcePath:     resolvedSrc,
				Size:           srcMeta.Size,
				DevID:          srcMeta.DevID,
				Inode:          srcMeta.Inode,
				Status:         "privacy_blocked",
				PrivacyMatched: pat,
				Message:        "matched privacy blacklist; explicit confirmation required",
			})
			continue
		}

		if !srcMeta.IsDir {
			relDst := computeRelTarget(resolvedSrc, resolvedBaseRoot, req.StructureMode)
			tasks = append(tasks, fileTask{srcPath: resolvedSrc, relDst: relDst, srcMeta: srcMeta})
			continue
		}

		// Source is a directory: guard against linking a directory into itself.
		if isSameOrSubpath(resolvedTargetDir, resolvedSrc) {
			resp.Items = append(resp.Items, ItemResult{
				SourcePath: resolvedSrc,
				TargetPath: resolvedTargetDir,
				Status:     "error",
				Message:    ErrTargetInsideSource.Error(),
			})
			resp.ErrorCount++
			continue
		}

		// Expand directory recursively (cp -al semantics), strictly on demand.
		dirBaseName := filepath.Base(resolvedSrc)
		walkErr := filepath.WalkDir(resolvedSrc, func(walkPath string, d fs.DirEntry, wErr error) error {
			if wErr != nil {
				resp.Items = append(resp.Items, ItemResult{
					SourcePath: walkPath,
					Status:     "error",
					Message:    wErr.Error(),
				})
				resp.ErrorCount++
				return nil
			}
			if walkPath == resolvedSrc {
				return nil
			}

			// Check privacy blacklist on nested entries too.
			if hit, pat := e.sandbox.CheckPrivacy(walkPath); hit && !req.ConfirmPrivacy {
				resp.NeedsPrivacyConfirm = true
				resp.Items = append(resp.Items, ItemResult{
					SourcePath:     walkPath,
					Status:         "privacy_blocked",
					PrivacyMatched: pat,
					Message:        "nested path matched privacy blacklist; explicit confirmation required",
				})
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}

			meta, err := e.stat.LstatMeta(walkPath)
			if err != nil {
				resp.Items = append(resp.Items, ItemResult{
					SourcePath: walkPath,
					Status:     "error",
					Message:    err.Error(),
				})
				resp.ErrorCount++
				return nil
			}
			if meta.IsSymlink {
				resp.Items = append(resp.Items, ItemResult{
					SourcePath: walkPath,
					Status:     "skipped",
					Message:    "skipped symlink inside directory",
				})
				resp.SkippedCount++
				return nil
			}
			if meta.IsDir {
				if meta.DevID != dstMeta.DevID {
					resp.Items = append(resp.Items, ItemResult{
						SourcePath: walkPath,
						DevID:      meta.DevID,
						Status:     "skipped",
						Message:    "skipped nested mountpoint on different device",
					})
					resp.SkippedCount++
					return filepath.SkipDir
				}
				return nil
			}
			if meta.DevID != dstMeta.DevID {
				resp.SameDevice = false
				resp.Items = append(resp.Items, ItemResult{
					SourcePath: walkPath,
					DevID:      meta.DevID,
					Status:     "error",
					Message:    ErrCrossDevice.Error(),
				})
				resp.ErrorCount++
				return nil
			}

			var relDst string
			if req.StructureMode == StructureFlat {
				relDst = filepath.Base(walkPath)
			} else {
				relWithinDir, err := filepath.Rel(resolvedSrc, walkPath)
				if err != nil {
					relWithinDir = filepath.Base(walkPath)
				}
				relDst = filepath.Join(dirBaseName, relWithinDir)
			}
			tasks = append(tasks, fileTask{srcPath: walkPath, relDst: relDst, srcMeta: meta})
			return nil
		})
		if walkErr != nil {
			resp.Items = append(resp.Items, ItemResult{
				SourcePath: resolvedSrc,
				Status:     "error",
				Message:    walkErr.Error(),
			})
			resp.ErrorCount++
		}
	}

	// Execute or plan each collected regular file task.
	plannedTargets := make(map[string]struct{}, len(tasks))
	for _, t := range tasks {
		candidate := filepath.Join(resolvedTargetDir, t.relDst)
		resolvedCand, err := e.sandbox.ResolveTarget(candidate)
		if err != nil {
			resp.Items = append(resp.Items, ItemResult{
				SourcePath: t.srcPath,
				TargetPath: candidate,
				Status:     "error",
				Message:    err.Error(),
			})
			resp.ErrorCount++
			continue
		}

		item := e.processFileTask(t.srcPath, resolvedCand, t.srcMeta, req, plannedTargets)
		resp.Items = append(resp.Items, item)
		switch item.Status {
		case "created":
			resp.CreatedCount++
		case "planned":
			resp.PlannedCount++
		case "skipped", "idempotent":
			resp.SkippedCount++
		case "error":
			resp.ErrorCount++
		}
	}

	if e.audit != nil {
		status := "ok"
		if resp.ErrorCount > 0 {
			status = "warning"
		}
		if resp.NeedsPrivacyConfirm {
			status = "warning"
		}
		_ = e.audit.Record(audit.Event{
			Action:     "hardlink.create",
			Actor:      req.Actor,
			SourcePath: strings.Join(req.Sources, "; "),
			TargetPath: resolvedTargetDir,
			DryRun:     req.DryRun,
			Count:      resp.CreatedCount,
			Status:     status,
			Message: fmt.Sprintf("created=%d planned=%d skipped=%d errors=%d privacy_blocked=%v",
				resp.CreatedCount, resp.PlannedCount, resp.SkippedCount, resp.ErrorCount, resp.NeedsPrivacyConfirm),
		})
	}

	return resp, nil
}

func (e *Engine) processFileTask(
	srcPath, dstPath string,
	srcMeta fsutil.FileMeta,
	req CreateRequest,
	plannedTargets map[string]struct{},
) ItemResult {
	finalDst := dstPath
	_, alreadyPlanned := plannedTargets[normalizeKey(finalDst)]
	existingMeta, statErr := e.stat.LstatMeta(finalDst)
	exists := statErr == nil || alreadyPlanned

	if exists {
		switch req.ConflictPolicy {
		case ConflictSkip:
			return ItemResult{
				SourcePath: srcPath,
				TargetPath: finalDst,
				Size:       srcMeta.Size,
				DevID:      srcMeta.DevID,
				Inode:      srcMeta.Inode,
				Status:     "skipped",
				Message:    "target already exists (policy=skip)",
			}
		case ConflictOverwriteSameInode:
			if statErr == nil && existingMeta.DevID == srcMeta.DevID && existingMeta.Inode == srcMeta.Inode {
				roApplied := false
				if !req.DryRun && req.ProtectReadOnly {
					if err := fsutil.SetReadOnly(finalDst); err == nil {
						roApplied = true
					}
				}
				return ItemResult{
					SourcePath:      srcPath,
					TargetPath:      finalDst,
					Size:            srcMeta.Size,
					DevID:           srcMeta.DevID,
					Inode:           srcMeta.Inode,
					Status:          "idempotent",
					ReadOnlyApplied: roApplied,
					Message:         "target already hard-linked to the exact same inode",
				}
			}
			return ItemResult{
				SourcePath: srcPath,
				TargetPath: finalDst,
				Size:       srcMeta.Size,
				DevID:      srcMeta.DevID,
				Inode:      srcMeta.Inode,
				Status:     "error",
				Message:    "target exists with a different inode; refusing overwrite to prevent data loss",
			}
		case ConflictRename:
			var err error
			finalDst, err = nextAvailableName(finalDst, plannedTargets)
			if err != nil {
				return ItemResult{
					SourcePath: srcPath,
					TargetPath: dstPath,
					Status:     "error",
					Message:    err.Error(),
				}
			}
		}
	}

	plannedTargets[normalizeKey(finalDst)] = struct{}{}

	if req.DryRun {
		return ItemResult{
			SourcePath:      srcPath,
			TargetPath:      finalDst,
			Size:            srcMeta.Size,
			DevID:           srcMeta.DevID,
			Inode:           srcMeta.Inode,
			Status:          "planned",
			ReadOnlyApplied: req.ProtectReadOnly,
			Message:         "dry-run: ready to create hard link",
		}
	}

	if err := os.MkdirAll(filepath.Dir(finalDst), 0o755); err != nil {
		return ItemResult{
			SourcePath: srcPath,
			TargetPath: finalDst,
			Status:     "error",
			Message:    fmt.Sprintf("create parent dir: %v", err),
		}
	}

	if err := os.Link(srcPath, finalDst); err != nil {
		return ItemResult{
			SourcePath: srcPath,
			TargetPath: finalDst,
			Status:     "error",
			Message:    fmt.Sprintf("os.Link failed: %v", err),
		}
	}

	roApplied := false
	msg := "hard link created (0 extra bytes)"
	if req.ProtectReadOnly {
		if err := fsutil.SetReadOnly(finalDst); err != nil {
			msg = fmt.Sprintf("hard link created, but chmod a-w failed: %v", err)
		} else {
			roApplied = true
			msg = "hard link created with read-only protection (chmod a-w)"
		}
	}

	return ItemResult{
		SourcePath:      srcPath,
		TargetPath:      finalDst,
		Size:            srcMeta.Size,
		DevID:           srcMeta.DevID,
		Inode:           srcMeta.Inode,
		Status:          "created",
		ReadOnlyApplied: roApplied,
		Message:         msg,
	}
}

func computeRelTarget(resolvedSrc, resolvedBaseRoot string, mode StructureMode) string {
	if mode == StructurePreserveTree && resolvedBaseRoot != "" {
		if rel, err := filepath.Rel(resolvedBaseRoot, resolvedSrc); err == nil &&
			rel != "." && !strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel) {
			return rel
		}
	}
	return filepath.Base(resolvedSrc)
}

func nextAvailableName(path string, planned map[string]struct{}) (string, error) {
	dir := filepath.Dir(path)
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(filepath.Base(path), ext)
	for i := 1; i <= 9999; i++ {
		candidate := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", base, i, ext))
		if _, inPlan := planned[normalizeKey(candidate)]; inPlan {
			continue
		}
		if _, err := os.Lstat(candidate); os.IsNotExist(err) {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("could not allocate unique filename for %q", path)
}

func deepestExistingDir(path string) (string, error) {
	cur := filepath.Clean(path)
	for {
		info, err := os.Stat(cur)
		if err == nil {
			if info.IsDir() {
				return cur, nil
			}
			return filepath.Dir(cur), nil
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", fmt.Errorf("no existing ancestor directory for %q", path)
		}
		cur = parent
	}
}

func isSameOrSubpath(candidate, parent string) bool {
	c := normalizeKey(candidate)
	p := normalizeKey(parent)
	if c == p {
		return true
	}
	sep := string(os.PathSeparator)
	if !strings.HasSuffix(p, sep) {
		p += sep
	}
	return strings.HasPrefix(c, p)
}

func normalizeKey(p string) string {
	cleaned := filepath.Clean(p)
	if os.PathSeparator == '\\' {
		return strings.ToLower(cleaned)
	}
	return cleaned
}
