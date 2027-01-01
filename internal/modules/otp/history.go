package otp

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	db "github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
	"github.com/mtmdi/sms-hub/internal/platform/httpx"
)

type historyReader interface {
	History(context.Context, db.AdminDispatchHistoryParams) ([]json.RawMessage, error)
}

func (r *PostgresRepository) History(ctx context.Context, arg db.AdminDispatchHistoryParams) ([]json.RawMessage, error) {
	return r.q.AdminDispatchHistory(ctx, arg)
}
func historyMAC(key []byte, scope string, payload []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("auth:dispatches:" + scope + "\x00"))
	mac.Write(payload)
	return mac.Sum(nil)
}

type historyCursor struct {
	CreatedAt  time.Time `json:"created_at"`
	DispatchID string    `json:"dispatch_id"`
}

func (s *Service) history(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	bad := func() { invalidFilters(w, r) }
	v, parseErr := url.ParseQuery(r.URL.RawQuery)
	if parseErr != nil {
		bad()
		return
	}
	p := db.AdminDispatchHistoryParams{BeforeAt: time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC), BeforeID: "ffffffff-ffff-ffff-ffff-ffffffffffff", PageSize: 21}
	for k, vs := range v {
		if len(vs) != 1 || vs[0] == "" {
			bad()
			return
		}
		x := vs[0]
		switch k {
		case "client_app_id", "business_id":
			if !httpx.IsUUID(x) || !businessUUID(&x).Valid {
				bad()
				return
			}
			if k == "business_id" {
				p.Business = businessUUID(&x)
			} else {
				p.App = businessUUID(&x)
			}
		case "status":
			if strings.Contains(x, "|") || !strings.Contains("|QUEUED|DISPATCHING|FAILOVER_ATTEMPTING|AMBIGUOUS_PENDING_DLR|ACCEPTED_BY_PROVIDER|FAILED|EXPIRED|", "|"+x+"|") {
				bad()
				return
			}
			p.State = x
		case "limit":
			n, e := strconv.Atoi(x)
			if e != nil || n < 1 || n > 100 {
				bad()
				return
			}
			p.PageSize = int32(n + 1)
		case "cursor":
		default:
			bad()
			return
		}
	}
	token := v.Get("cursor")
	v.Del("cursor")
	v.Del("limit")
	scope := v.Encode()
	if token != "" {
		data, e := base64.RawURLEncoding.DecodeString(token)
		if e != nil || len(data) <= 32 || len(data) > 256 {
			bad()
			return
		}
		payload := data[:len(data)-32]
		var cur historyCursor
		if !hmac.Equal(data[len(payload):], historyMAC(s.cfg.AuthPepper, scope, payload)) || json.Unmarshal(payload, &cur) != nil {
			bad()
			return
		}
		p.BeforeAt, p.BeforeID = cur.CreatedAt, cur.DispatchID
	}
	repo, ok := s.repo.(historyReader)
	if !ok {
		writeOTPProblem(w, r, ErrDispatchNotFound, r.Header.Get("X-Request-Id"))
		return
	}
	data, e := repo.History(r.Context(), p)
	if e != nil {
		writeOTPProblem(w, r, e, r.Header.Get("X-Request-Id"))
		return
	}
	if data == nil {
		data = []json.RawMessage{}
	}
	var next any
	if len(data) == int(p.PageSize) {
		data = data[:len(data)-1]
		var last historyCursor
		if e = json.Unmarshal(data[len(data)-1], &last); e != nil {
			writeOTPProblem(w, r, e, r.Header.Get("X-Request-Id"))
			return
		}
		payload, _ := json.Marshal(last)
		next = base64.RawURLEncoding.EncodeToString(append(payload, historyMAC(s.cfg.AuthPepper, scope, payload)...))
	}
	httpx.WriteJSON(w, 200, map[string]any{"data": data, "meta": map[string]any{"has_more": next != nil, "next_cursor": next}})
}

func invalidFilters(w http.ResponseWriter, r *http.Request) {

	httpx.WriteProblem(w, r, httpx.ProblemDetails{Status: 400, Title: "Invalid filters", ErrorCode: "ERR-SYS-001", Type: "urn:crm:problem:sys:001", TraceID: r.Header.Get("X-Request-Id")})
}
