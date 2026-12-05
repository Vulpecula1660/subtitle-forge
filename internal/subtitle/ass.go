package subtitle

import (
	"fmt"
	"math"
	"os"
	"strings"

	"github.com/Vulpecula1660/subtitle-forge/internal/util"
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
		cfg.PrimaryColor, // PrimaryColour
		cfg.KaraokeColor, // SecondaryColour (karaoke fill)
		cfg.OutlineColor, // OutlineColour
		cfg.BackColor,    // BackColour
		cfg.Bold,         // Bold (-1=true, 0=false)
		cfg.Spacing,      // Spacing
		cfg.Outline,      // Outline (float)
		cfg.Shadow,       // Shadow (float)
		cfg.MarginL,      // MarginL
		cfg.MarginR,      // MarginR
		cfg.MarginV,      // MarginV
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
// If the subtitle starts before its first word (lead-in), an empty \k tag
// holds the highlight until the word is spoken.
func buildKaraokeText(sub SubtitleEntry, cfg ASSConfig, blurPrefix string) string {
	tags := karaokeTags(sub)
	brk := karaokeBreak(sub, cfg)

	var b strings.Builder
	if blurPrefix != "" {
		b.WriteString(blurPrefix[:len(blurPrefix)-1]) // "{\blur0.8"
	}
	lead := int(math.Round((sub.Words[0].Start - sub.Start) * 100))
	if lead > 0 {
		if blurPrefix == "" {
			b.WriteString("{")
		}
		fmt.Fprintf(&b, "\\k%d}", lead)
	} else if blurPrefix != "" {
		// merge blur into the first word's tag: {\blur0.8\kf80}word
		tags[0] = strings.TrimPrefix(tags[0], "{")
	}
	for i, t := range tags {
		if i > 0 {
			if i == brk {
				b.WriteString("\\N")
			} else if sub.Words[i].SpaceBefore || (!cfg.IsCJK && !hasSpaceInfo(sub.Words)) {
				b.WriteByte(' ')
			}
		}
		b.WriteString(t)
	}
	return b.String()
}

func karaokeTags(sub SubtitleEntry) []string {
	tags := make([]string, len(sub.Words))
	for i, w := range sub.Words {
		tags[i] = fmt.Sprintf("{\\kf%d}%s", kfCentiseconds(sub.Words, i, sub.End), w.Text)
	}
	return tags
}

// hasSpaceInfo reports whether any word carries spacing information. Entries
// built by hand (or from old transcripts) have none, and Latin words are then
// separated by spaces as before.
func hasSpaceInfo(words []WordTiming) bool {
	for _, w := range words {
		if w.SpaceBefore {
			return true
		}
	}
	return false
}

// karaokeBreak returns the word index before which a \N line break goes, or
// -1. It uses the same break scoring as SRT wrapping, restricted to word
// boundaries.
func karaokeBreak(sub SubtitleEntry, cfg ASSConfig) int {
	if cfg.CharsPerLine <= 0 || len(sub.Words) < 2 {
		return -1
	}
	sep := !cfg.IsCJK && !hasSpaceInfo(sub.Words)
	var runes []rune
	pos := make([]int, len(sub.Words))
	for i, w := range sub.Words {
		if i > 0 && (w.SpaceBefore || sep) {
			runes = append(runes, ' ')
		}
		pos[i] = len(runes)
		runes = append(runes, []rune(w.Text)...)
	}
	if trimmedLen(runes) <= cfg.CharsPerLine {
		return -1
	}
	best, bestScore := -1, math.Inf(1)
	for k := 1; k < len(sub.Words); k++ {
		c := breakCost(runes, pos[k])
		if math.IsInf(c, 1) {
			continue
		}
		l1, l2 := trimmedLen(runes[:pos[k]]), trimmedLen(runes[pos[k]:])
		score := 2*c + balanceWeight*math.Abs(float64(l1-l2)) +
			1000*float64(max(l1-cfg.CharsPerLine, 0)+max(l2-cfg.CharsPerLine, 0))
		if score < bestScore {
			best, bestScore = k, score
		}
	}
	return best
}

// assEscapeText escapes plain text for ASS (no karaoke) and adds \N line breaks.
// It uses the same balanced two-line wrapping as SRT output.
func assEscapeText(text string, cpl int) string {
	return strings.Join(wrapTwoLines(text, cpl), "\\N")
}
