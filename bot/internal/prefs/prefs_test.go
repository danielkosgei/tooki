package prefs

import (
	"os"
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

func TestEnrollKeepsEngine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prefs.json")
	s, _ := Load(path)

	if err := s.SetEngine("u1", "piper"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetEnrolled("u1", true); err != nil {
		t.Fatal(err)
	}

	again, err := Load(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if !again.Enrolled("u1") || again.Engine("u1") != "piper" {
		t.Fatalf("got enrolled=%v engine=%q, want true piper", again.Enrolled("u1"), again.Engine("u1"))
	}

	if err := again.SetEnrolled("u1", false); err != nil {
		t.Fatal(err)
	}
	if again.Enrolled("u1") || again.Engine("u1") != "piper" {
		t.Fatalf("unenroll changed engine or kept enrollment")
	}
}

func TestLoadsOldStringFormat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prefs.json")
	if err := os.WriteFile(path, []byte(`{"u1": "piper"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Load(path)
	if err != nil {
		t.Fatalf("load old format: %v", err)
	}
	if got := s.Engine("u1"); got != "piper" {
		t.Fatalf("got %q, want piper", got)
	}
}
