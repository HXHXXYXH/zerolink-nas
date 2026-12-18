package bindmount

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const disabledPrefix = "#DISABLED#"

// Rule represents a single read-only bind-mount entry in mounts.conf.
type Rule struct {
	ID      string `json:"id"`
	Source  string `json:"source"`
	Target  string `json:"target"`
	Enabled bool   `json:"enabled"`
	LineNo  int    `json:"line_no,omitempty"`
}

// confLine preserves raw comments and blank lines for lossless round-trip serialization.
type confLine struct {
	isRule bool
	raw    string
	rule   Rule
}

// ConfFile represents a parsed mounts.conf file (100% compatible with QNAP/Linux bind-mount scripts).
type ConfFile struct {
	lines []confLine
}

// ComputeRuleID produces a deterministic 12-hex-char identifier for a (source, target) pair.
func ComputeRuleID(src, dst string) string {
	h := sha256.Sum256([]byte(strings.TrimSpace(src) + "|" + strings.TrimSpace(dst)))
	return hex.EncodeToString(h[:6])
}

// ParseMountsConf parses mounts.conf text.
// Active rules follow `SRC|DST`. Disabled rules follow `#DISABLED# SRC|DST` so legacy
// shell scripts naturally skip them as comments while ZeroLink-NAS
// preserves them for one-click re-enabling.
func ParseMountsConf(content string) (*ConfFile, error) {
	cf := &ConfFile{}
	scanner := bufio.NewScanner(strings.NewReader(content))
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		raw := strings.TrimRight(scanner.Text(), "\r")
		trimmed := strings.TrimSpace(raw)

		if trimmed == "" {
			cf.lines = append(cf.lines, confLine{raw: raw})
			continue
		}

		if strings.HasPrefix(trimmed, disabledPrefix) {
			rest := strings.TrimSpace(strings.TrimPrefix(trimmed, disabledPrefix))
			src, dst, ok := splitRulePair(rest)
			if ok {
				cf.lines = append(cf.lines, confLine{
					isRule: true,
					rule: Rule{
						ID:      ComputeRuleID(src, dst),
						Source:  src,
						Target:  dst,
						Enabled: false,
						LineNo:  lineNo,
					},
				})
				continue
			}
			// Malformed disabled comment -> preserve as comment
			cf.lines = append(cf.lines, confLine{raw: raw})
			continue
		}

		if strings.HasPrefix(trimmed, "#") {
			cf.lines = append(cf.lines, confLine{raw: raw})
			continue
		}

		src, dst, ok := splitRulePair(trimmed)
		if !ok {
			return nil, fmt.Errorf("mounts.conf line %d: invalid rule syntax %q (expected SOURCE|TARGET)", lineNo, trimmed)
		}
		cf.lines = append(cf.lines, confLine{
			isRule: true,
			rule: Rule{
				ID:      ComputeRuleID(src, dst),
				Source:  src,
				Target:  dst,
				Enabled: true,
				LineNo:  lineNo,
			},
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return cf, nil
}

// LoadMountsConf reads and parses mounts.conf from disk. If missing, returns an empty ConfFile.
func LoadMountsConf(path string) (*ConfFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &ConfFile{
				lines: []confLine{
					{raw: "# ZeroLink-NAS mounts.conf (format: SOURCE|TARGET)"},
				},
			}, nil
		}
		return nil, fmt.Errorf("read mounts.conf %q: %w", path, err)
	}
	return ParseMountsConf(string(raw))
}

// Rules returns a copy of all parsed rules (both enabled and disabled).
func (cf *ConfFile) Rules() []Rule {
	out := make([]Rule, 0)
	for _, l := range cf.lines {
		if l.isRule {
			out = append(out, l.rule)
		}
	}
	return out
}

// AddRule appends a new rule if no rule with the same ID already exists.
func (cf *ConfFile) AddRule(src, dst string, enabled bool) (Rule, error) {
	src = strings.TrimSpace(src)
	dst = strings.TrimSpace(dst)
	if src == "" || dst == "" || strings.Contains(src, "|") || strings.Contains(dst, "|") {
		return Rule{}, errors.New("source and target must be non-empty and must not contain '|'")
	}
	id := ComputeRuleID(src, dst)
	for _, l := range cf.lines {
		if !l.isRule {
			continue
		}
		if l.rule.ID == id {
			return Rule{}, fmt.Errorf("rule already exists for %s -> %s", src, dst)
		}
		if enabled && l.rule.Enabled && l.rule.Target == dst {
			return Rule{}, fmt.Errorf("duplicate active target mountpoint: %s", dst)
		}
	}
	rule := Rule{
		ID:      id,
		Source:  src,
		Target:  dst,
		Enabled: enabled,
	}
	cf.lines = append(cf.lines, confLine{isRule: true, rule: rule})
	return rule, nil
}

// SetEnabled toggles a rule's enabled state by ID.
func (cf *ConfFile) SetEnabled(id string, enabled bool) (Rule, error) {
	idx := -1
	for i, l := range cf.lines {
		if l.isRule && l.rule.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return Rule{}, fmt.Errorf("rule %q not found", id)
	}
	if enabled {
		target := cf.lines[idx].rule.Target
		for i, l := range cf.lines {
			if i != idx && l.isRule && l.rule.Enabled && l.rule.Target == target {
				return Rule{}, fmt.Errorf("cannot enable: another active rule already targets %s", target)
			}
		}
	}
	cf.lines[idx].rule.Enabled = enabled
	return cf.lines[idx].rule, nil
}

// RemoveRule deletes a rule by ID and returns the removed Rule.
func (cf *ConfFile) RemoveRule(id string) (Rule, error) {
	for i, l := range cf.lines {
		if l.isRule && l.rule.ID == id {
			removed := l.rule
			cf.lines = append(cf.lines[:i], cf.lines[i+1:]...)
			return removed, nil
		}
	}
	return Rule{}, fmt.Errorf("rule %q not found", id)
}

// Serialize formats the ConfFile back to LF-delimited text compatible with Linux/QTS shell scripts.
func (cf *ConfFile) Serialize() string {
	var b strings.Builder
	for _, l := range cf.lines {
		if !l.isRule {
			b.WriteString(l.raw)
			b.WriteByte('\n')
			continue
		}
		if l.rule.Enabled {
			b.WriteString(l.rule.Source)
			b.WriteByte('|')
			b.WriteString(l.rule.Target)
			b.WriteByte('\n')
		} else {
			b.WriteString(disabledPrefix)
			b.WriteByte(' ')
			b.WriteString(l.rule.Source)
			b.WriteByte('|')
			b.WriteString(l.rule.Target)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// SaveAtomic writes mounts.conf atomically with LF line endings so shell scripts on QTS
// never encounter Windows CRLF issues or half-written configs.
func (cf *ConfFile) SaveAtomic(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create mounts.conf dir: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".mounts.conf-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp mounts.conf: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.WriteString(cf.Serialize()); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func splitRulePair(s string) (string, string, bool) {
	parts := strings.Split(s, "|")
	if len(parts) != 2 {
		return "", "", false
	}
	src := strings.TrimSpace(parts[0])
	dst := strings.TrimSpace(parts[1])
	if src == "" || dst == "" {
		return "", "", false
	}
	return src, dst, true
}
