package media

import (
	"bufio"
	"bytes"
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// SplitAudioAt splits an MP3 file at the given times (seconds) using stream
// copy (-c:a copy). Returns the chunk file paths in order.
func SplitAudioAt(inputPath string, points []float64, outputDir string) ([]string, error) {
	if len(points) == 0 {
		return []string{inputPath}, nil
	}
	ts := make([]string, len(points))
	for i, p := range points {
		ts[i] = strconv.FormatFloat(p, 'f', 3, 64)
	}
	return runSegment(inputPath, outputDir, "-segment_times", strings.Join(ts, ","))
}

func runSegment(inputPath, outputDir, flag, value string) ([]string, error) {
	base := strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath))
	pattern := filepath.Join(outputDir, base+"_chunk_%03d.mp3")

	cmd := exec.Command("ffmpeg",
		"-i", inputPath,
		"-f", "segment",
		flag, value,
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
	sort.Strings(chunks)
	return chunks, nil
}

// Silence is a silent interval detected in an audio file.
type Silence struct {
	Start, End float64
}

// DetectSilences runs ffmpeg's silencedetect filter over the file.
// noiseDB is the silence threshold (e.g. -35), minDur the shortest silence
// to report in seconds.
func DetectSilences(path string, noiseDB, minDur float64) ([]Silence, error) {
	cmd := exec.Command("ffmpeg",
		"-hide_banner", "-nostats",
		"-i", path,
		"-af", fmt.Sprintf("silencedetect=noise=%gdB:d=%g", noiseDB, minDur),
		"-f", "null", "-",
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("silencedetect failed: %w", err)
	}
	return parseSilences(stderr.String()), nil
}

// parseSilences parses silencedetect log lines:
//
//	[silencedetect @ 0x...] silence_start: 12.345
//	[silencedetect @ 0x...] silence_end: 13.2 | silence_duration: 0.855
func parseSilences(log string) []Silence {
	var out []Silence
	start := -1.0
	sc := bufio.NewScanner(strings.NewReader(log))
	for sc.Scan() {
		line := sc.Text()
		if v, ok := fieldAfter(line, "silence_start:"); ok {
			start = v
		} else if v, ok := fieldAfter(line, "silence_end:"); ok && start >= 0 {
			out = append(out, Silence{Start: start, End: v})
			start = -1
		}
	}
	return out
}

func fieldAfter(line, key string) (float64, bool) {
	i := strings.Index(line, key)
	if i < 0 {
		return 0, false
	}
	f := strings.Fields(line[i+len(key):])
	if len(f) == 0 {
		return 0, false
	}
	v, err := strconv.ParseFloat(f[0], 64)
	return v, err == nil
}

// ChooseSplitPoints picks chunk boundaries roughly every target seconds.
// Each boundary is moved back to the middle of the longest silence within
// window seconds before the ideal point, so that no word is cut in half
// between two chunks. Without a suitable silence the ideal point is used.
func ChooseSplitPoints(total, target float64, silences []Silence, window float64) []float64 {
	if target <= 0 || total <= target {
		return nil
	}
	var points []float64
	prev := 0.0
	for prev+target < total {
		ideal := prev + target
		best, bestLen := ideal, 0.0
		for _, s := range silences {
			mid := (s.Start + s.End) / 2
			if mid < ideal-window || mid > ideal || mid <= prev {
				continue
			}
			if l := s.End - s.Start; l > bestLen {
				best, bestLen = mid, l
			}
		}
		if total-best < 1.0 {
			break // don't create a near-empty last chunk
		}
		points = append(points, best)
		prev = best
	}
	return points
}

// ChunkOffsets returns the start time of each chunk in the original audio,
// computed from the probed durations of the chunks themselves (stream-copy
// splitting cuts on frame boundaries, not exactly at the requested times).
// If probing fails, fallback is returned.
func ChunkOffsets(chunks []string, fallback []float64) []float64 {
	offsets := make([]float64, len(chunks))
	t := 0.0
	for i, c := range chunks {
		offsets[i] = t
		if i == len(chunks)-1 {
			break
		}
		info, err := Probe(c)
		if err != nil || info.Duration <= 0 {
			return fallback
		}
		t += info.Duration
	}
	return offsets
}
