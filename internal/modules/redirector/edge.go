package redirector

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/mtmdi/sms-hub/internal/domain/botfilter"
	"github.com/mtmdi/sms-hub/internal/domain/shortener"
	db "github.com/mtmdi/sms-hub/internal/platform/db/sqlcgen"
	"github.com/mtmdi/sms-hub/internal/platform/httpx"
	"github.com/mtmdi/sms-hub/internal/ports"
	"net"
	"net/http"
	"net/netip"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Resolver interface {
	Domains(context.Context) []db.VEdgeActiveDomain
	Resolve(context.Context, string, string) (db.VEdgeShortLink, error)
}
type Handler struct {
	lookup         Resolver
	relay          *Relay
	salt           [32]byte
	ranges         []netip.Prefix
	approved       map[string]struct{}
	mu             sync.Mutex
	second, minute int64
	total          int
	clients        map[string]int
}

func New(r Resolver, relay *Relay) *Handler {
	h := &Handler{lookup: r, relay: relay, clients: map[string]int{}}
	if _, e := rand.Read(h.salt[:]); e != nil {
		panic(e)
	}
	for _, s := range strings.Split(os.Getenv("EDGE_DATACENTER_CIDRS"), ",") {
		if p, e := netip.ParsePrefix(strings.TrimSpace(s)); e == nil {
			h.ranges = append(h.ranges, p)
		}
	}
	h.approved = map[string]struct{}{}
	for _, host := range strings.Split(os.Getenv("EDGE_TRACKING_HOSTS"), ",") {
		h.approved[strings.TrimSpace(strings.ToLower(host))] = struct{}{}
	}
	return h
}

var hostPattern = regexp.MustCompile(`^([a-z0-9-]+\.)+[a-z]{2,63}$`)
var unsafe = regexp.MustCompile(`[0-9]{8}|@|(?i)[a-f0-9]{8}-[a-f0-9]{4}-`)

