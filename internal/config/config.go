package config

import (
	"fmt"
	"os"

	"github.com/BurntSushi/toml"
)

// Config is the top-level configuration.
type Config struct {
	API        APIConfig        `toml:"api"`
	Proxy      ProxyConfig      `toml:"proxy"`
	Processing ProcessingConfig `toml:"processing"`
	Network    NetworkConfig    `toml:"network"`
	Subtitle   SubtitleConfig   `toml:"subtitle"`
	Media      MediaConfig      `toml:"media"`
	Output     OutputConfig     `toml:"output"`
}

type APIConfig struct {
	Model                 string `toml:"model"`
	Language              string `toml:"language"`
	Diarize               bool   `toml:"diarize"`
	TagAudioEvents        bool   `toml:"tag_audio_events"`
	TimestampsGranularity string `toml:"timestamps_granularity"`
}

type ProxyConfig struct {
	URL string `toml:"url"`
}

type ProcessingConfig struct {
	SplitThresholdMin    int `toml:"split_threshold_min"`
	MaxConcurrentUploads int `toml:"max_concurrent_uploads"`
	MaxRetries           int `toml:"max_retries"`
	RetryBaseDelaySec    int `toml:"retry_base_delay_sec"`
	RateLimitPerMinute   int `toml:"rate_limit_per_minute"`
}

type NetworkConfig struct {
	ConnectTimeoutSec int `toml:"connect_timeout_sec"`
	ReadTimeoutSec    int `toml:"read_timeout_sec"`
}

type SubtitleConfig struct {
	MinDuration       float64 `toml:"min_duration"`
	MaxDuration       float64 `toml:"max_duration"`
	MinGap            float64 `toml:"min_gap"`
	CJKCPS            int     `toml:"cjk_cps"`
	LatinCPS          int     `toml:"latin_cps"`
	CJKCharsPerLine   int     `toml:"cjk_chars_per_line"`
	LatinCharsPerLine int     `toml:"latin_chars_per_line"`
	ClampFactor       float64 `toml:"clamp_factor"`      // word duration clamp: median × factor (0=off, default 2.5)
	MaxWordDuration   float64 `toml:"max_word_duration"` // absolute max word duration in seconds (default 3.0)
	Linger            float64 `toml:"linger"`            // keep a subtitle up to N seconds after speech ends, if the gap allows (default 0.5)
	CloseGap          float64 `toml:"close_gap"`         // gaps shorter than N seconds are closed to min_gap to avoid flicker (default 0.5)
	PauseSplit        float64 `toml:"pause_split"`       // a pause longer than N seconds always starts a new subtitle (default 1.2)
}

type MediaConfig struct {
	AudioBitrate    string `toml:"audio_bitrate"`
	AudioSampleRate int    `toml:"audio_sample_rate"`
	AudioChannels   int    `toml:"audio_channels"`
}

type OutputConfig struct {
	Format             string         `toml:"format"`      // "srt" (default) or "ass"
	TrackWords         bool           `toml:"track_words"` // word-level karaoke highlighting (ass only)
	WordLevelSRT       bool           `toml:"word_level_srt"`
	SaveTranscriptJSON bool           `toml:"save_transcript_json"`
	OutputDir          string         `toml:"output_dir"`
	ASS                ASSStyleConfig `toml:"ass"` // ASS style overrides
}

// ASSStyleConfig holds user overrides for ASS subtitle styling.
// Zero/empty values mean "use language preset default".
type ASSStyleConfig struct {
	FontName     string  `toml:"font_name"`     // empty = auto by language
	FontSize     int     `toml:"font_size"`     // 0 = auto by language
	Bold         *int    `toml:"bold"`          // nil = auto; -1=true, 0=false
	Outline      float64 `toml:"outline"`       // 0 = auto by language
	Shadow       float64 `toml:"shadow"`        // 0 = auto (default 1.0)
	Blur         float64 `toml:"blur"`          // 0 = auto (default 0.8)
	Spacing      float64 `toml:"spacing"`       // 0 = auto by language
	MarginL      int     `toml:"margin_l"`      // 0 = auto (default 120)
	MarginR      int     `toml:"margin_r"`      // 0 = auto (default 120)
	MarginV      int     `toml:"margin_v"`      // 0 = auto (default 50)
	WrapStyle    *int    `toml:"wrap_style"`    // nil = auto (default 3)
	PrimaryColor string  `toml:"primary_color"` // empty = &H00FFFFFF
	KaraokeColor string  `toml:"karaoke_color"` // empty = &H0000FFFF
	OutlineColor string  `toml:"outline_color"` // empty = &H00000000
	BackColor    string  `toml:"back_color"`    // empty = &HA0000000
	PlayResX     int     `toml:"play_res_x"`    // 0 = 1920
	PlayResY     int     `toml:"play_res_y"`    // 0 = 1080
}

// DefaultConfig returns a Config with all default values matching the PLAN.
func DefaultConfig() *Config {
	return &Config{
		API: APIConfig{
			Model:                 "scribe_v3",
			Language:              "ja",
			Diarize:               false,
			TagAudioEvents:        false,
			TimestampsGranularity: "word",
		},
		Proxy: ProxyConfig{
			URL: "",
		},
		Processing: ProcessingConfig{
			SplitThresholdMin:    300,
			MaxConcurrentUploads: 1,
			MaxRetries:           5,
			RetryBaseDelaySec:    1,
			RateLimitPerMinute:   300,
		},
		Network: NetworkConfig{
			ConnectTimeoutSec: 30,
			ReadTimeoutSec:    600,
		},
		Subtitle: SubtitleConfig{
			MinDuration:       0.83,
			MaxDuration:       7.0,
			MinGap:            0.083,
			CJKCPS:            9,
			LatinCPS:          20,
			CJKCharsPerLine:   25,
			LatinCharsPerLine: 42,
			ClampFactor:       2.5,
			MaxWordDuration:   3.0,
			Linger:            0.5,
			CloseGap:          0.5,
			PauseSplit:        1.2,
		},
		Media: MediaConfig{
			AudioBitrate:    "192k",
			AudioSampleRate: 44100,
			AudioChannels:   2,
		},
		Output: OutputConfig{
			Format:             "srt",
			WordLevelSRT:       false,
			SaveTranscriptJSON: true,
			OutputDir:          "",
		},
	}
}

// Load reads the config from disk. If the file doesn't exist, returns defaults.
func Load() (*Config, error) {
	cfg := DefaultConfig()
	path := ConfigFilePath()

	info, err := os.Stat(path)
	if os.IsNotExist(err) || (err == nil && info.Size() == 0) {
		// First run or empty file — write defaults to disk.
		if saveErr := Save(cfg); saveErr != nil {
			fmt.Fprintf(os.Stderr, "subtitle-forge: warning: could not write default config to %s: %v\n", path, saveErr)
		}
		return cfg, nil
	}

	if _, err := toml.DecodeFile(path, cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

// Save writes the config to disk.
func Save(cfg *Config) error {
	if err := EnsureConfigDir(); err != nil {
		return err
	}
	f, err := os.Create(ConfigFilePath())
	if err != nil {
		return err
	}
	defer f.Close()
	return toml.NewEncoder(f).Encode(cfg)
}
