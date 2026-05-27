package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/user/elevate/internal/api"
	"github.com/user/elevate/internal/config"
	"github.com/user/elevate/internal/keys"
	"github.com/user/elevate/internal/media"
	"github.com/user/elevate/internal/subtitle"
)

// Engine orchestrates the full transcription pipeline.
type Engine struct {
	Config   *config.Config
	Client   *api.Client
	KeyMgr   *keys.Manager
	OnProgress ProgressCallback
}

// TranscribeOptions holds per-job options (CLI flags override config).
type TranscribeOptions struct {
	InputFile   string
	SourceURL   string // if set, use URL mode
	StreamIndex int    // -1 = auto
	Language    string // override config
	OutputDir   string // override config
	WordLevel   bool   // also generate word-level SRT
	Format      string // "srt" (default) or "ass"
	TrackWords  bool   // word-level karaoke highlighting (ass only)
}

// TranscribeResult is the output of a transcription job.
type TranscribeResult struct {
	SRTPath        string
	ASSPath        string // if format=ass
	WordSRTPath    string // if word-level enabled
	TranscriptPath string // if save_transcript_json enabled
	Duration       time.Duration
	ChunksTotal    int
	Language       string
}

// Transcribe runs the full pipeline for a single file.
func (e *Engine) Transcribe(ctx context.Context, opts TranscribeOptions) (*TranscribeResult, error) {
	startTime := time.Now()
	cfg := e.Config

	lang := cfg.API.Language
	if opts.Language != "" {
		lang = opts.Language
	}

	outputDir := cfg.Output.OutputDir
	if opts.OutputDir != "" {
		outputDir = opts.OutputDir
	}
	if outputDir == "" {
		if opts.InputFile != "" {
			outputDir = filepath.Dir(opts.InputFile)
		} else {
			outputDir = "."
		}
	}

	// ---- URL mode (no local processing) ----
	if opts.SourceURL != "" {
		return e.transcribeURL(ctx, opts, lang, outputDir, startTime)
	}

	// ---- File mode ----
	if opts.InputFile == "" {
		return nil, fmt.Errorf("no input file or URL specified")
	}

	e.reportPhase(PhaseProbing)

	// Check for resume state
	state, audioPath, chunkPaths, err := e.checkResume(opts)
	if err != nil {
		return nil, err
	}

	// Probe media
	info, err := media.Probe(opts.InputFile)
	if err != nil {
		return nil, fmt.Errorf("probe failed: %w", err)
	}

	// Determine audio path
	if audioPath == "" {
		audioPath, err = e.prepareAudio(opts, info, outputDir)
		if err != nil {
			return nil, err
		}
	}

	// Determine chunks
	splitDurSec := cfg.Processing.SplitThresholdMin * 60
	if chunkPaths == nil {
		if info.Duration > float64(splitDurSec) {
			e.reportPhase(PhaseSplitting)
			chunkPaths, err = media.SplitAudio(audioPath, splitDurSec, outputDir)
			if err != nil {
				return nil, fmt.Errorf("split failed: %w", err)
			}
		} else {
			chunkPaths = []string{audioPath}
		}
	}

	// Calculate time offsets
	timeOffsets := make([]float64, len(chunkPaths))
	for i := range chunkPaths {
		timeOffsets[i] = float64(i) * float64(splitDurSec)
	}

	// Save state for resume
	if state == nil {
		hash, _ := HashFileHead(opts.InputFile)
		state = &State{
			Version:          1,
			InputFile:        opts.InputFile,
			InputFileHash:    hash,
			StreamIndex:      opts.StreamIndex,
			Language:         lang,
			ExtractedAudio:   audioPath,
			SplitDurationSec: splitDurSec,
			CreatedAt:        time.Now(),
		}
		for i, cp := range chunkPaths {
			state.Chunks = append(state.Chunks, ChunkState{
				Index:  i,
				Path:   cp,
				Status: "pending",
			})
		}
		SaveState(state)
	}

	// Upload chunks
	req := &api.TranscribeRequest{
		ModelID:               cfg.API.Model,
		LanguageCode:          lang,
		Diarize:               cfg.API.Diarize,
		TagAudioEvents:        cfg.API.TagAudioEvents,
		TimestampsGranularity: cfg.API.TimestampsGranularity,
		EnableLogging:         true,
	}

	retryConfig := api.RetryConfig{
		MaxRetries: cfg.Processing.MaxRetries,
		BaseDelay:  time.Duration(cfg.Processing.RetryBaseDelaySec) * time.Second,
	}

	chunkStatuses := make([]ChunkStatus, len(chunkPaths))
	results, uploadErr := UploadChunks(
		ctx, e.Client, e.KeyMgr, chunkPaths, timeOffsets,
		req, cfg.Processing.MaxConcurrentUploads, retryConfig,
		func(idx int, status ChunkStatus) {
			chunkStatuses[idx] = status
			if e.OnProgress != nil {
				key, _ := e.KeyMgr.CurrentKey()
				masked := maskKey(key)
				e.OnProgress(Progress{
					Phase:         PhaseUploading,
					ChunkTotal:    len(chunkPaths),
					ChunkStatuses: chunkStatuses,
					CurrentKey:    masked,
					ActiveKeys:    e.KeyMgr.ActiveCount(),
				})
			}
			// Update state
			statusStr := "pending"
			switch status {
			case ChunkDone:
				statusStr = "completed"
			case ChunkFailed:
				statusStr = "failed"
			}
			if idx < len(state.Chunks) {
				state.Chunks[idx].Status = statusStr
				SaveState(state)
			}
		},
	)

	if uploadErr != nil {
		e.reportPhase(PhaseFailed)
		return nil, fmt.Errorf("upload failed: %w", uploadErr)
	}

	// Merge transcripts
	e.reportPhase(PhaseMerging)
	transcript := MergeTranscripts(results, timeOffsets)

	// Generate subtitles
	e.reportPhase(PhaseGenerating)
	baseName := strings.TrimSuffix(filepath.Base(opts.InputFile), filepath.Ext(opts.InputFile))

	// Save transcript JSON BEFORE pipeline (pipeline mutates words in-place)
	if cfg.Output.SaveTranscriptJSON {
		jsonPath := filepath.Join(outputDir, baseName+".transcript.json")
		data, _ := json.MarshalIndent(transcript, "", "  ")
		os.WriteFile(jsonPath, data, 0644)
		// will set result.TranscriptPath below
	}

	// Compute frame-aware minimum gap (2 frames at source FPS)
	minGap := info.FrameGap()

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
		WordLevel:         opts.WordLevel || cfg.Output.WordLevelSRT,
		ClampFactor:       cfg.Subtitle.ClampFactor,
		MaxWordDuration:   cfg.Subtitle.MaxWordDuration,
	}

	pipeResult := subtitle.RunPipeline(transcript.Words, pipeCfg)

	isCJK := lang == "zh" || lang == "zho" || lang == "ja" || lang == "ko" ||
		lang == "cmn" || lang == "yue" || lang == "jpn" || lang == "kor"
	cpl := cfg.Subtitle.LatinCharsPerLine
	if isCJK {
		cpl = cfg.Subtitle.CJKCharsPerLine
	}

	result := &TranscribeResult{
		Duration:    time.Since(startTime),
		ChunksTotal: len(chunkPaths),
		Language:    transcript.LanguageCode,
	}

	// Determine output format
	format := opts.Format
	if format == "" {
		format = cfg.Output.Format
	}
	if format == "" {
		format = "srt"
	}

	// Resolve track-words: CLI flag || config
	trackWords := opts.TrackWords || cfg.Output.TrackWords

	switch format {
	case "ass":
		assPath := filepath.Join(outputDir, baseName+".ass")
		assCfg := buildASSConfig(lang, baseName, isCJK, cpl, trackWords, cfg)
		if err := subtitle.WriteASS(assPath, pipeResult.Subtitles, assCfg); err != nil {
			return nil, fmt.Errorf("write ASS: %w", err)
		}
		result.ASSPath = assPath

		// Also write SRT as companion (always useful to have)
		srtPath := filepath.Join(outputDir, baseName+".srt")
		if err := subtitle.WriteSRT(srtPath, pipeResult.Subtitles, cpl); err != nil {
			return nil, fmt.Errorf("write SRT: %w", err)
		}
		result.SRTPath = srtPath

	default: // "srt"
		srtPath := filepath.Join(outputDir, baseName+".srt")
		if err := subtitle.WriteSRT(srtPath, pipeResult.Subtitles, cpl); err != nil {
			return nil, fmt.Errorf("write SRT: %w", err)
		}
		result.SRTPath = srtPath
	}

	// Word-level SRT
	if pipeCfg.WordLevel && len(pipeResult.Words) > 0 {
		wordPath := filepath.Join(outputDir, baseName+".word.srt")
		if err := subtitle.WriteWordLevelSRT(wordPath, pipeResult.Words); err != nil {
			return nil, fmt.Errorf("write word SRT: %w", err)
		}
		result.WordSRTPath = wordPath
	}

	// Set transcript path (already saved above)
	if cfg.Output.SaveTranscriptJSON {
		result.TranscriptPath = filepath.Join(outputDir, baseName+".transcript.json")
	}

	// Cleanup
	DeleteState(opts.InputFile)
	if audioPath != opts.InputFile {
		os.Remove(audioPath)
	}
	if len(chunkPaths) > 1 {
		for _, cp := range chunkPaths {
			os.Remove(cp)
		}
	}

	e.reportPhase(PhaseDone)
	return result, nil
}

