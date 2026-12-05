package subtitle

import (
	"math"
	"sort"

	"github.com/Vulpecula1660/subtitle-forge/internal/api"
)

// minClampThreshold is the shortest token duration that is ever treated as
// anomalous. Single CJK characters have a median duration of ~0.1s, so a
// purely relative threshold would flag ordinary drawn-out syllables.
const minClampThreshold = 1.0

// ClampResult holds statistics from the clamping pass.
type ClampResult struct {
	TotalWords     int
	ClampedWords   int
	MedianDuration float64 // median duration per letter/digit
	Threshold      float64 // threshold for a single-character token
	factor         float64
	maxWordDur     float64
}

// ThresholdFor returns the anomaly threshold for a token with n letters/digits.
func (r ClampResult) ThresholdFor(n int) float64 {
	if n < 1 {
		n = 1
	}
	t := math.Max(r.MedianDuration*r.factor*float64(n), minClampThreshold)
	return math.Min(t, r.maxWordDur)
}

// ClampWordTimestamps fixes anomalous word durations from the STT API.
//
// The API occasionally returns tokens whose span includes a long silence or
// music section. Run SplitMergedTokens first: most such tokens are punctuation
// glued to the next word, and those are better fixed by splitting.
//
// Algorithm (loosely based on stable-ts clamp_max):
//  1. Compute the median duration per letter/digit over normal tokens (< 3s).
//     Using a per-character median keeps the threshold meaningful for both
//     word-level (Latin) and character-level (CJK) tokens.
//  2. threshold(token) = max(median × clampFactor × chars, 1.0s), capped at
//     maxWordDur.
//  3. A token longer than its threshold is shrunk to max(median × factor ×
//     chars, 0.25s). The silence is assumed to be on the side facing a
//     sentence boundary: a token that starts a sentence keeps its End (the
//     silence is before it), any other token keeps its Start.
//
// clampFactor=0 disables clamping entirely. Words are modified in place.
func ClampWordTimestamps(words []api.Word, clampFactor float64, maxWordDur float64) ClampResult {
	result := ClampResult{TotalWords: len(words), factor: clampFactor, maxWordDur: maxWordDur}

	if clampFactor <= 0 {
		return result
	}
	if result.maxWordDur <= 0 {
		result.maxWordDur = math.Inf(1)
	}

	var perRune []float64
	for i := range words {
		if words[i].Type != "word" {
			continue
		}
		n := contentRunes(words[i].Text)
		dur := words[i].End - words[i].Start
		if n > 0 && dur > 0 && dur < 3.0 {
			perRune = append(perRune, dur/float64(n))
		}
	}
	if len(perRune) == 0 {
		return result
	}
	sort.Float64s(perRune)
	result.MedianDuration = perRune[len(perRune)/2]
	result.Threshold = result.ThresholdFor(1)

	prevEndsSentence := true // start of transcript counts as a boundary
	for i := range words {
		w := &words[i]
		if w.Type != "word" {
			continue
		}
		n := contentRunes(w.Text)
		if n == 0 {
			// punctuation-only token
			prevEndsSentence = ClassifyPunctuation(w.Text) <= PunctMedium
			continue
		}

		dur := w.End - w.Start
		if th := result.ThresholdFor(n); dur > th {
			target := math.Min(math.Max(result.MedianDuration*clampFactor*float64(n), 0.25), th)
			if prevEndsSentence {
				w.Start = w.End - target
			} else {
				w.End = w.Start + target
			}
			result.ClampedWords++
		}
		prevEndsSentence = ClassifyPunctuation(w.Text) <= PunctMedium
	}

	return result
}
