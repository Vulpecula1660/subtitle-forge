package subtitle

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/Vulpecula1660/subtitle-forge/internal/api"
)

// ---------------------------------------------------------------------------
// Preset selection tests
// ---------------------------------------------------------------------------

func TestPresetForLanguage(t *testing.T) {
	tests := []struct {
		lang         string
		wantFont     string
		wantCPL      int
		wantFontSize int
	}{
		// Simplified Chinese variants
		{"zh", "Noto Sans CJK SC", 18, 54},
		{"zh-cn", "Noto Sans CJK SC", 18, 54},
		{"zh-sg", "Noto Sans CJK SC", 18, 54},
		{"cmn", "Noto Sans CJK SC", 18, 54},
		{"zho", "Noto Sans CJK SC", 18, 54},
		{"zh-hans", "Noto Sans CJK SC", 18, 54},
		// Traditional Chinese variants
		{"zh-tw", "Noto Sans CJK TC", 18, 54},
		{"zh-hk", "Noto Sans CJK TC", 18, 54},
		{"zh-hant", "Noto Sans CJK TC", 18, 54},
		{"yue", "Noto Sans CJK TC", 18, 54},
		// Japanese
		{"ja", "Noto Sans CJK JP", 16, 54},
		{"jpn", "Noto Sans CJK JP", 16, 54},
		{"ja-jp", "Noto Sans CJK JP", 16, 54},
		// Korean
		{"ko", "Noto Sans CJK KR", 18, 54},
		{"kor", "Noto Sans CJK KR", 18, 54},
		{"ko-kr", "Noto Sans CJK KR", 18, 54},
		// Latin/Cyrillic/default
		{"en", "Noto Sans", 42, 52},
		{"ru", "Noto Sans", 42, 52},
		{"de", "Noto Sans", 42, 52},
		{"", "Noto Sans", 42, 52},
		{"fr-ca", "Noto Sans", 42, 52},
		// Case insensitivity
		{"ZH-CN", "Noto Sans CJK SC", 18, 54},
		{"JA", "Noto Sans CJK JP", 16, 54},
	}

	for _, tt := range tests {
		t.Run(tt.lang, func(t *testing.T) {
			p := PresetForLanguage(tt.lang)
			if p.FontName != tt.wantFont {
				t.Errorf("lang=%q: FontName = %q, want %q", tt.lang, p.FontName, tt.wantFont)
			}
			if p.CharsPerLine != tt.wantCPL {
				t.Errorf("lang=%q: CharsPerLine = %d, want %d", tt.lang, p.CharsPerLine, tt.wantCPL)
			}
			if p.FontSize != tt.wantFontSize {
				t.Errorf("lang=%q: FontSize = %d, want %d", tt.lang, p.FontSize, tt.wantFontSize)
			}
			// All presets should have positive blur
			if p.Blur <= 0 {
				t.Errorf("lang=%q: Blur = %f, want > 0", tt.lang, p.Blur)
			}
		})
	}
}

func TestASSConfigForLanguage(t *testing.T) {
	cfg := ASSConfigForLanguage("zh-cn")
	if cfg.FontName != "Noto Sans CJK SC" {
		t.Errorf("FontName = %q, want Noto Sans CJK SC", cfg.FontName)
	}
	if cfg.FontSize != 54 {
		t.Errorf("FontSize = %d, want 54", cfg.FontSize)
	}
	if cfg.Bold != -1 {
		t.Errorf("Bold = %d, want -1", cfg.Bold)
	}
	if cfg.Outline != 2.5 {
		t.Errorf("Outline = %f, want 2.5", cfg.Outline)
	}
	if cfg.MarginL != 120 {
		t.Errorf("MarginL = %d, want 120", cfg.MarginL)
	}
	if cfg.WrapStyle != 3 {
		t.Errorf("WrapStyle = %d, want 3", cfg.WrapStyle)
	}
	if cfg.BackColor != "&HA0000000" {
		t.Errorf("BackColor = %q, want &HA0000000", cfg.BackColor)
	}
}

