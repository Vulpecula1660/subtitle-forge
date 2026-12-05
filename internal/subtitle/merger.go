package subtitle

import (
	"math"

	"github.com/Vulpecula1660/subtitle-forge/internal/util"
)

// WordTiming holds per-word timing for karaoke/ASS output.
type WordTiming struct {
	Text        string
	Start       float64
	End         float64
	SpaceBefore bool // a space separates this word from the previous one
}

// SubtitleEntry is a final subtitle ready for output.
type SubtitleEntry struct {
	Index     int
	Text      string
	Start     float64
	End       float64
	SpeakerID string       // from diarization; empty if diarize=false
	Words     []WordTiming // per-word timings for ASS karaoke; nil for SRT-only
}

// MergeConfig holds parameters for the merging algorithm.
type MergeConfig struct {
	MinDuration       float64
	MaxDuration       float64
	MinGap            float64
	CJKCPS            int
	LatinCPS          int
	CJKCharsPerLine   int
	LatinCharsPerLine int
	MaxLines          int
	IsCJK             bool
	Linger            float64 // keep a subtitle up to this long after speech ends
	CloseGap          float64 // gaps shorter than this are closed to MinGap
	MaxMergeGap       float64 // never merge across a pause longer than this (0 = 2.0s)
}

// maxLeadIn is how far a subtitle may start before its speech when it needs
// more time to meet the reading speed and the following gap is taken.
const maxLeadIn = 0.4

// MergeSentences merges sentence entries into subtitle entries using
// benefit scoring and eligibility checks, then fixes up display timing.
func MergeSentences(sentences []SentenceEntry, cfg MergeConfig) []SubtitleEntry {
	if len(sentences) == 0 {
		return nil
	}

	cps := float64(cfg.LatinCPS)
	cpl := cfg.LatinCharsPerLine
	if cfg.IsCJK {
		cps = float64(cfg.CJKCPS)
		cpl = cfg.CJKCharsPerLine
	}
	maxMergeGap := cfg.MaxMergeGap
	if maxMergeGap <= 0 {
		maxMergeGap = 2.0
	}

	newEntry := func(s SentenceEntry) SubtitleEntry {
		return SubtitleEntry{Text: s.Text, Start: s.Start, End: s.End, SpeakerID: s.SpeakerID, Words: s.Words}
	}

	var subs []SubtitleEntry
	var cur SubtitleEntry
	have := false

	for si, s := range sentences {
		if s.IsAudioEvent {
			if have {
				subs = append(subs, cur)
			}
			subs = append(subs, SubtitleEntry{Text: s.Text, Start: s.Start, End: s.End})
			have = false
			continue
		}
		if !have {
			cur, have = newEntry(s), true
			continue
		}

		// Never merge across different speakers
		if cur.SpeakerID != "" && s.SpeakerID != "" && cur.SpeakerID != s.SpeakerID {
			subs = append(subs, cur)
			cur = newEntry(s)
			continue
		}

		gap := s.Start - cur.End
		mergedDuration := s.End - cur.Start
		mergedText := mergeText(cur.Text, s.Text, s.SpaceBefore)
		mergedChars := util.CharCount(mergedText)

		eligible := gap >= cfg.MinGap && gap <= maxMergeGap &&
			mergedDuration <= math.Min(cfg.MaxDuration, 6.0) &&
			fitsWrapped(mergedText, cpl, cfg.MaxLines)
		// Reading speed is judged on the time the merged subtitle can
		// actually stay on screen: speech plus linger, up to the next one.
		displayEnd := s.End + cfg.Linger
		if si+1 < len(sentences) {
			displayEnd = math.Min(displayEnd, sentences[si+1].Start-cfg.MinGap)
		}
		displayDur := math.Max(displayEnd, s.End) - cur.Start
		if eligible && displayDur > 0 {
			if float64(mergedChars)/displayDur > dynamicCPSLimit(mergedChars, cps) {
				eligible = false
			}
		}

		if !eligible || mergeBenefit(cur, s, cfg) <= 5.0 {
			subs = append(subs, cur)
			cur = newEntry(s)
			continue
		}

		cur.Text = mergedText
		cur.End = s.End
		words := append([]WordTiming(nil), s.Words...)
		if len(words) > 0 {
			words[0].SpaceBefore = s.SpaceBefore
		}
		cur.Words = append(cur.Words, words...)
	}
	if have {
		subs = append(subs, cur)
	}

	subs = postProcess(subs, cfg, cps)
	return reindex(subs)
}

