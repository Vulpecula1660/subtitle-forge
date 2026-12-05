package subtitle

import (
	"math"

	"github.com/Vulpecula1660/subtitle-forge/internal/util"
)

// splitLongSentences breaks sentences that cannot be shown as a single
// subtitle — text that does not fit in maxLines×cpl, or speech longer than
// maxDur — at the best word boundary. Without this the merger would keep
// the whole sentence and postProcess would cut its display time at maxDur
// while it is still being spoken.
//
// Split points are scored by the pause between the words (longer is better),
// the line-break quality of the boundary (punctuation, phrase boundary, never
// inside a word) and how evenly the two halves come out. Parts are split
// recursively until they fit.
func splitLongSentences(sentences []SentenceEntry, cpl, maxLines int, maxDur float64) []SentenceEntry {
	var out []SentenceEntry
	for _, s := range sentences {
		out = appendSplit(out, s, cpl, maxLines, maxDur, 0)
	}
	return out
}

func appendSplit(out []SentenceEntry, s SentenceEntry, cpl, maxLines int, maxDur float64, depth int) []SentenceEntry {
	if s.IsAudioEvent || len(s.Words) < 2 || depth > 16 ||
		(fitsWrapped(s.Text, cpl, maxLines) && s.End-s.Start <= maxDur) {
		return append(out, s)
	}
	k := bestSentenceSplit(s.Words)
	if k <= 0 {
		return append(out, s)
	}
	left := sentenceFromWords(s, s.Words[:k], s.SpaceBefore)
	rightWords := append([]WordTiming(nil), s.Words[k:]...)
	space := rightWords[0].SpaceBefore
	rightWords[0].SpaceBefore = false
	right := sentenceFromWords(s, rightWords, space)

	out = appendSplit(out, left, cpl, maxLines, maxDur, depth+1)
	return appendSplit(out, right, cpl, maxLines, maxDur, depth+1)
}

func sentenceFromWords(parent SentenceEntry, words []WordTiming, spaceBefore bool) SentenceEntry {
	return SentenceEntry{
		Text:        TextFromWords(words),
		Start:       words[0].Start,
		End:         words[len(words)-1].End,
		SpeakerID:   parent.SpeakerID,
		SpaceBefore: spaceBefore,
		Words:       words,
	}
}

// bestSentenceSplit returns k such that the sentence is split before
// words[k], or -1.
func bestSentenceSplit(words []WordTiming) int {
	text := []rune(TextFromWords(words))
	// rune index where each word starts (after its leading space)
	pos := make([]int, len(words))
	p := 0
	for i, w := range words {
		if i > 0 && w.SpaceBefore {
			p++
		}
		pos[i] = p
		p += len([]rune(w.Text))
	}
	total := float64(util.CharCount(string(text)))

	best, bestScore := -1, math.Inf(1)
	for k := 1; k < len(words); k++ {
		c := breakCost(text, pos[k])
		if math.IsInf(c, 1) {
			continue
		}
		left := float64(trimmedLen(text[:pos[k]]))
		right := float64(trimmedLen(text[pos[k]:]))
		if left == 0 || right == 0 {
			continue
		}
		pause := math.Min(math.Max(words[k].Start-words[k-1].End, 0), 2.0)
		score := 2*c - 6*pause + 10*math.Abs(left-right)/total
		if left < 4 || right < 4 {
			score += 20 // avoid one-word fragments
		}
		if score < bestScore {
			best, bestScore = k, score
		}
	}
	return best
}

// fitsWrapped reports whether text can be displayed in maxLines lines of cpl
// characters without breaking inside a word.
func fitsWrapped(text string, cpl, maxLines int) bool {
	runes := []rune(text)
	if cpl <= 0 || len(runes) <= cpl {
		return true
	}
	if maxLines < 2 || len(runes) > cpl*maxLines+1 {
		return false
	}
	br := bestLineBreak(runes, cpl)
	if br < 0 {
		return false
	}
	return trimmedLen(runes[:br]) <= cpl && trimmedLen(runes[br:]) <= cpl && breakCost(runes, br) < costInsideWord
}
