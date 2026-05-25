package subtitle

import (
	"fmt"
	"os"
	"strings"

	"github.com/user/elevate/internal/util"
)

// WriteSRT writes subtitle entries to an SRT file.
func WriteSRT(path string, subs []SubtitleEntry, cpl int) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	for _, s := range subs {
		lines := splitLines(s.Text, cpl)
		_, err := fmt.Fprintf(f, "%d\n%s --> %s\n%s\n\n",
			s.Index,
			util.FormatSRTTime(s.Start),
			util.FormatSRTTime(s.End),
			strings.Join(lines, "\n"),
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// WriteWordLevelSRT writes one word per subtitle entry.
func WriteWordLevelSRT(path string, words []WordEntry) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	for i, w := range words {
		_, err := fmt.Fprintf(f, "%d\n%s --> %s\n%s\n\n",
			i+1,
			util.FormatSRTTime(w.Start),
			util.FormatSRTTime(w.End),
			w.Text,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// WordEntry is a single word for word-level SRT.
type WordEntry struct {
	Text  string
	Start float64
	End   float64
}

// splitLines splits text into lines respecting the chars-per-line limit.
func splitLines(text string, cpl int) []string {
	chars := util.CharCount(text)
	if chars <= cpl {
		return []string{text}
	}

	// Try to find a good split point near the middle
	runes := []rune(text)
	mid := len(runes) / 2
	bestPos := -1
	bestDist := len(runes)

	// Look for punctuation/space near middle
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		isSplitPoint := r == ' ' || r == '，' || r == '、' || r == '；' ||
			r == ',' || r == ';' || r == '。' || r == '.' ||
			r == '！' || r == '？' || r == '!' || r == '?'
		if isSplitPoint {
			dist := abs(i - mid)
			if dist < bestDist {
				bestDist = dist
				bestPos = i
			}
		}
	}

	if bestPos > 0 && bestPos < len(runes)-1 {
		line1 := strings.TrimSpace(string(runes[:bestPos+1]))
		line2 := strings.TrimSpace(string(runes[bestPos+1:]))
		if line1 != "" && line2 != "" {
			return []string{line1, line2}
		}
	}

	// Fallback: split at middle
	line1 := string(runes[:mid])
	line2 := string(runes[mid:])
	return []string{line1, line2}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
