// Package prefs stores per-user settings (TTS engine, /enroll status) in a
// small JSON file so they survive restarts.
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

// User is one user's saved settings.
type User struct {
	Engine   string `json:"engine,omitempty"`   // "" = server default
	Voice    string `json:"voice,omitempty"`    // male | female, "" = server default
	Enrolled bool   `json:"enrolled,omitempty"` // read their voice-channel chat aloud
}

func (u User) empty() bool { return u == User{} }

// Store maps Discord user IDs to their settings.
type Store struct {
	path string

	mu    sync.Mutex
	users map[string]User
}

// Load opens the store at path, starting empty if the file does not exist.
func Load(path string) (*Store, error) {
	s := &Store{path: path, users: map[string]User{}}

	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read prefs: %w", err)
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse prefs %s: %w", path, err)
	}
	for id, v := range raw {
		var u User
		if err := json.Unmarshal(v, &u); err != nil {
			// Older files stored just the engine name as a string.
			var engine string
			if err2 := json.Unmarshal(v, &engine); err2 != nil {
				return nil, fmt.Errorf("parse prefs %s for %s: %w", path, id, err)
			}
			u.Engine = engine
		}
		s.users[id] = u
	}
	return s, nil
}

// Engine returns the user's engine, or "" if they have not chosen one.
func (s *Store) Engine(userID string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.users[userID].Engine
}

// SetEngine saves the user's engine. An empty engine clears the choice.
func (s *Store) SetEngine(userID, engine string) error {
	return s.update(userID, func(u *User) { u.Engine = engine })
}

// Voice returns the user's voice (male or female), or "" for the default.
func (s *Store) Voice(userID string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.users[userID].Voice
}

// SetVoice saves the user's voice. An empty voice clears the choice.
func (s *Store) SetVoice(userID, voice string) error {
	return s.update(userID, func(u *User) { u.Voice = voice })
}

// Enrolled reports whether the user's voice-channel chat messages are read aloud.
func (s *Store) Enrolled(userID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.users[userID].Enrolled
}

// SetEnrolled turns reading the user's voice-channel chat on or off.
func (s *Store) SetEnrolled(userID string, enrolled bool) error {
	return s.update(userID, func(u *User) { u.Enrolled = enrolled })
}

func (s *Store) update(userID string, change func(*User)) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	u := s.users[userID]
	change(&u)
	if u.empty() {
		delete(s.users, userID)
	} else {
		s.users[userID] = u
	}
	return s.save()
}

// save writes the file atomically (temp file + rename). Caller holds mu.
func (s *Store) save() error {
	data, err := json.MarshalIndent(s.users, "", "  ")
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
