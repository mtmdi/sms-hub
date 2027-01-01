package crm

import (
	"context"
	"github.com/go-chi/chi/v5"
	"github.com/mtmdi/sms-hub/internal/modules/auth"
	"github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
	"net/http/httptest"
	"testing"
	"time"
)

type geoStub struct{}

func (geoStub) ListActiveIranCities(context.Context) ([]sqlcgen.IranCity, error) { return nil, nil }
func (geoStub) ListActiveIranCitiesByProvince(_ context.Context, id int16) ([]sqlcgen.IranCity, error) {
	return []sqlcgen.IranCity{{ProvinceID: id}}, nil
}
func (geoStub) ListActiveIranProvinces(context.Context) ([]sqlcgen.IranProvince, error) {
	return nil, nil
}
func TestGeoRoutes(t *testing.T) {
	r := chi.NewRouter()
	key := []byte("test")
	RegisterGeo(r, geoStub{}, auth.BearerAuthMiddleware(key, time.Now))
	for _, role := range []string{"PLATFORM_ADMIN", "MARKETING_OPERATOR", "ANALYST_VIEWER", ""} {
		token, _ := auth.SignAdminJWT(auth.AdminClaims{Subject: "test", Roles: []string{role}, ExpiresAt: time.Now().Unix() + 60}, key)
		for path, want := range map[string]int{"cities": 200, "provinces": 200, "cities?province_id=28": 200, "cities?province_id=0": 400, "cities?province_id=40000": 400} {
			req := httptest.NewRequest("GET", "/api/v1/geo/"+path, nil)
			if role != "" {
				req.Header.Set("Authorization", "Bearer "+token)
			} else {
				want = 401
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != want {
				t.Fatal(path, w.Code)
			}
		}
	}
}