// ---------------------------------------------------------------------------
// ASS output tests
// ---------------------------------------------------------------------------

func TestWriteASS_Basic(t *testing.T) {
	subs := []SubtitleEntry{
		{
			Index: 1,
			Text:  "你好世界",
			Start: 1.0,
			End:   3.0,
			Words: []WordTiming{
				{Text: "你好", Start: 1.0, End: 1.8},
				{Text: "世界", Start: 1.9, End: 2.8},
			},
		},
		{
			Index: 2,
			Text:  "Hello world",
			Start: 5.0,
			End:   7.0,
			Words: []WordTiming{
				{Text: "Hello", Start: 5.0, End: 5.5},
				{Text: "world", Start: 5.6, End: 6.8},
			},
		},
	}

	tmpFile := t.TempDir() + "/test.ass"
	cfg := ASSConfigForLanguage("zh")
	cfg.IsCJK = true
	cfg.CharsPerLine = 18
	cfg.Karaoke = true

	err := WriteASS(tmpFile, subs, cfg)
	if err != nil {
		t.Fatalf("WriteASS failed: %v", err)
	}

	data, err := os.ReadFile(tmpFile)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	content := string(data)

	// Check script info
	if !strings.Contains(content, "[Script Info]") {
		t.Error("missing [Script Info] section")
	}
	if !strings.Contains(content, "ScriptType: v4.00+") {
		t.Error("missing script type")
	}
	if !strings.Contains(content, "WrapStyle: 3") {
		t.Error("missing WrapStyle: 3")
	}

	// Check styles
	if !strings.Contains(content, "[V4+ Styles]") {
		t.Error("missing [V4+ Styles] section")
	}
	if !strings.Contains(content, "Style: Default") {
		t.Error("missing Default style")
	}

	// Check float outline/shadow in style line
	if !strings.Contains(content, "2.5,1.0,2,120,120,50") {
		t.Errorf("style line missing expected float outline/shadow and margins, content:\n%s", content)
	}

	// Check bold=-1 in style line
	if !strings.Contains(content, "&HA0000000,-1,0,0,0") {
		t.Errorf("style line missing Bold=-1, content:\n%s", content)
	}

	// Check events
	if !strings.Contains(content, "[Events]") {
		t.Error("missing [Events] section")
	}

	// Check karaoke tags present with blur merged into first tag
	// kf durations: 你好 Start=1.0 → next Start=1.9 = 90cs; 世界 Start=1.9 → sub.End=3.0 = 110cs
	if !strings.Contains(content, "{\\blur0.8\\kf90}你好") {
		t.Errorf("missing merged blur+karaoke tag for 你好, content:\n%s", content)
	}
	if !strings.Contains(content, "{\\kf110}世界") {
		t.Errorf("missing karaoke tag for 世界, content:\n%s", content)
	}

	// Check timestamps
	if !strings.Contains(content, "0:00:01.00") {
		t.Error("missing start timestamp 0:00:01.00")
	}
	if !strings.Contains(content, "0:00:03.00") {
		t.Error("missing end timestamp 0:00:03.00")
	}
}

func TestWriteASS_NoWords_PlainText(t *testing.T) {
	subs := []SubtitleEntry{
		{
			Index: 1,
			Text:  "No word timings here",
			Start: 0.0,
			End:   2.0,
			Words: nil,
		},
	}

	tmpFile := t.TempDir() + "/test_plain.ass"
	cfg := ASSConfigForLanguage("en")

	err := WriteASS(tmpFile, subs, cfg)
	if err != nil {
		t.Fatalf("WriteASS failed: %v", err)
	}

	data, _ := os.ReadFile(tmpFile)
	content := string(data)

	// Should have dialogue but no karaoke tags
	if !strings.Contains(content, "Dialogue:") {
		t.Error("missing Dialogue line")
	}
	if strings.Contains(content, "\\kf") {
		t.Error("should not have karaoke tags when no word timings")
	}
	// Plain text should have blur prefix
	if !strings.Contains(content, "{\\blur0.8}") {
		t.Errorf("missing blur prefix in plain text mode, content:\n%s", content)
	}
}

