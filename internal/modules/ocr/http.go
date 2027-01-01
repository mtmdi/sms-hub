package ocr

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/mtmdi/sms-hub/internal/modules/auth"
	db "github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
	"github.com/mtmdi/sms-hub/internal/platform/httpx"
	"github.com/mtmdi/sms-hub/internal/platform/storage"
	"github.com/mtmdi/sms-hub/internal/ports"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const root = "/api/v1/ocr/"
const batches = root + "batches/"

type api struct {
	s      Service
	key    []byte
	mu     sync.Mutex
	minute int64
	counts map[string]int
}
type response struct {
	body                any
	tag, location, mime string
	status              int
}
type request struct {
	ctx                                            context.Context
	tx                                             pgx.Tx
	actor, template, batch, image, row, match, key string
	admin                                          bool
	op                                             int
	data                                           object
	files                                          []file
	params                                         url.Values
}

func RegisterRoutes(r chi.Router, s Service, key []byte, bearer func(http.Handler) http.Handler) {
	a := &api{s: s, key: key}
	for i, route := range []string{"POST templates", "GET templates", "PATCH templates/{template_id}", "POST batches", "GET batches/{batch_id}", "GET batches/{batch_id}/staged-contacts", "GET batches/{batch_id}/images/{source_image_id}", "PATCH batches/{batch_id}/staged-contacts/{staged_row_id}", "POST batches/{batch_id}/commit", "GET batches", "POST batches/{batch_id}/cancel"} {
		op := i + 1
		method, path, _ := strings.Cut(route, " ")
		roles := []string{"PLATFORM_ADMIN", "CRM_OCR_OPERATOR"}
		if op == 1 || op == 3 {
			roles = roles[:1]
		}
		r.With(bearer, auth.RequireRoles(roles...)).MethodFunc(method, root+path, func(w http.ResponseWriter, r *http.Request) { a.handle(w, r, op) })
	}
}
func fail(w http.ResponseWriter, r *http.Request, e error) {
	var code problem
	if !errors.As(e, &code) {
		code = "ERR-SYS-010"
	}
	status := map[problem]int{bad: 400, invalid: 422, stale: 412, geometry: 422, retired: 404, large: 413, absent: 404, gone: 410, conflict: 409, unresolved: 422, "ERR-SYS-002": 409, "ERR-SYS-005": 415, "ERR-SYS-007": 428, "ERR-SYS-008": 429, "ERR-SYS-010": 503}[code]
	id := w.Header().Get("X-Request-Id")
	httpx.WriteProblem(w, r, httpx.ProblemDetails{Type: "urn:crm:problem:" + strings.ToLower(strings.ReplaceAll(string(code)[4:], "-", ":")), Status: status, Title: http.StatusText(status), Detail: http.StatusText(status), TraceID: id, Instance: "urn:request:" + id, ErrorCode: string(code)})
}
func uuid(s string, v byte) bool {
	return httpx.IsUUID(s) && s[14] == v && strings.ContainsRune("89ab", rune(s[19])) && s == strings.ToLower(s)
}
func (a *api) quota(w http.ResponseWriter, actor string, op int) bool {
	limit := 30
	if slices.Contains([]int{2, 5, 6, 7}, op) {
		limit = 120
	}
	if op == 4 {
		limit = 6
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now().Unix()
	if a.minute != now/60 {
		a.counts = map[string]int{}
		a.minute = now / 60
	}
	k := actor + strconv.Itoa(op)
	a.counts[k]++
	n := a.counts[k]
	h := w.Header()
	h.Set("X-RateLimit-Limit", fmt.Sprint(limit))
	h.Set("X-RateLimit-Remaining", fmt.Sprint(max(0, limit-n)))
	h.Set("X-RateLimit-Reset", fmt.Sprint((a.minute+1)*60))
	if n > limit {
		h.Set("Retry-After", fmt.Sprint(60-now%60))
		return false
	}
	return true
}
func (a *api) handle(w http.ResponseWriter, r *http.Request, op int) {
	actor, _ := auth.AdminFromContext(r.Context())
	trace := r.Header.Get("X-Request-Id")
	if !httpx.IsUUID(trace) {
		trace = ports.NewEventID()
	}
	h := w.Header()
	h.Set("X-Request-Id", trace)
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	if !a.quota(w, actor.UserID, op) {
		fail(w, r, problem("ERR-SYS-008"))
		return
	}
	param := func(k string) string { return chi.URLParam(r, k) }
	q := request{ctx: r.Context(), op: op, actor: actor.UserID, admin: actor.HasRole("PLATFORM_ADMIN"), template: param("template_id"), batch: param("batch_id"), image: param("source_image_id"), row: param("staged_row_id"), key: r.Header.Get("Idempotency-Key"), match: r.Header.Get("If-Match")}
	for _, v := range []string{q.template, q.batch, q.image, q.row} {
		if v != "" && !uuid(v, '7') {
			fail(w, r, bad)
			return
		}
	}
	var e error
	q.params, e = url.ParseQuery(r.URL.RawQuery)
	if e != nil || len(q.params) > 0 && op != 2 && op != 6 && op != 10 {
		fail(w, r, bad)
		return
	}
	if r.Method != "GET" {
		if (op != 8 || q.key != "") && !uuid(q.key, '4') {
			fail(w, r, bad)
			return
		}
		if (op == 3 || op == 8 || op == 9 || op == 11) && q.match == "" {
			fail(w, r, problem("ERR-SYS-007"))
			return
		}
		if op == 4 {
			r.Body = http.MaxBytesReader(w, r.Body, 51<<20)
			q.template, q.files, e = upload(r)
			if e != nil {
				fail(w, r, e)
				return
			}
		} else if op != 11 {
			if strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]) != "application/json" {
				fail(w, r, problem("ERR-SYS-005"))
				return
			}
			d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
			if d.Decode(&q.data) != nil || len(q.data) == 0 || d.Decode(new(any)) != io.EOF {
				fail(w, r, bad)
				return
			}
		}
	}
	var out response
	e = pgx.BeginFunc(q.ctx, a.s.Pool, func(tx pgx.Tx) error {
		q.tx = tx
		if r.Method == "GET" {
			out, e = a.execute(q)
			return e
		}
		// Serialize retries by principal and operation. Only identifiers and
		// fingerprints enter audit_logs, never extracted text or image data.
		if q.key == "" {
			q.key = ports.NewEventID()
		}
		key := hash("ocr:" + q.actor + ":" + r.URL.Path + ":" + q.key)
		digests := []string{}
		for _, f := range q.files {
			digests = append(digests, hex.EncodeToString(f.sum))
		}
		fp := hex.EncodeToString(hash(string(encode([]any{q.data, q.template, digests, q.match}))))
		if _, err := tx.Exec(q.ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", hex.EncodeToString(key)); err != nil {
			return err
		}
		var previous, id string
		err := tx.QueryRow(q.ctx, "SELECT safe_details->>'fingerprint',resource_id FROM audit_logs WHERE operation_key=$1", key).Scan(&previous, &id)
		if err == nil {
			if previous != fp {
				return problem("ERR-SYS-002")
			}
			switch op {
			case 11:
				q.batch = id
				out, e = batchReply(q, 202)
				return e
			case 1, 3:
				return templateReply(q, id, &out)
			case 8:
				out, e = reviewReply(q)
				return e
			default:
				q.batch = id
				out, e = batchReply(q, 202)
				return e
			}
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		out, err = a.execute(q)
		if err != nil {
			return err
		}
		id = out.location
		if id == "" {
			id = q.batch
		}
		return audit(q.ctx, tx, q.actor, fmt.Sprintf("API-OCR-%02d", op), id, key, object{"fingerprint": fp})
	})
	if e != nil {
		fail(w, r, e)
		return
	}
	if op == 11 {
		// Terminal decision and durable purge marker commit before object deletion.
		cleanup, stop := context.WithTimeout(context.WithoutCancel(q.ctx), 10*time.Second)
		defer stop()
		for i := 0; i < 10; i++ {
			err := pgx.BeginFunc(cleanup, a.s.Pool, func(tx pgx.Tx) error { return a.s.purgeBatch(cleanup, tx, q.batch) })
			if err != nil {
				break
			}
		}
		if updated, err := db.New(a.s.Pool).OCRBatch(q.ctx, q.batch); err == nil {
			out.body = updated
			var stamp struct {
				At time.Time `json:"updated_at"`
			}
			if json.Unmarshal(updated, &stamp) == nil {
				out.tag = httpx.StrongETag(q.batch, stamp.At)
			}
		}
	}
	if out.tag != "" {
		h.Set("ETag", out.tag)
	}
	if op == 4 {
		h.Set("Location", batches+out.location)
	}
	if out.mime != "" {
		h.Set("Content-Type", out.mime)
		w.WriteHeader(200)
		_, _ = w.Write(out.body.([]byte))
		return
	}
	httpx.WriteJSON(w, out.status, out.body)
}

