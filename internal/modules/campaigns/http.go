package campaigns

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/mtmdi/sms-hub/internal/modules/auth"
	"github.com/mtmdi/sms-hub/internal/platform/httpx"
	"github.com/mtmdi/sms-hub/internal/ports"
)

var (
	campaignManagers = []string{"PLATFORM_ADMIN", "CAMPAIGN_MANAGER"}
	campaignReaders  = []string{"PLATFORM_ADMIN", "CAMPAIGN_MANAGER", "ANALYST", "VIEWER"}
	providerAdmins   = []string{"PLATFORM_ADMIN"}
)

type rateLimiter struct {
	sync.Mutex
	minute int64
	counts map[string]int
}

func (l *rateLimiter) allow(w http.ResponseWriter, key string, max int) bool {
	l.Lock()
	defer l.Unlock()
	now := time.Now().Unix()
	if l.minute != now/60 {
		l.minute = now / 60
		l.counts = make(map[string]int)
	}
	reset := (l.minute + 1) * 60
	h := w.Header()
	h.Set("X-RateLimit-Limit", strconv.Itoa(max))
	h.Set("X-RateLimit-Reset", strconv.FormatInt(reset, 10))
	if l.counts[key] >= max {
		h.Set("Retry-After", strconv.FormatInt(reset-now, 10))
		h.Set("X-RateLimit-Remaining", "0")
		return false
	}
	l.counts[key]++
	h.Set("X-RateLimit-Remaining", strconv.Itoa(max-l.counts[key]))
	return true
}

func requestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(r.Header.Get("X-Request-Id"))
		if !httpx.IsUUID(id) {
			id = newUUIDv7()
			r.Header.Set("X-Request-Id", id)
		}
		w.Header().Set("X-Request-Id", id)
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// RegisterRoutes mounts Phase 5A campaign, SMS costing, provider, and DLR webhook endpoints.
func RegisterRoutes(router chi.Router, svc *Service, bearer func(http.Handler) http.Handler) {
	var limits rateLimiter

	// Authenticated control-plane routes.
	router.Group(func(r chi.Router) {
		r.Use(requestIDMiddleware, bearer)

		r.With(auth.RequireRoles(campaignReaders...)).Post("/api/v1/sms/preview-encoding", func(w http.ResponseWriter, req *http.Request) {
			actor := actorFromReq(req)
			if !limits.allow(w, actor.UserID+":preview-encoding", 20) {
				writeCampaignProblem(w, req, newFault("ERR-SYS-008", "rate limit exceeded for SMS encoding preview"))
				return
			}
			var body EncodingPreviewRequest
			if !decodeStrictJSON(w, req, 1<<20, &body) {
				return
			}
			res, err := svc.PreviewEncoding(req.Context(), body)
			if err != nil {
				writeCampaignProblem(w, req, err)
				return
			}
			httpx.WriteJSON(w, http.StatusOK, res)
		})

		r.With(auth.RequireRoles(campaignManagers...)).Post("/api/v1/campaigns", func(w http.ResponseWriter, req *http.Request) {
			actor := actorFromReq(req)
			if !limits.allow(w, actor.UserID+":campaigns:write", 30) {
				writeCampaignProblem(w, req, newFault("ERR-SYS-008", "rate limit exceeded"))
				return
			}
			idemKey, ok := requireIdempotencyKey(w, req)
			if !ok {
				return
			}
			var body CreateCampaignRequest
			if !decodeStrictJSON(w, req, 1<<20, &body) {
				return
			}
			c, replay, err := svc.CreateCampaign(req.Context(), actor, idemKey, body)
			if err != nil {
				writeCampaignProblem(w, req, err)
				return
			}
			w.Header().Set("ETag", httpx.StrongETag(c.CampaignID, c.UpdatedAt))
			status := http.StatusCreated
			if replay {
				w.Header().Set("X-Idempotency-Replayed", "true")
				status = http.StatusOK
			}
			httpx.WriteJSON(w, status, c)
		})

		r.With(auth.RequireRoles(campaignReaders...)).Get("/api/v1/campaigns", func(w http.ResponseWriter, req *http.Request) {
			actor := actorFromReq(req)
			if !limits.allow(w, actor.UserID+":campaigns:read", 120) {
				writeCampaignProblem(w, req, newFault("ERR-SYS-008", "rate limit exceeded"))
				return
			}
			q := req.URL.Query()
			var statusFilter *string
			if v := strings.TrimSpace(q.Get("status")); v != "" {
				statusFilter = &v
			}
			var businessFilter *string
			if q.Has("business_id") {
				v := strings.ToLower(q.Get("business_id"))
				if len(q["business_id"]) != 1 || !httpx.IsUUID(v) {
					writeCampaignProblem(w, req, newFault("ERR-SYS-001", "invalid business_id UUID"))
					return
				}
				businessFilter = &v
			}
			var segmentFilter *string
			if v := strings.TrimSpace(q.Get("segment_id")); v != "" {
				if !httpx.IsUUID(v) {
					writeCampaignProblem(w, req, newFault("ERR-SYS-001", "invalid segment_id UUID"))
					return
				}
				segmentFilter = &v
			}
			limit := parseLimit(q.Get("limit"), 20, 100)
			var beforeAt *time.Time
			beforeID := ""
			if cur := strings.TrimSpace(q.Get("cursor")); cur != "" {
				ts, id, err := decodeCampaignCursor(cur)
				if err != nil {
					writeCampaignProblem(w, req, newFault("ERR-SYS-001", "invalid cursor"))
					return
				}
				beforeAt = &ts
				beforeID = id
			}
			items, err := svc.ListCampaigns(req.Context(), actor, statusFilter, segmentFilter, businessFilter, beforeAt, beforeID, limit+1)
			if err != nil {
				writeCampaignProblem(w, req, err)
				return
			}
			hasMore := len(items) > limit
			if hasMore {
				items = items[:limit]
			}
			var nextCursor *string
			if hasMore && len(items) > 0 {
				last := items[len(items)-1]
				enc := encodeCampaignCursor(last.CreatedAt, last.CampaignID)
				nextCursor = &enc
			}
			httpx.WriteJSON(w, http.StatusOK, map[string]any{
				"data": items,
				"meta": PageMeta{NextCursor: nextCursor, HasMore: hasMore},
			})
		})

		r.With(auth.RequireRoles(campaignReaders...)).Get("/api/v1/campaigns/{campaign_id}", func(w http.ResponseWriter, req *http.Request) {
			actor := actorFromReq(req)
			if !limits.allow(w, actor.UserID+":campaigns:read", 120) {
				writeCampaignProblem(w, req, newFault("ERR-SYS-008", "rate limit exceeded"))
				return
			}
			campaignID := chi.URLParam(req, "campaign_id")
			if !httpx.IsUUID(campaignID) {
				writeCampaignProblem(w, req, newFault("ERR-SYS-001", "invalid campaign_id UUID"))
				return
			}
			c, err := svc.GetCampaign(req.Context(), actor, campaignID)
			if err != nil {
				writeCampaignProblem(w, req, err)
				return
			}
			w.Header().Set("ETag", httpx.StrongETag(c.CampaignID, c.UpdatedAt))
			httpx.WriteJSON(w, http.StatusOK, c)
		})

		r.With(auth.RequireRoles(campaignManagers...)).Patch("/api/v1/campaigns/{campaign_id}", func(w http.ResponseWriter, req *http.Request) {
			actor := actorFromReq(req)
			if !limits.allow(w, actor.UserID+":campaigns:write", 30) {
				writeCampaignProblem(w, req, newFault("ERR-SYS-008", "rate limit exceeded"))
				return
			}
			campaignID := chi.URLParam(req, "campaign_id")
			if !httpx.IsUUID(campaignID) {
				writeCampaignProblem(w, req, newFault("ERR-SYS-001", "invalid campaign_id UUID"))
				return
			}
			cur, err := svc.GetCampaign(req.Context(), actor, campaignID)
			if err != nil {
				writeCampaignProblem(w, req, err)
				return
			}
			if !httpx.RequireIfMatch(w, req, httpx.StrongETag(cur.CampaignID, cur.UpdatedAt), traceIDFromReq(req)) {
				return
			}
			patchReq, ok := decodeCampaignPatchJSON(w, req)
			if !ok {
				return
			}
			updated, rePrepare, err := svc.UpdateCampaign(req.Context(), actor, campaignID, cur.RowVersion, patchReq)
			if err != nil {
				writeCampaignProblem(w, req, err)
				return
			}
			w.Header().Set("ETag", httpx.StrongETag(updated.CampaignID, updated.UpdatedAt))
			status := http.StatusOK
			if rePrepare {
				status = http.StatusAccepted
				w.Header().Set("X-Re-Prepare-Required", "true")
			}
			httpx.WriteJSON(w, status, updated)
		})

		r.With(auth.RequireRoles(campaignManagers...)).Post("/api/v1/campaigns/{campaign_id}/prepare-snapshot", func(w http.ResponseWriter, req *http.Request) {
			actor := actorFromReq(req)
			if !limits.allow(w, actor.UserID+":campaigns:write", 30) {
				writeCampaignProblem(w, req, newFault("ERR-SYS-008", "rate limit exceeded"))
				return
			}
			campaignID := chi.URLParam(req, "campaign_id")
			if !httpx.IsUUID(campaignID) {
				writeCampaignProblem(w, req, newFault("ERR-SYS-001", "invalid campaign_id UUID"))
				return
			}
			idemKey, ok := requireIdempotencyKey(w, req)
			if !ok {
				return
			}
			cur, err := svc.GetCampaign(req.Context(), actor, campaignID)
			if err != nil {
				writeCampaignProblem(w, req, err)
				return
			}
			if !httpx.RequireIfMatch(w, req, httpx.StrongETag(cur.CampaignID, cur.UpdatedAt), traceIDFromReq(req)) {
				return
			}
			var empty struct{}
			if !decodeOptionalEmptyJSON(w, req, &empty) {
				return
			}
			updated, err := svc.PrepareSnapshot(req.Context(), actor, campaignID, cur.RowVersion, idemKey)
			if err != nil {
				writeCampaignProblem(w, req, err)
				return
			}
			w.Header().Set("ETag", httpx.StrongETag(updated.CampaignID, updated.UpdatedAt))
			httpx.WriteJSON(w, http.StatusAccepted, updated)
		})

		r.With(auth.RequireRoles(campaignManagers...)).Post("/api/v1/campaigns/{campaign_id}/approve-and-launch", func(w http.ResponseWriter, req *http.Request) {
			actor := actorFromReq(req)
			if !limits.allow(w, actor.UserID+":campaigns:write", 30) {
				writeCampaignProblem(w, req, newFault("ERR-SYS-008", "rate limit exceeded"))
				return
			}
			campaignID := chi.URLParam(req, "campaign_id")
			if !httpx.IsUUID(campaignID) {
				writeCampaignProblem(w, req, newFault("ERR-SYS-001", "invalid campaign_id UUID"))
				return
			}
			idemKey, ok := requireIdempotencyKey(w, req)
			if !ok {
				return
			}
			cur, err := svc.GetCampaign(req.Context(), actor, campaignID)
			if err != nil {
				writeCampaignProblem(w, req, err)
				return
			}
			if !httpx.RequireIfMatch(w, req, httpx.StrongETag(cur.CampaignID, cur.UpdatedAt), traceIDFromReq(req)) {
				return
			}
			var body ApproveAndLaunchRequest
			if !decodeStrictJSON(w, req, 1<<20, &body) {
				return
			}
			launched, replay, err := svc.ApproveAndLaunch(req.Context(), actor, campaignID, cur.RowVersion, idemKey, body)
			if err != nil {
				writeCampaignProblem(w, req, err)
				return
			}
			w.Header().Set("ETag", httpx.StrongETag(launched.CampaignID, launched.UpdatedAt))
			if replay {
				w.Header().Set("X-Idempotency-Replayed", "true")
			}
			httpx.WriteJSON(w, http.StatusAccepted, launched)
		})

		r.With(auth.RequireRoles(campaignManagers...)).Post("/api/v1/campaigns/{campaign_id}/pause", func(w http.ResponseWriter, req *http.Request) {
			handleCampaignTransition(w, req, &limits, svc, func(actor Actor, id string, ver int64, idem string) (Campaign, bool, error) {
				return svc.PauseCampaign(req.Context(), actor, id, ver, idem)
			})
		})

		r.With(auth.RequireRoles(campaignManagers...)).Post("/api/v1/campaigns/{campaign_id}/resume", func(w http.ResponseWriter, req *http.Request) {
			handleCampaignTransition(w, req, &limits, svc, func(actor Actor, id string, ver int64, idem string) (Campaign, bool, error) {
				return svc.ResumeCampaign(req.Context(), actor, id, ver, idem)
			})
		})

		r.With(auth.RequireRoles(campaignManagers...)).Post("/api/v1/campaigns/{campaign_id}/cancel", func(w http.ResponseWriter, req *http.Request) {
			handleCampaignTransition(w, req, &limits, svc, func(actor Actor, id string, ver int64, idem string) (Campaign, bool, error) {
				return svc.CancelCampaign(req.Context(), actor, id, ver, idem)
			})
		})

		r.With(auth.RequireRoles(campaignReaders...)).Get("/api/v1/providers", func(w http.ResponseWriter, req *http.Request) {
			actor := actorFromReq(req)
			if !limits.allow(w, actor.UserID+":providers:read", 120) {
				writeCampaignProblem(w, req, newFault("ERR-SYS-008", "rate limit exceeded"))
				return
			}
			q := req.URL.Query()
			var lt *ports.LineType
			if v := strings.TrimSpace(q.Get("account_line_type")); v != "" {
				parsed := ports.LineType(v)
				if parsed != ports.LineTypePromotional && parsed != ports.LineTypeServicePattern {
					writeCampaignProblem(w, req, newFault("ERR-SYS-001", "invalid account_line_type"))
					return
				}
				lt = &parsed
			}
			var isActive *bool
			if v := strings.TrimSpace(q.Get("is_active")); v != "" {
				b, err := strconv.ParseBool(v)
				if err != nil {
					writeCampaignProblem(w, req, newFault("ERR-SYS-001", "invalid is_active boolean"))
					return
				}
				isActive = &b
			}
			limit := parseLimit(q.Get("limit"), 20, 100)
			var afterCode, afterKey, afterID string
			if cur := strings.TrimSpace(q.Get("cursor")); cur != "" {
				var err error
				afterCode, afterKey, afterID, err = decodeProviderCursor(cur)
				if err != nil {
					writeCampaignProblem(w, req, newFault("ERR-SYS-001", "invalid cursor"))
					return
				}
			}
			items, hasMore, err := svc.ListProviders(req.Context(), actor, lt, isActive, afterCode, afterKey, afterID, limit)
			if err != nil {
				writeCampaignProblem(w, req, err)
				return
			}
			var nextCursor *string
			if hasMore && len(items) > 0 {
				last := items[len(items)-1]
				enc := encodeProviderCursor(string(last.ProviderCode), last.AccountKey, last.ProviderID)
				nextCursor = &enc
			}
			httpx.WriteJSON(w, http.StatusOK, map[string]any{
				"data": items,
				"meta": PageMeta{NextCursor: nextCursor, HasMore: hasMore},
			})
		})

		r.With(auth.RequireRoles(campaignReaders...)).Get("/api/v1/providers/{provider_id}/balance", func(w http.ResponseWriter, req *http.Request) {
			actor := actorFromReq(req)
			if !limits.allow(w, actor.UserID+":providers:read", 120) {
				writeCampaignProblem(w, req, newFault("ERR-SYS-008", "rate limit exceeded"))
				return
			}
			providerID := chi.URLParam(req, "provider_id")
			if !httpx.IsUUID(providerID) {
				writeCampaignProblem(w, req, newFault("ERR-SYS-001", "invalid provider_id UUID"))
				return
			}
			bal, err := svc.GetProviderBalance(req.Context(), actor, providerID)
			if err != nil {
				writeCampaignProblem(w, req, err)
				return
			}
			httpx.WriteJSON(w, http.StatusOK, bal)
		})

		r.With(auth.RequireRoles(providerAdmins...)).Post("/api/v1/provider-tariffs", func(w http.ResponseWriter, req *http.Request) {
			actor := actorFromReq(req)
			if !limits.allow(w, actor.UserID+":tariffs:write", 30) {
				writeCampaignProblem(w, req, newFault("ERR-SYS-008", "rate limit exceeded"))
				return
			}
			idemKey, ok := requireIdempotencyKey(w, req)
			if !ok {
				return
			}
			var body CreateProviderTariffRequest
			if !decodeStrictJSON(w, req, 1<<20, &body) {
				return
			}
			if !httpx.IsUUID(body.ProviderID) {
				writeCampaignProblem(w, req, newFault("ERR-SYS-006", "invalid provider_id UUID"))
				return
			}
			tariff, replay, err := svc.CreateProviderTariff(req.Context(), actor, idemKey, body)
			if err != nil {
				writeCampaignProblem(w, req, err)
				return
			}
			status := http.StatusCreated
			if replay {
				w.Header().Set("X-Idempotency-Replayed", "true")
				status = http.StatusOK
			}
			httpx.WriteJSON(w, status, tariff)
		})

		r.With(auth.RequireRoles(campaignReaders...)).Get("/api/v1/reports/costs", func(w http.ResponseWriter, req *http.Request) {
			actor := actorFromReq(req)
			if !limits.allow(w, actor.UserID+":reports:costs", 30) {
				writeCampaignProblem(w, req, newFault("ERR-SYS-008", "rate limit exceeded"))
				return
			}
			q := req.URL.Query()
			from, err := time.Parse(time.RFC3339, strings.TrimSpace(q.Get("from")))
			if err != nil {
				writeCampaignProblem(w, req, newFault("ERR-SMS-004", "invalid RFC3339 from query parameter"))
				return
			}
			to, err := time.Parse(time.RFC3339, strings.TrimSpace(q.Get("to")))
			if err != nil {
				writeCampaignProblem(w, req, newFault("ERR-SMS-004", "invalid RFC3339 to query parameter"))
				return
			}
			var trafficType, campaignID, clientAppID, providerID, businessID *string
			if q.Has("business_id") {
				v := q.Get("business_id")
				if !httpx.IsUUID(v) || len(q["business_id"]) != 1 {
					writeCampaignProblem(w, req, newFault("ERR-SMS-004", "invalid business_id"))
					return
				}
				businessID = &v
			}
			if v := strings.TrimSpace(q.Get("traffic_type")); v != "" {
				if v != "OTP" && v != "CAMPAIGN" {
					writeCampaignProblem(w, req, newFault("ERR-SMS-004", "traffic_type must be OTP or CAMPAIGN"))
					return
				}
				trafficType = &v
			}
			if v := strings.TrimSpace(q.Get("campaign_id")); v != "" {
				if !httpx.IsUUID(v) {
					writeCampaignProblem(w, req, newFault("ERR-SMS-004", "invalid campaign_id UUID"))
					return
				}
				campaignID = &v
			}
			if v := strings.TrimSpace(q.Get("client_app_id")); v != "" {
				if !httpx.IsUUID(v) {
					writeCampaignProblem(w, req, newFault("ERR-SMS-004", "invalid client_app_id UUID"))
					return
				}
				clientAppID = &v
			}
			if v := strings.TrimSpace(q.Get("provider_id")); v != "" {
				if !httpx.IsUUID(v) {
					writeCampaignProblem(w, req, newFault("ERR-SMS-004", "invalid provider_id UUID"))
					return
				}
				providerID = &v
			}
			report, err := svc.GetCostReport(req.Context(), actor, from, to, trafficType, campaignID, clientAppID, providerID, businessID)
			if err != nil {
				writeCampaignProblem(w, req, err)
				return
			}
			httpx.WriteJSON(w, http.StatusOK, report)
		})
	})

	// Unauthenticated dual-control signed webhook endpoint (API-SMS-06).
	router.With(requestIDMiddleware).Post("/webhooks/v1/sms/{provider_slug}/dlr", func(w http.ResponseWriter, req *http.Request) {
		slug := strings.TrimSpace(chi.URLParam(req, "provider_slug"))
		if !limits.allow(w, "dlr:"+slug, 300) {
			writeCampaignProblem(w, req, newFault("ERR-SYS-008", "DLR webhook rate limit exceeded"))
			return
		}
		mt, _, err := mime.ParseMediaType(req.Header.Get("Content-Type"))
		if err != nil || mt != "application/json" {
			writeCampaignProblem(w, req, newFault("ERR-SYS-001", "Content-Type must be application/json"))
			return
		}
		req.Body = http.MaxBytesReader(w, req.Body, 256<<10)
		rawBody, err := io.ReadAll(req.Body)
		if err != nil {
			writeCampaignProblem(w, req, newFault("ERR-SYS-001", "invalid or oversized DLR payload"))
			return
		}
		var dlrReq DlrWebhookRequest
		dec := json.NewDecoder(bytes.NewReader(rawBody))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&dlrReq); err != nil {
			writeCampaignProblem(w, req, newFault("ERR-SMS-007", "malformed DLR webhook JSON body"))
			return
		}
		var extra any
		if dec.Decode(&extra) != io.EOF {
			writeCampaignProblem(w, req, newFault("ERR-SMS-007", "unexpected trailing tokens in DLR JSON"))
			return
		}

		receipt, err := svc.HandleDLRWebhook(req.Context(), DLRWebhookInput{
			ProviderSlug: slug,
			AccountKey:   strings.TrimSpace(req.Header.Get("X-DLR-Account")),
			TimestampRaw: strings.TrimSpace(req.Header.Get("X-DLR-Timestamp")),
			Signature:    strings.TrimSpace(req.Header.Get("X-DLR-Signature")),
			RemoteIP:     req.RemoteAddr,
			RawBody:      rawBody,
			Body:         dlrReq,
		})
		if err != nil {
			writeCampaignProblem(w, req, err)
			return
		}
		status := http.StatusAccepted
		if receipt.Duplicate {
			status = http.StatusOK
		}
		httpx.WriteJSON(w, status, receipt)
	})
}

