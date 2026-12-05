package subtitle

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/Vulpecula1660/subtitle-forge/internal/api"
)

func TestClampWordTimestamps_Basic(t *testing.T) {
	words := []api.Word{
		{Text: "hello", Start: 0.0, End: 0.3, Type: "word"},
		{Text: "world", Start: 0.4, End: 0.7, Type: "word"},
		{Text: "test", Start: 1.0, End: 1.2, Type: "word"},
		// Anomaly: 30s word
		{Text: "broken", Start: 2.0, End: 32.0, Type: "word"},
		{Text: "ok", Start: 33.0, End: 33.3, Type: "word"},
	}

	result := ClampWordTimestamps(words, 2.5, 3.0)

	if result.ClampedWords != 1 {
		t.Errorf("expected 1 clamped word, got %d", result.ClampedWords)
	}

	// The anomalous word should be clamped
	broken := words[3]
	dur := broken.End - broken.Start
	if dur > 1.0 {
		t.Errorf("anomalous word not clamped: duration=%.2f, expected <=1.0", dur)
	}

	// Normal words untouched
	if words[0].End != 0.3 {
		t.Errorf("normal word modified: end=%.2f, expected 0.3", words[0].End)
	}

	// Surrounding words should NOT be moved (no gap snap)
	if words[4].Start != 33.0 {
		t.Errorf("next word was moved: start=%.2f, expected 33.0", words[4].Start)
	}
}

func TestClampWordTimestamps_Disabled(t *testing.T) {
	words := []api.Word{
		{Text: "broken", Start: 2.0, End: 32.0, Type: "word"},
	}

	result := ClampWordTimestamps(words, 0, 3.0) // factor=0 disables

	if result.ClampedWords != 0 {
		t.Errorf("clamping should be disabled with factor=0")
	}
	if words[0].End != 32.0 {
		t.Errorf("word should not be modified when disabled")
	}
}

func TestClampWordTimestamps_SkipsNonWords(t *testing.T) {
	words := []api.Word{
		{Text: " ", Start: 0.0, End: 50.0, Type: "spacing"},
		{Text: "(music)", Start: 0.0, End: 50.0, Type: "audio_event"},
		{Text: "ok", Start: 0.0, End: 0.3, Type: "word"},
	}

	result := ClampWordTimestamps(words, 2.5, 3.0)

	if result.ClampedWords != 0 {
		t.Errorf("non-word types should not be clamped, got %d", result.ClampedWords)
	}
	// spacing and audio_event should be untouched
	if words[0].End != 50.0 {
		t.Errorf("spacing was modified")
	}
	if words[1].End != 50.0 {
		t.Errorf("audio_event was modified")
	}
}

func TestClampWordTimestamps_PreservesTimeline(t *testing.T) {
	// Clamp must NOT cascade — words after anomaly keep their original Start
	words := []api.Word{
		{Text: "好", Start: 1.0, End: 1.3, Type: "word"},
		{Text: "长", Start: 2.0, End: 60.0, Type: "word"}, // anomaly: 58s
		{Text: "。", Start: 60.0, End: 60.0, Type: "word"},
		{Text: "下", Start: 65.0, End: 65.3, Type: "word"},
		{Text: "一", Start: 65.3, End: 65.5, Type: "word"},
	}

	ClampWordTimestamps(words, 2.5, 3.0)

	// "长" gets clamped
	if words[1].End > 3.0 {
		t.Errorf("anomalous word not clamped: end=%.2f", words[1].End)
	}

	// But "。" at 60.0 must stay at 60.0 (NOT snapped to 3.001)
	if words[2].Start != 60.0 {
		t.Errorf("punctuation was moved: start=%.2f, expected 60.0", words[2].Start)
	}

	// "下" at 65.0 must stay at 65.0
	if words[3].Start != 65.0 {
		t.Errorf("subsequent word was moved: start=%.2f, expected 65.0", words[3].Start)
	}
}

func TestClampWordTimestamps_RealTranscript(t *testing.T) {
	path := "../../test_files/harry_potter.transcript.json"
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Skip("test file not available: harry_potter.transcript.json")
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	var transcript api.TranscribeResponse
	if err := json.Unmarshal(data, &transcript); err != nil {
		t.Fatal(err)
	}

	// Count anomalies before
	anomBefore := 0
	for _, w := range transcript.Words {
		if w.Type == "word" && w.End-w.Start > 3.0 {
			anomBefore++
		}
	}

	result := ClampWordTimestamps(transcript.Words, 2.5, 3.0)

	t.Logf("Total words:       %d", result.TotalWords)
	t.Logf("Median duration:   %.3fs", result.MedianDuration)
	t.Logf("Threshold:         %.3fs", result.Threshold)
	t.Logf("Anomalies before:  %d (>3.0s)", anomBefore)
	t.Logf("Clamped words:     %d", result.ClampedWords)

	// After clamping, no word should exceed threshold
	for _, w := range transcript.Words {
		if w.Type != "word" {
			continue
		}
		dur := w.End - w.Start
		if th := result.ThresholdFor(contentRunes(w.Text)); dur > th+0.001 { // tiny epsilon for float
			t.Errorf("word %q still has dur=%.2f after clamp (threshold=%.3f)",
				w.Text, dur, th)
		}
	}

	if result.ClampedWords == 0 && anomBefore > 0 {
		t.Errorf("expected anomalies to be clamped, got none")
	}
}

func TestClampWordTimestamps_KeepsDrawnOutCJKSyllables(t *testing.T) {
	// Character-level tokens: median ~0.1s. A 0.6s drawn-out syllable is
	// normal speech and must not be clamped.
	var words []api.Word
	for i := 0; i < 20; i++ {
		words = append(words, api.Word{Text: "あ", Start: float64(i) * 0.1, End: float64(i)*0.1 + 0.1, Type: "word"})
	}
	words = append(words, api.Word{Text: "ね", Start: 2.0, End: 2.6, Type: "word"})

	result := ClampWordTimestamps(words, 2.5, 3.0)
	if result.ClampedWords != 0 {
		t.Errorf("expected no clamping, got %d", result.ClampedWords)
	}
}

func TestClampWordTimestamps_SentenceStartKeepsEnd(t *testing.T) {
	// A token right after a sentence end absorbed the pause before it:
	// keep its End (when it is actually spoken), move its Start.
	words := []api.Word{
		{Text: "好", Start: 1.0, End: 1.2, Type: "word"},
		{Text: "。", Start: 1.2, End: 1.2, Type: "word"},
		{Text: "长", Start: 1.2, End: 9.0, Type: "word"},
		{Text: "下", Start: 9.0, End: 9.2, Type: "word"},
	}
	ClampWordTimestamps(words, 2.5, 3.0)
	if words[2].End != 9.0 || words[2].Start < 8.0 {
		t.Errorf("expected start moved toward 9.0, got %.2f-%.2f", words[2].Start, words[2].End)
	}
}