func TestWriteASS_NoKaraoke(t *testing.T) {
	subs := []SubtitleEntry{
		{
			Index: 1,
			Text:  "你好世界",
			Start: 1.0,
			End:   3.0,
			Words: []WordTiming{
				{Text: "你好", Start: 1.0, End: 1.8},
				{Text: "世界", Start: 1.9, End: 2.8},
			},
		},
	}

	tmpFile := t.TempDir() + "/test_nokaraoke.ass"
	cfg := ASSConfigForLanguage("zh")
	cfg.IsCJK = true
	cfg.Karaoke = false

	err := WriteASS(tmpFile, subs, cfg)
	if err != nil {
		t.Fatalf("WriteASS failed: %v", err)
	}

	data, _ := os.ReadFile(tmpFile)
	content := string(data)

	if !strings.Contains(content, "Dialogue:") {
		t.Error("missing Dialogue line")
	}
	if strings.Contains(content, "\\kf") {
		t.Error("should not have karaoke tags when Karaoke=false")
	}
	// Should have blur prefix + plain text
	if !strings.Contains(content, "{\\blur0.8}你好世界") {
		t.Errorf("missing blur+plain text, content:\n%s", content)
	}
}

func TestWriteASS_BlurDisabled(t *testing.T) {
	subs := []SubtitleEntry{
		{
			Index: 1,
			Text:  "test",
			Start: 0.0,
			End:   1.0,
		},
	}

	tmpFile := t.TempDir() + "/test_noblur.ass"
	cfg := ASSConfigForLanguage("en")
	cfg.Blur = 0 // explicitly disabled

	err := WriteASS(tmpFile, subs, cfg)
	if err != nil {
		t.Fatalf("WriteASS failed: %v", err)
	}

	data, _ := os.ReadFile(tmpFile)
	content := string(data)

	if strings.Contains(content, "\\blur") {
		t.Errorf("should not have blur tag when Blur=0, content:\n%s", content)
	}
}

func TestWriteASS_BlurWithKaraoke(t *testing.T) {
	subs := []SubtitleEntry{
		{
			Index: 1,
			Text:  "Hello world",
			Start: 0.0,
			End:   2.0,
			Words: []WordTiming{
				{Text: "Hello", Start: 0.0, End: 0.8},
				{Text: "world", Start: 0.9, End: 1.8},
			},
		},
	}

	tmpFile := t.TempDir() + "/test_blur_karaoke.ass"
	cfg := ASSConfigForLanguage("en")
	cfg.Karaoke = true

	err := WriteASS(tmpFile, subs, cfg)
	if err != nil {
		t.Fatalf("WriteASS failed: %v", err)
	}

	data, _ := os.ReadFile(tmpFile)
	content := string(data)

	// First word should have merged blur+kf tag
	// Hello Start=0.0 → next Start=0.9 = 90cs; world Start=0.9 → sub.End=2.0 = 110cs
	if !strings.Contains(content, "{\\blur0.8\\kf90}Hello") {
		t.Errorf("missing merged blur+kf tag for Hello, content:\n%s", content)
	}
	// Second word should have only kf tag
	if !strings.Contains(content, "{\\kf110}world") {
		t.Errorf("missing kf tag for world, content:\n%s", content)
	}
}

