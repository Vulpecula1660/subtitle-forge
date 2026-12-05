package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"time"

	"github.com/spf13/cobra"
	"github.com/Vulpecula1660/subtitle-forge/internal/api"
	"github.com/Vulpecula1660/subtitle-forge/internal/config"
	"github.com/Vulpecula1660/subtitle-forge/internal/engine"
	"github.com/Vulpecula1660/subtitle-forge/internal/keys"
	"github.com/Vulpecula1660/subtitle-forge/internal/proxy"
)

var (
	flagStream     int
	flagURL        string
	flagWordLevel  bool
	flagOutputDir  string
	flagFormat     string
	flagTrackWords bool
)

var transcribeCmd = &cobra.Command{
	Use:   "transcribe <file>",
	Short: "Transcribe an audio or video file",
	Long: `Transcribe a local file or URL using ElevenLabs Scribe API.
Supports video files (MKV, MP4, etc.) with automatic audio extraction,
chunked processing for long files, and intelligent subtitle generation.`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}

		// Apply CLI overrides
		if cfgProxy != "" {
			cfg.Proxy.URL = cfgProxy
		}
		if cfgLanguage != "" {
			cfg.API.Language = cfgLanguage
		}

		// Build HTTP client with proxy
		connectTimeout := time.Duration(cfg.Network.ConnectTimeoutSec) * time.Second
		readTimeout := time.Duration(cfg.Network.ReadTimeoutSec) * time.Second
		tlsTimeout := 30 * time.Second

		httpClient, err := proxy.BuildClient(cfg.Proxy.URL, connectTimeout, tlsTimeout)
		if err != nil {
			return fmt.Errorf("proxy setup: %w", err)
		}

		apiClient := api.NewClient(httpClient, readTimeout)

		keyMgr, err := keys.NewManager(config.KeysFilePath())
		if err != nil {
			return fmt.Errorf("key manager: %w", err)
		}
		if keyMgr.ActiveCount() == 0 {
			return errNoKeys()
		}

		// Determine output format: CLI flag > config > default
		format := cfg.Output.Format
		if flagFormat != "" {
			format = flagFormat
		}
		if format == "" {
			format = "srt"
		}
		if format != "srt" && format != "ass" {
			return fmt.Errorf("unsupported format %q (use srt or ass)", format)
		}

		opts := engine.TranscribeOptions{
			StreamIndex: flagStream,
			WordLevel:   flagWordLevel,
			OutputDir:   flagOutputDir,
			Format:      format,
			TrackWords:  flagTrackWords,
		}

		if flagURL != "" {
			opts.SourceURL = flagURL
		} else if len(args) > 0 {
			opts.InputFile = args[0]
			if _, err := os.Stat(opts.InputFile); err != nil {
				return fmt.Errorf("file not found: %s", opts.InputFile)
			}
		} else {
			return fmt.Errorf("provide a file path or --url")
		}

		if cfgLanguage != "" {
			opts.Language = cfgLanguage
		}

		eng := &engine.Engine{
			Config: cfg,
			Client: apiClient,
			KeyMgr: keyMgr,
			OnProgress: func(p engine.Progress) {
				switch p.Phase {
			case engine.PhaseProbing:
				fmt.Println("  Probing media...")
			case engine.PhaseExtracting:
				if p.Percent > 0 {
					fmt.Fprintf(os.Stdout, "\r  Extracting audio... %3.0f%%", p.Percent)
					if p.Percent >= 100 {
						fmt.Println() // newline after completion
					}
				} else {
					fmt.Println("  Extracting audio...")
				}
				case engine.PhaseSplitting:
					fmt.Println("  Splitting audio into chunks...")
				case engine.PhaseUploading:
					if flagURL != "" && p.CurrentKey == "" {
						// URL mode: initial message before API call
						fmt.Println("  Sending URL to ElevenLabs API...")
						fmt.Println("  Server will download and transcribe the video. This may take a few minutes.")
						break
					}
					if p.CurrentKey == "" {
						break
					}
					// Count chunk statuses
					uploading, done := 0, 0
					for _, s := range p.ChunkStatuses {
						switch s {
						case engine.ChunkUploading:
							uploading++
						case engine.ChunkDone:
							done++
						}
					}
					total := p.ChunkTotal
					if total <= 1 {
						// Single chunk: print once at start, skip the done callback
						if done == 0 {
							fmt.Printf("  Transcribing... [key: %s, %d keys active]\n", p.CurrentKey, p.ActiveKeys)
						}
					} else {
						// Multiple chunks: show progress on each event
						fmt.Printf("  Chunks: %d/%d done, %d uploading [key: %s, %d keys active]\n",
							done, total, uploading, p.CurrentKey, p.ActiveKeys)
					}
				case engine.PhaseWaitingServer:
					elapsed := p.Elapsed.Round(time.Second)
					fmt.Fprintf(os.Stdout, "\r  Waiting for server response... (%s)", elapsed)
				case engine.PhaseMerging:
					fmt.Println("  Merging transcripts...")
				case engine.PhaseGenerating:
					if flagURL != "" {
						// Clear the \r waiting line before printing next phase
						fmt.Println()
					}
					fmt.Println("  Generating subtitles...")
				case engine.PhaseDone:
					fmt.Println("  Done!")
				case engine.PhaseFailed:
					fmt.Fprintf(os.Stderr, "  Failed: %s\n", p.Error)
				}
			},
		}

		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
		defer cancel()

		result, err := eng.Transcribe(ctx, opts)
		if err != nil {
			return err
		}

		fmt.Printf("\nTranscription complete:\n")
		if result.ASSPath != "" {
			fmt.Printf("  ASS:       %s\n", result.ASSPath)
		}
		if result.SRTPath != "" {
			fmt.Printf("  SRT:       %s\n", result.SRTPath)
		}
		if result.WordSRTPath != "" {
			fmt.Printf("  Word SRT:  %s\n", result.WordSRTPath)
		}
		if result.TranscriptPath != "" {
			fmt.Printf("  JSON:      %s\n", result.TranscriptPath)
		}
		fmt.Printf("  Language:  %s\n", result.Language)
		fmt.Printf("  Chunks:    %d\n", result.ChunksTotal)
		fmt.Printf("  Duration:  %s\n", result.Duration.Round(time.Second))
		return nil
	},
}

func init() {
	transcribeCmd.Flags().IntVar(&flagStream, "stream", -1, "audio stream index (0-based)")
	transcribeCmd.Flags().StringVar(&flagURL, "url", "", "URL to transcribe (YouTube, TikTok, etc.)")
	transcribeCmd.Flags().BoolVar(&flagWordLevel, "word-level", false, "also generate word-level SRT")
	transcribeCmd.Flags().StringVarP(&flagOutputDir, "output", "o", "", "output directory")
	transcribeCmd.Flags().StringVarP(&flagFormat, "format", "f", "", "output format: srt (default) or ass")
	transcribeCmd.Flags().BoolVarP(&flagTrackWords, "track-words", "t", false, "highlight words as they are spoken (requires --format ass)")
	rootCmd.AddCommand(transcribeCmd)
}
