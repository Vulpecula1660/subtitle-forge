package subtitle

import (
	"fmt"
	"os"
	"strings"

	"github.com/Vulpecula1660/subtitle-forge/internal/util"
)

// WriteSRT writes subtitle entries to an SRT file.
func WriteSRT(path string, subs []SubtitleEntry, cpl int) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	for _, s := range subs {
		lines := wrapTwoLines(s.Text, cpl)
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

// wrapTwoLines splits text into at most two lines. Text that fits in cpl
// stays on one line. Otherwise the break point is chosen by bestLineBreak:
// both lines within cpl when possible, preferring punctuation, spaces and
// phrase boundaries, never splitting a katakana/Latin word or a number when an
// alternative exists, and respecting Japanese line-start/line-end rules.
func wrapTwoLines(text string, cpl int) []string {
	runes := []rune(text)
	if cpl <= 0 || len(runes) <= cpl {
		return []string{text}
	}
	best := bestLineBreak(runes, cpl)
	if best < 0 {
		return []string{text}
	}
	line1 := strings.TrimSpace(string(runes[:best]))
	line2 := strings.TrimSpace(string(runes[best:]))
	if line1 == "" || line2 == "" {
		return []string{text}
	}
	return []string{line1, line2}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