func mergeText(a, b string, space bool) string {
	if space {
		return a + " " + b
	}
	return a + b
}

func dynamicCPSLimit(chars int, baseCPS float64) float64 {
	switch {
	case chars <= 3:
		return baseCPS * 3.0
	case chars <= 5:
		return baseCPS * 2.0
	case chars <= 10:
		return baseCPS * 1.5
	default:
		return baseCPS
	}
}

func mergeBenefit(cur SubtitleEntry, next SentenceEntry, cfg MergeConfig) float64 {
	benefit := 0.0
	duration := cur.End - cur.Start
	gap := next.Start - cur.End
	chars := util.CharCount(cur.Text)

	// Duration below minimum: bonus
	if duration < cfg.MinDuration {
		benefit += 20.0 * (cfg.MinDuration - duration)
	}

	// Gap bonus
	if gap < 0.3 {
		benefit += 10.0 * (0.3 - gap) / 0.3
	} else if gap < 0.5 {
		benefit += 3.0
	}

	// Short text bonus
	if chars < 3 {
		benefit += 5.0 * float64(3-chars)
	} else if chars < 7 {
		benefit += 2.0 * float64(7-chars)
	}

	return benefit
}

// postProcess turns speech spans into display spans.
//
// For each subtitle (Start/End are still the first/last word times):
//  1. Wanted end = the later of speech end + Linger and the time needed to
//     satisfy MinDuration and the reading speed, capped at MaxDuration.
//  2. The end never runs into the next subtitle: it stops MinGap before it.
//     If the remaining gap would be shorter than CloseGap, the subtitle is
//     extended up to MinGap before the next one so the screen does not blink.
//  3. If the subtitle is still too short for its text (the next one follows
//     closely), it may start up to maxLeadIn earlier, if the previous gap
//     allows.
//
// The result never overlaps, and an end is only cut before the speech ends
// when the next subtitle starts first.
func postProcess(subs []SubtitleEntry, cfg MergeConfig, cps float64) []SubtitleEntry {
	prevEnd := math.Inf(-1)
	for i := range subs {
		s := &subs[i]
		speechEnd := s.End
		chars := util.CharCount(s.Text)
		need := cfg.MinDuration
		if chars > 0 {
			need = math.Max(need, float64(chars)/dynamicCPSLimit(chars, cps))
		}
		need = math.Min(need, cfg.MaxDuration)

		end := math.Max(speechEnd+cfg.Linger, s.Start+need)
		end = math.Min(end, math.Max(s.Start+cfg.MaxDuration, speechEnd))

		if i+1 < len(subs) {
			next := &subs[i+1]
			limit := next.Start - cfg.MinGap
			if limit < s.Start+0.1 {
				// Next subtitle starts (almost) together with this one:
				// delay it rather than overlapping.
				next.Start = s.Start + 0.1 + cfg.MinGap
				if next.End < next.Start+0.1 {
					next.End = next.Start + 0.1
				}
				limit = s.Start + 0.1
			}
			if end > limit || (limit-end < cfg.CloseGap && limit-s.Start <= cfg.MaxDuration) {
				end = limit
			}
		}

		// Still too short to read: start a little earlier if there is room.
		if end-s.Start < need {
			earliest := math.Max(prevEnd+cfg.MinGap, s.Start-maxLeadIn)
			s.Start = math.Max(math.Min(s.Start, end-need), earliest)
		}

		s.End = end
		prevEnd = end
	}
	return subs
}

func reindex(subs []SubtitleEntry) []SubtitleEntry {
	for i := range subs {
		subs[i].Index = i + 1
	}
	return subs
}