func handleCampaignTransition(w http.ResponseWriter, req *http.Request, limits *rateLimiter, svc *Service, fn func(actor Actor, id string, ver int64, idem string) (Campaign, bool, error)) {
	actor := actorFromReq(req)
	if !limits.allow(w, actor.UserID+":campaigns:write", 30) {
		writeCampaignProblem(w, req, newFault("ERR-SYS-008", "rate limit exceeded"))
		return
	}
	campaignID := chi.URLParam(req, "campaign_id")
	if !httpx.IsUUID(campaignID) {
		writeCampaignProblem(w, req, newFault("ERR-SYS-001", "invalid campaign_id UUID"))
		return
	}
	idemKey, ok := requireIdempotencyKey(w, req)
	if !ok {
		return
	}
	cur, err := svc.GetCampaign(req.Context(), actor, campaignID)
	if err != nil {
		writeCampaignProblem(w, req, err)
		return
	}
	if !httpx.RequireIfMatch(w, req, httpx.StrongETag(cur.CampaignID, cur.UpdatedAt), traceIDFromReq(req)) {
		return
	}
	var empty struct{}
	if !decodeOptionalEmptyJSON(w, req, &empty) {
		return
	}
	updated, replay, err := fn(actor, campaignID, cur.RowVersion, idemKey)
	if err != nil {
		writeCampaignProblem(w, req, err)
		return
	}
	w.Header().Set("ETag", httpx.StrongETag(updated.CampaignID, updated.UpdatedAt))
	if replay {
		w.Header().Set("X-Idempotency-Replayed", "true")
	}
	httpx.WriteJSON(w, http.StatusOK, updated)
}