func (e *Engine) transcribeURL(ctx context.Context, opts TranscribeOptions, lang, outputDir string, startTime time.Time) (*TranscribeResult, error) {
	cfg := e.Config

	apiKey, err := e.KeyMgr.NextKey()
	if err != nil {
		return nil, err
	}

	req := &api.TranscribeRequest{
		SourceURL:             opts.SourceURL,
		ModelID:               cfg.API.Model,
		LanguageCode:          lang,
		Diarize:               cfg.API.Diarize,
		TagAudioEvents:        cfg.API.TagAudioEvents,
		TimestampsGranularity: cfg.API.TimestampsGranularity,
		EnableLogging:         true,
	}

	retryConfig := api.RetryConfig{
		MaxRetries: cfg.Processing.MaxRetries,
		BaseDelay:  time.Duration(cfg.Processing.RetryBaseDelaySec) * time.Second,
	}

	e.reportPhase(PhaseUploading)

	// Start a ticker goroutine to show elapsed time while waiting for the API.
	// The API downloads the video and transcribes it server-side — this can take minutes.
	waitStart := time.Now()
	waitDone := make(chan struct{})
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if e.OnProgress != nil {
					e.OnProgress(Progress{
						Phase:   PhaseWaitingServer,
						Elapsed: time.Since(waitStart),
					})
				}
			case <-waitDone:
				return
			}
		}
	}()

	transcript, _, err := e.Client.TranscribeWithRetry(ctx, apiKey, req, retryConfig,
		func(kind api.ErrorKind) (string, bool) {
			newKey, ok := e.KeyMgr.OnKeyError(apiKey, kind)
			if ok {
				apiKey = newKey
			}
			return newKey, ok
		},
	)
	close(waitDone)

	if err != nil {
		e.reportPhase(PhaseFailed)
		return nil, err
	}
	e.KeyMgr.RecordUsage(apiKey)

	// Generate subtitles
	e.reportPhase(PhaseGenerating)
	baseName := baseNameFromURL(opts.SourceURL)

	// Save transcript JSON BEFORE pipeline (pipeline mutates words in-place)
	if cfg.Output.SaveTranscriptJSON {
		jsonPath := filepath.Join(outputDir, baseName+".transcript.json")
		data, _ := json.MarshalIndent(transcript, "", "  ")
		os.WriteFile(jsonPath, data, 0644)
	}

	pipeCfg := subtitle.PipelineConfig{
		MinDuration:       cfg.Subtitle.MinDuration,
		MaxDuration:       cfg.Subtitle.MaxDuration,
		MinGap:            cfg.Subtitle.MinGap,
		CJKCPS:            cfg.Subtitle.CJKCPS,
		LatinCPS:          cfg.Subtitle.LatinCPS,
		CJKCharsPerLine:   cfg.Subtitle.CJKCharsPerLine,
		LatinCharsPerLine: cfg.Subtitle.LatinCharsPerLine,
		MaxLines:          2,
		LanguageCode:      transcript.LanguageCode,
		WordLevel:         opts.WordLevel || cfg.Output.WordLevelSRT,
		ClampFactor:       cfg.Subtitle.ClampFactor,
		MaxWordDuration:   cfg.Subtitle.MaxWordDuration,
	}

	pipeResult := subtitle.RunPipeline(transcript.Words, pipeCfg)

	isCJK := lang == "zh" || lang == "zho" || lang == "ja" || lang == "ko" ||
		lang == "cmn" || lang == "yue" || lang == "jpn" || lang == "kor"
	cpl := cfg.Subtitle.LatinCharsPerLine
	if isCJK {
		cpl = cfg.Subtitle.CJKCharsPerLine
	}

	result := &TranscribeResult{
		Duration:    time.Since(startTime),
		ChunksTotal: 1,
		Language:    transcript.LanguageCode,
	}

	// Determine output format
	format := opts.Format
	if format == "" {
		format = cfg.Output.Format
	}
	if format == "" {
		format = "srt"
	}

	// Resolve track-words: CLI flag || config
	trackWords := opts.TrackWords || cfg.Output.TrackWords

	switch format {
	case "ass":
		assPath := filepath.Join(outputDir, baseName+".ass")
		assCfg := buildASSConfig(lang, baseName, isCJK, cpl, trackWords, cfg)
		if err := subtitle.WriteASS(assPath, pipeResult.Subtitles, assCfg); err != nil {
			return nil, fmt.Errorf("write ASS: %w", err)
		}
		result.ASSPath = assPath

		// Also write SRT as companion
		srtPath := filepath.Join(outputDir, baseName+".srt")
		if err := subtitle.WriteSRT(srtPath, pipeResult.Subtitles, cpl); err != nil {
			return nil, fmt.Errorf("write SRT: %w", err)
		}
		result.SRTPath = srtPath

	default: // "srt"
		srtPath := filepath.Join(outputDir, baseName+".srt")
		if err := subtitle.WriteSRT(srtPath, pipeResult.Subtitles, cpl); err != nil {
			return nil, fmt.Errorf("write SRT: %w", err)
		}
		result.SRTPath = srtPath
	}

	if cfg.Output.SaveTranscriptJSON {
		result.TranscriptPath = filepath.Join(outputDir, baseName+".transcript.json")
	}

	e.reportPhase(PhaseDone)
	return result, nil
}

