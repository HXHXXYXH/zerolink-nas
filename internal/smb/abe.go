package smb

import (
	"bufio"
	"os"
	"strings"
)

// ShareABEStatus summarizes the read-only Access-Based Share Enumeration status of one SMB share.
type ShareABEStatus struct {
	Name                   string `json:"name"`
	Path                   string `json:"path,omitempty"`
	AccessBasedShareEnum   bool   `json:"access_based_share_enum"`
	AccessBasedEnumInShare bool   `json:"access_based_enum_in_share"`
	ReadOnly               bool   `json:"read_only"`
	GuestOK                bool   `json:"guest_ok"`
	HasInvalidUsers        bool   `json:"has_invalid_users"`
}

// ABEReport is a strictly read-only audit of smb.conf for QNAP / Linux Samba stealth isolation.
type ABEReport struct {
	SMBConfPath         string           `json:"smb_conf_path"`
	Readable            bool             `json:"readable"`
	GlobalABEEnabled    bool             `json:"global_abe_enabled"`
	Shares              []ShareABEStatus `json:"shares"`
	Recommendations     []string         `json:"recommendations"`
	SuggestedSnippet    string           `json:"suggested_snippet"`
	SafeRestartCommand  string           `json:"safe_restart_command"`
}

// InspectABEFile reads smb.conf strictly read-only and evaluates ABE stealth isolation settings.
func InspectABEFile(smbConfPath string) ABEReport {
	rep := ABEReport{
		SMBConfPath: smbConfPath,
		Shares:      []ShareABEStatus{},
		SuggestedSnippet: "[global]\naccess based share enum = yes\n\n" +
			"# Per-share stealth example:\n" +
			"[Public]\naccess based share enum = yes\ninvalid users = \"guest\",\"tv\"\n",
		SafeRestartCommand: "cp /etc/config/smb.conf /etc/config/smb.conf.bak && testparm -s >/dev/null && sh /etc/init.d/smb.sh restart >/dev/null 2>&1 </dev/null",
	}
	raw, err := os.ReadFile(smbConfPath)
	if err != nil {
		rep.Readable = false
		rep.Recommendations = []string{
			"smb.conf is not readable in the current environment (normal on dev hosts or non-privileged Docker containers without read-only mount).",
			"To inspect live QTS SMB ABE settings, mount /etc/config/smb.conf read-only or run native QPKG.",
		}
		return rep
	}
	rep.Readable = true
	parsed := ParseSMBConf(string(raw))
	rep.GlobalABEEnabled = parsed.GlobalABEEnabled
	rep.Shares = parsed.Shares
	rep.Recommendations = parsed.Recommendations
	return rep
}

// ParseSMBConf parses Samba smb.conf content into a structured ABE audit report.
func ParseSMBConf(content string) ABEReport {
	rep := ABEReport{
		Readable: true,
		Shares:   []ShareABEStatus{},
	}

	type rawSection struct {
		name string
		kv   map[string]string
	}
	var sections []*rawSection
	var current *rawSection

	scanner := bufio.NewScanner(strings.NewReader(content))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			name := strings.TrimSpace(line[1 : len(line)-1])
			current = &rawSection{
				name: name,
				kv:   make(map[string]string),
			}
			sections = append(sections, current)
			continue
		}
		if current == nil {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(line[:eq]))
		v := strings.TrimSpace(line[eq+1:])
		current.kv[k] = v
	}

	for _, sec := range sections {
		if strings.EqualFold(sec.name, "global") {
			rep.GlobalABEEnabled = parseSambaBool(sec.kv["access based share enum"])
		}
	}

	missingABE := 0
	for _, sec := range sections {
		if strings.EqualFold(sec.name, "global") || strings.EqualFold(sec.name, "printers") || strings.EqualFold(sec.name, "print$") {
			continue
		}
		inShare := parseSambaBool(sec.kv["access based share enum"])
		effectiveABE := inShare || rep.GlobalABEEnabled
		if !effectiveABE {
			missingABE++
		}
		readOnly := parseSambaBool(sec.kv["read only"])
		if w, ok := sec.kv["writeable"]; ok && !parseSambaBool(w) {
			readOnly = true
		}
		if w, ok := sec.kv["writable"]; ok && !parseSambaBool(w) {
			readOnly = true
		}
		st := ShareABEStatus{
			Name:                   sec.name,
			Path:                   sec.kv["path"],
			AccessBasedShareEnum:   effectiveABE,
			AccessBasedEnumInShare: inShare,
			ReadOnly:               readOnly,
			GuestOK:                parseSambaBool(sec.kv["guest ok"]) || parseSambaBool(sec.kv["public"]),
			HasInvalidUsers:        strings.TrimSpace(sec.kv["invalid users"]) != "",
		}
		rep.Shares = append(rep.Shares, st)
	}

	if !rep.GlobalABEEnabled {
		rep.Recommendations = append(rep.Recommendations,
			"Enable `access based share enum = yes` under [global] so unauthorized shares stay hidden from restricted accounts (such as TV/guest users).")
	}
	if missingABE > 0 {
		rep.Recommendations = append(rep.Recommendations,
			"Some shares do not have ABE enabled; verify per-share permissions and `invalid users` for Public/home shares.")
	}
	if len(rep.Recommendations) == 0 {
		rep.Recommendations = append(rep.Recommendations,
			"SMB Access-Based Share Enumeration (ABE) is active across all discovered shares.")
	}

	return rep
}

func parseSambaBool(val string) bool {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "yes", "true", "1", "on":
		return true
	default:
		return false
	}
}
