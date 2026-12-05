package cmd

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/Vulpecula1660/subtitle-forge/internal/api"
	"github.com/Vulpecula1660/subtitle-forge/internal/config"
	"github.com/Vulpecula1660/subtitle-forge/internal/keys"
	"github.com/Vulpecula1660/subtitle-forge/internal/proxy"
)

var keysCmd = &cobra.Command{
	Use:   "keys",
	Short: "Manage API keys",
}

var keysListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all API keys",
	RunE: func(cmd *cobra.Command, args []string) error {
		mgr, err := keys.NewManager(config.KeysFilePath())
		if err != nil {
			return err
		}
		all := mgr.Keys()
		if len(all) == 0 {
			fmt.Println("No API keys configured.")
			fmt.Println()
			fmt.Println("ElevenLabs requires an API key for transcription. The free tier")
			fmt.Println("includes 4.5 hours of speech-to-text per month (no credit card).")
			fmt.Println()
			fmt.Println("  1. Sign up at https://elevenlabs.io/app/sign-up  (free)")
			fmt.Println("  2. Go to Settings -> API Keys, copy your key")
			fmt.Println("  3. Run:  subtitle-forge keys add <your-key>")
			return nil
		}

		fmt.Printf("API Keys (%d total, %d active)\n\n", mgr.TotalCount(), mgr.ActiveCount())
		fmt.Printf("  %-4s %-18s %-12s %-8s %s\n", "#", "Key", "Status", "Reqs", "Last Used")
		for i, k := range all {
			status := "Active"
			if !k.Active {
				status = k.InactiveReason
			}
			lastUsed := "never"
			if k.LastUsedAt != nil {
				lastUsed = k.LastUsedAt.Format("2006-01-02 15:04")
			}
			fmt.Printf("  %-4d %-18s %-12s %-8d %s\n",
				i+1, k.MaskedKey(), status, k.RequestsMade, lastUsed)
		}
		return nil
	},
}

var keysAddCmd = &cobra.Command{
	Use:   "add <key>",
	Short: "Add an API key",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := config.EnsureConfigDir(); err != nil {
			return err
		}
		mgr, err := keys.NewManager(config.KeysFilePath())
		if err != nil {
			return err
		}
		key := strings.TrimSpace(args[0])
		if mgr.AddKey(key) {
			fmt.Printf("Added key: %s\n", maskKeyStr(key))
		} else {
			fmt.Printf("Key already exists: %s\n", maskKeyStr(key))
		}
		return nil
	},
}

var keysImportCmd = &cobra.Command{
	Use:   "import <file>",
	Short: "Import keys from a file (one per line)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := config.EnsureConfigDir(); err != nil {
			return err
		}
		mgr, err := keys.NewManager(config.KeysFilePath())
		if err != nil {
			return err
		}

		f, err := os.Open(args[0])
		if err != nil {
			return err
		}
		defer f.Close()

		added, skipped := 0, 0
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			if mgr.AddKey(line) {
				added++
			} else {
				skipped++
			}
		}
		if err := scanner.Err(); err != nil {
			return err
		}

		fmt.Printf("Imported %d keys (%d duplicates skipped)\n", added, skipped)
		return nil
	},
}

var keysVerifyCmd = &cobra.Command{
	Use:   "verify",
	Short: "Verify all active keys",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		mgr, err := keys.NewManager(config.KeysFilePath())
		if err != nil {
			return err
		}

		connectTimeout := time.Duration(cfg.Network.ConnectTimeoutSec) * time.Second
		httpClient, err := proxy.BuildClient(cfg.Proxy.URL, connectTimeout, 30*time.Second)
		if err != nil {
			return err
		}
		apiClient := api.NewClient(httpClient, time.Duration(cfg.Network.ReadTimeoutSec)*time.Second)

		all := mgr.Keys()
		valid, invalid := 0, 0
		for _, k := range all {
			if !k.Active {
				continue
			}
			ok, err := apiClient.VerifyKey(context.Background(), k.Key)
			if err != nil {
				fmt.Printf("  %s  ERROR (%v)\n", k.MaskedKey(), err)
				invalid++
				continue
			}
			if ok {
				fmt.Printf("  %s  OK\n", k.MaskedKey())
				valid++
			} else {
				fmt.Printf("  %s  INVALID\n", k.MaskedKey())
				invalid++
			}
		}
		fmt.Printf("\n%d valid, %d invalid\n", valid, invalid)
		return nil
	},
}

var keysReactivateCmd = &cobra.Command{
	Use:   "reactivate",
	Short: "Reactivate all quota-exhausted keys",
	RunE: func(cmd *cobra.Command, args []string) error {
		mgr, err := keys.NewManager(config.KeysFilePath())
		if err != nil {
			return err
		}
		n := mgr.ReactivateAll()
		fmt.Printf("Reactivated %d keys\n", n)
		return nil
	},
}

func init() {
	keysCmd.AddCommand(keysListCmd, keysAddCmd, keysImportCmd, keysVerifyCmd, keysReactivateCmd)
	rootCmd.AddCommand(keysCmd)
}

func maskKeyStr(key string) string {
	if len(key) <= 10 {
		return key
	}
	return key[:6] + "..." + key[len(key)-4:]
}
