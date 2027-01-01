package auth

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// Trust a single configured issuer and pinned RS256 SubjectPublicKeyInfo.
// Never resolve URLs supplied by a token or follow token endpoint redirects.
type OIDC struct {
	Issuer, Endpoint, ClientID, ClientSecret string
	PublicKey                                *rsa.PublicKey
}

func ConfiguredOIDC() OIDC {
	o := OIDC{Issuer: os.Getenv("OIDC_ISSUER"), Endpoint: os.Getenv("OIDC_TOKEN_URL"), ClientID: os.Getenv("OIDC_CLIENT_ID"), ClientSecret: os.Getenv("OIDC_CLIENT_SECRET")}
	if block, _ := pem.Decode([]byte(os.Getenv("OIDC_PUBLIC_KEY"))); block != nil {
		k, _ := x509.ParsePKIXPublicKey(block.Bytes)
		o.PublicKey, _ = k.(*rsa.PublicKey)
	}
	return o
}

func (o OIDC) Exchange(ctx context.Context, in Login) (Identity, error) {
	endpoint, e := url.Parse(o.Endpoint)
	if e != nil || endpoint.Scheme != "https" || endpoint.Host == "" || endpoint.User != nil || o.PublicKey == nil || o.PublicKey.N.BitLen() < 2048 || o.ClientID == "" || o.Issuer == "" {
		return Identity{}, ErrInvalidToken
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {in.Code}, "code_verifier": {in.Verifier}, "redirect_uri": {in.Redirect}, "client_id": {o.ClientID}}
	req, e := http.NewRequestWithContext(ctx, "POST", o.Endpoint, strings.NewReader(form.Encode()))
	if e != nil {
		return Identity{}, ErrInvalidToken
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if o.ClientSecret != "" {
		req.SetBasicAuth(o.ClientID, o.ClientSecret)
	}
	client := http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(req)
	if e != nil {
		return Identity{}, ErrInvalidToken
	}
	defer res.Body.Close()
	var out struct {
		Token string `json:"id_token"`
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&out) != nil {
		return Identity{}, ErrInvalidToken
	}
	return o.verify(out.Token)
}

func (o OIDC) verify(token string) (Identity, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Identity{}, ErrInvalidToken
	}
	decode := base64.RawURLEncoding.DecodeString
	sig, e := decode(parts[2])
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if e != nil || rsa.VerifyPKCS1v15(o.PublicKey, crypto.SHA256, sum[:], sig) != nil {
		return Identity{}, ErrInvalidToken
	}
	h, e := decode(parts[0])
	var header struct{ Alg string }
	if e != nil || json.Unmarshal(h, &header) != nil || header.Alg != "RS256" {
		return Identity{}, ErrInvalidToken
	}
	b, e := decode(parts[1])
	var claims struct {
		Iss, Sub, Aud, Azp string
		Exp, Nbf, Iat      int64
	}
	now := time.Now().Unix()
	if e != nil || json.Unmarshal(b, &claims) != nil || claims.Iss != o.Issuer || claims.Sub == "" || claims.Aud != o.ClientID || claims.Azp != "" && claims.Azp != o.ClientID || claims.Exp <= now || claims.Nbf > now || claims.Iat <= 0 || claims.Iat > now {
		return Identity{}, ErrInvalidToken
	}
	return Identity{claims.Iss, claims.Sub}, nil
}
