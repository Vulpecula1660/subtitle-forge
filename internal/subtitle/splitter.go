package subtitle

import (
	"github.com/user/elevate/internal/api"
	"github.com/user/elevate/internal/util"
)

// SentenceEntry is a sentence with timing.
type SentenceEntry struct {
	Text         string
	Start        float64
	End          float64
	SpeakerID    string       // from diarization (e.g. "speaker_0"); empty if diarize=false
	IsAudioEvent bool
	Words        []WordTiming // per-word timings preserved from API words
}

// SplitSentences splits API words into sentences using three-tier punctuation.
// Speaker-aware: forces a split whenever speaker_id changes between words.
// Rules from PLAN section 7.2:
//   - High priority: ALWAYS split
//   - Medium priority: split if accumulated >= 3 words
//   - Low priority: split if accumulated >= 5 words AND total chars >= 15
func SplitSentences(words []api.Word) []SentenceEntry {
	var sentences []SentenceEntry
	var current []api.Word
	curSpeaker := "" // tracks speaker_id of current accumulator

	flush := func() {
		if len(current) == 0 {
			return
		}
		text := joinWords(current)
		if text == "" {
			current = current[:0]
			return
		}
		// Extract per-word timings
		var wt []WordTiming
		for _, cw := range current {
			if cw.Type == "word" {
				wt = append(wt, WordTiming{
					Text:  cw.Text,
					Start: cw.Start,
					End:   cw.End,
				})
			}
		}
		sentences = append(sentences, SentenceEntry{
			Text:      text,
			Start:     current[0].Start,
			End:       current[len(current)-1].End,
			SpeakerID: curSpeaker,
			Words:     wt,
		})
		current = current[:0]
	}

	for _, w := range words {
		switch w.Type {
		case "spacing":
			continue

		case "audio_event":
			flush()
			sentences = append(sentences, SentenceEntry{
				Text:         w.Text,
				Start:        w.Start,
				End:          w.End,
				IsAudioEvent: true,
			})
			continue

		case "word":
			// Force split on speaker change
			if w.SpeakerID != "" && curSpeaker != "" && w.SpeakerID != curSpeaker {
				flush()
			}
			// Track speaker for accumulator
			if w.SpeakerID != "" {
				curSpeaker = w.SpeakerID
			}

			current = append(current, w)

			prio := ClassifyPunctuation(w.Text)
			wordCount := len(current)
			charCount := countCharsInWords(current)

			switch prio {
			case PunctHigh:
				flush()
			case PunctMedium:
				if wordCount >= 3 {
					flush()
				}
			case PunctLow:
				if wordCount >= 5 && charCount >= 15 {
					flush()
				}
			}
		}
	}

	flush()
	return sentences
}

// joinWords concatenates word texts with CJK-awareness.
func joinWords(words []api.Word) string {
	if len(words) == 0 {
		return ""
	}
	// Detect if content is CJK based on first substantial word
	isCJK := false
	for _, w := range words {
		if w.Type == "word" && len(w.Text) > 0 {
			isCJK = util.IsCJKText(w.Text)
			break
		}
	}

	result := ""
	for i, w := range words {
		if w.Type != "word" {
			continue
		}
		if i > 0 && result != "" {
			if isCJK {
				// No spaces between CJK words
				result += w.Text
			} else {
				result += " " + w.Text
			}
		} else {
			result += w.Text
		}
	}
	return result
}

func countCharsInWords(words []api.Word) int {
	n := 0
	for _, w := range words {
		if w.Type == "word" {
			n += util.CharCount(w.Text)
		}
	}
	return n
}
