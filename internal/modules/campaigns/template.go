package campaigns

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/mtmdi/sms-hub/internal/domain/filterast"
	"github.com/mtmdi/sms-hub/internal/domain/smsparts"
)

var (
	customAttrNameRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	baseContactFields = map[string]struct{}{
		"first_name":    {},
		"last_name":     {},
		"gender":        {},
		"province_name": {},
		"city_name":     {},
		"age_bucket":    {},
	}
)

type templateSegment struct {
	literal   string
	field     string
	fallback  string
	isCustom  bool
	isLink    bool
}

// ParsedTemplate represents a validated single-pass SMS campaign template.
type ParsedTemplate struct {
	raw          string
	segments     []templateSegment
	hasShortLink bool
	customKeys   []string
}

// HasShortLink reports whether {{short_link}} is referenced in the template.
func (p ParsedTemplate) HasShortLink() bool {
	return p.hasShortLink
}

// CustomAttributeKeys returns sorted unique custom attribute keys referenced by the template.
func (p ParsedTemplate) CustomAttributeKeys() []string {
	out := make([]string, len(p.customKeys))
	copy(out, p.customKeys)
	return out
}

// ParseTemplate validates UTF-8, byte bounds (<= 4096), single-pass placeholders,
// mandatory fallbacks, allowed CRM/custom keys, and single {{short_link}} usage (BR-CMP-001, BR-CMP-002).
func ParseTemplate(tmpl string, registry filterast.MapRegistry) (ParsedTemplate, error) {
	if !utf8.ValidString(tmpl) || strings.TrimSpace(tmpl) == "" {
		return ParsedTemplate{}, newFault("ERR-CMP-001", "message_template must be non-empty valid UTF-8", FieldError{Field: "/message_template", Reason: "empty or invalid utf-8", Code: "INVALID_TEMPLATE"})
	}
	if len(tmpl) > 4096 {
		return ParsedTemplate{}, newFault("ERR-CMP-001", "message_template exceeds 4096 bytes", FieldError{Field: "/message_template", Reason: "exceeds 4096 bytes", Code: "TEMPLATE_TOO_LONG"})
	}

	var segs []templateSegment
	customSet := make(map[string]struct{})
	hasShortLink := false

	i := 0
	for i < len(tmpl) {
		openIdx := strings.Index(tmpl[i:], "{{")
		closeWithoutOpen := strings.Index(tmpl[i:], "}}")
		if closeWithoutOpen >= 0 && (openIdx < 0 || closeWithoutOpen < openIdx) {
			return ParsedTemplate{}, newFault("ERR-CMP-001", "unmatched closing delimiter }} in message_template", FieldError{Field: "/message_template", Reason: "unmatched }} delimiter", Code: "INVALID_PLACEHOLDER"})
		}
		if openIdx < 0 {
			segs = append(segs, templateSegment{literal: tmpl[i:]})
			break
		}
		if openIdx > 0 {
			segs = append(segs, templateSegment{literal: tmpl[i : i+openIdx]})
		}
		exprStart := i + openIdx + 2
		closeRel := strings.Index(tmpl[exprStart:], "}}")
		if closeRel < 0 {
			return ParsedTemplate{}, newFault("ERR-CMP-001", "unclosed placeholder {{ in message_template", FieldError{Field: "/message_template", Reason: "unclosed {{ placeholder", Code: "INVALID_PLACEHOLDER"})
		}
		expr := tmpl[exprStart : exprStart+closeRel]
		if strings.Contains(expr, "{{") {
			return ParsedTemplate{}, newFault("ERR-CMP-001", "nested placeholder {{ inside expression is forbidden", FieldError{Field: "/message_template", Reason: "nested placeholder", Code: "NESTED_PLACEHOLDER"})
		}
		if expr == "short_link" {
			if hasShortLink {
				return ParsedTemplate{}, newFault("ERR-CMP-001", "{{short_link}} may appear at most once in message_template", FieldError{Field: "/message_template", Reason: "duplicate short_link placeholder", Code: "DUPLICATE_SHORT_LINK"})
			}
			hasShortLink = true
			segs = append(segs, templateSegment{isLink: true})
			i = exprStart + closeRel + 2
			continue
		}
		pipeIdx := strings.IndexByte(expr, '|')
		if pipeIdx <= 0 {
			return ParsedTemplate{}, newFault("ERR-CMP-001", "variable placeholder must include explicit non-empty fallback {{field|fallback}}", FieldError{Field: "/message_template", Reason: "missing fallback delimiter |", Code: "MISSING_FALLBACK"})
		}
		fieldName := strings.TrimSpace(expr[:pipeIdx])
		fallback := expr[pipeIdx+1:]
		if fieldName == "short_link" {
			return ParsedTemplate{}, newFault("ERR-CMP-001", "{{short_link}} must not declare a fallback", FieldError{Field: "/message_template", Reason: "short_link cannot have fallback", Code: "INVALID_SHORT_LINK"})
		}
		if strings.TrimSpace(fallback) == "" || strings.Contains(fallback, "{{") || strings.Contains(fallback, "}}") {
			return ParsedTemplate{}, newFault("ERR-CMP-001", "placeholder fallback must be non-empty and free of delimiters", FieldError{Field: "/message_template", Reason: "invalid fallback text", Code: "INVALID_FALLBACK"})
		}
		if strings.HasPrefix(fieldName, "custom.") {
			attrKey := strings.TrimPrefix(fieldName, "custom.")
			if !customAttrNameRe.MatchString(attrKey) {
				return ParsedTemplate{}, newFault("ERR-CMP-001", "invalid custom attribute placeholder key", FieldError{Field: "/message_template", Reason: "invalid custom attribute key", Code: "UNKNOWN_ATTRIBUTE"})
			}
			if registry != nil {
				def, ok := registry[attrKey]
				if !ok || !def.IsActive {
					return ParsedTemplate{}, newFault("ERR-CMP-001", "referenced custom attribute is unknown or inactive", FieldError{Field: "/message_template", Reason: "unknown or inactive custom attribute", Code: "UNKNOWN_ATTRIBUTE"})
				}
			}
			customSet[attrKey] = struct{}{}
			segs = append(segs, templateSegment{field: attrKey, fallback: fallback, isCustom: true})
		} else {
			if _, ok := baseContactFields[fieldName]; !ok {
				return ParsedTemplate{}, newFault("ERR-CMP-001", "unknown base placeholder field in message_template", FieldError{Field: "/message_template", Reason: "unknown placeholder field", Code: "UNKNOWN_FIELD"})
			}
			segs = append(segs, templateSegment{field: fieldName, fallback: fallback})
		}
		i = exprStart + closeRel + 2
	}

	customKeys := make([]string, 0, len(customSet))
	for k := range customSet {
		customKeys = append(customKeys, k)
	}
	sort.Strings(customKeys)

	return ParsedTemplate{
		raw:          tmpl,
		segments:     segs,
		hasShortLink: hasShortLink,
		customKeys:   customKeys,
	}, nil
}

