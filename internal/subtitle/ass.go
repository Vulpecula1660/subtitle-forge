package subtitle

import (
	"fmt"
	"math"
	"os"
	"strings"

	"github.com/user/elevate/internal/util"
)

// ---------------------------------------------------------------------------
// Language-aware ASS presets (Netflix TTSG + unanimated fansub standards)
// ---------------------------------------------------------------------------

// ASSPreset defines language-group-specific styling defaults for ASS output.
// Values target 1920x1080 PlayRes with Noto Sans font family.
type ASSPreset struct {
	FontName     string
	FontSize     int
	Bold         int     // -1 = true, 0 = false (ASS convention)
	Outline      float64 // border width (px at PlayRes)
	Shadow       float64 // shadow offset
	Blur         float64 // \blur tag value (Gaussian edge blur)
	Spacing      float64 // inter-character spacing
	MarginL      int
	MarginR      int
	MarginV      int
	CharsPerLine int
	WrapStyle    int // 0=smart, 1=EOL, 2=no wrap, 3=smart+bottom-wider
}

// presetZHCN — Simplified Chinese (mainland PRC, Singapore).
var presetZHCN = ASSPreset{
	FontName: "Noto Sans CJK SC", FontSize: 54, Bold: -1,
	Outline: 2.5, Shadow: 1.0, Blur: 0.8, Spacing: 0,
	MarginL: 120, MarginR: 120, MarginV: 50,
	CharsPerLine: 18, WrapStyle: 3,
}

// presetZHTW — Traditional Chinese (Taiwan, Hong Kong).
var presetZHTW = ASSPreset{
	FontName: "Noto Sans CJK TC", FontSize: 54, Bold: -1,
	Outline: 2.5, Shadow: 1.0, Blur: 0.8, Spacing: 0,
	MarginL: 120, MarginR: 120, MarginV: 50,
	CharsPerLine: 18, WrapStyle: 3,
}

// presetJA — Japanese.
var presetJA = ASSPreset{
	FontName: "Noto Sans CJK JP", FontSize: 54, Bold: -1,
	Outline: 2.5, Shadow: 1.0, Blur: 0.8, Spacing: 0,
	MarginL: 120, MarginR: 120, MarginV: 50,
	CharsPerLine: 16, WrapStyle: 3,
}

// presetKO — Korean.
var presetKO = ASSPreset{
	FontName: "Noto Sans CJK KR", FontSize: 54, Bold: -1,
	Outline: 2.5, Shadow: 1.0, Blur: 0.8, Spacing: 0,
	MarginL: 120, MarginR: 120, MarginV: 50,
	CharsPerLine: 18, WrapStyle: 3,
}

// presetDefault — Latin, Cyrillic, and everything else.
var presetDefault = ASSPreset{
	FontName: "Noto Sans", FontSize: 52, Bold: -1,
	Outline: 2.2, Shadow: 1.0, Blur: 0.8, Spacing: 0.2,
	MarginL: 120, MarginR: 120, MarginV: 50,
	CharsPerLine: 42, WrapStyle: 3,
}

// PresetForLanguage returns the optimal ASSPreset for the given language code.
// Accepts BCP-47 codes (zh, zh-cn, zh-tw, ja, ko), ISO 639-3 (cmn, yue, jpn, kor),
// and ElevenLabs codes (zho). Empty string returns the default (Latin/Cyrillic) preset.
func PresetForLanguage(lang string) ASSPreset {
	lang = strings.ToLower(strings.TrimSpace(lang))

	// Strip region for initial match, but check full code first for zh variants
	switch lang {
	case "zh-cn", "zh-sg", "zh-hans":
		return presetZHCN
	case "zh-tw", "zh-hk", "zh-mo", "zh-hant":
		return presetZHTW
	}

	// Strip region suffix for broader matches
	base := lang
	if idx := strings.IndexAny(lang, "-_"); idx != -1 {
		base = lang[:idx]
	}

	switch base {
	case "zh", "cmn", "zho":
		// Bare "zh" / "cmn" / "zho" → Simplified Chinese (mainland is the default)
		return presetZHCN
	case "yue":
		// Cantonese — typically Traditional Chinese glyphs (HK)
		return presetZHTW
	case "ja", "jpn":
		return presetJA
	case "ko", "kor":
		return presetKO
	default:
		return presetDefault
	}
}

