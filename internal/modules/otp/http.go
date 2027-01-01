package otp

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/mtmdi/sms-hub/internal/modules/auth"
	"github.com/mtmdi/sms-hub/internal/platform/cache"
	"github.com/mtmdi/sms-hub/internal/platform/httpx"
	"github.com/mtmdi/sms-hub/internal/ports"
)

// RegisterOTPRoutes mounts client-authenticated OTP runtime endpoints (X-API-Key).
func RegisterOTPRoutes(r chi.Router, svc *Service, apiKeyAuth func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(apiKeyAuth)
		r.Post("/api/v1/otp/send", handleSendOTP(svc))
		r.Get("/api/v1/otp/dispatches/{dispatch_id}", handleGetDispatch(svc))
	})
}

// RegisterAdminOTPRoutes mounts Control-Plane OTP app/template CRUD routes (JWT + PLATFORM_ADMIN).
func RegisterAdminOTPRoutes(r chi.Router, svc *Service, bearerAuth func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(bearerAuth)
		r.Use(auth.RequireRoles(auth.RolePlatformAdmin))

		r.Post("/api/v1/otp/client-apps", handleCreateClientApp(svc))
		r.Get("/api/v1/otp/dispatches", svc.history)
		r.Get("/api/v1/otp/client-apps", handleListClientApps(svc))
		r.Get("/api/v1/otp/client-apps/{client_app_id}", handleGetClientApp(svc))
		r.Patch("/api/v1/otp/client-apps/{client_app_id}", handlePatchClientApp(svc))
		r.Post("/api/v1/otp/templates", handleCreateTemplate(svc))
		r.Get("/api/v1/otp/templates", handleListTemplates(svc))
	})
}

func handleSendOTP(svc *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		traceID := r.Header.Get("X-Request-Id")
		client, ok := auth.OTPClientFromContext(r.Context())
		if !ok {
			httpx.WriteProblem(w, r, httpx.ProblemDetails{
				Type: "urn:crm:problem:auth:001", Title: "Unauthorized", Status: http.StatusUnauthorized,
				Detail: "missing OTP client principal", ErrorCode: "ERR-AUTH-001", TraceID: traceID,
			})
			return
		}
		idemKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
		if !httpx.IsUUID(idemKey) {
			httpx.WriteProblem(w, r, httpx.ProblemDetails{
				Type: "urn:crm:problem:sys:001", Title: "Bad Request", Status: http.StatusBadRequest,
				Detail: "Idempotency-Key UUID header is required", ErrorCode: "ERR-SYS-001", TraceID: traceID,
			})
			return
		}

		var req SendRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			httpx.WriteProblem(w, r, httpx.ProblemDetails{
				Type: "urn:crm:problem:sys:001", Title: "Bad Request", Status: http.StatusBadRequest,
				Detail: "malformed OTP JSON payload", ErrorCode: "ERR-SYS-001", TraceID: traceID,
			})
			return
		}

		receipt, replay, err := svc.AdmitOTP(r.Context(), client, idemKey, req)
		if err != nil {
			writeOTPProblem(w, r, err, traceID)
			return
		}
		if replay {
			httpx.WriteJSON(w, http.StatusOK, receipt)
			return
		}
		w.Header().Set("Location", "/api/v1/otp/dispatches/"+receipt.DispatchID)
		httpx.WriteJSON(w, http.StatusAccepted, receipt)
	}
}

func handleGetDispatch(svc *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		traceID := r.Header.Get("X-Request-Id")
		client, _ := auth.OTPClientFromContext(r.Context())
		dispatchID := chi.URLParam(r, "dispatch_id")
		rec, err := svc.GetDispatch(r.Context(), dispatchID, client.ClientAppID)
		if err != nil {
			writeOTPProblem(w, r, err, traceID)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, rec)
	}
}

func handleCreateClientApp(svc *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		traceID := r.Header.Get("X-Request-Id")
		var req CreateClientAppRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			httpx.WriteProblem(w, r, httpx.ProblemDetails{
				Type: "urn:crm:problem:sys:001", Title: "Bad Request", Status: http.StatusBadRequest,
				Detail: "invalid client app JSON payload", ErrorCode: "ERR-SYS-001", TraceID: traceID,
			})
			return
		}
		app, rawKey, err := svc.CreateClientApp(r.Context(), req)
		if err != nil {
			writeOTPProblem(w, r, err, traceID)
			return
		}
		w.Header().Set("ETag", httpx.StrongETag(app.ClientAppID, app.UpdatedAt))
		httpx.WriteJSON(w, http.StatusCreated, struct {
			ClientApp
			APIKey string `json:"api_key"`
		}{ClientApp: app, APIKey: rawKey})
	}
}

