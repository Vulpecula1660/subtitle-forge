package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/Vulpecula1660/subtitle-forge/internal/api"
	"github.com/Vulpecula1660/subtitle-forge/internal/config"
	"github.com/Vulpecula1660/subtitle-forge/internal/engine"
	"github.com/Vulpecula1660/subtitle-forge/internal/keys"
	"github.com/Vulpecula1660/subtitle-forge/internal/media"
	"github.com/Vulpecula1660/subtitle-forge/internal/proxy"
)

var (
	batchExt   string
	batchForce bool
)

var batchCmd = &cobra.Command{
	Use:   "batch <dir|files...>",
	Short: "Batch process multiple files",
	Long: `Process multiple audio/video files sequentially.
Give a directory to process all supported files in it, or list files explicitly.`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}
		if cfgProxy != "" {
			cfg.Proxy.URL = cfgProxy
		}
		if cfgLanguage != "" {
			cfg.API.Language = cfgLanguage
		}

		// Collect files
		var files []string
		for _, arg := range args {
			info, err := os.Stat(arg)
			if err != nil {
				return fmt.Errorf("not found: %s", arg)
			}
			if info.IsDir() {
				entries, _ := os.ReadDir(arg)
				for _, e := range entries {
					if e.IsDir() {
						continue
					}
					ext := strings.ToLower(filepath.Ext(e.Name()))
					if batchExt != "" {
						// Filter by extension list
						for _, allowed := range strings.Split(batchExt, ",") {
							if ext == "."+strings.TrimPrefix(allowed, ".") {
								files = append(files, filepath.Join(arg, e.Name()))
								break
							}
						}
					} else if media.IsSupportedFile(ext) {
						files = append(files, filepath.Join(arg, e.Name()))
					}
				}
			} else {
				files = append(files, arg)
			}
		}

		if len(files) == 0 {
			return fmt.Errorf("no supported files found")
		}

		fmt.Printf("Batch: %d files to process\n\n", len(files))

		connectTimeout := time.Duration(cfg.Network.ConnectTimeoutSec) * time.Second
		readTimeout := time.Duration(cfg.Network.ReadTimeoutSec) * time.Second
		httpClient, err := proxy.BuildClient(cfg.Proxy.URL, connectTimeout, 30*time.Second)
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

		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
		defer cancel()

		succeeded, failed := 0, 0
		startTime := time.Now()

		for i, f := range files {
			select {
			case <-ctx.Done():
				fmt.Printf("\nBatch interrupted after %d/%d files\n", i, len(files))
				return nil
			default:
			}

			// Skip if SRT already exists
			baseName := strings.TrimSuffix(f, filepath.Ext(f))
			srtPath := baseName + ".srt"
			if !batchForce {
				if _, err := os.Stat(srtPath); err == nil {
					fmt.Printf("[%d/%d] SKIP %s (SRT exists)\n", i+1, len(files), filepath.Base(f))
					continue
				}
			}

			fmt.Printf("[%d/%d] %s\n", i+1, len(files), filepath.Base(f))

			eng := &engine.Engine{
				Config: cfg,
				Client: apiClient,
				KeyMgr: keyMgr,
				OnProgress: func(p engine.Progress) {
					fmt.Printf("  %s\n", p.Phase)
				},
			}

			opts := engine.TranscribeOptions{
				InputFile:   f,
				StreamIndex: flagStream,
			}
			if cfgLanguage != "" {
				opts.Language = cfgLanguage
			}

			result, err := eng.Transcribe(ctx, opts)
			if err != nil {
				fmt.Printf("  FAILED: %v\n", err)
				failed++
				continue
			}
			fmt.Printf("  OK: %s (%s)\n", result.SRTPath, result.Duration.Round(time.Second))
			succeeded++

			// Delay between files
			time.Sleep(1 * time.Second)
		}

		fmt.Printf("\nBatch complete: %d succeeded, %d failed, %s total\n",
			succeeded, failed, time.Since(startTime).Round(time.Second))
		return nil
	},
}

func init() {
	batchCmd.Flags().StringVar(&batchExt, "ext", "", "filter by extensions (comma-separated, e.g. mkv,mp4)")
	batchCmd.Flags().BoolVar(&batchForce, "force", false, "overwrite existing SRT files")
	batchCmd.Flags().IntVar(&flagStream, "stream", -1, "audio stream index (0-based)")
	rootCmd.AddCommand(batchCmd)
}
