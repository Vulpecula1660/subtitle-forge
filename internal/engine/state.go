package engine

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"
)

// State is the checkpoint/resume state for a transcription job.
type State struct {
	Version          int          `json:"version"`
	InputFile        string       `json:"input_file"`
	InputFileHash    string       `json:"input_file_hash"`
	StreamIndex      int          `json:"stream_index"`
	Language         string       `json:"language"`
	ExtractedAudio   string       `json:"extracted_audio"`
	Chunks           []ChunkState `json:"chunks"`
	SplitDurationSec int          `json:"split_duration_sec"`
	CreatedAt        time.Time    `json:"created_at"`
	UpdatedAt        time.Time    `json:"updated_at"`
}

// ChunkState tracks a single chunk.
type ChunkState struct {
	Index          int    `json:"index"`
	Path           string `json:"path"`
	Status         string `json:"status"` // "pending", "completed", "failed"
	TranscriptPath string `json:"transcript_path"`
}

// StatePath returns the state file path for an input file.
func StatePath(inputFile string) string {
	return inputFile + ".subtitle-forge_state.json"
}

// LoadState loads checkpoint state from disk.
func LoadState(path string) (*State, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, err
	}
	return &state, nil
}

// SaveState writes checkpoint state to disk.
func SaveState(state *State) error {
	state.UpdatedAt = time.Now()
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	path := StatePath(state.InputFile)
	return os.WriteFile(path, data, 0644)
}

// DeleteState removes the state file.
func DeleteState(inputFile string) {
	os.Remove(StatePath(inputFile))
}

// HashFileHead computes SHA256 of the first 1MB of a file for identity verification.
func HashFileHead(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	_, err = io.CopyN(h, f, 1024*1024) // 1 MB
	if err != nil && err != io.EOF {
		return "", err
	}
	return fmt.Sprintf("sha256:%x", h.Sum(nil)), nil
}

// VerifyState checks if the state matches the current input file.
func VerifyState(state *State, inputFile string) (bool, error) {
	hash, err := HashFileHead(inputFile)
	if err != nil {
		return false, err
	}
	return state.InputFileHash == hash, nil
}