func actorFromReq(r *http.Request) Actor {
	claims, ok := auth.AdminFromContext(r.Context())
	if !ok {
		return Actor{}
	}
	return Actor{UserID: claims.UserID, Roles: claims.Roles}
}

func traceIDFromReq(r *http.Request) string {
	return strings.TrimSpace(r.Header.Get("X-Request-Id"))
}

func requireIdempotencyKey(w http.ResponseWriter, r *http.Request) (string, bool) {
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if len(key) < 8 || len(key) > 128 {
		writeCampaignProblem(w, r, newFault("ERR-SYS-001", "Idempotency-Key header is required (8-128 chars)"))
		return "", false
	}
	return key, true
}

func decodeStrictJSON(w http.ResponseWriter, r *http.Request, maxBytes int64, dst any) bool {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		writeCampaignProblem(w, r, newFault("ERR-SYS-001", "Content-Type must be application/json"))
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeCampaignProblem(w, r, newFault("ERR-SYS-001", "malformed or invalid JSON request body"))
		return false
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		writeCampaignProblem(w, r, newFault("ERR-SYS-001", "unexpected trailing JSON tokens"))
		return false
	}
	return true
}

func decodeOptionalEmptyJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.ContentLength == 0 {
		return true
	}
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		writeCampaignProblem(w, r, newFault("ERR-SYS-001", "Content-Type must be application/json"))
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		writeCampaignProblem(w, r, newFault("ERR-SYS-001", "invalid request body"))
		return false
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return true
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeCampaignProblem(w, r, newFault("ERR-SYS-001", "unexpected JSON fields"))
		return false
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		writeCampaignProblem(w, r, newFault("ERR-SYS-001", "unexpected trailing JSON tokens"))
		return false
	}
	return true
}

