// Package storage limits S3 operations to the private transient OCR bucket.
package storage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var Missing = errors.New("object not found")
var unavailable = errors.New("private object store unavailable")
var object = regexp.MustCompile(`^abandoned/[a-f0-9-]{36}/[a-f0-9-]{36}(\.preview|\.result|\.job)?$`)

type Client struct{ Endpoint, Access, Secret string }

func mac(key []byte, v string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(v))
	return h.Sum(nil)
}
func digest(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

// Sign only path-style, single-part requests. Never follow redirects or
// propagate upstream response bodies into application errors.
func (c Client) request(ctx context.Context, method, key string, query url.Values, data []byte) ([]byte, error) {
	if c.Access == "" || c.Secret == "" || key != "" && !object.MatchString(key) {
		return nil, unavailable
	}
	base := c.Endpoint
	if !strings.Contains(base, "://") {
		base = "http://" + base
	}
	u, e := url.Parse(base)
	if e != nil || u.User != nil || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.Scheme != "https" && u.Host != "minio:9000" && u.Hostname() != "127.0.0.1" {
		return nil, unavailable
	}
	u.Path = "/ocr-transient/" + key
	u.RawQuery = strings.ReplaceAll(query.Encode(), "+", "%20")
	r, e := http.NewRequestWithContext(ctx, method, u.String(), bytes.NewReader(data))
	if e != nil {
		return nil, unavailable
	}
	stamp := time.Now().UTC().Format("20060102T150405Z")
	day := stamp[:8]
	scope := day + "/us-east-1/s3/aws4_request"
	payload := digest(data)
	headers := "host;x-amz-content-sha256;x-amz-date"
	canonical := strings.Join([]string{method, u.EscapedPath(), u.RawQuery, "host:" + u.Host, "x-amz-content-sha256:" + payload, "x-amz-date:" + stamp, "", headers, payload}, "\n")
	signing := mac(mac(mac(mac([]byte("AWS4"+c.Secret), day), "us-east-1"), "s3"), "aws4_request")
	sig := mac(signing, "AWS4-HMAC-SHA256\n"+stamp+"\n"+scope+"\n"+digest([]byte(canonical)))
	r.Header.Set("X-Amz-Date", stamp)
	r.Header.Set("X-Amz-Content-Sha256", payload)
	r.Header.Set("Authorization", fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%x", c.Access, scope, headers, sig))
	client := http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, e := client.Do(r)
	if e != nil {
		return nil, unavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		return nil, Missing
	}
	if resp.StatusCode/100 != 2 {
		return nil, unavailable
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, (10<<20)+1))
	if e != nil || len(b) > 10<<20 {
		return nil, unavailable
	}
	return b, nil
}
func (c Client) Put(ctx context.Context, key string, b []byte) error {
	if !object.MatchString(key) || len(b) == 0 || len(b) > 10<<20 {
		return unavailable
	}
	_, e := c.request(ctx, "PUT", key, nil, b)
	return e
}
func (c Client) Get(ctx context.Context, key string) ([]byte, error) {
	if !object.MatchString(key) {
		return nil, unavailable
	}
	return c.request(ctx, "GET", key, nil, nil)
}

type version struct{ Key, VersionId string }

func (c Client) Purge(ctx context.Context, key string) error {
	if !object.MatchString(key) {
		return unavailable
	}
	for range 4 {
		b, e := c.request(ctx, "GET", "", url.Values{"versions": {""}, "prefix": {key}}, nil)
		if e != nil {
			return e
		}
		var page struct {
			XMLName               xml.Name `xml:"ListVersionsResult"`
			Version, DeleteMarker []version
			IsTruncated           bool
		}
		if xml.Unmarshal(b, &page) != nil {
			return unavailable
		}
		versions := append(page.Version, page.DeleteMarker...)
		if len(versions) == 0 && !page.IsTruncated {
			return nil
		}
		for _, v := range versions {
			if v.Key != key && v.Key != key+".preview" && v.Key != key+".result" && v.Key != key+".job" {
				return unavailable
			}
			var q url.Values
			if v.VersionId != "" {
				q = url.Values{"versionId": {v.VersionId}}
			}
			if _, e = c.request(ctx, "DELETE", v.Key, q, nil); e != nil && !errors.Is(e, Missing) {
				return e
			}
		}
	}
	return unavailable
}