func (e *Engine) prepareAudio(opts TranscribeOptions, info *media.MediaInfo, outputDir string) (string, error) {
	cfg := e.Config

	// Build a progress callback that feeds into the engine's progress system
	progressFn := func(pct float64) {
		if e.OnProgress != nil {
			e.OnProgress(Progress{
				Phase:   PhaseExtracting,
				Percent: pct,
			})
		}
	}

	if info.IsAudioFile() {
		// Direct audio file
		stream, _ := info.DefaultStream()
		if media.NeedsTranscode(stream.CodecName) {
			e.reportPhase(PhaseExtracting)
			baseName := strings.TrimSuffix(filepath.Base(opts.InputFile), filepath.Ext(opts.InputFile))
			outPath := filepath.Join(outputDir, baseName+"_audio.mp3")
			err := media.TranscodeToMP3(opts.InputFile, outPath,
				cfg.Media.AudioBitrate, cfg.Media.AudioSampleRate, cfg.Media.AudioChannels,
				info.Duration, progressFn)
			if err != nil {
				return "", fmt.Errorf("transcode failed: %w", err)
			}
			return outPath, nil
		}
		return opts.InputFile, nil
	}

	// Video file — extract audio
	if len(info.AudioStreams) == 0 {
		return "", fmt.Errorf("no audio streams found in %s", opts.InputFile)
	}

	streamIdx := opts.StreamIndex
	if streamIdx < 0 {
		// Auto-select
		stream, ok := info.DefaultStream()
		if !ok {
			return "", fmt.Errorf("no audio streams found")
		}
		streamIdx = stream.Index
	}
	if streamIdx >= len(info.AudioStreams) {
		return "", fmt.Errorf("stream index %d out of range (file has %d audio streams)", streamIdx, len(info.AudioStreams))
	}

	e.reportPhase(PhaseExtracting)
	baseName := strings.TrimSuffix(filepath.Base(opts.InputFile), filepath.Ext(opts.InputFile))
	outPath := filepath.Join(outputDir, baseName+"_audio.mp3")

	codec := info.AudioStreams[streamIdx].CodecName
	err := media.ExtractAudio(opts.InputFile, streamIdx, outPath,
		codec, cfg.Media.AudioBitrate, cfg.Media.AudioSampleRate, cfg.Media.AudioChannels,
		info.Duration, progressFn)
	if err != nil {
		return "", fmt.Errorf("extract audio failed: %w", err)
	}
	return outPath, nil
}

