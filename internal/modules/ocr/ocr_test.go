package ocr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mtmdi/sms-hub/internal/modules/auth"
	"github.com/mtmdi/sms-hub/internal/platform/config"
	"github.com/mtmdi/sms-hub/internal/ports"
	"mime/multipart"
	"net/http/httptest"
	"net/textproto"
	"os"
	"strings"
	"testing"
	"time"
)

func TestNormalization(t *testing.T) {
	now := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	c := catalog{Cities: []object{{"name_fa": "کیش", "province_id": 1, "city_id": 2}}}
	for _, date := range []string{"۷۴/۰۵/۱۲", "1374/05/12", "13,740,512"} {
		n, w := normalize(object{"raw_phone": "۰۹۱۲‌۰۰۰۰۰۰۰", "raw_first_name": "  كي  ي ", "raw_city": "كيش", "raw_age_or_birth": date}, nil, object{"phone": 0.84, "name": 0.85}, c, now)
		if n["phone_e164"] != "+989120000000" || n["first_name"] != "کی ی" || n["city_id"] != 2 || n["birth_date"] != "1995-08-03" || len(w) != 1 {
			t.Fatal("normalization", date, n["birth_date"], w)
		}
	}
	n, _ := normalize(object{"raw_age_or_birth": "٢٥"}, nil, nil, c, now)
	if n["birth_year"] != 2001 || n["age_recorded_at"] == nil || n["age"] != nil {
		t.Fatal("age")
	}
	for _, s := range []string{"02111111111", "90,000,006", "123456789012"} {
		_, w := normalize(object{"raw_phone": s}, nil, nil, c, now)
		if !blocked(w) {
			t.Fatal("accepted invalid phone")
		}
	}
}
func TestReclassification(t *testing.T) {
	n := object{"phone_e164": "synthetic", "first_name": "new", "custom_attributes": object{"a": "2"}}
	old := object{"phone_e164": "synthetic", "first_name": "old", "opt_out_marketing": true, "custom_attributes": object{"a": "1"}}
	for _, tc := range []struct {
		prior    object
		dup, bad bool
		want     string
	}{{nil, false, false, "NEW"}, {nil, true, false, "IN_BATCH_DUPLICATE"}, {n, false, false, "EXACT_DUPLICATE"}, {old, false, false, "CONFLICT_UPDATE"}, {old, true, true, "INVALID"}} {
		if classify(n, tc.prior, tc.dup, tc.bad) != tc.want {
			t.Fatal(tc.want)
		}
	}
	for _, policy := range []string{"SKIP_EXISTING", "FILL_EMPTY_ONLY", "OVERWRITE_WITH_NEW"} {
		r, changed := merge(old, n, policy)
		if r["opt_out_marketing"] != true || changed != (policy == "OVERWRITE_WITH_NEW") {
			t.Fatal(policy)
		}
	}
	n["last_name"] = "verified"
	r, ok := merge(old, n, "FILL_EMPTY_ONLY")
	if !ok || r["first_name"] != "old" || r["last_name"] != "verified" {
		t.Fatal("fill")
	}
}
func TestUpload(t *testing.T) {
	for _, tc := range []struct {
		count int
		mime  string
		size  int
		want  error
	}{{2, "image/png", 32, nil}, {1, "image/jpeg", 32, problem("ERR-SYS-005")}, {11, "image/png", 32, large}, {1, "image/png", 10<<20 + 1, large}, {0, "", 0, invalid}} {
		var body bytes.Buffer
		w := multipart.NewWriter(&body)
		w.WriteField("template_id", ports.NewEventID())
		for range tc.count {
			p, _ := w.CreatePart(textproto.MIMEHeader{"Content-Disposition": {`form-data; name="images"; filename="a"`}, "Content-Type": {tc.mime}})
			p.Write(append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, tc.size)...))
		}
		w.Close()
		r := httptest.NewRequest("POST", "/", &body)
		r.Header.Set("Content-Type", w.FormDataContentType())
		_, f, e := upload(r)
		if e != tc.want {
			t.Fatal(tc, e)
		}
		if e == nil && (!bytes.Equal(f[0].sum, f[1].sum) || len(f[0].sum) != 32) {
			t.Fatal("digest")
		}
	}
}
func TestRBACAndProblems(t *testing.T) {
	key := bytes.Repeat([]byte("k"), 32)
	r := chi.NewRouter()
	RegisterRoutes(r, Service{}, key, auth.BearerAuthMiddleware(key, time.Now))
	for _, tc := range []struct {
		role     string
		op, path string
		want     int
	}{{"", "GET", "templates", 401}, {"ANALYST", "GET", "templates", 403}, {"CRM_OCR_OPERATOR", "POST", "templates", 403}, {"PLATFORM_ADMIN", "POST", "templates", 400}, {"CRM_OCR_OPERATOR", "PATCH", "batches/" + ports.NewEventID() + "/staged-contacts/" + ports.NewEventID(), 428}} {
		req := httptest.NewRequest(tc.op, root+tc.path, nil)
		w := httptest.NewRecorder()
		if tc.role != "" {
			tok, _ := auth.SignAdminJWT(auth.AdminClaims{UserID: ports.NewEventID(), Subject: "test", Roles: []string{tc.role}, ExpiresAt: time.Now().Unix() + 60}, key)
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		r.ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	for i, code := range []problem{geometry, retired, large, absent, gone, conflict, unresolved} {
		w := httptest.NewRecorder()
		fail(w, httptest.NewRequest("GET", "/secret", nil), code)
		if !strings.Contains(w.Body.String(), fmt.Sprintf("ERR-OCR-%03d", i+1)) || strings.Contains(w.Body.String(), "secret") {
			t.Fatal(w.Body.String())
		}
	}
}
func TestTemplateAndEdit(t *testing.T) {
	m := object{}
	json.Unmarshal([]byte(`{"template_key":"printed","name_fa":"test","layout":{"schema_version":1,"reference_width":500,"reference_height":100,"body_top":20,"row_height":10,"columns":[{"column_key":"tel","x1":0,"x2":500}]},"field_mapping":{"tel":{"recognition_profile":"NUMERIC_PHONE","target":"phone_e164"}}}`), &m)
	if !validTemplate(m) {
		t.Fatal("valid template rejected")
	}
	obj(m["layout"])["body_top"] = float64(100)
	if validTemplate(m) {
		t.Fatal("out of bounds")
	}
	if _, e := review(request{data: object{"reviewer_edits": object{"opt_out_marketing": false}}}, 1); e != invalid {
		t.Fatal("protected field")
	}
	if _, e := parseResult([]byte("{}"), "a", "b"); e == nil {
		t.Fatal("empty result")
	}
}
func TestDisposableOCR(t *testing.T) {
	dsn := os.Getenv("SMSHUB_DISPOSABLE_PG_URL")
	if dsn == "" {
		t.Skip("CI disposable database only")
	}
	cfg, e := pgxpool.ParseConfig(dsn)
	if e != nil || cfg.ConnConfig.Host != "127.0.0.1" || cfg.ConnConfig.Database != "smshub_ac_cmp_016" || cfg.ConnConfig.User != "smshub_ac_app" {
		t.Fatal("unexpected database")
	}
	ctx := context.Background()
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	for _, policy := range []string{"CANCEL", "FILL_EMPTY_ONLY", "SKIP_EXISTING", "OVERWRITE_WITH_NEW"} {
		t.Run(policy, func(t *testing.T) {
			tx, e := pool.Begin(ctx)
			if e != nil {
				t.Fatal(e)
			}
			defer tx.Rollback(ctx)
			actor, template, id, img := ports.NewEventID(), ports.NewEventID(), ports.NewEventID(), ports.NewEventID()
			exec := func(sql string, args ...any) {
				t.Helper()
				if _, e := tx.Exec(ctx, sql, args...); e != nil {
					t.Fatal(e)
				}
			}
			exec("INSERT INTO admin_users(admin_user_id,identity_issuer,identity_subject) VALUES($1,'ocr','review')", actor)
			exec("INSERT INTO ocr_table_templates(template_id,template_key,template_version,name_fa,layout,field_mapping,created_by) VALUES($1,'demo',1,'demo','{}','{}',$2)", template, actor)
			exec("INSERT INTO import_batches(import_batch_id,template_id,status,source_image_count,uploaded_by) VALUES($1,$2,'EXTRACTING',1,$3)", id, template, actor)
			exec("INSERT INTO import_source_images(source_image_id,import_batch_id,sha256,content_type,size_bytes) VALUES($1,$2,$3,'image/png',30)", img, id, hash(img))
			if policy == "CANCEL" {
				exec("UPDATE import_source_images SET object_key=$1 WHERE source_image_id=$2", "test/"+img, img)
				api := api{}
				q := request{ctx: ctx, tx: tx, actor: actor, batch: id, op: 10}
				if page, err := api.execute(q); err != nil || !bytes.Contains(encode(page.body), []byte(id)) {
					t.Fatal("batch list", err)
				}
				reply, err := batchReply(q, 200)
				if err != nil {
					t.Fatal(err)
				}
				q.op = 11
				q.match = reply.tag
				if out, err := api.execute(q); err != nil || !bytes.Contains(encode(out.body), []byte("CANCELLED")) {
					t.Fatal("cancel", err)
				}
				store := &testPurge{}
				if err := (Service{Store: store}).purgeBatch(ctx, tx, id); err != nil || store.calls != 1 {
					t.Fatal("purge", err)
				}
				var purged bool
				if err := tx.QueryRow(ctx, "SELECT purged_at IS NOT NULL FROM import_batches WHERE import_batch_id=$1", id).Scan(&purged); err != nil || !purged {
					t.Fatal("purge timestamp", err)
				}
				return
			}
			phone := "+989" + "000001234"
			exec("INSERT INTO contacts(contact_id,phone_e164,first_name,source_type,opt_out_marketing,opt_out_at) VALUES($1,$2,'old','MANUAL',true,now())", ports.NewEventID(), phone)
			r := result{Batch: id, Image: img, Rows: []object{{"raw_phone": phone, "raw_first_name": "new", "field_confidence": object{"phone_e164": 0.9}, "source_regions": object{}}, {"raw_phone": "021", "field_confidence": object{}, "source_regions": object{}}}}
			for range 2 {
				if e = ingest(ctx, tx, r); e != nil {
					t.Fatal(e)
				}
			}
			var count int
			if e = tx.QueryRow(ctx, "SELECT count(*) FROM staged_contacts WHERE import_batch_id=$1", id).Scan(&count); e != nil || count != 2 {
				t.Fatal(count, e)
			}
			q := request{ctx: ctx, tx: tx, actor: actor, batch: id, op: 8}
			for i, decision := range []string{"APPROVED", "REJECTED"} {
				if e = tx.QueryRow(ctx, "SELECT staged_contact_id FROM staged_contacts WHERE source_image_id=$1 AND source_row_index=$2", img, i).Scan(&q.row); e != nil {
					t.Fatal(e)
				}
				q.data = object{"approval_decision": decision}
				if i == 0 {
					q.data["reviewer_edits"] = object{"last_name": "reviewed"}
				}
				if _, e = review(q, int64(i+1)); e != nil {
					t.Fatal(e)
				}
			}
			if e = tx.QueryRow(ctx, "SELECT count(*) FROM contacts WHERE source_batch_id=$1", id).Scan(&count); e != nil || count != 0 {
				t.Fatal("premature write", e)
			}
			q.op = 9
			q.key = "00000000-0000-4000-8000-000000000001"
			q.data = object{"merge_policy": policy, "review_revision": float64(2)}
			a := api{}
			if _, e = a.execute(q); !errors.Is(e, stale) {
				t.Fatal(e)
			}
			reply, e := batchReply(q, 200)
			if e != nil {
				t.Fatal(e)
			}
			q.match = reply.tag
			if _, e = a.execute(q); e != nil {
				t.Fatal(e)
			}
			if e = finalize(ctx, tx, id); e != nil {
				t.Fatal(e)
			}
			q.op = 11
			if _, err := a.execute(q); !errors.Is(err, conflict) {
				t.Fatal("cancel after commit", err)
			}
			var opt bool
			var name, source, state string
			if e = tx.QueryRow(ctx, "SELECT opt_out_marketing,first_name,source_type,(SELECT status FROM import_batches WHERE import_batch_id=$2) FROM contacts WHERE phone_e164=$1", phone, id).Scan(&opt, &name, &source, &state); e != nil || !opt || state != "COMPLETED" || (source == "IMAGE_OCR") != (policy != "SKIP_EXISTING") || (name == "new") != (policy == "OVERWRITE_WITH_NEW") {
				t.Fatal(e, state, policy)
			}
		})
	}
}

type timeoutTx struct {
	pgx.Tx
	statements []string
	args       [][]any
}

func (tx *timeoutTx) Exec(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	tx.statements = append(tx.statements, query)
	tx.args = append(tx.args, args)
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func TestExtractTimeout(t *testing.T) {
	const key = "OCR_EXTRACT_TIMEOUT_MINUTES"
	for _, bad := range []string{"4", "181", "abc"} {
		t.Setenv(key, bad)
		if _, err := config.Load(config.ServiceAPI); err == nil || !strings.Contains(err.Error(), key) {
			t.Fatalf("expected configuration error for %q", bad)
		}
	}
	t.Setenv(key, "")
	cfg, err := config.Load(config.ServiceAPI)
	if err != nil || cfg.OCRExtractTimeout != time.Hour {
		t.Fatal("default timeout", err)
	}
	t.Setenv(key, "90")
	cfg, err = config.Load(config.ServiceAPI)
	if err != nil || cfg.OCRExtractTimeout != 90*time.Minute {
		t.Fatal("custom timeout", err)
	}
	for _, tc := range []struct {
		limit, elapsed time.Duration
		expired        bool
	}{
		{cfg.OCRExtractTimeout, 89 * time.Minute, false},
		{cfg.OCRExtractTimeout, 91 * time.Minute, true},
		{0, 59 * time.Minute, false}, {0, time.Hour, true},
	} {
		tx := new(timeoutTx)
		if err := missingResult(context.Background(), tx, "batch", "image", tc.elapsed, tc.limit); err != nil {
			t.Fatal(err)
		}
		if tc.expired {
			if len(tx.args) != 2 || tx.args[0][1] != "FAILED" || tx.args[0][2] != "EXTRACT_TIMEOUT" || !strings.Contains(tx.statements[1], "purge_after_at") {
				t.Fatal("expected timeout and purge", tx.statements)
			}
		} else if len(tx.args) != 1 || !strings.Contains(tx.statements[0], "UPDATE message_outbox") {
			t.Fatal("expected reschedule", tx.statements)
		}
	}
}

type testPurge struct {
	Store
	calls int
}

func (s *testPurge) Purge(context.Context, string) error { s.calls++; return nil }