func decodeCampaignPatchJSON(w http.ResponseWriter, r *http.Request) (UpdateCampaignRequest, bool) {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		writeCampaignProblem(w, r, newFault("ERR-SYS-001", "Content-Type must be application/json"))
		return UpdateCampaignRequest{}, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		writeCampaignProblem(w, r, newFault("ERR-SYS-001", "invalid JSON request body"))
		return UpdateCampaignRequest{}, false
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err != nil {
		writeCampaignProblem(w, r, newFault("ERR-SYS-001", "malformed JSON request body"))
		return UpdateCampaignRequest{}, false
	}
	var out UpdateCampaignRequest
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		writeCampaignProblem(w, r, newFault("ERR-SYS-001", "unknown or invalid field in campaign patch"))
		return UpdateCampaignRequest{}, false
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		writeCampaignProblem(w, r, newFault("ERR-SYS-001", "unexpected trailing JSON tokens"))
		return UpdateCampaignRequest{}, false
	}
	_, out.HasLandingURL = keys["landing_url"]
	_, out.HasOverrideReason = keys["override_reason"]
	_, hasProv := keys["provider_id"]
	_, hasLine := keys["line_id"]
	out.HasRoute = hasProv || hasLine
	return out, true
}

func writeCampaignProblem(w http.ResponseWriter, r *http.Request, err error) {
	traceID := traceIDFromReq(r)
	if f, ok := asFault(err); ok {
		fields := make([]httpx.FieldError, 0, len(f.FieldErrors))
		for _, fe := range f.FieldErrors {
			fields = append(fields, httpx.FieldError{Field: fe.Field, Message: fe.Reason})
		}
		httpx.WriteProblem(w, r, httpx.ProblemDetails{
			Type:      f.TypeURN,
			Title:     f.Title,
			Status:    f.Status,
			Detail:    f.Detail,
			ErrorCode: f.ErrorCode,
			TraceID:   traceID,
			Errors:    fields,
		})
		return
	}
	httpx.WriteProblem(w, r, httpx.ProblemDetails{
		Type:      "urn:crm:problem:sys:009",
		Title:     "Internal Server Error",
		Status:    http.StatusInternalServerError,
		Detail:    "internal campaign service error",
		ErrorCode: "ERR-SYS-009",
		TraceID:   traceID,
	})
}

