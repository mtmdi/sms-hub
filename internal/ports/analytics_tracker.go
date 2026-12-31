package ports

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"regexp"
	"time"
)

const ClickLane = "analytics.click"

type Click struct {
	ID     string    `json:"event_id"`
	Code   string    `json:"short_code"`
	Token  string    `json:"opaque_click_token"`
	At     time.Time `json:"clicked_at"`
	Class  string    `json:"classification"`
	UA     string    `json:"user_agent"`
	IP     string    `json:"ip_hash,omitempty"`
	Method string    `json:"http_method"`
	Lang   string    `json:"accept_language,omitempty"`
	Cloud  bool      `json:"is_datacenter,omitempty"`
}

func NewEventID() string {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		panic(e)
	}
	binary.BigEndian.PutUint64(b[:8], uint64(time.Now().UnixMilli())<<16|0x7000|uint64(b[6]&15)<<8|uint64(b[7]))
	b[8] = b[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

var CodePattern = regexp.MustCompile("^[A-Za-z0-9]{6,8}$")
var TokenPattern = regexp.MustCompile("^[A-Za-z0-9_-]{32}$")
var slug = regexp.MustCompile("^[A-Za-z0-9._-]{1,80}$")
var sensitive = regexp.MustCompile(`[0-9]{8}|(?i)[a-f0-9]{8}-[a-f0-9]{4}-|[a-fA-F0-9]{32}`)

func SafeUTM(m map[string]string) map[string]string {
	out := map[string]string{"utm_source": "sms", "utm_medium": "campaign"}
	for _, k := range []string{"utm_campaign", "utm_content"} {
		if v := m[k]; slug.MatchString(v) && !sensitive.MatchString(v) {
			out[k] = v
		}
	}
	return out
}

type WebClick struct {
	Site                     string
	Origin, Device, Language string
	UTM                      map[string]string
	At                       time.Time
}
type AnalyticsTrackerPort interface {
	Track(context.Context, WebClick) error
}
