package media

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// MediaInfo holds parsed ffprobe output.
type MediaInfo struct {
	Duration     float64       // total duration in seconds
	AudioStreams []AudioStream
	HasVideo     bool
	VideoFPS     float64       // video frame rate (0 if no video or unknown)
}

// AudioStream represents a single audio track.
type AudioStream struct {
	Index      int
	CodecName  string
	Channels   int
	SampleRate int
	Language   string
	Title      string
	Bitrate    int64
	IsDefault  bool
}

// ChannelLabel returns a human-readable channel layout.
func (a *AudioStream) ChannelLabel() string {
	switch a.Channels {
	case 1:
		return "Mono"
	case 2:
		return "Stereo"
	case 6:
		return "5.1"
	case 8:
		return "7.1"
	default:
		return strconv.Itoa(a.Channels) + "ch"
	}
}

// ffprobeOutput is the raw JSON from ffprobe.
type ffprobeOutput struct {
	Format struct {
		Duration string `json:"duration"`
	} `json:"format"`
	Streams []ffprobeStream `json:"streams"`
}

type ffprobeStream struct {
	Index         int    `json:"index"`
	CodecType     string `json:"codec_type"`
	CodecName     string `json:"codec_name"`
	Channels      int    `json:"channels"`
	SampleRate    string `json:"sample_rate"`
	BitRate       string `json:"bit_rate"`
	RFrameRate    string `json:"r_frame_rate"`
	AvgFrameRate  string `json:"avg_frame_rate"`
	Disposition   struct {
		Default int `json:"default"`
	} `json:"disposition"`
	Tags map[string]string `json:"tags"`
}

// FFmpegAvailable checks if ffmpeg and ffprobe are in PATH.
func FFmpegAvailable() (ffmpeg bool, ffprobe bool) {
	_, err1 := exec.LookPath("ffmpeg")
	_, err2 := exec.LookPath("ffprobe")
	return err1 == nil, err2 == nil
}

// Probe runs ffprobe on a file and returns parsed media info.
func Probe(filePath string) (*MediaInfo, error) {
	cmd := exec.Command("ffprobe",
		"-v", "quiet",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		filePath,
	)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("ffprobe failed: %w", err)
	}

	var raw ffprobeOutput
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, fmt.Errorf("parse ffprobe output: %w", err)
	}

	info := &MediaInfo{}

	// Duration
	if raw.Format.Duration != "" {
		info.Duration, _ = strconv.ParseFloat(raw.Format.Duration, 64)
	}

	// Streams
	audioIndex := 0
	for _, s := range raw.Streams {
		switch s.CodecType {
		case "video":
			info.HasVideo = true
			// Parse FPS from first video stream
			if info.VideoFPS == 0 {
				info.VideoFPS = parseFraction(s.RFrameRate)
				if info.VideoFPS == 0 {
					info.VideoFPS = parseFraction(s.AvgFrameRate)
				}
			}
		case "audio":
			as := AudioStream{
				Index:     audioIndex,
				CodecName: s.CodecName,
				Channels:  s.Channels,
				IsDefault: s.Disposition.Default == 1,
			}
			if s.SampleRate != "" {
				as.SampleRate, _ = strconv.Atoi(s.SampleRate)
			}
			if s.BitRate != "" {
				as.Bitrate, _ = strconv.ParseInt(s.BitRate, 10, 64)
			}
			if lang, ok := s.Tags["language"]; ok {
				as.Language = lang
			}
			if title, ok := s.Tags["title"]; ok {
				as.Title = title
			}
			info.AudioStreams = append(info.AudioStreams, as)
			audioIndex++
		}
	}

	return info, nil
}

// FrameGap returns the minimum gap between subtitle events (2 frames in seconds).
// Falls back to 0.083 (~2 frames at 24fps) if FPS is unknown.
func (m *MediaInfo) FrameGap() float64 {
	if m.VideoFPS > 0 {
		return 2.0 / m.VideoFPS
	}
	return 0.083 // default: 2 frames at 24fps
}

// parseFraction parses ffprobe frame rate fractions like "24000/1001" or "24/1".
func parseFraction(s string) float64 {
	if s == "" || s == "0/0" {
		return 0
	}
	parts := strings.SplitN(s, "/", 2)
	if len(parts) != 2 {
		f, _ := strconv.ParseFloat(s, 64)
		return f
	}
	num, err1 := strconv.ParseFloat(parts[0], 64)
	den, err2 := strconv.ParseFloat(parts[1], 64)
	if err1 != nil || err2 != nil || den == 0 {
		return 0
	}
	return num / den
}

// IsAudioFile checks if the file has audio but no video streams.
func (m *MediaInfo) IsAudioFile() bool {
	return !m.HasVideo && len(m.AudioStreams) > 0
}

// FindStreamByLanguage returns the first audio stream matching a language tag.
func (m *MediaInfo) FindStreamByLanguage(lang string) (AudioStream, bool) {
	for _, s := range m.AudioStreams {
		if s.Language == lang {
			return s, true
		}
	}
	return AudioStream{}, false
}

// DefaultStream returns the default audio stream, or the first one.
func (m *MediaInfo) DefaultStream() (AudioStream, bool) {
	for _, s := range m.AudioStreams {
		if s.IsDefault {
			return s, true
		}
	}
	if len(m.AudioStreams) > 0 {
		return m.AudioStreams[0], true
	}
	return AudioStream{}, false
}