// ---------------------------------------------------------------------------
// ASSConfig — full configuration for ASS output
// ---------------------------------------------------------------------------

// ASSConfig holds style and rendering settings for ASS output.
type ASSConfig struct {
	Title        string  // video title for script info
	FontName     string  // primary font
	FontSize     int     // primary font size
	Bold         int     // -1 = true, 0 = false
	PrimaryColor string  // ASS &HAABBGGRR (default: &H00FFFFFF white)
	KaraokeColor string  // highlight fill color (default: &H0000FFFF yellow)
	OutlineColor string  // text outline (default: &H00000000 black)
	BackColor    string  // shadow/background (default: &HA0000000 semi-transparent black)
	Outline      float64 // outline thickness
	Shadow       float64 // shadow offset
	Blur         float64 // \blur tag value (per-line override, not a Style field)
	Spacing      float64 // inter-character spacing
	MarginL      int     // left margin
	MarginR      int     // right margin
	MarginV      int     // vertical margin from bottom
	WrapStyle    int     // Script Info WrapStyle value
	PlayResX     int     // reference resolution width (default: 1920)
	PlayResY     int     // reference resolution height (default: 1080)
	IsCJK        bool    // affects spacing in karaoke tags
	CharsPerLine int     // for line splitting
	Karaoke      bool    // enable \kf word-level highlighting
}

// DefaultASSConfig returns defaults using the Latin/Cyrillic preset.
// For language-aware defaults, use ASSConfigForLanguage().
func DefaultASSConfig() ASSConfig {
	return ASSConfigForLanguage("")
}

// ASSConfigForLanguage returns an ASSConfig populated from the language preset.
func ASSConfigForLanguage(lang string) ASSConfig {
	p := PresetForLanguage(lang)
	return ASSConfig{
		Title:        "Elevate Transcription",
		FontName:     p.FontName,
		FontSize:     p.FontSize,
		Bold:         p.Bold,
		PrimaryColor: "&H00FFFFFF", // white
		KaraokeColor: "&H0000FFFF", // yellow (BGR: 00FFFF)
		OutlineColor: "&H00000000", // black
		BackColor:    "&HA0000000", // semi-transparent black (alpha 160)
		Outline:      p.Outline,
		Shadow:       p.Shadow,
		Blur:         p.Blur,
		Spacing:      p.Spacing,
		MarginL:      p.MarginL,
		MarginR:      p.MarginR,
		MarginV:      p.MarginV,
		WrapStyle:    p.WrapStyle,
		PlayResX:     1920,
		PlayResY:     1080,
		CharsPerLine: p.CharsPerLine,
	}
}

// ---------------------------------------------------------------------------
// ASS file writer
// ---------------------------------------------------------------------------