func handleListClientApps(svc *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		traceID := r.Header.Get("X-Request-Id")
		var business *string
		if biz := r.URL.Query().Get("business_id"); r.URL.Query().Has("business_id") {
			if !httpx.IsUUID(biz) || len(r.URL.Query()["business_id"]) != 1 {
				invalidFilters(w, r)
				return
			}
			business = &biz
		}
		apps, err := svc.ListClientApps(r.Context(), nil, business, 100)
		if err != nil {
			writeOTPProblem(w, r, err, traceID)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": apps})
	}
}

func handleGetClientApp(svc *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		traceID := r.Header.Get("X-Request-Id")
		id := chi.URLParam(r, "client_app_id")
		app, err := svc.GetClientApp(r.Context(), id)
		if err != nil {
			writeOTPProblem(w, r, err, traceID)
			return
		}
		w.Header().Set("ETag", httpx.StrongETag(app.ClientAppID, app.UpdatedAt))
		httpx.WriteJSON(w, http.StatusOK, app)
	}
}

func handlePatchClientApp(svc *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		traceID := r.Header.Get("X-Request-Id")
		id := chi.URLParam(r, "client_app_id")
		current, err := svc.GetClientApp(r.Context(), id)
		if err != nil {
			writeOTPProblem(w, r, err, traceID)
			return
		}
		currentETag := httpx.StrongETag(current.ClientAppID, current.UpdatedAt)
		if !httpx.RequireIfMatch(w, r, currentETag, traceID) {
			return
		}

		var req UpdateClientAppRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			httpx.WriteProblem(w, r, httpx.ProblemDetails{
				Type: "urn:crm:problem:sys:001", Title: "Bad Request", Status: http.StatusBadRequest,
				Detail: "invalid patch JSON payload", ErrorCode: "ERR-SYS-001", TraceID: traceID,
			})
			return
		}

		updated, rotatedKey, err := svc.UpdateClientApp(r.Context(), id, current.UpdatedAt, req)
		if err != nil {
			writeOTPProblem(w, r, err, traceID)
			return
		}
		w.Header().Set("ETag", httpx.StrongETag(updated.ClientAppID, updated.UpdatedAt))
		if rotatedKey != "" {
			httpx.WriteJSON(w, http.StatusOK, struct {
				ClientApp
				APIKey string `json:"api_key"`
			}{ClientApp: updated, APIKey: rotatedKey})
			return
		}
		httpx.WriteJSON(w, http.StatusOK, updated)
	}
}

func handleCreateTemplate(svc *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		traceID := r.Header.Get("X-Request-Id")
		var tpl Template
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&tpl); err != nil {
			httpx.WriteProblem(w, r, httpx.ProblemDetails{
				Type: "urn:crm:problem:sys:001", Title: "Bad Request", Status: http.StatusBadRequest,
				Detail: "invalid template JSON payload", ErrorCode: "ERR-SYS-001", TraceID: traceID,
			})
			return
		}
		created, err := svc.CreateTemplate(r.Context(), tpl)
		if err != nil {
			writeOTPProblem(w, r, err, traceID)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, created)
	}
}

