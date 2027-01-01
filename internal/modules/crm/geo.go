package crm

import (
	"context"
	"github.com/go-chi/chi/v5"
	"github.com/mtmdi/sms-hub/internal/modules/auth"
	"github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
	"github.com/mtmdi/sms-hub/internal/platform/httpx"
	"net/http"
	"strconv"
)

type Geography interface {
	ListActiveIranProvinces(context.Context) ([]sqlcgen.IranProvince, error)
	ListActiveIranCities(context.Context) ([]sqlcgen.IranCity, error)
	ListActiveIranCitiesByProvince(context.Context, int16) ([]sqlcgen.IranCity, error)
}

func RegisterGeo(r chi.Router, q Geography, bearer func(http.Handler) http.Handler) {
	g := r.With(requestID, bearer, auth.RequireRoles(auth.BusinessReaders()...))
	send := func(w http.ResponseWriter, r *http.Request, data any, err error) {
		if err != nil {
			httpx.WriteProblem(w, r, httpx.ProblemDetails{Status: 500, Title: "Reference data unavailable", ErrorCode: "ERR-SYS-009", Type: "urn:crm:problem:sys:009", TraceID: r.Header.Get("X-Request-Id")})
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"data": data})
	}
	g.Get("/api/v1/geo/provinces", func(w http.ResponseWriter, r *http.Request) {
		rows, e := q.ListActiveIranProvinces(r.Context())
		if rows == nil {
			rows = []sqlcgen.IranProvince{}
		}
		send(w, r, rows, e)
	})
	g.Get("/api/v1/geo/cities", func(w http.ResponseWriter, r *http.Request) {
		var rows []sqlcgen.IranCity
		var e error
		params := r.URL.Query()
		if params.Has("province_id") {
			id, err := strconv.ParseInt(params.Get("province_id"), 10, 16)
			if err != nil || id < 1 || len(params["province_id"]) != 1 {
				httpx.WriteProblem(w, r, httpx.ProblemDetails{Status: 400, Title: "Invalid province_id", ErrorCode: "ERR-SYS-001", Type: "urn:crm:problem:sys:001", TraceID: r.Header.Get("X-Request-Id")})
				return
			}
			rows, e = q.ListActiveIranCitiesByProvince(r.Context(), int16(id))
		} else {
			rows, e = q.ListActiveIranCities(r.Context())
		}
		if rows == nil {
			rows = []sqlcgen.IranCity{}
		}
		send(w, r, rows, e)
	})
}
