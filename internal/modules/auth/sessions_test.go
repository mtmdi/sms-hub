package auth

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/go-chi/chi/v5"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type mockOIDC struct{}

func (mockOIDC) Exchange(_ context.Context, in Login) (Identity, error) {
	if in.Code != "valid" {
		return Identity{}, ErrInvalidToken
	}
	return Identity{"issuer", "user"}, nil
}
func TestLoginAndRefresh(t *testing.T) {
	r := chi.NewRouter()
	active := true
	secret := []byte("test")
	store := NewMemoryRefreshStore()
	mount := func() {
		r = chi.NewRouter()
		RegisterSessions(r, secret, "https://app.test/", mockOIDC{}, func(_ context.Context, id Identity) (AdminClaims, error) {
			if !active {
				return AdminClaims{}, ErrInvalidToken
			}
			return AdminClaims{Subject: id.Subject, UserID: "user", Roles: []string{RolePlatformAdmin}}, nil
		}, store)
	}
	mount()
	i := 0
	call := func(code string, cookies []*http.Cookie, csrf bool, want int) ([]*http.Cookie, string) {
		t.Helper()
		i++
		path := "login"
		body := fmt.Sprintf(`{"code":"%s","redirect_uri":"https://app.test/","code_verifier":"%s"}`, code, strings.Repeat("a", 43))
		if cookies != nil {
			path = "refresh"
			body = ""
		}
		req := httptest.NewRequest("POST", "/api/v1/auth/"+path, strings.NewReader(body))
		req.Header.Set("Origin", "https://app.test")
		req.Header.Set("Idempotency-Key", fmt.Sprintf("01940000-0000-4000-8000-%012d", i))
		for _, c := range cookies {
			req.AddCookie(c)
			if csrf && c.Name == csrfCookie {
				req.Header.Set("X-CSRF-Token", c.Value)
			}
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatal(path, w.Code)
		}
		if want == 401 {
			if !strings.Contains(w.Body.String(), "ERR-AUTH-001") {
				t.Fatal("problem")
			}
			return nil, ""
		}
		var out struct {
			Token string `json:"access_token"`
		}
		json.Unmarshal(w.Body.Bytes(), &out)
		if _, err := VerifyAdminJWT(out.Token, secret, time.Now()); err != nil {
			t.Fatal(err)
		}
		for _, c := range w.Result().Cookies() {
			if !c.Secure || c.HttpOnly != (c.Name == refreshCookie) || c.SameSite != http.SameSiteStrictMode {
				t.Fatal("cookie policy")
			}
		}
		return w.Result().Cookies(), out.Token
	}
	call("invalid", nil, false, 401)
	cookies, token := call("valid", nil, false, 200)
	i--
	if _, replayed := call("valid", nil, false, 200); replayed != token {
		t.Fatal("login replay")
	}
	call("", cookies, false, 401)
	mount()
	next, fresh := call("", cookies, true, 200)
	i--
	if _, replayed := call("", cookies, true, 200); replayed != fresh {
		t.Fatal("refresh replay")
	}
	if fresh == token {
		t.Fatal("not rotated")
	}
	call("", cookies, true, 401)
	active = false
	call("", next, true, 401)
}

func TestPinnedOIDC(t *testing.T) {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	o := OIDC{Issuer: "https://identity.test", ClientID: "app", PublicKey: &k.PublicKey}
	enc := base64.RawURLEncoding.EncodeToString
	now := time.Now().Unix()
	input := enc([]byte(`{"alg":"RS256"}`)) + "." + enc([]byte(fmt.Sprintf(`{"iss":"https://identity.test","sub":"id","aud":"app","iat":%d,"exp":%d}`, now, now+60)))
	sum := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, k, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	token := input + "." + enc(sig)
	if id, e := o.verify(token); e != nil || id.Subject != "id" {
		t.Fatal("valid signature rejected")
	}
	if _, e := o.verify(token + "a"); e == nil {
		t.Fatal("modified signature accepted")
	}
	o.ClientID = "other"
	if _, e := o.verify(token); e == nil {
		t.Fatal("wrong audience accepted")
	}
}

func TestRotationRaceAndLogout(t *testing.T) {
	store := NewMemoryRefreshStore()
	ctx := context.Background()
	s := session{Expires: time.Now().Add(time.Hour)}
	rec := receipt{Expires: s.Expires}
	if err := store.Rotate(ctx, "", "old", s, "login", rec); err != nil {
		t.Fatal(err)
	}
	results := make(chan string, 8)
	for i := 0; i < 8; i++ {
		go func() {
			k := randomValue()
			if store.Rotate(ctx, "old", k, s, "key"+k, rec) != nil {
				k = ""
			}
			results <- k
		}()
	}
	var winner string
	for i := 0; i < 8; i++ {
		if k := <-results; k != "" {
			if winner != "" {
				t.Fatal("double rotation")
			}
			winner = k
		}
	}
	if winner == "" {
		t.Fatal("no winner")
	}
	if err := store.Revoke(ctx, winner); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := store.Read(ctx, winner); ok {
		t.Fatal("logout failed")
	}
}
