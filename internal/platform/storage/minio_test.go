package storage

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPrivateObjects(t *testing.T) {
	key := "abandoned/" + strings.Repeat("a", 36) + "/" + strings.Repeat("b", 36)
	deleted := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") || r.Header.Get("X-Amz-Content-Sha256") == "" || r.Header.Get("X-Amz-Acl") != "" || !strings.HasPrefix(r.URL.Path, "/ocr-transient/") {
			t.Error("private signing")
		}
		if r.URL.Query().Has("versions") {
			w.Write([]byte("<ListVersionsResult>"))
			if !deleted {
				w.Write([]byte("<Version><Key>" + key + "</Key><VersionId>abc</VersionId></Version>"))
			}
			w.Write([]byte("</ListVersionsResult>"))
			return
		}
		if r.Method == "DELETE" {
			deleted = r.URL.Query().Get("versionId") == "abc"
		}
		w.Write([]byte("content"))
	}))
	defer srv.Close()
	c := Client{srv.URL, "local", "placeholder"}
	ctx := context.Background()
	if e := c.Put(ctx, key, []byte("content")); e != nil {
		t.Fatal(e)
	}
	if b, e := c.Get(ctx, key); e != nil || string(b) != "content" {
		t.Fatal(e)
	}
	if _, e := c.Get(ctx, "../escape"); e == nil {
		t.Fatal("traversal")
	}
	if e := c.Purge(ctx, key); e != nil || !deleted {
		t.Fatal("verification", e)
	}
}