func handleListTemplates(svc *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		traceID := r.Header.Get("X-Request-Id")
		items, err := svc.ListTemplates(r.Context(), 100)
		if err != nil {
			writeOTPProblem(w, r, err, traceID)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func writeOTPProblem(w http.ResponseWriter, r *http.Request, err error, traceID string) {
	var quotaErr *QuotaRejectedError
	switch {
	case errors.As(err, &quotaErr):
		w.Header().Set("Retry-After", strconv.Itoa(quotaErr.RetryAfterSec))
		w.Header().Set("X-RateLimit-Limit", strconv.Itoa(quotaErr.Limit))
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(quotaErr.Remaining))
		w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(quotaErr.ResetUnix, 10))
		httpx.WriteProblem(w, r, httpx.ProblemDetails{
			Type: "urn:crm:problem:otp:004", Title: "Too Many Requests", Status: http.StatusTooManyRequests,
			Detail: quotaErr.Error(), ErrorCode: "ERR-OTP-004", TraceID: traceID,
		})
	case errors.Is(err, errInvalidRecipientPhone):
		httpx.WriteProblem(w, r, httpx.ProblemDetails{
			Type: "urn:crm:problem:otp:001", Title: "Unprocessable Entity", Status: http.StatusUnprocessableEntity,
			Detail: "invalid Iranian mobile number", ErrorCode: "ERR-OTP-001", TraceID: traceID,
		})
	case errors.Is(err, ErrTemplateParamInvalid):
		httpx.WriteProblem(w, r, httpx.ProblemDetails{
			Type: "urn:crm:problem:otp:002", Title: "Unprocessable Entity", Status: http.StatusUnprocessableEntity,
			Detail: "invalid OTP template tokens or purpose", ErrorCode: "ERR-OTP-002", TraceID: traceID,
		})
	case errors.Is(err, ErrTemplateNotFound), errors.Is(err, ports.ErrPromotionalLineForbiddenForOTP):
		httpx.WriteProblem(w, r, httpx.ProblemDetails{
			Type: "urn:crm:problem:otp:003", Title: "Unprocessable Entity", Status: http.StatusUnprocessableEntity,
			Detail: "no eligible SERVICE_PATTERN template or line available", ErrorCode: "ERR-OTP-003", TraceID: traceID,
		})
	case errors.Is(err, cache.ErrOTPStoreUnavailable):
		httpx.WriteProblem(w, r, httpx.ProblemDetails{
			Type: "urn:crm:problem:otp:005", Title: "Service Unavailable", Status: http.StatusServiceUnavailable,
			Detail: "OTP quota state store unavailable", ErrorCode: "ERR-OTP-005", TraceID: traceID,
		})
	case errors.Is(err, ErrDispatchNotFound), errors.Is(err, ErrClientAppNotFound):
		httpx.WriteProblem(w, r, httpx.ProblemDetails{
			Type: "urn:crm:problem:otp:006", Title: "Not Found", Status: http.StatusNotFound,
			Detail: "requested OTP resource was not found", ErrorCode: "ERR-OTP-006", TraceID: traceID,
		})
	case errors.Is(err, ErrClientAppKeyConflict):
		httpx.WriteProblem(w, r, httpx.ProblemDetails{
			Type: "urn:crm:problem:otp:007", Title: "Conflict", Status: http.StatusConflict,
			Detail: "client app key conflict or invalid quota", ErrorCode: "ERR-OTP-007", TraceID: traceID,
		})
	case errors.Is(err, ErrTemplateConflict):
		httpx.WriteProblem(w, r, httpx.ProblemDetails{
			Type: "urn:crm:problem:otp:008", Title: "Conflict", Status: http.StatusConflict,
			Detail: "OTP template version already registered", ErrorCode: "ERR-OTP-008", TraceID: traceID,
		})
	case errors.Is(err, cache.ErrIdempotencyConflict):
		httpx.WriteProblem(w, r, httpx.ProblemDetails{
			Type: "urn:crm:problem:sys:002", Title: "Conflict", Status: http.StatusConflict,
			Detail: "Idempotency-Key reused with different request payload", ErrorCode: "ERR-SYS-002", TraceID: traceID,
		})
	case errors.Is(err, cache.ErrIdempotencyInFlight):
		w.Header().Set("Retry-After", "2")
		httpx.WriteProblem(w, r, httpx.ProblemDetails{
			Type: "urn:crm:problem:sys:003", Title: "Conflict", Status: http.StatusConflict,
			Detail: "identical Idempotency-Key request is currently in flight", ErrorCode: "ERR-SYS-003", TraceID: traceID,
		})
	case errors.Is(err, ErrETagMismatch):
		httpx.WriteProblem(w, r, httpx.ProblemDetails{
			Type: "urn:crm:problem:sys:004", Title: "Precondition Failed", Status: http.StatusPreconditionFailed,
			Detail: "If-Match ETag precondition failed", ErrorCode: "ERR-SYS-004", TraceID: traceID,
		})
	default:
		httpx.WriteProblem(w, r, httpx.ProblemDetails{
			Type: "urn:crm:problem:sys:009", Title: "Internal Server Error", Status: http.StatusInternalServerError,
			Detail: "internal OTP processing failure", ErrorCode: "ERR-SYS-009", TraceID: traceID,
		})
	}
}
