package crm

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mtmdi/sms-hub/internal/domain/filterast"
	"github.com/mtmdi/sms-hub/internal/domain/phone"
	db "github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
)

type dbAttribute = db.CRMCreateAttributeParams
type attributeType = db.AttributeType
type dbContact = db.CRMCreateContactParams
type gender = db.ContactGender

type Service struct {
	pool *pgxpool.Pool
	key  []byte
}

func NewService(pool *pgxpool.Pool, secret []byte) *Service {
	return &Service{pool: pool, key: mac(secret, "crm/v1")}
}
func mac(key []byte, parts ...string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(encode(parts))
	return h.Sum(nil)
}
func (s *Service) aead() cipher.AEAD {
	block, _ := aes.NewCipher(s.key)
	a, _ := cipher.NewGCM(block)
	return a
}

type boundary struct {
	ID string
	At time.Time
}

func (s *Service) cursor(scope string, b boundary) string {
	a := s.aead()
	n := make([]byte, a.NonceSize())
	if _, e := rand.Read(n); e != nil {
		panic(e)
	}
	return base64.RawURLEncoding.EncodeToString(a.Seal(n, n, encode(b), []byte(scope)))
}
func (s *Service) open(scope, token string) (boundary, error) {
	var b boundary
	a := s.aead()
	n := a.NonceSize()
	if len(token) > 1024 {
		return b, bad
	}
	data, e := base64.RawURLEncoding.DecodeString(token)
	if e != nil || len(data) <= n {
		return b, bad
	}
	plain, e := a.Open(nil, data[:n], data[n:], []byte(scope))
	if e != nil || json.Unmarshal(plain, &b) != nil {
		return b, bad
	}
	return b, nil
}

func registry(ctx context.Context, q *db.Queries) (filterast.MapRegistry, error) {
	rows, e := q.CRMRegistry(ctx)
	if e != nil {
		return nil, e
	}
	reg := filterast.MapRegistry{}
	for _, row := range rows {
		d := filterast.CustomAttributeDef{Key: row.AttributeKey, DataType: filterast.AttributeDataType(row.DataType), IsActive: row.IsActive, IsFilterable: row.IsFilterable}
		if len(row.EnumOptions) > 0 {
			if e = json.Unmarshal(row.EnumOptions, &d.EnumValues); e != nil {
				return nil, e
			}
		}
		reg[d.Key] = d
	}
	return reg, nil
}
func (s *Service) transaction(ctx context.Context, fn func(*db.Queries) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return fn(db.New(tx)) })
}

// Internal tag commands operate on an authorized actor and a whole batch.
func (s *Service) SaveTag(ctx context.Context, slug, label string) (string, error) {
	label = clean(label)
	if !slugPattern.MatchString(slug) || len([]rune(label)) > 120 || label == "" {
		return "", invalid
	}
	return db.New(s.pool).CRMTag(ctx, db.CRMTagParams{TagID: uuid(), Slug: slug, LabelFa: label})
}
func (s *Service) ArchiveTag(ctx context.Context, id string) error {
	_, e := db.New(s.pool).CRMArchiveTag(ctx, id)
	return e
}
func (s *Service) SetTag(ctx context.Context, actor, slug string, ids []string, attach bool) error {
	if len(ids) < 1 || len(ids) > 500 || !validID(actor, '7') {
		return invalid
	}
	ids = append([]string(nil), ids...)
	sort.Strings(ids)
	return s.transaction(ctx, func(q *db.Queries) error {
		tag, e := q.CRMActiveTag(ctx, slug)
		if e != nil {
			return e
		}
		unique := []string{}
		for i, id := range ids {
			if i > 0 && id == ids[i-1] {
				continue
			}
			if !validID(id, '7') {
				return invalid
			}
			if _, e = q.CRMLockContact(ctx, id); e != nil {
				return e
			}
			unique = append(unique, id)
		}
		for _, id := range unique {
			if attach {
				e = q.CRMAttach(ctx, db.CRMAttachParams{ContactID: id, TagID: tag, AddedBy: uid(actor)})
			} else {
				e = q.CRMDetach(ctx, db.CRMDetachParams{ContactID: id, TagID: tag})
			}
			if e != nil {
				return e
			}
		}
		return nil
	})
}
func (s *Service) ArchiveSegment(ctx context.Context, id string, version int64) error {
	n, e := db.New(s.pool).CRMArchiveSegment(ctx, db.CRMArchiveSegmentParams{SegmentID: id, SegmentVersion: version})
	if e == nil && n != 1 {
		return stale
	}
	return e
}

func consent(ctx context.Context, q *db.Queries, event db.CRMConsentParams) (raw, error) {
	if _, e := q.CRMLockContact(ctx, event.ContactID); e != nil {
		return nil, e
	}
	n, e := q.CRMConsent(ctx, event)
	if e != nil {
		return nil, e
	}
	if n == 1 {
		if event.BusinessID.Valid {
			if e = q.BusinessConsent(ctx, event.ConsentEventID); e != nil {
				return nil, e
			}
		} else if e = q.CRMApplyConsent(ctx, db.CRMApplyConsentParams{Cid: event.ContactID, Eid: event.ConsentEventID}); e != nil {
			return nil, e
		}
	}
	return q.CRMReceipt(ctx, db.CRMReceiptParams{SourceEventKey: event.SourceEventKey, ContactID: event.ContactID})
}

