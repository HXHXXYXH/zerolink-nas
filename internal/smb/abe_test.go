package smb

import (
	"strings"
	"testing"
)

func TestParseSMBConfABEStatus(t *testing.T) {
	sample := `
[global]
workgroup = WORKGROUP
access based share enum = yes

[MediaTV]
path = /share/CACHEDEV1_DATA/MediaTV
read only = yes
guest ok = no

[Public]
path = /share/CACHEDEV1_DATA/Public
invalid users = "guest","tv"
writeable = yes
`
	rep := ParseSMBConf(sample)
	if !rep.GlobalABEEnabled {
		t.Fatal("expected GlobalABEEnabled=true")
	}
	if len(rep.Shares) != 2 {
		t.Fatalf("expected 2 shares, got %d", len(rep.Shares))
	}
	if rep.Shares[0].Name != "MediaTV" || !rep.Shares[0].ReadOnly || !rep.Shares[0].AccessBasedShareEnum {
		t.Fatalf("unexpected MediaTV share status: %+v", rep.Shares[0])
	}
	if rep.Shares[1].Name != "Public" || !rep.Shares[1].HasInvalidUsers || rep.Shares[1].ReadOnly {
		t.Fatalf("unexpected Public share status: %+v", rep.Shares[1])
	}
}

func TestInspectABEFileMissingReturnsSafeGuidance(t *testing.T) {
	rep := InspectABEFile("/nonexistent/path/smb.conf")
	if rep.Readable {
		t.Fatal("expected Readable=false for nonexistent file")
	}
	if !strings.Contains(rep.SafeRestartCommand, "smb.sh restart >/dev/null 2>&1 </dev/null") {
		t.Fatalf("expected QTS safe restart command with stdio redirection, got %q", rep.SafeRestartCommand)
	}
}
