package ports

import (
	"context"
	"time"
)

// ClickClassification distinguishes human candidates from SMS preview bots.
type ClickClassification string

const (
	ClickHumanCandidate ClickClassification = "HUMAN_CANDIDATE"
	ClickBotFiltered    ClickClassification = "BOT_FILTERED"
)

// EdgeClickEvent carries strictly non-PII attribution fields forwarded by
// worker-analytics to Self-Hosted Matomo (ADR-005, INV-04).
type EdgeClickEvent struct {
	EventID          string              `json:"event_id"`
	ShortCode        string              `json:"short_code"`
	OpaqueClickToken string              `json:"opaque_click_token"`
	DestinationURL   string              `json:"destination_url"`
	ClickedAt        time.Time           `json:"clicked_at"`
	Classification   ClickClassification `json:"classification"`
	UserAgent        string              `json:"user_agent,omitempty"`
	Referer          string              `json:"referer,omitempty"`
	IPHash           string              `json:"ip_hash,omitempty"`
}

// AnalyticsTrackerPort forwards sanitized short-link click events to Matomo.
type AnalyticsTrackerPort interface {
	TrackEdgeRedirectClick(ctx context.Context, event EdgeClickEvent) error
}
