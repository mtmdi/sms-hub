package botfilter

import (
	"testing"
	"time"
)

func TestClassifyPriorityMatrix(t *testing.T) {
	dispatched := time.Date(2026, 8, 12, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name       string
		signal     ClickSignal
		wantBot    bool
		wantReason string
	}{
		{
			name: "HEAD prefetch even with mobile UA",
			signal: ClickSignal{
				Method:    "HEAD",
				UserAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148 Safari/604.1",
				ClickedAt: dispatched.Add(10 * time.Second),
			},
			wantBot:    true,
			wantReason: ReasonPreviewMethod,
		},
		{
			name: "OPTIONS method flagged as PREVIEW_METHOD",
			signal: ClickSignal{
				Method:    "options",
				UserAgent: "Mozilla/5.0 (Linux; Android 14)",
				ClickedAt: dispatched.Add(5 * time.Second),
			},
			wantBot:    true,
			wantReason: ReasonPreviewMethod,
		},
		{
			name: "Empty user agent flagged",
			signal: ClickSignal{
				Method:    "GET",
				UserAgent: "   ",
				ClickedAt: dispatched.Add(30 * time.Second),
			},
			wantBot:    true,
			wantReason: ReasonKnownBotUA,
		},
		{
			name: "Known preview UAs",
			signal: ClickSignal{
				Method:    "GET",
				UserAgent: "WhatsApp/2.23.20 A",
				ClickedAt: dispatched.Add(30 * time.Second),
			},
			wantBot:    true,
			wantReason: ReasonKnownBotUA,
		},
		{
			name: "TelegramBot preview",
			signal: ClickSignal{
				Method:    "GET",
				UserAgent: "TelegramBot (like TwitterBot)",
				ClickedAt: dispatched.Add(3 * time.Second),
			},
			wantBot:    true,
			wantReason: ReasonKnownBotUA,
		},
		{
			name: "curl CLI",
			signal: ClickSignal{
				Method:    "GET",
				UserAgent: "curl",
				ClickedAt: dispatched.Add(3 * time.Second),
			},
			wantBot:    true,
			wantReason: ReasonKnownBotUA,
		},
		{
			name: "Fast click <2s from datacenter preview ASN",
			signal: ClickSignal{
				Method:                   "GET",
				UserAgent:                "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 Chrome/120.0.0.0 Safari/537.36",
				ClickedAt:                dispatched.Add(800 * time.Millisecond),
				DispatchedAt:             &dispatched,
				IsDatacenterOrPreviewASN: true,
			},
			wantBot:    true,
			wantReason: ReasonEarlyDatacenter,
		},
		{
			name: "Fast click <2s from Iranian residential/mobile carrier ASN is HUMAN",
			signal: ClickSignal{
				Method:                   "GET",
				UserAgent:                "Mozilla/5.0 (Linux; Android 14; SM-S918B) AppleWebKit/537.36 Chrome/122.0.0.0 Mobile Safari/537.36",
				ClickedAt:                dispatched.Add(900 * time.Millisecond),
				DispatchedAt:             &dispatched,
				IsDatacenterOrPreviewASN: false,
			},
			wantBot:    false,
			wantReason: "",
		},
		{
			name: "Slow click >=2s from datacenter/VPN is not early-datacenter bot",
			signal: ClickSignal{
				Method:                   "GET",
				UserAgent:                "Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) Mobile/15E148 Safari/604.1",
				ClickedAt:                dispatched.Add(3 * time.Second),
				DispatchedAt:             &dispatched,
				IsDatacenterOrPreviewASN: true,
			},
			wantBot:    false,
			wantReason: "",
		},
		{
			name: "Normal human GET without dispatch timestamp",
			signal: ClickSignal{
				Method:    "GET",
				UserAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) Mobile/15E148 Safari/604.1",
				ClickedAt: dispatched.Add(10 * time.Second),
			},
			wantBot:    false,
			wantReason: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Classify(tc.signal)
			if got.IsSuspectedBot != tc.wantBot || got.Reason != tc.wantReason {
				t.Fatalf("Classify() = %+v, want (bot=%v, reason=%q)", got, tc.wantBot, tc.wantReason)
			}
		})
	}
}
