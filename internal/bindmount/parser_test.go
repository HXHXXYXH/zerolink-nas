package bindmount

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestMountsConfBackwardCompatRoundTrip(t *testing.T) {
	sample := `# Existing QNAP bind-mount config
/share/CACHEDEV1_DATA/Main/Movies|/share/CACHEDEV1_DATA/MediaTV/Movies
/share/CACHEDEV1_DATA/Main/学习资料|/share/CACHEDEV1_DATA/Shared/来自主库_只读/学习资料

# Custom comment preserved
#DISABLED# /share/CACHEDEV1_DATA/Main/Old|/share/CACHEDEV1_DATA/Shared/Old
`
	cf, err := ParseMountsConf(sample)
	if err != nil {
		t.Fatalf("ParseMountsConf failed: %v", err)
	}
	rules := cf.Rules()
	if len(rules) != 3 {
		t.Fatalf("expected 3 rules (2 enabled + 1 disabled), got %d", len(rules))
	}
	if !rules[0].Enabled || !rules[1].Enabled || rules[2].Enabled {
		t.Fatalf("unexpected enabled states: %+v", rules)
	}

	// Toggle rule 1 off
	if _, err := cf.SetEnabled(rules[0].ID, false); err != nil {
		t.Fatalf("SetEnabled failed: %v", err)
	}

	// Add a new rule
	added, err := cf.AddRule("/share/CACHEDEV1_DATA/Main/Software", "/share/CACHEDEV1_DATA/Shared/Software", true)
	if err != nil {
		t.Fatalf("AddRule failed: %v", err)
	}

	// Reject duplicate active target
	if _, err := cf.AddRule("/share/CACHEDEV1_DATA/Main/Other", "/share/CACHEDEV1_DATA/Shared/Software", true); err == nil {
		t.Fatal("expected error for duplicate active target")
	}

	// Atomic save & reload preserves comments, LF endings, and rule states
	confPath := filepath.Join(t.TempDir(), "mounts.conf")
	if err := cf.SaveAtomic(confPath); err != nil {
		t.Fatalf("SaveAtomic failed: %v", err)
	}
	serialized := cf.Serialize()
	if strings.Contains(serialized, "\r\n") {
		t.Fatal("mounts.conf must use LF line endings for QTS shell compatibility")
	}
	if !strings.Contains(serialized, "# Custom comment preserved") {
		t.Fatal("expected existing comments to be preserved")
	}

	reloaded, err := LoadMountsConf(confPath)
	if err != nil {
		t.Fatalf("LoadMountsConf failed: %v", err)
	}
	r2 := reloaded.Rules()
	if len(r2) != 4 {
		t.Fatalf("expected 4 rules after reload, got %d", len(r2))
	}
	if r2[0].Enabled {
		t.Fatal("expected first rule to remain disabled")
	}
	if r2[3].ID != added.ID || !r2[3].Enabled {
		t.Fatalf("expected newly added rule preserved: %+v", r2[3])
	}
}
