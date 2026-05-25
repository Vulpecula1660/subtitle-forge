package subtitle

import (
	"strings"

	"github.com/user/elevate/internal/api"
	"github.com/user/elevate/internal/util"
)

// PipelineConfig holds all config for the subtitle generation pipeline.
type PipelineConfig struct {
	MinDuration       float64
	MaxDuration       float64
	MinGap            float64
	CJKCPS            int
	LatinCPS          int
	CJKCharsPerLine   int
	LatinCharsPerLine int
	MaxLines          int
	LanguageCode      string // for CJK detection
	WordLevel         bool   // also generate word-level SRT
	ClampFactor       float64 // word timestamp clamp: median × factor (0=off)
	MaxWordDuration   float64 // absolute ceiling for single word duration
}

// PipelineResult holds the output of the pipeline.
type PipelineResult struct {
	Subtitles []SubtitleEntry
	Words     []WordEntry   // only if WordLevel=true
	Clamp     ClampResult   // statistics from word timestamp clamping
}

// RunPipeline executes the full subtitle generation pipeline:
// words[] -> clamp -> sentence splitting -> subtitle merging -> output
func RunPipeline(words []api.Word, cfg PipelineConfig) *PipelineResult {
	isCJK := util.IsCJKLanguage(cfg.LanguageCode)

	// If language not specified, detect from content
	if cfg.LanguageCode == "" && len(words) > 0 {
		sample := ""
		for _, w := range words {
			if w.Type == "word" {
				sample += w.Text
				if len(sample) > 50 {
					break
				}
			}
		}
		isCJK = util.IsCJKText(sample)
	}

	// Stage 0: Clamp anomalous word timestamps (modifies words in-place)
	clampResult := ClampWordTimestamps(words, cfg.ClampFactor, cfg.MaxWordDuration)

	// Stage 1: Sentence splitting
	sentences := SplitSentences(words)

	// Stage 1.5: Text normalization (Netflix TTSG compliance)
	for i := range sentences {
		sentences[i].Text = normalizeText(sentences[i].Text)
	}

	// Stage 2: Subtitle merging
	mergeCfg := MergeConfig{
		MinDuration:       cfg.MinDuration,
		MaxDuration:       cfg.MaxDuration,
		MinGap:            cfg.MinGap,
		CJKCPS:            cfg.CJKCPS,
		LatinCPS:          cfg.LatinCPS,
		CJKCharsPerLine:   cfg.CJKCharsPerLine,
		LatinCharsPerLine: cfg.LatinCharsPerLine,
		MaxLines:          cfg.MaxLines,
		IsCJK:             isCJK,
	}
	subtitles := MergeSentences(sentences, mergeCfg)

	result := &PipelineResult{
		Subtitles: subtitles,
		Clamp:     clampResult,
	}

	// Stage 3: Optional word-level entries
	if cfg.WordLevel {
		for _, w := range words {
			if w.Type == "word" {
				result.Words = append(result.Words, WordEntry{
					Text:  w.Text,
					Start: w.Start,
					End:   w.End,
				})
			}
		}
	}

	return result
}

// normalizeText applies Netflix TTSG-compliant text corrections.
func normalizeText(s string) string {
	// Three periods → smart ellipsis (U+2026)
	s = strings.ReplaceAll(s, "...", "\u2026")
	// CJK three-dot leader → smart ellipsis
	s = strings.ReplaceAll(s, "\u2025\u2025\u2025", "\u2026") // ‥‥‥
	return s
}