func (e *Engine) checkResume(opts TranscribeOptions) (*State, string, []string, error) {
	statePath := StatePath(opts.InputFile)
	state, err := LoadState(statePath)
	if err != nil {
		return nil, "", nil, nil // no state, start fresh
	}

	// Verify identity
	valid, err := VerifyState(state, opts.InputFile)
	if err != nil || !valid {
		DeleteState(opts.InputFile)
		return nil, "", nil, nil // stale state, start fresh
	}

	// Check extracted audio
	audioPath := state.ExtractedAudio
	if _, err := os.Stat(audioPath); err != nil {
		return state, "", nil, nil // audio missing, re-extract
	}

	// Check chunks
	var pendingChunks []string
	allExist := true
	for _, c := range state.Chunks {
		if _, err := os.Stat(c.Path); err != nil {
			allExist = false
			break
		}
		if c.Status != "completed" {
			pendingChunks = append(pendingChunks, c.Path)
		}
	}
	if !allExist {
		return state, audioPath, nil, nil // chunks missing, re-split
	}

	// Return only pending chunks for upload
	var chunkPaths []string
	for _, c := range state.Chunks {
		chunkPaths = append(chunkPaths, c.Path)
	}
	return state, audioPath, chunkPaths, nil
}

func (e *Engine) reportPhase(phase Phase) {
	if e.OnProgress != nil {
		e.OnProgress(Progress{Phase: phase})
	}
}

