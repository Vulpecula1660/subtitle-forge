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

// wrapTwoLines splits text into at most two lines. It balances the two lines
// and prefers punctuation or space break points, while keeping each line within
// cpl characters whenever the text fits in two lines. If the text cannot fit in
// two lines, it still splits once (two lines) rather than dropping text.
func wrapTwoLines(text string, cpl int) []string {
	runes := []rune(text)
	n := len(runes)
	if cpl <= 0 || n <= cpl {
		return []string{text}
	}

	// Split positions that keep both lines within cpl.
	lo, hi := n-cpl, cpl
	if lo < 1 {
		lo = 1
	}
	if hi > n-1 {
		hi = n - 1
	}

	ideal := n / 2
	best, bestDist := -1, n

	// 1. Prefer a punctuation/space break inside the valid range, closest to
	//    the balanced (middle) position.
	for i := lo; i <= hi; i++ {
		if isWrapPoint(runes[i-1]) {
			if d := abs(i - ideal); d < bestDist {
				best, bestDist = i, d
			}
		}
	}

	// 2. No break point in range: split at the middle. Both lines still fit
	//    because ideal is inside [lo, hi] whenever n <= 2*cpl.
	if best < 0 && lo <= ideal && ideal <= hi {
		best = ideal
	}

	// 3. Text too long for two lines at this width. For space-separated text,
	//    prefer a word boundary so a word is not cut in half.
	if best < 0 && strings.ContainsRune(text, ' ') {
		for i := 1; i < n; i++ {
			if runes[i-1] == ' ' {
				if d := abs(i - ideal); d < bestDist {
					best, bestDist = i, d
				}
			}
		}
	}
	if best < 0 {
		best = ideal
		if best < 1 {
			best = 1
		}
		if best > n-1 {
			best = n - 1
		}
	}

	line1 := strings.TrimSpace(string(runes[:best]))
	line2 := strings.TrimSpace(string(runes[best:]))
	if line1 == "" || line2 == "" {
		return []string{text}
	}
	return []string{line1, line2}
}

// isWrapPoint reports whether a line break is allowed after r.
func isWrapPoint(r rune) bool {
	switch r {
	case ' ', ',', ';', '.', '!', '?',
		'\u3001', '\u3002', '\uff0c', '\uff1b', '\uff1a', '\uff01', '\uff1f', '\u2026':
		return true
	}
	return false
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