type file struct {
	mime      string
	data, sum []byte
}

func magic(b []byte, m string) bool {
	if len(b) < 12 {
		return false
	}
	switch m {
	case "image/jpeg", "image/png", "image/webp":
		return http.DetectContentType(b) == m
	case "image/heic", "image/heif":
		return string(b[4:8]) == "ftyp" && slices.Contains([]string{"heic", "heix", "hevc", "hevx", "mif1", "msf1"}, string(b[8:12]))
	}
	return false
}
func upload(r *http.Request) (string, []file, error) {
	reader, e := r.MultipartReader()
	if e != nil {
		return "", nil, problem("ERR-SYS-005")
	}
	var template string
	var files []file
	count, total := 0, 0
	for {
		p, e := reader.NextPart()
		if e == io.EOF {
			break
		}
		if e != nil {
			return "", nil, bad
		}
		b, e := io.ReadAll(io.LimitReader(p, (10<<20)+1))
		total += len(b)
		if e != nil || len(b) > 10<<20 || total > 50<<20 {
			return "", nil, large
		}
		if p.FormName() == "template_id" && template == "" && uuid(string(b), '7') {
			template = string(b)
			continue
		}
		if p.FormName() != "images" {
			return "", nil, bad
		}
		count++
		if count > 10 {
			return "", nil, large
		}
		m := p.Header.Get("Content-Type")
		if !magic(b, m) {
			return "", nil, problem("ERR-SYS-005")
		}
		sum := sha256.Sum256(b)
		files = append(files, file{m, b, sum[:]})
	}
	if template == "" || count == 0 {
		return "", nil, invalid
	}
	return template, files, nil
}
func (a *api) create(q request) (response, error) {
	var active bool
	if e := q.tx.QueryRow(q.ctx, "SELECT retired_at IS NULL FROM ocr_table_templates WHERE template_id=$1 FOR SHARE", q.template).Scan(&active); e != nil || !active {
		if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return response{}, e
		}
		return response{}, retired
	}
	unique := map[string]bool{}
	var files []file
	for _, f := range q.files {
		if !unique[string(f.sum)] {
			files = append(files, f)
			unique[string(f.sum)] = true
		}
	}
	q.batch = ports.NewEventID()
	repo := db.New(q.tx)
	if e := repo.OCRCreateBatch(q.ctx, db.OCRCreateBatchParams{ImportBatchID: q.batch, TemplateID: q.template, SourceImageCount: int32(len(files)), UploadedBy: q.actor}); e != nil {
		return response{}, e
	}
	for _, f := range files {
		id := ports.NewEventID()
		key := "abandoned/" + q.batch + "/" + id
		if e := a.s.Store.Put(q.ctx, key, f.data); e != nil {
			return response{}, e
		}
		if e := repo.OCRImage(q.ctx, db.OCRImageParams{SourceImageID: id, ImportBatchID: q.batch, Sha256: f.sum, ObjectKey: pgtype.Text{String: key, Valid: true}, ContentType: f.mime, SizeBytes: int64(len(f.data))}); e != nil {
			return response{}, e
		}
		if e := repo.OCRQueue(q.ctx, db.OCRQueueParams{OutboxID: ports.NewEventID(), ReferenceID: id, EventKey: hash("ocr:" + id)}); e != nil {
			return response{}, e
		}
	}
	return batchReply(q, 202)
}
func batchReply(q request, status int) (response, error) {
	body, e := db.New(q.tx).OCRBatch(q.ctx, q.batch)
	if e != nil {
		return response{}, e
	}
	var stamp struct {
		At time.Time `json:"updated_at"`
	}
	if e = json.Unmarshal(body, &stamp); e != nil {
		return response{}, e
	}
	return response{body: body, status: status, tag: httpx.StrongETag(q.batch, stamp.At), location: q.batch}, nil
}
func templateReply(q request, id string, out *response) error {
	body, e := db.New(q.tx).OCRTemplate(q.ctx, id)
	if e != nil {
		return e
	}
	var t struct {
		At time.Time `json:"created_at"`
	}
	if e = json.Unmarshal(body, &t); e != nil {
		return e
	}
	*out = response{body: body, status: 201, tag: httpx.StrongETag(id, t.At), location: id}
	return nil
}
func (a *api) execute(q request) (response, error) {
	switch q.op {
	case 1, 3:
		return templates(q)
	case 2, 10:
		return a.list(q)
	case 4:
		return a.create(q)
	}
	lock, e := db.New(q.tx).OCRLock(q.ctx, q.batch)
	if errors.Is(e, pgx.ErrNoRows) || e == nil && !q.admin && lock.UploadedBy != q.actor {
		return response{}, absent
	}
	if e != nil {
		return response{}, e
	}
	switch q.op {
	case 5:
		return batchReply(q, 200)
	case 6:
		return a.list(q)
	case 7:
		var key, mime string
		var purged bool
		e = q.tx.QueryRow(q.ctx, "SELECT coalesce(object_key,''),content_type,purged_at IS NOT NULL FROM import_source_images WHERE import_batch_id=$1 AND source_image_id=$2", q.batch, q.image).Scan(&key, &mime, &purged)
		if errors.Is(e, pgx.ErrNoRows) {
			return response{}, absent
		}
		if e != nil {
			return response{}, e
		}
		if purged {
			return response{}, gone
		}
		if lock.Status != "READY_FOR_REVIEW" {
			return response{}, absent
		}
		if mime == "image/heif" || mime == "image/heic" {
			key += ".preview"
			mime = "image/jpeg"
		}
		b, err := a.s.Store.Get(q.ctx, key)
		if errors.Is(err, storage.Missing) {
			return response{}, absent
		}
		if err != nil {
			return response{}, err
		}
		if !magic(b, mime) {
			return response{}, absent
		}
		return response{mime: mime, body: b}, nil
	}
	if q.op == 11 && (lock.Status == "COMPLETED" || lock.Status == "COMMITTING") {
		return response{}, conflict
	}
	if q.match != httpx.StrongETag(q.batch, lock.UpdatedAt) {
		return response{}, stale
	}
	if q.op == 11 {
		if len(q.data) != 0 {
			return response{}, bad
		}
		if e := terminal(q.ctx, q.tx, q.batch, "CANCELLED", "OPERATOR_CANCELLED"); e != nil {
			return response{}, e
		}
		return batchReply(q, 202)
	}
	if lock.Status != "READY_FOR_REVIEW" || q.data["review_revision"] != float64(lock.ReviewRevision) {
		return response{}, conflict
	}
	if q.op == 8 {
		return review(q, lock.ReviewRevision)
	}
	policy := str(q.data["merge_policy"])
	if len(q.data) != 2 || !slices.Contains([]string{"SKIP_EXISTING", "FILL_EMPTY_ONLY", "OVERWRITE_WITH_NEW"}, policy) {
		return response{}, unresolved
	}
	var actor, key pgtype.UUID
	if actor.Scan(q.actor) != nil || key.Scan(q.key) != nil {
		return response{}, bad
	}
	n, e := db.New(q.tx).OCRReserveCommit(q.ctx, db.OCRReserveCommitParams{ImportBatchID: q.batch, ReviewRevision: lock.ReviewRevision, ApprovedBy: actor, CommitKey: key, MergePolicy: db.NullOcrMergePolicy{OcrMergePolicy: db.OcrMergePolicy(policy), Valid: true}})
	if e != nil {
		return response{}, e
	}
	if n != 1 {
		return response{}, unresolved
	}
	return batchReply(q, 202)
}
func allowed(m object, keys ...string) bool {
	for k := range m {
		if !slices.Contains(keys, k) {
			return false
		}
	}
	return true
}
func integer(x any) int {
	v, ok := x.(float64)
	if !ok || v < 0 || v > 20000 || float64(int(v)) != v {
		return -1
	}
	return int(v)
}

