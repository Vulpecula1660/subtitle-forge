package media

import (
	"bufio"
	"bytes"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// ProgressFunc is called with a percentage (0.0–100.0) during FFmpeg operations.
type ProgressFunc func(percent float64)

// ExtractAudio extracts an audio stream from a video file and transcodes to MP3.
// streamIndex is the audio stream index (0-based among audio streams).
// totalDuration is the media duration in seconds (from probe), used for progress.
// onProgress may be nil.
func ExtractAudio(inputPath string, streamIndex int, outputPath string,
	codec string, bitrate string, sampleRate int, channels int,
	totalDuration float64, onProgress ProgressFunc) error {

	args := []string{
		"-i", inputPath,
		"-map", fmt.Sprintf("0:a:%d", streamIndex),
	}

	if codec == "mp3" {
		args = append(args, "-c:a", "copy")
	} else {
		args = append(args,
			"-c:a", "libmp3lame",
			"-b:a", bitrate,
			"-ar", fmt.Sprintf("%d", sampleRate),
			"-ac", fmt.Sprintf("%d", channels),
		)
	}

	args = append(args, "-y")
	// Machine-readable progress on stdout
	args = append(args, "-progress", "pipe:1", "-nostats")
	args = append(args, outputPath)

	return runFFmpegWithProgress(args, totalDuration, onProgress)
}

// TranscodeToMP3 transcodes any audio file to MP3.
// totalDuration is the media duration in seconds (from probe), used for progress.
// onProgress may be nil.
func TranscodeToMP3(inputPath, outputPath, bitrate string, sampleRate, channels int,
	totalDuration float64, onProgress ProgressFunc) error {

	args := []string{
		"-i", inputPath,
		"-c:a", "libmp3lame",
		"-b:a", bitrate,
		"-ar", fmt.Sprintf("%d", sampleRate),
		"-ac", fmt.Sprintf("%d", channels),
		"-y",
		"-progress", "pipe:1", "-nostats",
		outputPath,
	}

	return runFFmpegWithProgress(args, totalDuration, onProgress)
}

// runFFmpegWithProgress executes ffmpeg, parsing `-progress pipe:1` output
// from stdout. The progress lines contain key=value pairs; we parse
// `out_time_us` (microseconds) and compute percent from totalDuration.
// `progress=end` signals completion.
func runFFmpegWithProgress(args []string, totalDuration float64, onProgress ProgressFunc) error {
	cmd := exec.Command("ffmpeg", args...)

	// Capture stderr for error diagnostics
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf

	// If no progress callback or unknown duration, fall back to simple execution
	if onProgress == nil || totalDuration <= 0 {
		cmd.Stdout = nil
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("ffmpeg failed: %w\noutput: %s", err, string(out))
		}
		return nil
	}

	// Pipe stdout for progress parsing
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("ffmpeg stdout pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("ffmpeg start: %w", err)
	}

	totalUs := totalDuration * 1_000_000
	scanner := bufio.NewScanner(stdout)
	var lastPercent float64

	for scanner.Scan() {
		line := scanner.Text()

		if strings.HasPrefix(line, "out_time_us=") {
			val := strings.TrimPrefix(line, "out_time_us=")
			us, err := strconv.ParseFloat(val, 64)
			if err != nil || us < 0 {
				continue
			}
			pct := (us / totalUs) * 100
			if pct > 100 {
				pct = 100
			}
			// Only report if changed by at least 0.5% to avoid spamming
			if pct-lastPercent >= 0.5 || pct >= 100 {
				onProgress(pct)
				lastPercent = pct
			}
		}

		if line == "progress=end" {
			if lastPercent < 100 {
				onProgress(100)
			}
			break
		}
	}

	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("ffmpeg failed: %w\nstderr: %s", err, stderrBuf.String())
	}
	return nil
}