// Render renders the SMS text in a single pass and appends the approved opt-out suffix once (BR-CMP-001, BR-CMP-002).
func (p ParsedTemplate) Render(base map[string]string, custom map[string]any, shortURL string, optOutSuffix string) string {
	var b strings.Builder
	for _, seg := range p.segments {
		switch {
		case seg.isLink:
			b.WriteString(shortURL)
		case seg.isCustom:
			if val, ok := custom[seg.field]; ok && val != nil {
				s := strings.TrimSpace(fmt.Sprintf("%v", val))
				if s != "" && s != "<nil>" {
					b.WriteString(s)
					continue
				}
			}
			b.WriteString(seg.fallback)
		case seg.field != "":
			if val := strings.TrimSpace(base[seg.field]); val != "" {
				b.WriteString(val)
			} else {
				b.WriteString(seg.fallback)
			}
		default:
			b.WriteString(seg.literal)
		}
	}
	out := b.String()
	suffix := optOutSuffix
	if suffix == "" {
		suffix = DefaultOptOutSuffix
	}
	if strings.TrimSpace(suffix) != "" {
		trimmed := strings.TrimSpace(suffix)
		if !strings.HasSuffix(strings.TrimSpace(out), trimmed) {
			out += suffix
		}
	}
	return out
}

