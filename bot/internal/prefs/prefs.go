// Package prefs stores each user's chosen TTS engine in a small JSON file so
// the choice survives restarts.
package prefs

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

// Store maps Discord user IDs to engine names.
type Store struct {
	path string

	mu      sync.Mutex
	engines map[string]string
}

// Load opens the store at path, starting empty if the file does not exist.
func Load(path string) (*Store, error) {
	s := &Store{path: path, engines: map[string]string{}}

	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read prefs: %w", err)
	}
	if err := json.Unmarshal(data, &s.engines); err != nil {
		return nil, fmt.Errorf("parse prefs %s: %w", path, err)
	}
	return s, nil
}

// Engine returns the user's engine, or "" if they have not chosen one.
func (s *Store) Engine(userID string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.engines[userID]
}

// SetEngine saves the user's engine. An empty engine clears the choice.
func (s *Store) SetEngine(userID, engine string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if engine == "" {
		delete(s.engines, userID)
	} else {
		s.engines[userID] = engine
	}
	return s.save()
}

// save writes the file atomically (temp file + rename). Caller holds mu.
func (s *Store) save() error {
	data, err := json.MarshalIndent(s.engines, "", "  ")
	if err != nil {
		return fmt.Errorf("encode prefs: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("create prefs dir: %w", err)
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write prefs: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return fmt.Errorf("save prefs: %w", err)
	}
	return nil
}
