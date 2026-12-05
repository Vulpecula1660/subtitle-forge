package subtitle

import (
	"strings"
	"unicode"

	"github.com/Vulpecula1660/subtitle-forge/internal/api"
	"github.com/Vulpecula1660/subtitle-forge/internal/util"
)

// SentenceEntry is a sentence with timing.
type SentenceEntry struct {
	Text         string
	Start        float64
	End          float64
	SpeakerID    string // from diarization (e.g. "speaker_0"); empty if diarize=false
	IsAudioEvent bool
	SpaceBefore  bool         // a space separates this sentence from the previous one
	Words        []WordTiming // per-word timings preserved from API words
}

// SplitOptions tunes sentence splitting.
type SplitOptions struct {
	// PauseSplit forces a new sentence when the silence between two tokens
	// exceeds this many seconds, even without punctuation (0 = off).
	PauseSplit float64
}

// SplitSentences splits API words into sentences using three-tier punctuation.
// Speaker-aware: forces a split whenever speaker_id changes between words.
//   - High priority: ALWAYS split
//   - Medium priority: split if accumulated >= 3 words
//   - Low priority: split if accumulated >= 5 words AND total chars >= 15
func SplitSentences(words []api.Word) []SentenceEntry {
	return SplitSentencesWith(words, SplitOptions{})
}

