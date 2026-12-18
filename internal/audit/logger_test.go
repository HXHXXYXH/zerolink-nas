package audit

import (
	"path/filepath"
	"testing"
)

func TestAuditLoggerPersistenceAndOrdering(t *testing.T) {
	dir := t.TempDir()
	logFile := filepath.Join(dir, "audit.jsonl")

	l, err := NewLogger(logFile, 3)
	if err != nil {
		t.Fatal(err)
	}
	actions := []string{"ev1", "ev2", "ev3", "ev4"}
	for _, a := range actions {
		if err := l.Record(Event{Action: a, Status: "ok"}); err != nil {
			t.Fatal(err)
		}
	}

	recent := l.Recent(10)
	if len(recent) != 3 {
		t.Fatalf("expected capped ring len=3, got %d", len(recent))
	}
	if recent[0].Action != "ev4" || recent[1].Action != "ev3" || recent[2].Action != "ev2" {
		t.Fatalf("expected newest-first [ev4, ev3, ev2], got %+v", recent)
	}

	// Reload from JSONL file
	l2, err := NewLogger(logFile, 3)
	if err != nil {
		t.Fatal(err)
	}
	reloaded := l2.Recent(2)
	if len(reloaded) != 2 || reloaded[0].Action != "ev4" || reloaded[1].Action != "ev3" {
		t.Fatalf("unexpected reloaded events: %+v", reloaded)
	}
}
