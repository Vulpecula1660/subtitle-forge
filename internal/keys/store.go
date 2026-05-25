package keys

import (
	"encoding/json"
	"os"
	"time"
)

// KeyEntry represents a single API key with metadata.
type KeyEntry struct {
	Key            string     `json:"key"`
	Active         bool       `json:"active"`
	InactiveReason string     `json:"inactive_reason"`
	AddedAt        time.Time  `json:"added_at"`
	LastUsedAt     *time.Time `json:"last_used_at"`
	RequestsMade   int        `json:"requests_made"`
	LastError      string     `json:"last_error"`
	LastErrorAt    *time.Time `json:"last_error_at"`
}

// MaskedKey returns the key in display format: first 6 + ... + last 4.
func (k *KeyEntry) MaskedKey() string {
	if len(k.Key) <= 10 {
		return k.Key
	}
	return k.Key[:6] + "..." + k.Key[len(k.Key)-4:]
}

// LoadKeys reads keys from a JSON file. Returns empty slice if file doesn't exist.
func LoadKeys(path string) ([]KeyEntry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []KeyEntry{}, nil
		}
		return nil, err
	}
	if len(data) == 0 {
		return []KeyEntry{}, nil
	}
	var keys []KeyEntry
	if err := json.Unmarshal(data, &keys); err != nil {
		return nil, err
	}
	return keys, nil
}

// SaveKeys writes keys to a JSON file with indentation.
func SaveKeys(path string, keys []KeyEntry) error {
	data, err := json.MarshalIndent(keys, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}