// WriteASS writes subtitle entries to an ASS file with optional \kf karaoke.
func WriteASS(path string, subs []SubtitleEntry, cfg ASSConfig) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	// --- [Script Info] ---
	fmt.Fprintf(f, "\xEF\xBB\xBF") // UTF-8 BOM (required by some players)
	fmt.Fprintf(f, "[Script Info]\n")
	fmt.Fprintf(f, "Title: %s\n", cfg.Title)
	fmt.Fprintf(f, "ScriptType: v4.00+\n")
	fmt.Fprintf(f, "WrapStyle: %d\n", cfg.WrapStyle)
	fmt.Fprintf(f, "ScaledBorderAndShadow: yes\n")
	fmt.Fprintf(f, "PlayResX: %d\n", cfg.PlayResX)
	fmt.Fprintf(f, "PlayResY: %d\n", cfg.PlayResY)
	fmt.Fprintf(f, "YCbCr Matrix: TV.709\n")
	fmt.Fprintf(f, "\n")

	// --- [V4+ Styles] ---
	fmt.Fprintf(f, "[V4+ Styles]\n")
	fmt.Fprintf(f, "Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\n")

	// Style line with float Outline/Shadow, configurable Bold/Margins/Spacing
	fmt.Fprintf(f, "Style: Default,%s,%d,%s,%s,%s,%s,%d,0,0,0,100,100,%.1f,0,1,%.1f,%.1f,2,%d,%d,%d,1\n",
		cfg.FontName, cfg.FontSize,
		cfg.PrimaryColor,  // PrimaryColour
		cfg.KaraokeColor,  // SecondaryColour (karaoke fill)
		cfg.OutlineColor,  // OutlineColour
		cfg.BackColor,     // BackColour
		cfg.Bold,          // Bold (-1=true, 0=false)
		cfg.Spacing,       // Spacing
		cfg.Outline,       // Outline (float)
		cfg.Shadow,        // Shadow (float)
		cfg.MarginL,       // MarginL
		cfg.MarginR,       // MarginR
		cfg.MarginV,       // MarginV
	)
	fmt.Fprintf(f, "\n")

	// --- [Events] ---
	fmt.Fprintf(f, "[Events]\n")
	fmt.Fprintf(f, "Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n")

	for _, sub := range subs {
		start := util.FormatASSTime(sub.Start)
		end := util.FormatASSTime(sub.End)

		text := buildDialogueText(sub, cfg)

		fmt.Fprintf(f, "Dialogue: 0,%s,%s,Default,,0,0,0,,%s\n",
			start, end, text)
	}

	return nil
}

// ---------------------------------------------------------------------------
// Dialogue text builders
// ---------------------------------------------------------------------------

// buildDialogueText creates the full Text field for a Dialogue line.
// Prepends {\blur<n>} if cfg.Blur > 0, then appends karaoke or plain text.
func buildDialogueText(sub SubtitleEntry, cfg ASSConfig) string {
	blurPrefix := ""
	if cfg.Blur > 0 {
		blurPrefix = fmt.Sprintf("{\\blur%.1f}", cfg.Blur)
		// Trim trailing zero: \blur0.8 not \blur0.80... already fine with %.1f
	}

	if !cfg.Karaoke || len(sub.Words) == 0 {
		// Plain text mode
		text := assEscapeText(sub.Text, cfg.CharsPerLine)
		return blurPrefix + text
	}

	// Karaoke mode — merge \blur into first \kf tag if blur is set
	return buildKaraokeText(sub, cfg, blurPrefix)
}

// kfCentiseconds calculates the \kf duration in centiseconds for word[i].
// Duration spans from word[i].Start to word[i+1].Start (covering inter-word gaps),
// or from word[last].Start to subEnd (covering the tail after the last word).
// This ensures karaoke highlighting stays in sync with speech and doesn't
// "run ahead" while the subtitle is still displayed.
func kfCentiseconds(words []WordTiming, i int, subEnd float64) int {
	var dur float64
	if i < len(words)-1 {
		// Non-last word: hold until next word starts
		dur = words[i+1].Start - words[i].Start
	} else {
		// Last word: hold until subtitle ends
		dur = subEnd - words[i].Start
	}
	if dur < 0 {
		dur = 0
	}
	cs := int(math.Round(dur * 100))
	if cs < 1 {
		cs = 1
	}
	return cs
}