func maskKey(key string) string {
	if len(key) <= 10 {
		return key
	}
	return key[:6] + "..." + key[len(key)-4:]
}

// baseNameFromURL extracts a usable filename from a URL.
// For YouTube, uses the video ID. For other URLs, uses the last path segment.
// Falls back to "transcription" if nothing useful can be extracted.
func baseNameFromURL(rawURL string) string {
	// YouTube: extract video ID
	if strings.Contains(rawURL, "youtube.com") || strings.Contains(rawURL, "youtu.be") {
		// Try ?v=XXXXXXXXXXX
		if idx := strings.Index(rawURL, "v="); idx != -1 {
			id := rawURL[idx+2:]
			if ampIdx := strings.IndexAny(id, "&# "); ampIdx != -1 {
				id = id[:ampIdx]
			}
			if len(id) >= 8 {
				return "yt_" + id
			}
		}
		// Try youtu.be/XXXXXXXXXXX
		if strings.Contains(rawURL, "youtu.be/") {
			parts := strings.SplitN(rawURL, "youtu.be/", 2)
			if len(parts) == 2 {
				id := parts[1]
				if qIdx := strings.IndexAny(id, "?# "); qIdx != -1 {
					id = id[:qIdx]
				}
				if len(id) >= 8 {
					return "yt_" + id
				}
			}
		}
	}

	// TikTok: try to extract video ID from path
	if strings.Contains(rawURL, "tiktok.com") {
		parts := strings.Split(rawURL, "/")
		for i, p := range parts {
			if p == "video" && i+1 < len(parts) {
				id := parts[i+1]
				if qIdx := strings.IndexAny(id, "?# "); qIdx != -1 {
					id = id[:qIdx]
				}
				if len(id) >= 6 {
					return "tiktok_" + id
				}
			}
		}
	}

	// Generic URL: use last path segment without extension
	parts := strings.Split(rawURL, "/")
	for i := len(parts) - 1; i >= 0; i-- {
		seg := parts[i]
		if qIdx := strings.IndexAny(seg, "?# "); qIdx != -1 {
			seg = seg[:qIdx]
		}
		seg = strings.TrimSuffix(seg, filepath.Ext(seg))
		if seg != "" && len(seg) >= 3 {
			// Sanitize: keep only alphanumeric, dash, underscore
			clean := sanitizeFilename(seg)
			if len(clean) >= 3 {
				return clean
			}
		}
	}

	return "transcription"
}

