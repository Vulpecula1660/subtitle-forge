package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/Vulpecula1660/subtitle-forge/internal/media"
	"github.com/Vulpecula1660/subtitle-forge/internal/util"
)

var probeCmd = &cobra.Command{
	Use:   "probe <file>",
	Short: "Show media info (streams, codecs, duration)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		info, err := media.Probe(args[0])
		if err != nil {
			return err
		}

		fmt.Printf("File:     %s\n", args[0])
		fmt.Printf("Duration: %s (%.1f sec)\n", util.FormatDuration(info.Duration), info.Duration)
		fmt.Printf("Video:    %v\n", info.HasVideo)
		fmt.Printf("\nAudio streams:\n")

		if len(info.AudioStreams) == 0 {
			fmt.Println("  (none)")
			return nil
		}

		fmt.Printf("  %-4s %-10s %-10s %-8s %-20s %s\n", "#", "Codec", "Channels", "Lang", "Title", "Default")
		for _, s := range info.AudioStreams {
			def := ""
			if s.IsDefault {
				def = "*"
			}
			lang := s.Language
			if lang == "" {
				lang = "und"
			}
			title := s.Title
			if title == "" {
				title = "-"
			}
			fmt.Printf("  %-4d %-10s %-10s %-8s %-20s %s\n",
				s.Index, s.CodecName, s.ChannelLabel(), lang,
				util.TruncateString(title, 20), def)
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(probeCmd)
}
