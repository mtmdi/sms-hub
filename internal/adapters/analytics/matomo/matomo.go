package matomo

import (
	"context"
	"errors"
	"github.com/mtmdi/sms-hub/internal/domain/shortener"
	"github.com/mtmdi/sms-hub/internal/ports"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

var ErrRetry = errors.New("tracking temporarily unavailable")
var ErrUnknown = errors.New("unconfirmed tracking outcome")

type Tracker struct {
	Endpoint, Site, Token string
	mu                    sync.Mutex
	failures              int
	until                 time.Time
}

func (t *Tracker) Track(ctx context.Context, c ports.WebClick) error {
	t.mu.Lock()
	open := time.Now().Before(t.until)
	t.mu.Unlock()
	if open {
		return ErrRetry
	}
	dest, e := shortener.ValidateDestinationURL(c.Origin)
	if e != nil || dest.Scheme != "https" {
		return ErrUnknown
	}
	utm := url.Values{}
	for k, v := range ports.SafeUTM(c.UTM) {
		utm.Set(k, v)
	}
	form := url.Values{"idsite": {t.Site}, "rec": {"1"}, "apiv": {"1"}, "action_name": {"SMS click"}, "url": {"https://" + dest.Host + "/?" + utm.Encode()}}
	switch c.Device {
	case "mobile", "desktop", "tablet":
		form.Set("ua", c.Device)
	}
	switch c.Language {
	case "fa", "en", "ar":
		form.Set("lang", c.Language)
	}
	if t.Token != "" {
		form.Set("token_auth", t.Token)
		form.Set("cdt", c.At.UTC().Format(time.DateTime))
	}
	req, e := http.NewRequestWithContext(ctx, "POST", t.Endpoint, strings.NewReader(form.Encode()))
	if e != nil {
		return ErrUnknown
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, e := client.Do(req)
	t.mu.Lock()
	defer t.mu.Unlock()
	if e == nil {
		defer resp.Body.Close()
		if resp.StatusCode/100 == 2 {
			t.failures = 0
			return nil
		}
	}
	t.failures++
	if t.failures >= 5 {
		t.until = time.Now().Add(30 * time.Second)
	}
	if e == nil && (resp.StatusCode >= 500 || resp.StatusCode == 429) {
		return ErrRetry
	}
	return ErrUnknown
}
