package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/Vulpecula1660/subtitle-forge/internal/api"
	"github.com/Vulpecula1660/subtitle-forge/internal/config"
	"github.com/Vulpecula1660/subtitle-forge/internal/engine"
)

var flagSubFPS float64

var subtitleCmd = &cobra.Command{
	Use:   "subtitle <file.transcript.json>",
	Short: "Regenerate subtitles from a saved transcript JSON (no API call)",
	Long: `Rebuild SRT/ASS subtitles from a transcript JSON saved by "transcribe".
Useful after changing [subtitle] settings in config.toml: no audio is uploaded
and no API quota is used.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}

		data, err := os.ReadFile(args[0])
		if err != nil {
			return err
		}
		var transcript api.TranscribeResponse
		if err := json.Unmarshal(data, &transcript); err != nil {
			return fmt.Errorf("parse transcript: %w", err)
		}

		outputDir := flagOutputDir
		if outputDir == "" {
			outputDir = filepath.Dir(args[0])
		}
		base := filepath.Base(args[0])
		base = strings.TrimSuffix(base, ".json")
		base = strings.TrimSuffix(base, ".transcript")

		minGap := 0.0
		if flagSubFPS > 0 {
			minGap = 2.0 / flagSubFPS
		}

		result, err := engine.GenerateSubtitles(cfg, &transcript, engine.SubtitleJob{
			OutputDir:  outputDir,
			BaseName:   base,
			Language:   cfgLanguage,
			MinGap:     minGap,
			WordLevel:  flagWordLevel || cfg.Output.WordLevelSRT,
			Format:     flagFormat,
			TrackWords: flagTrackWords,
		})
		if err != nil {
			return err
		}

		if result.ASSPath != "" {
			fmt.Printf("  ASS:       %s\n", result.ASSPath)
		}
		fmt.Printf("  SRT:       %s\n", result.SRTPath)
		if result.WordSRTPath != "" {
			fmt.Printf("  Word SRT:  %s\n", result.WordSRTPath)
		}
		return nil
	},
}

func init() {
	subtitleCmd.Flags().StringVarP(&flagOutputDir, "output", "o", "", "output directory (default: next to the JSON)")
	subtitleCmd.Flags().StringVarP(&flagFormat, "format", "f", "", "output format: srt (default) or ass")
	subtitleCmd.Flags().BoolVarP(&flagTrackWords, "track-words", "t", false, "highlight words as they are spoken (requires --format ass)")
	subtitleCmd.Flags().BoolVar(&flagWordLevel, "word-level", false, "also generate word-level SRT")
	subtitleCmd.Flags().Float64Var(&flagSubFPS, "fps", 0, "video frame rate, used for the 2-frame minimum gap (default: min_gap from config)")
	rootCmd.AddCommand(subtitleCmd)
}