// Only the authenticated SMS ingestion boundary may attest a promotional signal.
type VerifiedSignal struct {
	ProviderID, InboundID, Phone, Keyword string
	OccurredAt                            time.Time
	AuthenticatedPromotional              bool
}

func (s *Service) InboundOptOut(ctx context.Context, v VerifiedSignal) error {
	k := strings.NewReplacer("۱", "1", "١", "1").Replace(strings.Join(strings.Fields(v.Keyword), ""))
	if !v.AuthenticatedPromotional || !validID(v.ProviderID, '7') || strings.TrimSpace(v.InboundID) == "" || k != "لغو11" {
		return invalid
	}
	return s.byPhone(ctx, v.Phone, db.CRMConsentParams{EventType: "OPT_OUT", Source: "PROVIDER_SIGNAL", KeywordNormalized: text(k), InboundChannel: text("INBOUND_KEYWORD"), ProviderID: uid(v.ProviderID), RawInboundID: text(v.InboundID), SourceEventKey: mac(s.key, "inbound", v.ProviderID, v.InboundID), OccurredAt: v.OccurredAt})
}

// ReOptIn accepts an authenticated evidence reference bound to the same phone.
func (s *Service) ReOptIn(ctx context.Context, number, evidencePhone, evidenceID string, at time.Time, business ...string) error {
	b := ""
	if len(business) > 0 {
		b = business[0]
		if len(business) != 1 || !uid(b).Valid {
			return invalid
		}
	}
	p, e := phone.Normalize(number)
	other, oe := phone.Normalize(evidencePhone)
	if e != nil || oe != nil || other != p || strings.TrimSpace(evidenceID) == "" {
		return invalid
	}
	return s.byPhone(ctx, p, db.CRMConsentParams{BusinessID: uid(b), EventType: "OPT_IN", Source: "INTERNAL_API", OccurredAt: at, SourceEventKey: mac(s.key, "opt-in"+b, p, evidenceID)})
}
func (s *Service) byPhone(ctx context.Context, number string, event db.CRMConsentParams) error {
	p, e := phone.Normalize(number)
	if e != nil || event.OccurredAt.IsZero() || event.OccurredAt.After(time.Now()) {
		return invalid
	}
	return s.transaction(ctx, func(q *db.Queries) error {
		if event.BusinessID.Valid {
			value, _ := event.BusinessID.Value()
			ok, e := q.BusinessActive(ctx, value.(string))
			if e != nil {
				return e
			}
			if !ok {
				return fault("ERR-BIZ-001")
			}
		}
		id, e := q.CRMContactByPhone(ctx, p)
		if e != nil {
			return e
		}
		event.ContactID = id
		event.ConsentEventID = uuid()
		_, e = consent(ctx, q, event)
		return e
	})
}

func marker(ctx context.Context, q *db.Queries, key, fp []byte) (string, error) {
	ok, e := q.CRMReserve(ctx, int64(binary.BigEndian.Uint64(key)))
	if e != nil {
		return "", e
	}
	if !ok {
		return "", busy
	}
	_, e = q.CRMMarker(ctx, key)
	if errors.Is(e, pgx.ErrNoRows) {
		return "", nil
	}
	if e != nil {
		return "", e
	}
	b, e := q.CRMMarker(ctx, fp)
	if errors.Is(e, pgx.ErrNoRows) {
		return "", conflict
	}
	if e != nil {
		return "", e
	}
	m, e := decode(b)
	if e != nil || str(m["id"]) == "" {
		return "", fmt.Errorf("invalid CRM marker")
	}
	return str(m["id"]), nil
}
func audit(ctx context.Context, q *db.Queries, actor, id, action string, keys ...[]byte) error {
	for _, key := range keys {
		if e := q.CRMAudit(ctx, db.CRMAuditParams{AuditLogID: uuid(), ActorUserID: uid(actor), Action: action, OperationKey: key, SafeDetails: encode(object{"id": id})}); e != nil {
			return e
		}
	}
	return nil
}

// ResolveGeo is for trusted imports. REST accepts numeric reference IDs only.
func (s *Service) ResolveGeo(ctx context.Context, province, city string) (int16, int32, error) {
	q := db.New(s.pool)
	provinces, e := q.ListActiveIranProvinces(ctx)
	if e != nil {
		return 0, 0, e
	}
	var pid int16
	for _, p := range provinces {
		if clean(p.NameFa) == clean(province) || p.ProvinceCode == province {
			if pid != 0 {
				return 0, 0, incompatible
			}
			pid = p.ProvinceID
		}
	}
	if pid == 0 {
		return 0, 0, incompatible
	}
	cities, e := q.ListActiveIranCitiesByProvince(ctx, pid)
	if e != nil {
		return 0, 0, e
	}
	var cid int32
	for _, c := range cities {
		match := c.CityCode == city || clean(c.NameFa) == clean(city)
		for _, alias := range c.AliasesFa {
			match = match || clean(alias) == clean(city)
		}
		if match {
			if cid != 0 {
				return 0, 0, incompatible
			}
			cid = c.CityID
		}
	}
	if cid == 0 {
		return 0, 0, incompatible
	}
	return pid, cid, nil
}
