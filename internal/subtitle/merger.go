package subtitle

import (
	"math"

	"github.com/user/elevate/internal/util"
)

// WordTiming holds per-word timing for karaoke/ASS output.
type WordTiming struct {
	Text  string
	Start float64
	End   float64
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
}

// MergeSentences merges sentence entries into subtitle entries using
// benefit scoring and eligibility checks from PLAN section 7.3.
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

	var subs []SubtitleEntry

	// Start with first sentence as current working subtitle
	cur := SubtitleEntry{
		Text:      sentences[0].Text,
		Start:     sentences[0].Start,
		End:       sentences[0].End,
		SpeakerID: sentences[0].SpeakerID,
		Words:     sentences[0].Words,
	}
	if sentences[0].IsAudioEvent {
		subs = append(subs, cur)
		cur = SubtitleEntry{}
		if len(sentences) == 1 {
			return reindex(subs)
		}
		cur = SubtitleEntry{
			Text:      sentences[1].Text,
			Start:     sentences[1].Start,
			End:       sentences[1].End,
			SpeakerID: sentences[1].SpeakerID,
			Words:     sentences[1].Words,
		}
		sentences = sentences[1:]
	}

	for i := 1; i < len(sentences); i++ {
		s := sentences[i]

		if s.IsAudioEvent {
			// Flush current, emit audio event separately
			if cur.Text != "" {
				subs = append(subs, cur)
			}
			subs = append(subs, SubtitleEntry{Text: s.Text, Start: s.Start, End: s.End})
			cur = SubtitleEntry{}
			continue
		}

		if cur.Text == "" {
			cur = SubtitleEntry{Text: s.Text, Start: s.Start, End: s.End, SpeakerID: s.SpeakerID, Words: s.Words}
			continue
		}

		// Never merge across different speakers
		if cur.SpeakerID != "" && s.SpeakerID != "" && cur.SpeakerID != s.SpeakerID {
			subs = append(subs, cur)
			cur = SubtitleEntry{Text: s.Text, Start: s.Start, End: s.End, SpeakerID: s.SpeakerID, Words: s.Words}
			continue
		}

		// Check merge eligibility
		gap := s.Start - cur.End
		mergedDuration := s.End - cur.Start
		mergedText := mergeText(cur.Text, s.Text, cfg.IsCJK)
		mergedChars := util.CharCount(mergedText)

		eligible := true

		// Gap check
		if gap < cfg.MinGap || gap > 2.0 {
			eligible = false
		}
		// Duration check
		if mergedDuration > math.Min(cfg.MaxDuration, 6.0) {
			eligible = false
		}
		// CPS check
		if mergedDuration > 0 {
			dynCPS := dynamicCPSLimit(mergedChars, cps)
			if float64(mergedChars)/mergedDuration > dynCPS {
				eligible = false
			}
		}
		// Line count check
		if !fitsInLines(mergedText, cpl, cfg.MaxLines) {
			eligible = false
		}

		if !eligible {
			subs = append(subs, cur)
			cur = SubtitleEntry{Text: s.Text, Start: s.Start, End: s.End, SpeakerID: s.SpeakerID, Words: s.Words}
			continue
		}

		// Calculate merge benefit
		benefit := mergeBenefit(cur, s, cfg)
		if benefit <= 5.0 {
			subs = append(subs, cur)
			cur = SubtitleEntry{Text: s.Text, Start: s.Start, End: s.End, SpeakerID: s.SpeakerID, Words: s.Words}
			continue
		}

		// Merge (same speaker or no speaker data)
		cur.Text = mergedText
		cur.End = s.End
		cur.Words = append(cur.Words, s.Words...)
	}

	if cur.Text != "" {
		subs = append(subs, cur)
	}

	// Post-merge: enforce min gap, clamp durations
	subs = postProcess(subs, cfg, cps)
	return reindex(subs)
}

func mergeText(a, b string, isCJK bool) string {
	if EndsWithPunctuation(a) {
		if isCJK {
			return a + b
		}
		return a + " " + b
	}
	if isCJK {
		return a + b
	}
	return a + " " + b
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

func fitsInLines(text string, cpl, maxLines int) bool {
	chars := util.CharCount(text)
	if chars <= cpl {
		return true // single line
	}
	if maxLines < 2 {
		return false
	}
	return chars <= cpl*2 // two lines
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

func postProcess(subs []SubtitleEntry, cfg MergeConfig, cps float64) []SubtitleEntry {
	for i := range subs {
		dur := subs[i].End - subs[i].Start

		// Clamp min duration
		if dur < cfg.MinDuration {
			subs[i].End = subs[i].Start + cfg.MinDuration
		}
		// Clamp max duration
		if dur > cfg.MaxDuration {
			subs[i].End = subs[i].Start + cfg.MaxDuration
		}

		// Extend if CPS too high
		chars := util.CharCount(subs[i].Text)
		dur = subs[i].End - subs[i].Start
		if dur > 0 {
			dynCPS := dynamicCPSLimit(chars, cps)
			if float64(chars)/dur > dynCPS {
				subs[i].End = subs[i].Start + float64(chars)/dynCPS
			}
		}

		// Enforce min gap with next subtitle
		if i+1 < len(subs) {
			gap := subs[i+1].Start - subs[i].End
			if gap < cfg.MinGap {
				subs[i].End = subs[i+1].Start - cfg.MinGap
				if subs[i].End < subs[i].Start {
					subs[i].End = subs[i].Start + cfg.MinDuration
				}
			}
		}
	}
	return subs
}

func reindex(subs []SubtitleEntry) []SubtitleEntry {
	for i := range subs {
		subs[i].Index = i + 1
	}
	return subs
}