func TestWriteASS_LineBreak(t *testing.T) {
	subs := []SubtitleEntry{
		{
			Index: 1,
			Text:  "这是一个很长的句子需要换行显示才能正确阅读",
			Start: 0.0,
			End:   5.0,
			Words: []WordTiming{
				{Text: "这是", Start: 0.0, End: 0.5},
				{Text: "一个", Start: 0.5, End: 1.0},
				{Text: "很长的", Start: 1.0, End: 1.5},
				{Text: "句子", Start: 1.5, End: 2.0},
				{Text: "需要", Start: 2.0, End: 2.5},
				{Text: "换行", Start: 2.5, End: 3.0},
				{Text: "显示", Start: 3.0, End: 3.5},
				{Text: "才能", Start: 3.5, End: 4.0},
				{Text: "正确", Start: 4.0, End: 4.5},
				{Text: "阅读", Start: 4.5, End: 5.0},
			},
		},
	}

	tmpFile := t.TempDir() + "/test_linebreak.ass"
	cfg := ASSConfigForLanguage("zh")
	cfg.IsCJK = true
	cfg.CharsPerLine = 12 // force line break
	cfg.Karaoke = true

	err := WriteASS(tmpFile, subs, cfg)
	if err != nil {
		t.Fatalf("WriteASS failed: %v", err)
	}

	data, _ := os.ReadFile(tmpFile)
	content := string(data)

	if !strings.Contains(content, "\\N") {
		t.Errorf("expected \\N line break in long subtitle, got:\n%s", content)
	}
	// Line break text should still have blur merged into first word
	if !strings.Contains(content, "{\\blur0.8\\kf50}") {
		t.Errorf("missing blur+kf tag after line break rebuild, content:\n%s", content)
	}
}

func TestWriteASS_LatinPresetDefaults(t *testing.T) {
	// Verify Latin/Cyrillic preset produces correct style line
	subs := []SubtitleEntry{
		{Index: 1, Text: "Test", Start: 0.0, End: 1.0},
	}

	tmpFile := t.TempDir() + "/test_latin.ass"
	cfg := ASSConfigForLanguage("en")

	err := WriteASS(tmpFile, subs, cfg)
	if err != nil {
		t.Fatalf("WriteASS failed: %v", err)
	}

	data, _ := os.ReadFile(tmpFile)
	content := string(data)

	if !strings.Contains(content, "Noto Sans") {
		t.Error("missing Noto Sans font name")
	}
	// Check font size 52 in style line
	if !strings.Contains(content, "Noto Sans,52,") {
		t.Errorf("missing FontSize 52, content:\n%s", content)
	}
	// Spacing should be 0.2 for Latin
	if !strings.Contains(content, "0.2,0,1,2.2,1.0") {
		t.Errorf("missing Latin spacing/outline/shadow values, content:\n%s", content)
	}
}

func TestPipeline_PreservesWordTimings(t *testing.T) {
	words := []api.Word{
		{Text: "你好", Start: 0.0, End: 0.5, Type: "word"},
		{Text: "世界。", Start: 0.6, End: 1.2, Type: "word"},
		{Text: "再见", Start: 2.0, End: 2.5, Type: "word"},
		{Text: "朋友。", Start: 2.6, End: 3.2, Type: "word"},
	}

	cfg := PipelineConfig{
		MinDuration:       0.5,
		MaxDuration:       7.0,
		MinGap:            0.04,
		CJKCPS:            9,
		LatinCPS:          20,
		CJKCharsPerLine:   25,
		LatinCharsPerLine: 42,
		MaxLines:          2,
		LanguageCode:      "zh",
		ClampFactor:       0,
		MaxWordDuration:   3.0,
	}

	result := RunPipeline(words, cfg)

	if len(result.Subtitles) == 0 {
		t.Fatal("expected at least one subtitle")
	}

	for i, sub := range result.Subtitles {
		if len(sub.Words) == 0 {
			t.Errorf("subtitle %d (%q) has no word timings", i+1, sub.Text)
		}
	}

	if len(result.Subtitles) >= 1 {
		sub := result.Subtitles[0]
		if len(sub.Words) != 2 {
			t.Errorf("first subtitle: expected 2 words, got %d", len(sub.Words))
		}
		if sub.Words[0].Text != "你好" {
			t.Errorf("first word: expected 你好, got %s", sub.Words[0].Text)
		}
	}
}

