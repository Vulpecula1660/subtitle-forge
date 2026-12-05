package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/Vulpecula1660/subtitle-forge/internal/config"
)

var (
	cfgProxy    string
	cfgLanguage string
)

var rootCmd = &cobra.Command{
	Use:   "subtitle-forge",
	Short: "ElevenLabs Audio/Video Transcription Engine",
	Long: `subtitle-forge is a CLI tool for transcribing audio and video files
using the ElevenLabs Scribe API with API key rotation, proxy support,
chunked processing, and intelligent CJK-aware subtitle generation.`,
	// Ensure config exists on every invocation.
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		if _, err := config.Load(); err != nil {
			fmt.Fprintf(os.Stderr, "subtitle-forge: warning: config load failed: %v\n", err)
		}
	},
}

func init() {
	rootCmd.PersistentFlags().StringVar(&cfgProxy, "proxy", "", "proxy URL (socks5://host:port)")
	rootCmd.PersistentFlags().StringVar(&cfgLanguage, "language", "", "language code (zh, en, etc.)")
}

// Execute is the entry point called from main.
func Execute() error {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return err
	}
	return nil
}

// errNoKeys is returned when no API keys are configured.
// It prints a friendly onboarding guide to stderr before returning.
func errNoKeys() error {
	msg := `
No API keys configured.

ElevenLabs requires an API key for transcription. The free tier
includes 4.5 hours of speech-to-text per month (enough for ~2 movies)
and does not require a credit card.

  1. Sign up at https://elevenlabs.io/app/sign-up  (free)
  2. Go to Settings → API Keys, copy your key
  3. Run:  subtitle-forge keys add <your-key>

You can add multiple keys for rotation:
  subtitle-forge keys add <key1>
  subtitle-forge keys add <key2>

Or import from a file (one key per line):
  subtitle-forge keys import keys.txt

Then retry your command.
`
	fmt.Fprint(os.Stderr, msg)
	return fmt.Errorf("no API keys configured")
}