// SplitSentencesWith is SplitSentences with options.
//
// Spaces come from the API's "spacing" tokens. If the transcript has none
// (older responses), a space is inserted between two non-CJK tokens. Spaces
// next to CJK punctuation (e.g. "、 ") are dropped.
func SplitSentencesWith(words []api.Word, opts SplitOptions) []SentenceEntry {
	hasSpacing := false
	for _, w := range words {
		if w.Type == "spacing" {
			hasSpacing = true
			break
		}
	}

	var sentences []SentenceEntry
	var current []WordTiming
	curSpeaker := ""
	sentenceSpace := false // space before the sentence being accumulated
	pendingSpace := false  // a spacing token was seen since the last word
	lastText := ""         // text of the previous word token (any sentence)
	lastEnd := 0.0
	haveLast := false

	flush := func() {
		if len(current) == 0 {
			return
		}
		// Leading punctuation-only tokens (e.g. an opening 「 split off
		// "、「") carry the previous sentence's time; move them to the first
		// spoken word so the subtitle does not appear early.
		for i := range current {
			if contentRunes(current[i].Text) > 0 {
				for j := 0; j < i; j++ {
					current[j].Start = current[i].Start
					current[j].End = current[i].Start
				}
				break
			}
		}
		text := TextFromWords(current)
		if strings.TrimSpace(text) != "" {
			sentences = append(sentences, SentenceEntry{
				Text:        text,
				Start:       current[0].Start,
				End:         current[len(current)-1].End,
				SpeakerID:   curSpeaker,
				SpaceBefore: sentenceSpace,
				Words:       current,
			})
		}
		current = nil
	}

	pinUntil := -1 // tokens up to this index are pinned to lastEnd (see below)
	for wi, w := range words {
		switch w.Type {
		case "spacing":
			pendingSpace = true
			continue

		case "audio_event":
			flush()
			sentences = append(sentences, SentenceEntry{
				Text:         w.Text,
				Start:        w.Start,
				End:          w.End,
				IsAudioEvent: true,
				SpaceBefore:  true,
			})
			pendingSpace = true
			continue

		case "word":
			space := false
			if haveLast {
				if hasSpacing {
					space = pendingSpace && keepSpace(lastText, w.Text)
				} else {
					space = needsSpace(lastText, w.Text)
				}
			}
			pendingSpace = false

			// Force split on speaker change
			if w.SpeakerID != "" && curSpeaker != "" && w.SpeakerID != curSpeaker {
				flush()
			}
			// Closing punctuation always belongs to the text before it. The
			// API sometimes places it seconds after the last word; pin it to
			// that word so the subtitle does not stay up through the pause.
			closing := contentRunes(w.Text) == 0 && trailingPunct[firstRune(w.Text)]
			if closing && hasContent(current) && w.Start > lastEnd {
				w.Start, w.End = lastEnd, lastEnd
			}
			// Force split on a long pause
			// (unless only punctuation such as an opening 「 is pending).
			if !closing && opts.PauseSplit > 0 && haveLast && hasContent(current) && w.Start-lastEnd > opts.PauseSplit {
				if end := strandedTail(words, wi, lastText); end >= 0 {
					pinUntil = end
				} else {
					flush()
				}
			}
			if wi <= pinUntil && w.Start > lastEnd {
				w.Start, w.End = lastEnd, lastEnd
			}
			if w.SpeakerID != "" {
				curSpeaker = w.SpeakerID
			}

			if len(current) == 0 {
				sentenceSpace = space
				space = false
			}
			current = append(current, WordTiming{Text: w.Text, Start: w.Start, End: w.End, SpaceBefore: space})
			lastText, lastEnd, haveLast = w.Text, w.End, true

			prio := ClassifyPunctuation(w.Text)
			wordCount := len(current)
			charCount := countChars(current)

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

// strandedTail detects the API timing a word's last character(s) seconds
// late, e.g. "ありがとうございま" … 8s … "す。". If the text before the
// pause has no punctuation and what follows is at most two characters
// closing the sentence, the tail is kept with the sentence. Returns the index
// of the last token of the tail, or -1.
func strandedTail(words []api.Word, i int, prevText string) int {
	if ClassifyPunctuation(prevText) != PunctNone {
		return -1
	}
	chars := 0
	for j := i; j < len(words); j++ {
		w := words[j]
		if w.Type == "spacing" {
			continue
		}
		if w.Type != "word" {
			return -1
		}
		chars += contentRunes(w.Text)
		if chars > 2 {
			return -1
		}
		if p := ClassifyPunctuation(w.Text); p == PunctHigh || p == PunctMedium {
			if chars == 0 {
				return -1
			}
			return j
		}
	}
	return -1
}

// TextFromWords joins word timings into display text.
func TextFromWords(words []WordTiming) string {
	var b strings.Builder
	for i, w := range words {
		if i > 0 && w.SpaceBefore {
			b.WriteByte(' ')
		}
		b.WriteString(w.Text)
	}
	return b.String()
}

// keepSpace reports whether an API spacing token between a and b should be
// kept. Spaces next to CJK punctuation are an artifact ("、 ") and dropped.
func keepSpace(a, b string) bool {
	ra, rb := lastRune(a), firstRune(b)
	return !util.IsCJKPunctuation(ra) && !util.IsCJKPunctuation(rb) && !isFullwidthPunct(ra) && !isFullwidthPunct(rb)
}

// needsSpace is the fallback when the transcript has no spacing tokens:
// separate two tokens with a space unless either side is CJK.
func needsSpace(a, b string) bool {
	ra, rb := lastRune(a), firstRune(b)
	if ra == 0 || rb == 0 {
		return false
	}
	if util.IsCJK(ra) || util.IsCJK(rb) || util.IsCJKPunctuation(ra) || util.IsCJKPunctuation(rb) ||
		isFullwidthPunct(ra) || isFullwidthPunct(rb) {
		return false
	}
	// No space before closing punctuation or after opening brackets.
	if unicode.IsPunct(rb) && strings.ContainsRune(".,!?;:)]}'\"", rb) {
		return false
	}
	if strings.ContainsRune("([{", ra) {
		return false
	}
	return true
}

// isFullwidthPunct covers CJK brackets and full-width forms not listed in
// util.IsCJKPunctuation (e.g. 」『』〈〉).
func isFullwidthPunct(r rune) bool {
	return (r >= 0x3000 && r <= 0x303F) || (r >= 0xFF00 && r <= 0xFF65 && !unicode.IsLetter(r) && !unicode.IsDigit(r))
}

func firstRune(s string) rune {
	for _, r := range s {
		return r
	}
	return 0
}

func lastRune(s string) rune {
	r := []rune(s)
	if len(r) == 0 {
		return 0
	}
	return r[len(r)-1]
}

func hasContent(words []WordTiming) bool {
	for _, w := range words {
		if contentRunes(w.Text) > 0 {
			return true
		}
	}
	return false
}

func countChars(words []WordTiming) int {
	n := 0
	for _, w := range words {
		n += util.CharCount(w.Text)
	}
	return n
}
