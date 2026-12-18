// Package smsparts calculates rendered SMS encoding (GSM 03.38 7-bit + extension vs. UCS-2),
// boundary-safe multipart segmentation (160/153 vs. 70/67 UTF-16 code units), and silent
// UCS-2 downgrade triggers such as ZWNJ and curly quotes (SPEC-04B, FR-SMS-001, INV-003).
package smsparts

import (
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// Encoding identifies the negotiated SMS character encoding.
type Encoding string

const (
	EncodingGSM7 Encoding = "GSM7"
	EncodingUCS2 Encoding = "UCS2"
)

// TriggerReason classifies why a message shifted from GSM-7 to UCS-2.
type TriggerReason string

const (
	TriggerNone              TriggerReason = ""
	TriggerZWNJ              TriggerReason = "ZWNJ"
	TriggerInvisibleFormat   TriggerReason = "INVISIBLE_FORMAT"
	TriggerCurlyQuote        TriggerReason = "CURLY_QUOTE"
	TriggerNonGSMPunctuation TriggerReason = "NON_GSM_PUNCTUATION"
	TriggerEmoji             TriggerReason = "EMOJI"
	TriggerPersianArabic     TriggerReason = "PERSIAN_ARABIC"
	TriggerOtherNonGSM       TriggerReason = "OTHER_NON_GSM"
)

// AnalysisResult captures character, code-unit/septet, part count, and silent-trigger telemetry.
type AnalysisResult struct {
	Encoding               Encoding      `json:"encoding"`
	CharCount              int           `json:"char_count"`
	RenderedLength         int           `json:"rendered_length"`
	PartCount              int           `json:"part_count"`
	RemainingInLastPart    int           `json:"remaining_in_last_part"`
	GSM7ExtensionUsed      bool          `json:"gsm7_extension_used"`
	SilentUCS2Trigger      bool          `json:"silent_ucs2_trigger"`
	ContainsHiddenUCS2Char bool          `json:"contains_hidden_ucs2_chars"`
	TriggerReason          TriggerReason `json:"trigger_reason,omitempty"`
	FirstTriggerOffset     int           `json:"first_trigger_offset"`
	Warnings               []string      `json:"warnings"`
}

var gsmBasicTable = map[rune]struct{}{
	'@': {}, '£': {}, '$': {}, '¥': {}, 'è': {}, 'é': {}, 'ù': {}, 'ì': {},
	'ò': {}, 'Ç': {}, '\n': {}, 'Ø': {}, 'ø': {}, '\r': {}, 'Å': {}, 'å': {},
	'Δ': {}, '_': {}, 'Φ': {}, 'Γ': {}, 'Λ': {}, 'Ω': {}, 'Π': {}, 'Ψ': {},
	'Σ': {}, 'Θ': {}, 'Ξ': {}, 'Æ': {}, 'æ': {}, 'ß': {}, 'É': {},
	' ': {}, '!': {}, '"': {}, '#': {}, '¤': {}, '%': {}, '&': {}, '\'': {},
	'(': {}, ')': {}, '*': {}, '+': {}, ',': {}, '-': {}, '.': {}, '/': {},
	'0': {}, '1': {}, '2': {}, '3': {}, '4': {}, '5': {}, '6': {}, '7': {},
	'8': {}, '9': {}, ':': {}, ';': {}, '<': {}, '=': {}, '>': {}, '?': {},
	'¡': {}, 'A': {}, 'B': {}, 'C': {}, 'D': {}, 'E': {}, 'F': {}, 'G': {},
	'H': {}, 'I': {}, 'J': {}, 'K': {}, 'L': {}, 'M': {}, 'N': {}, 'O': {},
	'P': {}, 'Q': {}, 'R': {}, 'S': {}, 'T': {}, 'U': {}, 'V': {}, 'W': {},
	'X': {}, 'Y': {}, 'Z': {}, 'Ä': {}, 'Ö': {}, 'Ñ': {}, 'Ü': {}, '§': {},
	'¿': {}, 'a': {}, 'b': {}, 'c': {}, 'd': {}, 'e': {}, 'f': {}, 'g': {},
	'h': {}, 'i': {}, 'j': {}, 'k': {}, 'l': {}, 'm': {}, 'n': {}, 'o': {},
	'p': {}, 'q': {}, 'r': {}, 's': {}, 't': {}, 'u': {}, 'v': {}, 'w': {},
	'x': {}, 'y': {}, 'z': {}, 'ä': {}, 'ö': {}, 'ñ': {}, 'ü': {}, 'à': {},
}

var gsmExtTable = map[rune]struct{}{
	'\f': {}, '^': {}, '{': {}, '}': {}, '\\': {},
	'[': {}, '~': {}, ']': {}, '|': {}, '€': {},
}

// Analyze inspects a final rendered SMS string without implicit normalization or ZWNJ stripping.
func Analyze(renderedText string) AnalysisResult {
	if renderedText == "" {
		return AnalysisResult{
			Encoding:           EncodingGSM7,
			FirstTriggerOffset: -1,
			Warnings:           []string{},
		}
	}

	charCount := utf8.RuneCountInString(renderedText)
	extUsed := false
	zwnjDetected := false
	hiddenDetected := false
	firstTriggerOffset := -1
	triggerReason := TriggerNone
	silentTrigger := false
	totalSeptets := 0

	runeIdx := 0
	for _, r := range renderedText {
		if _, ok := gsmBasicTable[r]; ok {
			totalSeptets++
			runeIdx++
			continue
		}
		if _, ok := gsmExtTable[r]; ok {
			extUsed = true
			totalSeptets += 2
			runeIdx++
			continue
		}

		if r == '\u200c' {
			zwnjDetected = true
			hiddenDetected = true
		} else if isHiddenFormatRune(r) {
			hiddenDetected = true
		}

		if firstTriggerOffset == -1 {
			firstTriggerOffset = runeIdx
			triggerReason, silentTrigger = classifyTrigger(r)
		}
		runeIdx++
	}

	if firstTriggerOffset == -1 {
		parts, lastLen := countParts(renderedText, 160, 153, func(r rune) int {
			if _, ok := gsmExtTable[r]; ok {
				return 2
			}
			return 1
		}, totalSeptets)
		capPerPart := 160
		if parts > 1 {
			capPerPart = 153
		}
		warnings := make([]string, 0, 2)
		if extUsed {
			warnings = append(warnings, "GSM7_EXTENSION_USED")
		}
		if parts > 1 {
			warnings = append(warnings, "MULTIPART")
		}
		return AnalysisResult{
			Encoding:               EncodingGSM7,
			CharCount:              charCount,
			RenderedLength:         totalSeptets,
			PartCount:              parts,
			RemainingInLastPart:    capPerPart - lastLen,
			GSM7ExtensionUsed:      extUsed,
			SilentUCS2Trigger:      false,
			ContainsHiddenUCS2Char: false,
			TriggerReason:          TriggerNone,
			FirstTriggerOffset:     -1,
			Warnings:               warnings,
		}
	}

	totalUTF16Units := len(utf16.Encode([]rune(renderedText)))
	parts, lastLen := countParts(renderedText, 70, 67, func(r rune) int {
		if r > 0xFFFF {
			return 2
		}
		return 1
	}, totalUTF16Units)
	capPerPart := 70
	if parts > 1 {
		capPerPart = 67
	}

	warnings := make([]string, 0, 3)
	if zwnjDetected {
		warnings = append(warnings, "ZWNJ_DETECTED")
	}
	warnings = append(warnings, "NON_GSM_CHARACTER")
	if parts > 1 {
		warnings = append(warnings, "MULTIPART")
	}

	return AnalysisResult{
		Encoding:               EncodingUCS2,
		CharCount:              charCount,
		RenderedLength:         totalUTF16Units,
		PartCount:              parts,
		RemainingInLastPart:    capPerPart - lastLen,
		GSM7ExtensionUsed:      false,
		SilentUCS2Trigger:      silentTrigger,
		ContainsHiddenUCS2Char: hiddenDetected,
		TriggerReason:          triggerReason,
		FirstTriggerOffset:     firstTriggerOffset,
		Warnings:               warnings,
	}
}

func countParts(text string, singleCap, multiCap int, costFn func(rune) int, totalUnits int) (parts int, lastPartUnits int) {
	if totalUnits <= singleCap {
		return 1, totalUnits
	}
	parts = 1
	cur := 0
	for _, r := range text {
		cost := costFn(r)
		if cur+cost > multiCap {
			parts++
			cur = cost
			continue
		}
		cur += cost
	}
	return parts, cur
}

func isHiddenFormatRune(r rune) bool {
	switch r {
	case '\u200b', '\u200c', '\u200d', '\u200e', '\u200f', '\ufeff', '\u00a0':
		return true
	default:
		return (r >= '\u202a' && r <= '\u202e') || (r >= '\u2066' && r <= '\u2069')
	}
}

func classifyTrigger(r rune) (TriggerReason, bool) {
	switch {
	case r == '\u200c':
		return TriggerZWNJ, true
	case isHiddenFormatRune(r):
		return TriggerInvisibleFormat, true
	case r == '“' || r == '”' || r == '‘' || r == '’' || r == '«' || r == '»':
		return TriggerCurlyQuote, true
	case r == '–' || r == '—' || r == '…' || r == '،' || r == '؛' || r == '؟':
		return TriggerNonGSMPunctuation, true
	case r > 0xFFFF || unicode.Is(unicode.So, r):
		return TriggerEmoji, false
	case unicode.In(r, unicode.Arabic):
		return TriggerPersianArabic, false
	case unicode.IsPunct(r):
		return TriggerNonGSMPunctuation, true
	default:
		return TriggerOtherNonGSM, false
	}
}