func TestWriteASS_RealTranscript(t *testing.T) {
	data, err := os.ReadFile("../../test_files/harry_potter.transcript.json")
	if err != nil {
		t.Skip("test file not available")
	}

	var transcript struct {
		Words []api.Word `json:"words"`
	}
	if err := json.Unmarshal(data, &transcript); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	cfg := PipelineConfig{
		MinDuration:       0.83,
		MaxDuration:       7.0,
		MinGap:            0.083,
		CJKCPS:            9,
		LatinCPS:          20,
		CJKCharsPerLine:   25,
		LatinCharsPerLine: 42,
		MaxLines:          2,
		LanguageCode:      "zh",
		ClampFactor:       2.5,
		MaxWordDuration:   3.0,
	}

	pipeResult := RunPipeline(transcript.Words, cfg)

	// Verify word timings are preserved
	withWords := 0
	totalWords := 0
	for _, sub := range pipeResult.Subtitles {
		if len(sub.Words) > 0 {
			withWords++
			totalWords += len(sub.Words)
		}
	}

	t.Logf("Total subtitles: %d", len(pipeResult.Subtitles))
	t.Logf("Subtitles with word timings: %d (%.1f%%)",
		withWords, float64(withWords)/float64(len(pipeResult.Subtitles))*100)
	t.Logf("Total word timings: %d", totalWords)

	if withWords == 0 {
		t.Fatal("no subtitles have word timings")
	}

	// Write ASS file with language-aware config
	assPath := "../../test_files/harry_potter.ass"
	assCfg := ASSConfigForLanguage("zh")
	assCfg.Title = "Harry Potter and the Sorcerer's Stone (Mandarin)"
	assCfg.IsCJK = true
	assCfg.CharsPerLine = 25
	assCfg.Karaoke = true

	if err := WriteASS(assPath, pipeResult.Subtitles, assCfg); err != nil {
		t.Fatalf("WriteASS failed: %v", err)
	}

	info, err := os.Stat(assPath)
	if err != nil {
		t.Fatalf("ASS file not created: %v", err)
	}
	t.Logf("ASS file size: %d bytes", info.Size())

	assData, _ := os.ReadFile(assPath)
	content := string(assData)

	dialogueCount := strings.Count(content, "\nDialogue:")
	t.Logf("Dialogue lines: %d", dialogueCount)

	karaokeCount := strings.Count(content, "\\kf")
	t.Logf("Karaoke tags: %d", karaokeCount)

	blurCount := strings.Count(content, "\\blur0.8")
	t.Logf("Blur tags: %d", blurCount)

	if dialogueCount == 0 {
		t.Error("no Dialogue lines in ASS output")
	}
	if karaokeCount == 0 {
		t.Error("no karaoke tags in ASS output")
	}
	if blurCount == 0 {
		t.Error("no blur tags in ASS output")
	}
	// Every dialogue line should have exactly one blur tag
	if blurCount != dialogueCount {
		t.Errorf("blur count (%d) != dialogue count (%d) — each line should have one blur tag",
			blurCount, dialogueCount)
	}

	// Verify new style defaults in output
	if !strings.Contains(content, "Noto Sans CJK SC") {
		t.Error("missing Noto Sans CJK SC font in style")
	}
	if !strings.Contains(content, "WrapStyle: 3") {
		t.Error("missing WrapStyle: 3 in script info")
	}
}

func TestFormatASSTime(t *testing.T) {
	subs := []SubtitleEntry{
		{Index: 1, Text: "test", Start: 3661.55, End: 3665.0},
	}

	tmpFile := t.TempDir() + "/test_time.ass"
	cfg := ASSConfigForLanguage("en")
	err := WriteASS(tmpFile, subs, cfg)
	if err != nil {
		t.Fatalf("WriteASS failed: %v", err)
	}

	data, _ := os.ReadFile(tmpFile)
	content := string(data)

	if !strings.Contains(content, "1:01:01.55") {
		t.Errorf("expected timestamp 1:01:01.55 in output, got:\n%s", content)
	}
}
