package files

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// maxPinsPerUser bounds how many folders one account can pin.
const maxPinsPerUser = 50

// Pins stores each user's pinned folders (quick-access bookmarks) in one JSON
// file. Pinning only records a path; opening it still runs as the user, so a
// pin can never grant access to anything.
type Pins struct {
	path string
	mu   sync.Mutex
	data map[string][]string
}

// NewPins creates a store backed by the given file.
func NewPins(path string) *Pins {
	return &Pins{path: path, data: map[string][]string{}}
}

// Load reads the pinned folders from disk. A missing file, or the older
// single-list format that was shared by all users, yields an empty set.
func (p *Pins) Load() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.data = map[string][]string{}
	raw, err := os.ReadFile(p.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if len(raw) == 0 {
		return nil
	}
	var loaded map[string][]string
	if err := json.Unmarshal(raw, &loaded); err != nil {
		return nil
	}
	p.data = loaded
	return nil
}

// Get returns a copy of the user's pinned folders.
func (p *Pins) Get(username string) []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string{}, p.data[username]...)
}

// Add pins a folder for the user.
func (p *Pins) Add(username, path string) error {
	clean, err := cleanPin(path)
	if err != nil {
		return err
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	list := p.data[username]
	for _, existing := range list {
		if existing == clean {
			return nil
		}
	}
	if len(list) >= maxPinsPerUser {
		return invalid("you can pin at most %d folders", maxPinsPerUser)
	}
	next := append(append([]string{}, list...), clean)
	sort.Strings(next)
	return p.saveLocked(username, next)
}

// Remove unpins a folder for the user.
func (p *Pins) Remove(username, path string) error {
	clean, err := cleanPin(path)
	if err != nil {
		return err
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	next := []string{}
	for _, existing := range p.data[username] {
		if existing != clean {
			next = append(next, existing)
		}
	}
	return p.saveLocked(username, next)
}

func cleanPin(path string) (string, error) {
	if !filepath.IsAbs(path) || len(path) > 4096 {
		return "", invalid("path must be absolute")
	}
	return filepath.Clean(path), nil
}

// saveLocked writes the file with the user's new list, and only then adopts it
// in memory, so a failed write leaves the state unchanged.
func (p *Pins) saveLocked(username string, list []string) error {
	updated := make(map[string][]string, len(p.data)+1)
	for k, v := range p.data {
		updated[k] = v
	}
	if len(list) == 0 {
		delete(updated, username)
	} else {
		updated[username] = list
	}

	raw, err := json.MarshalIndent(updated, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p.path), 0755); err != nil {
		return err
	}
	tmp := p.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0600); err != nil {
		return err
	}
	if err := os.Rename(tmp, p.path); err != nil {
		return fmt.Errorf("saving pinned folders: %w", err)
	}
	p.data = updated
	return nil
}
