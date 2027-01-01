package crm

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	db "github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
	"strconv"
	"strings"
	"time"
)

func (s *Service) tags(ctx context.Context, q *db.Queries, r request) (raw, error) {
	if r.method == "GET" {
		scope := r.actor + "/tags"
		b := boundary{ID: "00000000-0000-0000-0000-000000000000"}
		limit := 20
		for k, v := range r.query {
			if len(v) != 1 {
				return nil, bad
			}
			switch k {
			case "limit":
				n, e := strconv.Atoi(v[0])
				if e != nil || n < 1 || n > 100 {
					return nil, bad
				}
				limit = n
			case "cursor":
				var e error
				b, e = s.open(scope, v[0])
				if e != nil {
					return nil, e
				}
			default:
				return nil, bad
			}
		}
		rows, e := q.CRMListTags(ctx, db.CRMListTagsParams{TagID: b.ID, Limit: int32(limit + 1)})
		if e != nil {
			return nil, e
		}
		if rows == nil {
			rows = []raw{}
		}
		var next any
		if len(rows) > limit {
			rows = rows[:limit]
			last, e := decode(rows[limit-1])
			if e != nil {
				return nil, e
			}
			next = s.cursor(scope, boundary{ID: str(last["tag_id"]), At: time.Now()})
		}
		return encode(object{"data": rows, "meta": object{"has_more": next != nil, "next_cursor": next}}), nil
	}
	key := mac(s.key, r.method, r.kind, r.actor, r.id, r.key)
	if r.method != "POST" {
		key = mac(s.key, r.method, uuid())
	}
	fp := mac(s.key, "match", string(key), string(encode(r.body)))
	if r.method == "POST" {
		prior, e := marker(ctx, q, key, fp)
		if e != nil {
			return nil, e
		}
		if prior != "" {
			return encode(object{"tag_id": prior, "slug": r.body["slug"], "label_fa": clean(str(r.body["label_fa"]))}), nil
		}
	}
	id := r.id
	var out raw
	switch r.method {
	case "POST":
		slug, label := str(r.body["slug"]), clean(str(r.body["label_fa"]))
		if len(r.body) != 2 || !slugPattern.MatchString(slug) || len([]rune(label)) > 120 || label == "" {
			return nil, invalid
		}
		var e error
		id, e = q.CRMTag(ctx, db.CRMTagParams{TagID: uuid(), Slug: slug, LabelFa: label})
		if errors.Is(e, pgx.ErrNoRows) {
			return nil, invalid
		}
		if e != nil {
			return nil, e
		}
		out = encode(object{"tag_id": id, "slug": slug, "label_fa": label})
	case "DELETE":
		n, e := q.CRMArchiveTag(ctx, id)
		if e != nil {
			return nil, e
		}
		if n == 0 {
			return nil, pgx.ErrNoRows
		}
		out = encode(object{"tag_id": id})
	case "PUT":
		ids, ok := r.body["tag_ids"].([]any)
		if len(r.body) != 1 || !ok || len(ids) > 100 {
			return nil, invalid
		}
		prior, e := q.CRMLockContact(ctx, id)
		if e != nil {
			return nil, e
		}
		m, err := decode(prior)
		if err != nil {
			return nil, err
		}
		active, _ := m["tag_ids"].([]any)

		seen := map[string]bool{}
		for _, value := range ids {
			tag := str(value)
			if !validID(tag, '7') || seen[tag] {
				return nil, invalid
			}
			seen[tag] = true
			if _, e := q.CRMLockTagID(ctx, tag); e != nil {
				if errors.Is(e, pgx.ErrNoRows) {
					return nil, invalid
				}
				return nil, e
			}
		}
		if len(active) == len(seen) {
			same := true
			for _, v := range active {
				if !seen[str(v)] {
					same = false
				}
			}
			if same {
				return prior, nil
			}
		}
		if e := q.CRMClearTags(ctx, id); e != nil {
			return nil, e
		}
		for tag := range seen {
			if e := q.CRMAttach(ctx, db.CRMAttachParams{ContactID: id, TagID: tag, AddedBy: uid(r.actor)}); e != nil {
				return nil, e
			}
		}

		if _, e = q.CRMRefreshContactVersion(ctx, id); e != nil {
			return nil, e
		}
		out, e = q.CRMContact(ctx, id)
		if e != nil {
			return nil, e
		}
	}
	if r.method != "POST" {
		return out, audit(ctx, q, r.actor, id, r.method+" "+r.kind, key)
	}
	if e := audit(ctx, q, r.actor, id, r.method+" "+r.kind, key, fp); e != nil {
		return nil, e
	}
	return out, nil
}

func normalizedQuery(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '۰' && r <= '۹':
			return '0' + r - '۰'
		case r >= '٠' && r <= '٩':
			return '0' + r - '٠'
		}
		return r
	}, clean(s))
}
