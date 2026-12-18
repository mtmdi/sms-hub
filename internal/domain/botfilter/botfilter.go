// Package botfilter implements SPEC-04D multi-signal SMS preview-bot classification.
package botfilter

import (
	"strings"
	"time"
)

const (
	ReasonPreviewMethod   = "PREVIEW_METHOD"
	ReasonKnownBotUA      = "KNOWN_BOT_UA"
	ReasonEarlyDatacenter = "EARLY_DATACENTER"
)

// ClickSignal captures edge redirector metadata forwarded to worker-analytics.
type ClickSignal struct {
	Method                   string
	UserAgent                string
	ClickedAt                time.Time
	DispatchedAt             *time.Time
	IsDatacenterOrPreviewASN bool
}

// ClassificationResult holds the bot-filter decision matching SPEC-04D priority rules.
type ClassificationResult struct {
	IsSuspectedBot bool
	Reason         string
}

var knownBotTokens = []string{
	"applebot",
	"facebookexternalhit",
	"whatsapp",
	"telegrambot",
	"google-pagerenderer",
	"slackbot",
	"discordbot",
	"twitterbot",
	"linkedinbot",
	"linkpreview",
	"curl/",
	"python-requests",
	"go-http-client",
}

// Classify applies SPEC-04D priority rules (1: method, 2: UA, 3: early datacenter < 2s).
func Classify(input ClickSignal) ClassificationResult {
	method := strings.ToUpper(strings.TrimSpace(input.Method))
	if method == "HEAD" || method == "OPTIONS" {
		return ClassificationResult{
			IsSuspectedBot: true,
			Reason:         ReasonPreviewMethod,
		}
	}

	ua := strings.ToLower(strings.TrimSpace(input.UserAgent))
	if ua == "" || matchesKnownBotUA(ua) {
		return ClassificationResult{
			IsSuspectedBot: true,
			Reason:         ReasonKnownBotUA,
		}
	}

	if input.DispatchedAt != nil && input.IsDatacenterOrPreviewASN {
		delta := input.ClickedAt.Sub(*input.DispatchedAt)
		if delta >= 0 && delta < 2*time.Second {
			return ClassificationResult{
				IsSuspectedBot: true,
				Reason:         ReasonEarlyDatacenter,
			}
		}
	}

	return ClassificationResult{
		IsSuspectedBot: false,
		Reason:         "",
	}
}

func matchesKnownBotUA(uaLower string) bool {
	if uaLower == "curl" {
		return true
	}
	for _, token := range knownBotTokens {
		if strings.Contains(uaLower, token) {
			return true
		}
	}
	return false
}
