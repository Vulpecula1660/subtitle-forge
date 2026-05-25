package media

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

// SplitAudio splits an MP3 file into segments of the given duration.
// Returns the list of chunk file paths.
// This uses stream copy (-c:a copy), so it's fast and does not benefit
// from progress reporting.
func SplitAudio(inputPath string, segmentDurationSec int, outputDir string) ([]string, error) {
	base := strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath))
	pattern := filepath.Join(outputDir, base+"_chunk_%03d.mp3")

	cmd := exec.Command("ffmpeg",
		"-i", inputPath,
		"-f", "segment",
		"-segment_time", fmt.Sprintf("%d", segmentDurationSec),
		"-c:a", "copy",
		"-y", pattern,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("ffmpeg split failed: %w\noutput: %s", err, string(out))
	}

	// Find generated chunks by glob
	chunks, err := filepath.Glob(filepath.Join(outputDir, base+"_chunk_*.mp3"))
	if err != nil {
		return nil, err
	}

	return chunks, nil
}
