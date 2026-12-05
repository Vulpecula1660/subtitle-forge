package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"sync"

	"github.com/Vulpecula1660/subtitle-forge/internal/api"
	"github.com/Vulpecula1660/subtitle-forge/internal/keys"
)

// ChunkResult holds the result of a single chunk upload.
type ChunkResult struct {
	Index      int
	Transcript *api.TranscribeResponse
	Error      error
}

// UploadChunks uploads chunks concurrently with semaphore control.
// It handles key rotation via the key manager.
func UploadChunks(
	ctx context.Context,
	client *api.Client,
	keyMgr *keys.Manager,
	chunks []string,       // chunk file paths
	timeOffsets []float64, // time offset per chunk (seconds)
	req *api.TranscribeRequest, // template request (file path will be overridden)
	maxConcurrent int,
	retryConfig api.RetryConfig,
	onProgress func(index int, status ChunkStatus),
) ([]ChunkResult, error) {
	results := make([]ChunkResult, len(chunks))
	sem := make(chan struct{}, maxConcurrent)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error

	for i, chunkPath := range chunks {
		select {
		case <-ctx.Done():
			return results, ctx.Err()
		default:
		}

		sem <- struct{}{}
		wg.Add(1)

		go func(idx int, path string) {
			defer wg.Done()
			defer func() { <-sem }()

			if onProgress != nil {
				onProgress(idx, ChunkUploading)
			}

			apiKey, err := keyMgr.NextKey()
			if err != nil {
				results[idx] = ChunkResult{Index: idx, Error: err}
				if onProgress != nil {
					onProgress(idx, ChunkFailed)
				}
				return
			}

			chunkReq := *req // copy
			chunkReq.FilePath = path
			chunkReq.SourceURL = "" // chunks are always files

			resp, _, err := client.TranscribeWithRetry(
				ctx, apiKey, &chunkReq, retryConfig,
				func(kind api.ErrorKind) (string, bool) {
					newKey, ok := keyMgr.OnKeyError(apiKey, kind)
					if ok {
						apiKey = newKey
						if onProgress != nil {
							onProgress(idx, ChunkRetrying)
						}
					}
					return newKey, ok
				},
			)

			if err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
				results[idx] = ChunkResult{Index: idx, Error: err}
				if onProgress != nil {
					onProgress(idx, ChunkFailed)
				}
				return
			}

			keyMgr.RecordUsage(apiKey)
			results[idx] = ChunkResult{Index: idx, Transcript: resp}
			if onProgress != nil {
				onProgress(idx, ChunkDone)
			}
		}(i, chunkPath)
	}

	wg.Wait()
	return results, firstErr
}

// MergeTranscripts combines chunk transcripts with time offset adjustment.
func MergeTranscripts(results []ChunkResult, timeOffsets []float64) *api.TranscribeResponse {
	// Sort by index
	sort.Slice(results, func(i, j int) bool {
		return results[i].Index < results[j].Index
	})

	merged := &api.TranscribeResponse{}
	for _, r := range results {
		if r.Transcript == nil {
			continue
		}
		if merged.LanguageCode == "" {
			merged.LanguageCode = r.Transcript.LanguageCode
			merged.LanguageProbability = r.Transcript.LanguageProbability
		}

		offset := 0.0
		if r.Index < len(timeOffsets) {
			offset = timeOffsets[r.Index]
		}

		for _, w := range r.Transcript.Words {
			adjusted := w
			adjusted.Start += offset
			adjusted.End += offset
			merged.Words = append(merged.Words, adjusted)
		}

		if merged.Text != "" {
			merged.Text += " "
		}
		merged.Text += r.Transcript.Text
	}

	return merged
}

// SaveChunkTranscript saves a single chunk's transcript to JSON.
func SaveChunkTranscript(path string, resp *api.TranscribeResponse) error {
	data, err := json.MarshalIndent(resp, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

// LoadChunkTranscript loads a saved chunk transcript.
func LoadChunkTranscript(path string) (*api.TranscribeResponse, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var resp api.TranscribeResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("parse chunk transcript: %w", err)
	}
	return &resp, nil
}