func parseLimit(raw string, def, max int) int {
	if strings.TrimSpace(raw) == "" {
		return def
	}
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 1 {
		return def
	}
	if n > max {
		return max
	}
	return n
}

type campaignCursorPayload struct {
	CreatedAt  time.Time `json:"t"`
	CampaignID string    `json:"id"`
}

func encodeCampaignCursor(t time.Time, id string) string {
	b, _ := json.Marshal(campaignCursorPayload{CreatedAt: t.UTC(), CampaignID: id})
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeCampaignCursor(cur string) (time.Time, string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(cur)
	if err != nil {
		return time.Time{}, "", err
	}
	var p campaignCursorPayload
	if err := json.Unmarshal(raw, &p); err != nil || !httpx.IsUUID(p.CampaignID) || p.CreatedAt.IsZero() {
		return time.Time{}, "", errors.New("invalid cursor")
	}
	return p.CreatedAt.UTC(), p.CampaignID, nil
}

type providerCursorPayload struct {
	Code string `json:"c"`
	Key  string `json:"k"`
	ID   string `json:"id"`
}

func encodeProviderCursor(code, key, id string) string {
	b, _ := json.Marshal(providerCursorPayload{Code: code, Key: key, ID: id})
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeProviderCursor(cur string) (string, string, string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(cur)
	if err != nil {
		return "", "", "", err
	}
	var p providerCursorPayload
	if err := json.Unmarshal(raw, &p); err != nil || !httpx.IsUUID(p.ID) {
		return "", "", "", errors.New("invalid provider cursor")
	}
	return p.Code, p.Key, p.ID, nil
}
