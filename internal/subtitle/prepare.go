package subtitle

import (
	"math"
	"unicode"

	"github.com/Vulpecula1660/subtitle-forge/internal/api"
)

// trailingPunct is punctuation that closes the preceding text: sentence and
// clause enders, separators and closing brackets/quotes. When the API glues
// one of these to the *front* of a token, it belongs to the previous sentence.
var trailingPunct = map[rune]bool{
	'.': true, '!': true, '?': true, ',': true, ';': true, ':': true,
	')': true, ']': true, '}': true, '"': true, '\'': true,
	'。': true, '！': true, '？': true, '，': true, '、': true, '；': true, '：': true,
	'」': true, '』': true, '）': true, '】': true, '》': true, '〉': true,
	'”': true, '’': true, '…': true, '‥': true,
}

// SplitMergedTokens fixes tokens where Scribe glued closing punctuation to the
// start of the next word, e.g. "。2", "。「50", "？3", "、SNS".
//
// Such a token starts at the punctuation (the end of the previous sentence)
// and ends where the word is actually spoken, so it spans the whole pause
// between the two sentences. Left alone it prevents sentence splitting (the
// punctuation is not the last rune) and makes the next sentence appear
// seconds before it is spoken.
//
// The token is split into a zero-length punctuation token at the original
// start, followed by the word. If the original token is much longer than the
// word could plausibly take to say, the word is anchored to the original end
// (the next token normally starts there) and given an estimated duration.
//
// It returns a new slice; the input is not modified.
func SplitMergedTokens(words []api.Word) []api.Word {
	out := make([]api.Word, 0, len(words)+16)
	for _, w := range words {
		if w.Type != "word" {
			out = append(out, w)
			continue
		}
		runes := []rune(w.Text)
		k := 0
		for k < len(runes) && trailingPunct[runes[k]] {
			k++
		}
		if k == 0 || k == len(runes) {
			out = append(out, w)
			continue
		}

		punct := w
		punct.Text = string(runes[:k])
		punct.End = w.Start

		rest := w
		rest.Text = string(runes[k:])
		est := estimateSpokenDuration(runes[k:])
		if dur := w.End - w.Start; dur > est+0.3 {
			rest.Start = w.End - est
		}
		out = append(out, punct, rest)
	}
	return out
}

// estimateSpokenDuration gives a rough upper estimate of how long it takes to
// say a token. Digits and Latin letters inside CJK speech are read out as
// several syllables each, so the per-rune estimate is generous.
func estimateSpokenDuration(runes []rune) float64 {
	n := 0
	for _, r := range runes {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			n++
		}
	}
	if n == 0 {
		return 0
	}
	return math.Min(math.Max(0.12*float64(n), 0.15), 1.0)
}

// contentRunes counts letters and digits in a token (punctuation is ignored).
func contentRunes(text string) int {
	n := 0
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			n++
		}
	}
	return n
}