// buildASSConfig creates an ASSConfig from language presets + config.toml overrides.
func buildASSConfig(lang, title string, isCJK bool, cpl int, karaoke bool, cfg *config.Config) subtitle.ASSConfig {
	assCfg := subtitle.ASSConfigForLanguage(lang)
	assCfg.Title = title
	assCfg.IsCJK = isCJK
	assCfg.CharsPerLine = cpl
	assCfg.Karaoke = karaoke

	// Apply config.toml overrides (zero/empty = keep preset default)
	s := cfg.Output.ASS
	if s.FontName != "" {
		assCfg.FontName = s.FontName
	}
	if s.FontSize > 0 {
		assCfg.FontSize = s.FontSize
	}
	if s.Bold != nil {
		assCfg.Bold = *s.Bold
	}
	if s.Outline > 0 {
		assCfg.Outline = s.Outline
	}
	if s.Shadow > 0 {
		assCfg.Shadow = s.Shadow
	}
	if s.Blur > 0 {
		assCfg.Blur = s.Blur
	}
	if s.Spacing != 0 {
		assCfg.Spacing = s.Spacing
	}
	if s.MarginL > 0 {
		assCfg.MarginL = s.MarginL
	}
	if s.MarginR > 0 {
		assCfg.MarginR = s.MarginR
	}
	if s.MarginV > 0 {
		assCfg.MarginV = s.MarginV
	}
	if s.WrapStyle != nil {
		assCfg.WrapStyle = *s.WrapStyle
	}
	if s.PrimaryColor != "" {
		assCfg.PrimaryColor = s.PrimaryColor
	}
	if s.KaraokeColor != "" {
		assCfg.KaraokeColor = s.KaraokeColor
	}
	if s.OutlineColor != "" {
		assCfg.OutlineColor = s.OutlineColor
	}
	if s.BackColor != "" {
		assCfg.BackColor = s.BackColor
	}
	if s.PlayResX > 0 {
		assCfg.PlayResX = s.PlayResX
	}
	if s.PlayResY > 0 {
		assCfg.PlayResY = s.PlayResY
	}
	return assCfg
}

// sanitizeFilename keeps only safe characters for a filename.
func sanitizeFilename(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else if r == ' ' {
			b.WriteRune('_')
		}
	}
	result := b.String()
	if len(result) > 80 {
		result = result[:80]
	}
	return result
}
