// Code aligned with sqlc v2 (sql_package: "pgx/v5"). Re-run `make sqlc-generate` to regenerate.

package sqlcgen

import (
	"encoding/json"
	"time"
)

// VEdgeShortLink mirrors public.v_edge_short_links.
// Strictly PII-free: contains no contact_id, phone, or profile attributes.
type VEdgeShortLink struct {
	ShortCode        string          `json:"short_code"`
	DestinationUrl   string          `json:"destination_url"`
	UtmParams        json.RawMessage `json:"utm_params"`
	OpaqueClickToken string          `json:"opaque_click_token"`
	ExpiresAt        *time.Time      `json:"expires_at"`
}

type IranProvince struct {
	ProvinceID       int16  `json:"province_id"`
	ProvinceCode     string `json:"province_code"`
	NameFa           string `json:"name_fa"`
	IsActive         bool   `json:"is_active"`
	ReferenceVersion string `json:"reference_version"`
}

type IranCity struct {
	CityID           int32    `json:"city_id"`
	ProvinceID       int16    `json:"province_id"`
	CityCode         string   `json:"city_code"`
	NameFa           string   `json:"name_fa"`
	AliasesFa        []string `json:"aliases_fa"`
	IsActive         bool     `json:"is_active"`
	ReferenceVersion string   `json:"reference_version"`
}