// buildKaraokeText creates the ASS text body with \kf tags for word-level highlighting.
func buildKaraokeText(sub SubtitleEntry, cfg ASSConfig, blurPrefix string) string {
	var parts []string
	for i, w := range sub.Words {
		cs := kfCentiseconds(sub.Words, i, sub.End)

		if i == 0 && blurPrefix != "" {
			// Merge blur into first tag: {\blur0.8\kf80}word
			inner := blurPrefix[:len(blurPrefix)-1] // "{\blur0.8"
			parts = append(parts, fmt.Sprintf("%s\\kf%d}%s", inner, cs, w.Text))
		} else {
			parts = append(parts, fmt.Sprintf("{\\kf%d}%s", cs, w.Text))
		}
	}

	result := strings.Join(parts, joinSep(cfg.IsCJK))

	// Handle line breaks for long lines
	result = assInsertLineBreaks(result, sub, cfg)

	return result
}

// joinSep returns the separator between karaoke words.
// CJK: no space (characters are self-spacing).
// Latin: space between words.
func joinSep(isCJK bool) string {
	if isCJK {
		return ""
	}
	return " "
}

// assEscapeText escapes plain text for ASS (no karaoke) and adds \N line breaks.
func assEscapeText(text string, cpl int) string {
	chars := util.CharCount(text)
	if chars <= cpl || cpl <= 0 {
		return text
	}

	// Split into two lines at a good break point
	runes := []rune(text)
	mid := len(runes) / 2
	bestPos := -1
	bestDist := len(runes)

	for i := 0; i < len(runes); i++ {
		r := runes[i]
		isSplitPoint := r == ' ' || r == ',' || r == ';' ||
			r == '\u3001' || r == '\u3002' || r == '\uff0c' || r == '\uff1b' ||
			r == '.' || r == '!' || r == '?' || r == '\uff01' || r == '\uff1f'
		if isSplitPoint {
			dist := abs(i - mid)
			if dist < bestDist {
				bestDist = dist
				bestPos = i
			}
		}
	}

	if bestPos > 0 && bestPos < len(runes)-1 {
		line1 := strings.TrimSpace(string(runes[:bestPos+1]))
		line2 := strings.TrimSpace(string(runes[bestPos+1:]))
		if line1 != "" && line2 != "" {
			return line1 + "\\N" + line2
		}
	}

	// Fallback: split at middle
	return string(runes[:mid]) + "\\N" + string(runes[mid:])
}

// assInsertLineBreaks inserts \N line breaks into karaoke text when the
// total character count exceeds chars-per-line. Inserts the break between
// karaoke tag groups at the optimal position.
func assInsertLineBreaks(text string, sub SubtitleEntry, cfg ASSConfig) string {
	if cfg.CharsPerLine <= 0 {
		return text
	}

	totalChars := 0
	for _, w := range sub.Words {
		totalChars += util.CharCount(w.Text)
	}

	if totalChars <= cfg.CharsPerLine {
		return text // fits on one line
	}

	// Find the best word index to insert a line break
	targetChars := totalChars / 2
	cumChars := 0
	bestIdx := -1
	bestDist := totalChars

	for i, w := range sub.Words {
		cumChars += util.CharCount(w.Text)
		dist := abs(cumChars - targetChars)
		if dist < bestDist {
			bestDist = dist
			bestIdx = i
		}
	}

	if bestIdx < 0 || bestIdx >= len(sub.Words)-1 {
		return text
	}

	// Rebuild with \N inserted after bestIdx.
	// Preserve the blur tag on the first word if present.
	var parts1, parts2 []string
	sep := joinSep(cfg.IsCJK)

	for i, w := range sub.Words {
		cs := kfCentiseconds(sub.Words, i, sub.End)

		var tag string
		if i == 0 && cfg.Blur > 0 && cfg.Karaoke {
			tag = fmt.Sprintf("{\\blur%.1f\\kf%d}%s", cfg.Blur, cs, w.Text)
		} else {
			tag = fmt.Sprintf("{\\kf%d}%s", cs, w.Text)
		}

		if i <= bestIdx {
			parts1 = append(parts1, tag)
		} else {
			parts2 = append(parts2, tag)
		}
	}

	return strings.Join(parts1, sep) + "\\N" + strings.Join(parts2, sep)
}
