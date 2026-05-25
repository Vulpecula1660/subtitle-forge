package subtitle

import (
	"math"
	"sort"

	"github.com/user/elevate/internal/api"
)

// ClampResult holds statistics from the clamping pass.
type ClampResult struct {
	TotalWords     int
	ClampedWords   int
	MedianDuration float64
	Threshold      float64
}

// ClampWordTimestamps fixes anomalous word durations from the STT API.
//
// The ElevenLabs API occasionally returns word tokens with End timestamps
// far beyond the actual spoken duration (e.g., a single word spanning 30-120s
// because the model merged it with a long silence or music section).
//
// Algorithm (based on stable-ts clamp_max):
//  1. Compute median duration of all "normal" word tokens (dur < 3s).
//  2. threshold = median × clampFactor (default 2.5).
//  3. Also enforce an absolute maxWordDur ceiling (default 3.0s).
//  4. For any word where dur > min(threshold, maxWordDur):
//     set word.End = word.Start + clampedDuration.
//     The clamped duration is min(threshold, maxWordDur, 1.0) — never more than 1s.
//
// clampFactor=0 disables clamping entirely.
func ClampWordTimestamps(words []api.Word, clampFactor float64, maxWordDur float64) ClampResult {
	result := ClampResult{TotalWords: len(words)}

	if clampFactor <= 0 {
		return result
	}

	// Collect durations of normal word tokens for median calculation.
	var durs []float64
	for i := range words {
		if words[i].Type != "word" {
			continue
		}
		dur := words[i].End - words[i].Start
		if dur > 0 && dur < 3.0 {
			durs = append(durs, dur)
		}
	}

	if len(durs) == 0 {
		return result
	}

	sort.Float64s(durs)
	median := durs[len(durs)/2]
	result.MedianDuration = median

	// Dynamic threshold from median.
	dynThreshold := median * clampFactor

	// Effective threshold: the smaller of dynamic and absolute max.
	threshold := math.Min(dynThreshold, maxWordDur)
	result.Threshold = threshold

	// Clamped duration: when we fix a word, set it to at most 1.0s
	// or the threshold — whichever is smaller.
	clampTo := math.Min(threshold, 1.0)

	for i := range words {
		if words[i].Type != "word" {
			continue
		}
		dur := words[i].End - words[i].Start
		if dur > threshold {
			words[i].End = words[i].Start + clampTo
			result.ClampedWords++
		}
	}

	return result
}
