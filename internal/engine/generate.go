package engine

import (
	"fmt"
	"path/filepath"

	"github.com/Vulpecula1660/subtitle-forge/internal/api"
	"github.com/Vulpecula1660/subtitle-forge/internal/config"
	"github.com/Vulpecula1660/subtitle-forge/internal/subtitle"
)

// SubtitleJob describes how to turn a transcript into subtitle files.
type SubtitleJob struct {
	OutputDir  string
	BaseName   string  // output file name without extension
	Language   string  // requested language (may be empty; transcript language is used then)
	MinGap     float64 // minimum gap between events in seconds (0 = config value)
	WordLevel  bool    // also write <base>.word.srt
	Format     string  // "srt" or "ass" (empty = config value)
	TrackWords bool    // karaoke highlighting (ass only)
}

// GenerateSubtitles runs the subtitle pipeline on a transcript and writes the
// output files. It does not touch the network, so it can be used to
// regenerate subtitles from a saved transcript JSON.
func GenerateSubtitles(cfg *config.Config, transcript *api.TranscribeResponse, job SubtitleJob) (*TranscribeResult, error) {
	lang := job.Language
	if lang == "" {
		lang = transcript.LanguageCode
	}
	minGap := job.MinGap
	if minGap <= 0 {
		minGap = cfg.Subtitle.MinGap
	}

	pipeCfg := subtitle.PipelineConfig{
		MinDuration:       cfg.Subtitle.MinDuration,
		MaxDuration:       cfg.Subtitle.MaxDuration,
		MinGap:            minGap,
		CJKCPS:            cfg.Subtitle.CJKCPS,
		LatinCPS:          cfg.Subtitle.LatinCPS,
		CJKCharsPerLine:   cfg.Subtitle.CJKCharsPerLine,
		LatinCharsPerLine: cfg.Subtitle.LatinCharsPerLine,
		MaxLines:          2,
		LanguageCode:      transcript.LanguageCode,
		WordLevel:         job.WordLevel,
		ClampFactor:       cfg.Subtitle.ClampFactor,
		MaxWordDuration:   cfg.Subtitle.MaxWordDuration,
		Linger:            cfg.Subtitle.Linger,
		CloseGap:          cfg.Subtitle.CloseGap,
		PauseSplit:        cfg.Subtitle.PauseSplit,
	}

	pipeResult := subtitle.RunPipeline(transcript.Words, pipeCfg)
	cpl := pipeResult.CharsPerLine

	result := &TranscribeResult{Language: transcript.LanguageCode}

	format := job.Format
	if format == "" {
		format = cfg.Output.Format
	}
	if format == "" {
		format = "srt"
	}
	trackWords := job.TrackWords || cfg.Output.TrackWords

	if format == "ass" {
		assPath := filepath.Join(job.OutputDir, job.BaseName+".ass")
		assCfg := buildASSConfig(lang, job.BaseName, pipeResult.IsCJK, cpl, trackWords, cfg)
		if err := subtitle.WriteASS(assPath, pipeResult.Subtitles, assCfg); err != nil {
			return nil, fmt.Errorf("write ASS: %w", err)
		}
		result.ASSPath = assPath
	}

	// SRT is always written (as a companion when the format is ASS).
	srtPath := filepath.Join(job.OutputDir, job.BaseName+".srt")
	if err := subtitle.WriteSRT(srtPath, pipeResult.Subtitles, cpl); err != nil {
		return nil, fmt.Errorf("write SRT: %w", err)
	}
	result.SRTPath = srtPath

	if job.WordLevel && len(pipeResult.Words) > 0 {
		wordPath := filepath.Join(job.OutputDir, job.BaseName+".word.srt")
		if err := subtitle.WriteWordLevelSRT(wordPath, pipeResult.Words); err != nil {
			return nil, fmt.Errorf("write word SRT: %w", err)
		}
		result.WordSRTPath = wordPath
	}

	return result, nil
}