var slug = regexp.MustCompile("^[a-z][a-z0-9_-]{0,63}$")

func validTemplate(m object) bool {
	key, _ := m["template_key"].(string)
	name, _ := m["name_fa"].(string)
	if !slug.MatchString(key) || clean(name) == "" || utf8.RuneCountInString(name) > 120 {
		return false
	}
	l := obj(m["layout"])
	mapping := obj(m["field_mapping"])
	cols, _ := l["columns"].([]any)
	w, h, top, step := integer(l["reference_width"]), integer(l["reference_height"]), integer(l["body_top"]), integer(l["row_height"])
	if len(l) != 6 || integer(l["schema_version"]) != 1 || w < 1 || h < 1 || w*h > 32000000 || top < 0 || step <= 0 || top+step > h || len(cols) == 0 || len(cols) > 64 || len(cols) != len(mapping) {
		return false
	}
	targets := map[string]bool{}
	last := 0
	grid := strings.ToUpper(key) == "DBEAVER_GRID_12COL"
	names := strings.Fields("ntionlcd jbcd sex edu mblno pstcd tel bthdt brnch bthcty trnsct actlv")
	if grid && len(cols) != 12 {
		return false
	}
	for i, v := range cols {
		col := obj(v)
		k := str(col["column_key"])
		x, y := integer(col["x1"]), integer(col["x2"])
		field := obj(mapping[k])
		t := str(field["target"])
		if len(col) != 3 || !attrs.MatchString(k) || x < 0 || y <= x || y > w || len(field) != 2 || targets[t] || !slices.Contains([]string{"NUMERIC_AGE", "PERSIAN_TEXT", "NUMERIC_PHONE"}, str(field["recognition_profile"])) {
			return false
		}
		if grid && (k != names[i] || x < last) {
			return false
		}
		last = y
		if (!slices.Contains(core, t) || t == "age_recorded_at") && !(strings.HasPrefix(t, "custom.") && attrs.MatchString(t[7:])) {
			return false
		}
		targets[t] = true
	}
	return targets["phone_e164"]
}
func templates(q request) (response, error) {
	m := q.data
	version := 1
	if q.op == 3 {
		if !allowed(m, "layout", "field_mapping", "name_fa") {
			return response{}, geometry
		}
		var prior object
		var stamp time.Time
		e := q.tx.QueryRow(q.ctx, "SELECT to_jsonb(t),created_at,template_version FROM ocr_table_templates t WHERE template_id=$1 AND retired_at IS NULL FOR UPDATE", q.template).Scan(&prior, &stamp, &version)
		if errors.Is(e, pgx.ErrNoRows) {
			return response{}, retired
		}
		if e != nil {
			return response{}, e
		}
		if q.match != httpx.StrongETag(q.template, stamp) {
			return response{}, stale
		}
		for k, v := range m {
			prior[k] = v
		}
		m = prior
		version++
		if _, e = q.tx.Exec(q.ctx, "UPDATE ocr_table_templates SET retired_at=clock_timestamp() WHERE template_id=$1", q.template); e != nil {
			return response{}, e
		}
	} else if !allowed(m, "layout", "field_mapping", "name_fa", "template_key") {
		return response{}, geometry
	}
	if !validTemplate(m) {
		return response{}, geometry
	}
	id := ports.NewEventID()
	tag, e := q.tx.Exec(q.ctx, `INSERT INTO ocr_table_templates(template_id,template_key,template_version,name_fa,layout,field_mapping,created_by) VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT DO NOTHING`, id, m["template_key"], version, clean(str(m["name_fa"])), encode(m["layout"]), encode(m["field_mapping"]), q.actor)
	if e != nil {
		return response{}, e
	}
	if tag.RowsAffected() == 0 {
		return response{}, geometry
	}
	var out response
	e = templateReply(q, id, &out)
	return out, e
}
func rowDTO(m, old object) object {
	n := object{}
	for _, k := range append(slices.Clone(core), "custom_attributes") {
		n[k] = m[k]
		delete(m, k)
	}
	m["normalized"] = n
	m["batch_id"] = m["import_batch_id"]
	m["image_preview_ref"] = batches + str(m["batch_id"]) + "/images/" + str(m["source_image_id"])
	m["conflict_diff"] = differences(n, old)
	for _, k := range []string{"import_batch_id", "created_at", "updated_at"} {
		delete(m, k)
	}
	return m
}