func location(l db.VEdgeShortLink, approved map[string]struct{}) (string, error) {
	d, e := shortener.ValidateDestinationURL(l.DestinationUrl)
	if e != nil || d.Scheme != "https" || !hostPattern.MatchString(strings.ToLower(d.Hostname())) || d.Port() != "" && d.Port() != "443" || d.Fragment != "" || unsafe.MatchString(d.Path) || strings.Contains(d.Path, "\\") {
		return "", errors.New("invalid destination")
	}
	d.RawQuery = ""
	d.ForceQuery = false
	var tags map[string]string
	if e = json.Unmarshal(l.UtmParams, &tags); e != nil {
		return "", e
	}
	// The publication transaction projects a non-null token only for approved hosts.
	token := l.OpaqueClickToken
	_, listed := approved[strings.ToLower(d.Hostname())]
	enabled := listed && token.Valid && ports.TokenPattern.MatchString(token.String)
	return shortener.BuildRedirectURL(d, ports.SafeUTM(tags), enabled, token.String, approved)
}
func (h *Handler) allow(w http.ResponseWriter, ip string, now int64) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.second != now {
		h.total = 0
		h.second = now
	}
	if h.minute != now/60 {
		h.clients = map[string]int{}
		h.minute = now / 60
	}
	limit, remaining, reset := 120, 120-h.clients[ip], (now/60+1)*60
	if h.total >= 1000 {
		limit, remaining, reset = 1000, 0, now+1
	}
	for k, v := range map[string]int64{"Limit": int64(limit), "Remaining": int64(max(0, remaining-1)), "Reset": reset} {
		w.Header().Set("X-RateLimit-"+k, fmt.Sprint(v))
	}
	if remaining <= 0 {
		w.Header().Set("Retry-After", fmt.Sprint(reset-now))
		return false
	}
	h.total++
	h.clients[ip]++
	return true
}
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	w.Header().Set("Referrer-Policy", "no-referrer")
	fail := func(status int, code string) {
		id := ports.NewEventID()
		w.Header().Set("X-Request-Id", id)
		if r.Method == "HEAD" {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(status)
			return
		}
		typ := "urn:crm:problem:" + strings.ToLower(strings.ReplaceAll(code[4:], "-", ":"))
		httpx.WriteProblem(w, r, httpx.ProblemDetails{Status: status, Title: http.StatusText(status), Detail: http.StatusText(status), ErrorCode: code, Type: typ, Instance: "urn:request:" + id, TraceID: id})
	}
	code := strings.TrimPrefix(r.URL.EscapedPath(), "/")
	if !ports.CodePattern.MatchString(code) {
		fail(404, "ERR-LNK-001")
		return
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		w.Header().Set("Allow", "GET, HEAD")
		fail(405, "ERR-SYS-011")
		return
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	hash := hmac.New(sha256.New, h.salt[:])
	hash.Write([]byte(now.Format(time.DateOnly) + ip))
	digest := hex.EncodeToString(hash.Sum(nil))
	if !h.allow(w, digest, now.Unix()) {
		fail(429, "ERR-SYS-008")
		return
	}
	host := strings.ToLower(r.Host)
	if name, port, err := net.SplitHostPort(host); err == nil && regexp.MustCompile("^[0-9]{1,5}$").MatchString(port) {
		host = name
	}
	if !hostPattern.MatchString(host) {
		fail(404, "ERR-LNK-001")
		return
	}
	_, allowed := h.approved[host]
	destinations := make(map[string]struct{}, len(h.approved))
	for name := range h.approved {
		destinations[name] = struct{}{}
	}
	for _, d := range h.lookup.Domains(r.Context()) {
		if d.DomainRole == "SHORT_LINK" && d.Hostname == host {
			allowed = true
		}
		if d.DomainRole == "FIRST_PARTY_DESTINATION" {
			destinations[d.Hostname] = struct{}{}
		}
	}
	if !allowed {
		fail(404, "ERR-LNK-001")
		return
	}
	link, e := h.lookup.Resolve(r.Context(), host, code)
	if errors.Is(e, pgx.ErrNoRows) {
		fail(404, "ERR-LNK-001")
		return
	}
	if e != nil {
		fail(503, "ERR-LNK-003")
		return
	}
	if link.ExpiresAt.Valid && !link.ExpiresAt.Time.After(time.Now()) {
		fail(410, "ERR-LNK-002")
		return
	}
	target, e := location(link, destinations)
	if e != nil {
		fail(404, "ERR-LNK-001")
		return
	}
	w.Header().Set("Location", target)
	w.WriteHeader(302)
	token := link.OpaqueClickToken.String
	if !link.OpaqueClickToken.Valid || !ports.TokenPattern.MatchString(token) {
		token, e = shortener.GenerateOpaqueClickToken()
		if e != nil {
			h.relay.drop()
			return
		}
	}
	event := ports.Click{ID: ports.NewEventID(), At: now, Token: token, IP: digest, Code: code, Method: r.Method, Class: "HUMAN_CANDIDATE", UA: SafeUA(r.UserAgent())}
	if botfilter.Classify(botfilter.ClickSignal{Method: r.Method, UserAgent: event.UA}).IsSuspectedBot {
		event.Class = "BOT_FILTERED"
	}
	addr, _ := netip.ParseAddr(ip)
	for _, p := range h.ranges {
		if p.Contains(addr) {
			event.Cloud = true
			break
		}
	}
	switch lang := strings.ToLower(strings.Split(strings.Split(r.Header.Get("Accept-Language"), ",")[0], "-")[0]); lang {
	case "fa", "en", "ar":
		event.Lang = lang
	}
	h.relay.Offer(event)
}
func SafeUA(ua string) string {
	if ua == "" {
		return ""
	}
	if botfilter.Classify(botfilter.ClickSignal{UserAgent: ua}).IsSuspectedBot {
		return "LinkPreview"
	}
	lower := strings.ToLower(ua)
	for _, v := range []string{"ipad", "iphone", "android", "windows", "macintosh", "linux", "mobile"} {
		if strings.Contains(lower, v) {
			return v
		}
	}
	return "browser"
}
