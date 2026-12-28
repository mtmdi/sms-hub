package matomo

import (
	"context"
	"github.com/mtmdi/sms-hub/internal/ports"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTrackingPrivacyAndFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if e := r.ParseForm(); e != nil {
			t.Error(e)
		}
		if strings.Contains(r.Form.Encode(), "secret") || r.Form.Get("rec") != "1" || !strings.Contains(r.Form.Get("url"), "utm_source=sms") {
			t.Error("unsafe form")
		}
		if r.Form.Get("idsite") == "2" {
			w.WriteHeader(503)
		}
	}))
	defer srv.Close()
	a := Tracker{Endpoint: srv.URL, Site: "1"}
	c := ports.WebClick{Origin: "https://example.org/secret?sms_cid=secret", Device: "secret", Language: "secret", UTM: map[string]string{"contact_id": "secret", "utm_content": "secret@example.org"}}
	if e := a.Track(context.Background(), c); e != nil {
		t.Fatal(e)
	}
	a.Site = "2"
	if a.Track(context.Background(), c) != ErrRetry {
		t.Fatal("retry")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	cancel()
	if a.Track(ctx, c) != ErrUnknown {
		t.Fatal("ambiguous")
	}
}