const rowQuery = `SELECT to_jsonb(s),to_jsonb(c) FROM staged_contacts s LEFT JOIN contacts c ON c.contact_id=s.matched_contact_id AND c.deleted_at IS NULL WHERE s.import_batch_id=$1 `

func reviewReply(q request) (response, error) {
	var m, old object
	var rev int64
	var at time.Time
	if e := q.tx.QueryRow(q.ctx, rowQuery+" AND s.staged_contact_id=$2", q.batch, q.row).Scan(&m, &old); e != nil {
		return response{}, e
	}
	if e := q.tx.QueryRow(q.ctx, "SELECT review_revision,updated_at FROM import_batches WHERE import_batch_id=$1", q.batch).Scan(&rev, &at); e != nil {
		return response{}, e
	}
	return response{status: 200, tag: httpx.StrongETag(q.batch, at), body: object{"review_revision": rev, "staged_contact": rowDTO(m, old)}}, nil
}
func review(q request, rev int64) (response, error) {
	if !allowed(q.data, "review_revision", "reviewer_edits", "approval_decision") {
		return response{}, invalid
	}
	edits := obj(q.data["reviewer_edits"])
	decision := str(q.data["approval_decision"])
	if len(edits) == 0 && decision == "" {
		return response{}, invalid
	}
	if decision == "" {
		decision = "PENDING"
	}
	if !slices.Contains([]string{"PENDING", "APPROVED", "REJECTED"}, decision) {
		return response{}, unresolved
	}
	for k, v := range edits {
		if strings.HasPrefix(k, "custom.") && attrs.MatchString(k[7:]) {
			continue
		}
		if k == "custom_attributes" {
			if _, ok := v.(object); !ok {
				return response{}, invalid
			}
			continue
		}
		if !slices.Contains(core, k) || k == "age_recorded_at" {
			return response{}, invalid
		}
		switch v.(type) {
		case string, float64, nil:
		default:
			return response{}, invalid
		}
	}
	if len(edits) > 0 {
		rev++
	}
	tag, e := q.tx.Exec(q.ctx, `UPDATE staged_contacts SET reviewer_edits=reviewer_edits || $3::jsonb,approval_decision=CASE WHEN $4 THEN 'REJECTED' ELSE 'PENDING' END,
 reviewed_by=$5,reviewed_at=now(),reviewed_revision=$6 WHERE import_batch_id=$1 AND staged_contact_id=$2`, q.batch, q.row, encode(edits), decision == "REJECTED", q.actor, rev)
	if e != nil {
		return response{}, e
	}
	if tag.RowsAffected() == 0 {
		return response{}, absent
	}
	if e = refresh(q.ctx, q.tx, q.batch, rev, q.row, q.actor, decision, false); e != nil {
		return response{}, e
	}
	return reviewReply(q)
}
func (a *api) cursor(scope, id string) string {
	h := hmac.New(sha256.New, a.key)
	h.Write([]byte("ocr:" + scope + ":" + id))
	return base64.RawURLEncoding.EncodeToString(append([]byte(id), h.Sum(nil)...))
}
func (a *api) list(q request) (response, error) {
	v := q.params
	limit := 20
	for k, x := range v {
		if q.op == 10 && k != "limit" && k != "cursor" {
			return response{}, bad
		}
		if len(x) != 1 || x[0] == "" {
			return response{}, bad
		}
		switch k {
		case "cursor":
		case "limit":
			limit, _ = strconv.Atoi(x[0])
			if limit < 1 || limit > 100 {
				return response{}, bad
			}
		case "active_only", "low_confidence_only":
			if (k == "active_only") != (q.op == 2) || x[0] != "true" && x[0] != "false" {
				return response{}, bad
			}
		case "template_key":
			if q.op != 2 || !slug.MatchString(x[0]) {
				return response{}, bad
			}
		case "row_classification":
			if q.op != 6 || !slices.Contains([]string{"NEW", "EXACT_DUPLICATE", "INVALID", "IN_BATCH_DUPLICATE", "CONFLICT_UPDATE"}, x[0]) {
				return response{}, bad
			}
		default:
			return response{}, bad
		}
	}
	token := v.Get("cursor")
	v.Del("cursor")
	scope := strconv.Itoa(q.op) + ":" + q.actor + q.batch + v.Encode()
	after := "00000000-0000-0000-0000-000000000000"
	if token != "" {
		b, e := base64.RawURLEncoding.DecodeString(token)
		if e != nil || len(b) != 68 || !hmac.Equal([]byte(token), []byte(a.cursor(scope, string(b[:36])))) {
			return response{}, bad
		}
		after = string(b[:36])
	}
	var rows pgx.Rows
	var e error
	id := "template_id"
	if q.op == 10 {
		id = "batch_id"
		rows, e = q.tx.Query(q.ctx, `SELECT jsonb_build_object('batch_id',import_batch_id,'status',status,'source_image_count',source_image_count,'staged_row_count',staged_row_count,'approved_row_count',approved_row_count,'purged_at',purged_at,'created_at',created_at) FROM import_batches WHERE import_batch_id>$1 AND ($2 OR uploaded_by=$3) ORDER BY import_batch_id LIMIT $4`, after, q.admin, q.actor, limit+1)
	} else if q.op == 2 {
		rows, e = q.tx.Query(q.ctx, `SELECT to_jsonb(t)-'created_by' FROM ocr_table_templates t WHERE template_id>$1 AND ($2::text='' OR template_key=$2) AND (NOT $3 OR retired_at IS NULL) ORDER BY template_id LIMIT $4`, after, v.Get("template_key"), v.Get("active_only") != "false", limit+1)
	} else {
		id = "staged_contact_id"
		rows, e = q.tx.Query(q.ctx, rowQuery+` AND s.staged_contact_id>$2 AND ($3::text='' OR s.row_classification::text=$3) AND (NOT $4 OR EXISTS(SELECT FROM jsonb_each_text(s.field_confidence) f WHERE f.value::numeric<0.85)) ORDER BY s.staged_contact_id LIMIT $5`, q.batch, after, v.Get("row_classification"), v.Get("low_confidence_only") == "true", limit+1)
	}
	if e != nil {
		return response{}, e
	}
	defer rows.Close()
	data := []object{}
	for rows.Next() {
		var m, old object
		if q.op == 2 || q.op == 10 {
			e = rows.Scan(&m)
		} else {
			e = rows.Scan(&m, &old)
			if e == nil {
				m = rowDTO(m, old)
			}
		}
		if e != nil {
			return response{}, e
		}
		data = append(data, m)
	}
	if e = rows.Err(); e != nil {
		return response{}, e
	}
	var next any
	if len(data) > limit {
		data = data[:limit]
		next = a.cursor(scope, str(data[limit-1][id]))
	}
	return response{status: 200, body: object{"data": data, "meta": object{"next_cursor": next, "has_more": next != nil}}}, nil
}
