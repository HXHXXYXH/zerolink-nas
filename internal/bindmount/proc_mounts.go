package bindmount

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

// MountState classifies a rule's real kernel mount status from /proc/mounts.
type MountState string

const (
	StateMountedRO MountState = "mounted_ro"
	StateWarningRW MountState = "warning_rw"
	StateUnmounted MountState = "unmounted"
)

// ProcMountEntry represents a single line in Linux /proc/mounts.
type ProcMountEntry struct {
	Device     string
	MountPoint string
	FSType     string
	Options    []string
	IsReadOnly bool
}

// ParseProcMounts parses Linux /proc/mounts content in pure memory (zero disk I/O).
// When multiple stacked mounts exist at the same mount point, the last entry wins.
func ParseProcMounts(content string) map[string]ProcMountEntry {
	result := make(map[string]ProcMountEntry)
	scanner := bufio.NewScanner(strings.NewReader(content))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		dev := unescapeProcMountPath(fields[0])
		mp := cleanLinuxMountPath(unescapeProcMountPath(fields[1]))
		fsType := fields[2]
		opts := strings.Split(fields[3], ",")

		isRO := false
		for _, opt := range opts {
			// Exact token check: "ro" matches read-only mount, while "errors=remount-ro" does NOT!
			if opt == "ro" {
				isRO = true
				break
			}
		}

		result[mp] = ProcMountEntry{
			Device:     dev,
			MountPoint: mp,
			FSType:     fsType,
			Options:    opts,
			IsReadOnly: isRO,
		}
	}
	return result
}

// ReadProcMounts reads /proc/mounts (pure kernel memory procfs; never wakes sleeping HDDs).
func ReadProcMounts(procMountsPath string) (map[string]ProcMountEntry, error) {
	if procMountsPath == "" {
		procMountsPath = "/proc/mounts"
	}
	raw, err := os.ReadFile(procMountsPath)
	if err != nil {
		return nil, err
	}
	return ParseProcMounts(string(raw)), nil
}

// EvaluateMountState compares a rule's target path against parsed /proc/mounts entries.
func EvaluateMountState(target string, mounts map[string]ProcMountEntry) (MountState, []string) {
	key := cleanLinuxMountPath(target)
	entry, ok := mounts[key]
	if !ok {
		return StateUnmounted, nil
	}
	if entry.IsReadOnly {
		return StateMountedRO, entry.Options
	}
	return StateWarningRW, entry.Options
}

// unescapeProcMountPath decodes octal escapes used by Linux kernel seq_mangle
// (e.g., \040 -> space, \011 -> tab, \012 -> newline, \134 -> backslash).
func unescapeProcMountPath(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) && isOctal(s[i+1]) && isOctal(s[i+2]) && isOctal(s[i+3]) {
			v, err := strconv.ParseUint(s[i+1:i+4], 8, 8)
			if err == nil {
				b.WriteByte(byte(v))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func isOctal(c byte) bool {
	return c >= '0' && c <= '7'
}

func cleanLinuxMountPath(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	for len(p) > 1 && strings.HasSuffix(p, "/") {
		p = strings.TrimSuffix(p, "/")
	}
	return p
}
