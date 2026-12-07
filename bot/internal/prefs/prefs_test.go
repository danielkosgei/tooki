package prefs

import (
	"path/filepath"
	"testing"
)

func TestSetEngineSurvivesReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "prefs.json")

	s, err := Load(path)
	if err != nil {
		t.Fatalf("load empty: %v", err)
	}
	if got := s.Engine("u1"); got != "" {
		t.Fatalf("new store: got %q, want empty", got)
	}

	if err := s.SetEngine("u1", "piper"); err != nil {
		t.Fatalf("set: %v", err)
	}
	if err := s.SetEngine("u2", "edge"); err != nil {
		t.Fatalf("set: %v", err)
	}
	if err := s.SetEngine("u2", ""); err != nil {
		t.Fatalf("clear: %v", err)
	}

	again, err := Load(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if got := again.Engine("u1"); got != "piper" {
		t.Errorf("u1: got %q, want piper", got)
	}
	if got := again.Engine("u2"); got != "" {
		t.Errorf("u2: got %q, want cleared", got)
	}
}