// PreviewEncoding implements API-SMS-01 encoding and part preview without side effects.
func PreviewEncoding(req EncodingPreviewRequest, registry filterast.MapRegistry) (EncodingPreview, error) {
	parsed, err := ParseTemplate(req.MessageTemplate, registry)
	if err != nil {
		if f, ok := asFault(err); ok {
			return EncodingPreview{}, newFault("ERR-SMS-001", f.Detail, FieldError{Field: "/message_template", Reason: f.Detail, Code: "INVALID_TEMPLATE"})
		}
		return EncodingPreview{}, newFault("ERR-SMS-001", err.Error())
	}

	linkLen := DefaultShortLinkSample
	if req.ShortLinkLength != nil {
		if *req.ShortLinkLength < 1 || *req.ShortLinkLength > 2048 {
			return EncodingPreview{}, newFault("ERR-SMS-001", "short_link_length must be between 1 and 2048", FieldError{Field: "/short_link_length", Reason: "out of [1,2048]", Code: "INVALID_SHORT_LINK_LENGTH"})
		}
		linkLen = *req.ShortLinkLength
	}
	sampleURL := strings.Repeat("a", linkLen)
	if linkLen >= 13 {
		sampleURL = "https://l.ir/" + strings.Repeat("a", linkLen-13)
	}

	optOut := DefaultOptOutSuffix
	if req.OptOutSuffix != nil {
		if strings.TrimSpace(*req.OptOutSuffix) == "" {
			return EncodingPreview{}, newFault("ERR-SMS-001", "opt_out_suffix must not be blank", FieldError{Field: "/opt_out_suffix", Reason: "blank suffix", Code: "INVALID_OPT_OUT_SUFFIX"})
		}
		optOut = *req.OptOutSuffix
	}

	base := map[string]string{}
	custom := map[string]any{}
	for k, v := range req.SampleContact {
		if k == "custom_attributes" {
			if m, ok := v.(map[string]any); ok {
				for ck, cv := range m {
					custom[ck] = cv
				}
			}
			continue
		}
		if v != nil {
			base[k] = fmt.Sprintf("%v", v)
		}
	}

	rendered := parsed.Render(base, custom, sampleURL, optOut)
	if !utf8.ValidString(rendered) || rendered == "" {
		return EncodingPreview{}, newFault("ERR-SMS-001", "rendered preview message is empty or invalid UTF-8")
	}
	res := smsparts.Analyze(rendered)
	parts := res.PartCount
	if parts < 1 {
		parts = 1
	}
	warnings := make([]string, len(res.Warnings))
	copy(warnings, res.Warnings)
	return EncodingPreview{
		Encoding:                string(res.Encoding),
		CharCount:               res.CharCount,
		RenderedTextLength:      res.RenderedLength,
		PartCount:               parts,
		ContainsHiddenUCS2Chars: res.ContainsHiddenUCS2Char,
		Warnings:                warnings,
	}, nil
}

func deriveCampaignAEADKey(secret []byte) []byte {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte("campaigns/rendered-text/v1"))
	return mac.Sum(nil)
}

func sealRenderedText(key []byte, campaignID, recipientID, rendered string) ([]byte, []byte, error) {
	sum := sha256.Sum256([]byte(rendered))
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, nil, err
	}
	aad := []byte(campaignID + ":" + recipientID)
	ct := gcm.Seal(nonce, nonce, []byte(rendered), aad)
	return ct, sum[:], nil
}

func openRenderedText(key []byte, campaignID, recipientID string, ct []byte) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	ns := gcm.NonceSize()
	if len(ct) <= ns {
		return "", fmt.Errorf("invalid rendered_text_ciphertext length")
	}
	aad := []byte(campaignID + ":" + recipientID)
	pt, err := gcm.Open(nil, ct[:ns], ct[ns:], aad)
	if err != nil {
		return "", err
	}
	return string(pt), nil
}
