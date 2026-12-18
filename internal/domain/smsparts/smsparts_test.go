package smsparts

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

type vector struct {
	ID                string `json:"id"`
	Text              string `json:"text"`
	Kind              string `json:"kind"`
	Unit              string `json:"unit"`
	Count             int    `json:"count"`
	Suffix            string `json:"suffix"`
	TailUnit          string `json:"tail_unit"`
	TailCount         int    `json:"tail_count"`
	Encoding          string `json:"encoding"`
	CharCount         int    `json:"char_count"`
	RenderedLength    int    `json:"rendered_length"`
	PartCount         int    `json:"part_count"`
	SilentUCS2Trigger bool   `json:"silent_ucs2_trigger"`
	TriggerReason     string `json:"trigger_reason"`
}

func (v vector) buildText() string {
	switch v.Kind {
	case "repeat":
		return strings.Repeat(v.Unit, v.Count)
	case "repeat_plus":
		return strings.Repeat(v.Unit, v.Count) + v.Suffix + strings.Repeat(v.TailUnit, v.TailCount)
	default:
		return v.Text
	}
}

func TestAnalyzeVectors(t *testing.T) {
	raw, err := os.ReadFile("testdata/vectors.json")
	if err != nil {
		t.Fatalf("read vectors.json: %v", err)
	}
	var vectors []vector
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatalf("decode vectors.json: %v", err)
	}
	if len(vectors) != 15 {
		t.Fatalf("expected 15 vectors, got %d", len(vectors))
	}

	for _, tc := range vectors {
		t.Run(tc.ID, func(t *testing.T) {
			res := Analyze(tc.buildText())
			if string(res.Encoding) != tc.Encoding {
				t.Fatalf("Encoding = %q, want %q", res.Encoding, tc.Encoding)
			}
			if res.CharCount != tc.CharCount || res.RenderedLength != tc.RenderedLength || res.PartCount != tc.PartCount {
				t.Fatalf("counts = (chars:%d, len:%d, parts:%d), want (chars:%d, len:%d, parts:%d)",
					res.CharCount, res.RenderedLength, res.PartCount, tc.CharCount, tc.RenderedLength, tc.PartCount)
			}
			if res.SilentUCS2Trigger != tc.SilentUCS2Trigger {
				t.Fatalf("SilentUCS2Trigger = %v, want %v", res.SilentUCS2Trigger, tc.SilentUCS2Trigger)
			}
			if string(res.TriggerReason) != tc.TriggerReason {
				t.Fatalf("TriggerReason = %q, want %q", res.TriggerReason, tc.TriggerReason)
			}
		})
	}
}

func TestTriggerClassificationAndRenderedPerRecipient(t *testing.T) {
	emoji := Analyze("Hi 🎉")
	if emoji.Encoding != EncodingUCS2 || emoji.TriggerReason != TriggerEmoji || emoji.FirstTriggerOffset != 3 {
		t.Fatalf("unexpected emoji analysis: %+v", emoji)
	}

	hidden := Analyze("Test\u200fMessage")
	if !hidden.SilentUCS2Trigger || !hidden.ContainsHiddenUCS2Char || hidden.TriggerReason != TriggerInvisibleFormat {
		t.Fatalf("unexpected invisible char analysis: %+v", hidden)
	}

	punct := Analyze("Hello – world")
	if !punct.SilentUCS2Trigger || punct.TriggerReason != TriggerNonGSMPunctuation {
		t.Fatalf("unexpected non-GSM punctuation analysis: %+v", punct)
	}

	otherPunct := Analyze("Hello • world")
	if !otherPunct.SilentUCS2Trigger || otherPunct.TriggerReason != TriggerNonGSMPunctuation {
		t.Fatalf("unexpected unicode punct analysis: %+v", otherPunct)
	}

	otherChar := Analyze("Hello 世界")
	if otherChar.SilentUCS2Trigger || otherChar.TriggerReason != TriggerOtherNonGSM {
		t.Fatalf("unexpected non-GSM Han char analysis: %+v", otherChar)
	}

	escRaw := Analyze("Bad\u001bEsc")
	if escRaw.Encoding != EncodingUCS2 {
		t.Fatalf("raw 0x1B ESC must force UCS2 per BR-SMS-001, got %+v", escRaw)
	}

	extOnly := Analyze("Price ^{}\\[~]|€\f")
	if extOnly.Encoding != EncodingGSM7 || !extOnly.GSM7ExtensionUsed || extOnly.RenderedLength != 26 {
		t.Fatalf("unexpected GSM7 extension analysis: %+v", extOnly)
	}

	// Rendered per-recipient length variance (INV-003)
	shortRecipient := Analyze("Hello Ali, welcome!")
	persianRecipient := Analyze("Hello علی محمدحسین‌زاده, welcome!")
	if shortRecipient.Encoding != EncodingGSM7 || persianRecipient.Encoding != EncodingUCS2 {
		t.Fatalf("expected rendered divergence, got short=%s, persian=%s", shortRecipient.Encoding, persianRecipient.Encoding)
	}
}
