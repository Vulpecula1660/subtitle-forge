package keys

import (
	"fmt"
	"sync"
	"time"

	"github.com/Vulpecula1660/subtitle-forge/internal/api"
)

// Manager handles API key rotation and lifecycle, thread-safe.
type Manager struct {
	mu       sync.Mutex
	keys     []KeyEntry
	current  int // index of current key in round-robin
	filePath string
}

// NewManager creates a key manager, loading keys from disk.
func NewManager(filePath string) (*Manager, error) {
	keys, err := LoadKeys(filePath)
	if err != nil {
		return nil, fmt.Errorf("load keys: %w", err)
	}
	return &Manager{
		keys:     keys,
		current:  0,
		filePath: filePath,
	}, nil
}

// Keys returns a copy of all keys.
func (m *Manager) Keys() []KeyEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := make([]KeyEntry, len(m.keys))
	copy(cp, m.keys)
	return cp
}

// ActiveCount returns the number of active keys.
func (m *Manager) ActiveCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, k := range m.keys {
		if k.Active {
			n++
		}
	}
	return n
}

// TotalCount returns total number of keys.
func (m *Manager) TotalCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.keys)
}

// CurrentKey returns the current active key without advancing the cursor.
// Use for read-only purposes (e.g. progress display).
func (m *Manager) CurrentKey() (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.findActiveKeyLocked()
}

// NextKey returns the current active key and advances the cursor to the next
// active key (round-robin). Use this for actual API calls to distribute load.
func (m *Manager) NextKey() (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key, err := m.findActiveKeyLocked()
	if err != nil {
		return "", err
	}
	// Advance past current to next active for the next caller
	m.current = (m.current + 1) % len(m.keys)
	return key, nil
}

// findActiveKeyLocked finds the next active key starting from m.current.
// Caller must hold m.mu.
func (m *Manager) findActiveKeyLocked() (string, error) {
	n := len(m.keys)
	if n == 0 {
		return "", fmt.Errorf("no API keys configured")
	}
	for i := 0; i < n; i++ {
		idx := (m.current + i) % n
		if m.keys[idx].Active {
			m.current = idx
			return m.keys[idx].Key, nil
		}
	}
	return "", fmt.Errorf("no active API keys remaining (%d total, all exhausted)", n)
}

// RecordUsage marks the current key as used.
func (m *Manager) RecordUsage(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	for i := range m.keys {
		if m.keys[i].Key == key {
			m.keys[i].LastUsedAt = &now
			m.keys[i].RequestsMade++
			break
		}
	}
	m.saveLocked()
}

// OnKeyError handles key errors. Returns the next key and true if switch succeeded.
// This implements the rotation logic from PLAN section 4.2.
func (m *Manager) OnKeyError(failedKey string, kind api.ErrorKind) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()
	for i := range m.keys {
		if m.keys[i].Key != failedKey {
			continue
		}
		m.keys[i].LastErrorAt = &now
		switch kind {
		case api.ErrKeyQuota:
			m.keys[i].Active = false
			m.keys[i].InactiveReason = "quota_exhausted"
			m.keys[i].LastError = "quota exhausted"
		case api.ErrKeyInvalid:
			m.keys[i].Active = false
			m.keys[i].InactiveReason = "invalid"
			m.keys[i].LastError = "invalid/unauthorized"
		default:
			// Server errors: don't deactivate
			m.keys[i].LastError = "server/network error"
		}
		// Move to next key
		m.current = (i + 1) % len(m.keys)
		break
	}

	m.saveLocked()
	newKey, err := m.findActiveKeyLocked()
	if err != nil {
		return "", false
	}
	return newKey, true
}

// AddKey adds a new key if it doesn't already exist. Returns false if duplicate.
func (m *Manager) AddKey(key string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, k := range m.keys {
		if k.Key == key {
			return false
		}
	}
	m.keys = append(m.keys, KeyEntry{
		Key:     key,
		Active:  true,
		AddedAt: time.Now(),
	})
	m.saveLocked()
	return true
}

// RemoveKey removes a key. Returns false if not found.
func (m *Manager) RemoveKey(key string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, k := range m.keys {
		if k.Key == key {
			m.keys = append(m.keys[:i], m.keys[i+1:]...)
			m.saveLocked()
			return true
		}
	}
	return false
}

// ReactivateAll resets all inactive keys to active (quota, invalid, any reason).
func (m *Manager) ReactivateAll() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	count := 0
	for i := range m.keys {
		if !m.keys[i].Active {
			m.keys[i].Active = true
			m.keys[i].InactiveReason = ""
			count++
		}
	}
	m.saveLocked()
	return count
}

// Save persists current keys to disk. Caller must hold m.mu.
func (m *Manager) saveLocked() {
	_ = SaveKeys(m.filePath, m.keys)
}

// Save persists keys (public, acquires lock).
func (m *Manager) Save() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return SaveKeys(m.filePath, m.keys)
}
