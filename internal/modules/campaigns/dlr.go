package campaigns

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/mtmdi/sms-hub/internal/ports"
)

// DLRWebhookInput captures raw HTTP headers + raw body for constant-time HMAC validation (API-SMS-06).
type DLRWebhookInput struct {
	ProviderSlug string
	AccountKey   string
	TimestampRaw string
	Signature    string
	RemoteIP     string
	RawBody      []byte
	Body         DlrWebhookRequest
}

// HandleDLRWebhook implements API-SMS-06 dual-control webhook validation and idempotent reconciliation.
func (s *Service) HandleDLRWebhook(ctx context.Context, in DLRWebhookInput) (DlrReceipt, error) {
	p, cfg, err := s.repo.GetWebhookProvider(ctx, in.ProviderSlug, in.AccountKey)
	if err != nil {
		return DlrReceipt{}, err
	}

	if len(cfg.AllowedIPs) > 0 && !ipAllowed(in.RemoteIP, cfg.AllowedIPs) {
		return DlrReceipt{}, newFault("ERR-SMS-006", "source IP not in provider DLR allowlist")
	}

	tsSec, err := strconv.ParseInt(strings.TrimSpace(in.TimestampRaw), 10, 64)
	if err != nil {
		return DlrReceipt{}, newFault("ERR-SMS-005", "invalid X-DLR-Timestamp header")
	}
	now := s.cfg.NowFn().UTC()
	tsTime := time.Unix(tsSec, 0).UTC()
	if absDuration(now.Sub(tsTime)) > DefaultDLRWebhookMaxSkew {
		return DlrReceipt{}, newFault("ERR-SMS-005", "X-DLR-Timestamp outside +/- 300s skew tolerance")
	}

	if !sigHeaderPattern.MatchString(in.Signature) {
		return DlrReceipt{}, newFault("ERR-SMS-005", "malformed X-DLR-Signature header")
	}
	sigInput := in.TimestampRaw + "\n" + in.ProviderSlug + "\n" + in.AccountKey + "\n" + string(in.RawBody)
	mac := hmac.New(sha256.New, []byte(cfg.HMACSecret))
	_, _ = mac.Write([]byte(sigInput))
	expectedHex := "v1=" + hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expectedHex), []byte(in.Signature)) {
		return DlrReceipt{}, newFault("ERR-SMS-005", "X-DLR-Signature HMAC-SHA-256 verification failed")
	}

	if (in.Body.ProviderMessageID == nil || strings.TrimSpace(*in.Body.ProviderMessageID) == "") &&
		(in.Body.LocalID == nil || strings.TrimSpace(*in.Body.LocalID) == "") {
		return DlrReceipt{}, newFault("ERR-SMS-007", "either provider_message_id or local_id must be provided")
	}
	normStatus, ok := mapWebhookStatusCode(p.ProviderCode, in.Body.ProviderStatusCode)
	if !ok {
		return DlrReceipt{}, newFault("ERR-SMS-007", "unmappable provider_status_code")
	}

	return s.repo.ReconcileDLR(ctx, DLRReconcileInput{
		ProviderID:         p.ProviderID,
		ProviderCode:       p.ProviderCode,
		IngestSource:       "WEBHOOK",
		ProviderEventID:    in.Body.ProviderEventID,
		ProviderMessageID:  in.Body.ProviderMessageID,
		LocalID:            in.Body.LocalID,
		ProviderStatusCode: in.Body.ProviderStatusCode,
		NormalizedStatus:   normStatus,
		ProviderReportedAt: in.Body.ProviderReportedAt,
		ObservedAt:         now,
	})
}

// PollDueDLRs reconciles due ACCEPTED_BY_PROVIDER/AMBIGUOUS campaign attempts across 2m,15m,1h,6h,24h schedule (BR-SMS-010).
func (s *Service) PollDueDLRs(ctx context.Context, limit int) (int, error) {
	if limit <= 0 {
		limit = 50
	}
	now := s.cfg.NowFn().UTC()
	due, err := s.repo.ListDueDLRAttempts(ctx, now, limit)
	if err != nil {
		return 0, err
	}
	reconciled := 0
	for _, item := range due {
		origin := item.AttemptStartedAt
		if item.AcceptedAt != nil {
			origin = *item.AcceptedAt
		}
		if now.Sub(origin) >= DefaultDLRExpireWindow {
			_ = s.repo.AdvanceDLRAttemptSchedule(ctx, item.AttemptID, "EXPIRED", nil, item.PollStep, now)
			continue
		}
		adapter := s.adapters[item.ProviderCode]
		if adapter == nil || item.ProviderMessageID == "" {
			nextStep := item.PollStep + 1
			var nextPoll *time.Time
			if int(nextStep) < len(dlrPollSchedule) {
				t := origin.Add(dlrPollSchedule[nextStep])
				if t.Before(now) {
					t = now.Add(2 * time.Minute)
				}
				nextPoll = &t
			}
			_ = s.repo.AdvanceDLRAttemptSchedule(ctx, item.AttemptID, item.DeliveryStatus, nextPoll, nextStep, now)
			continue
		}
		res, err := adapter.FetchDeliveryStatus(ctx, ports.DeliveryStatusQuery{
			CredentialsRef:    item.CredentialsRef,
			ProviderMessageID: item.ProviderMessageID,
			LocalID:           item.LocalID,
		})
		if err != nil || !res.Conclusive {
			nextStep := item.PollStep + 1
			var nextPoll *time.Time
			if int(nextStep) < len(dlrPollSchedule) {
				t := origin.Add(dlrPollSchedule[nextStep])
				if t.Before(now) {
					t = now.Add(2 * time.Minute)
				}
				nextPoll = &t
			}
			_ = s.repo.AdvanceDLRAttemptSchedule(ctx, item.AttemptID, item.DeliveryStatus, nextPoll, nextStep, now)
			continue
		}
		normStatus, ok := mapPolledStatus(res.NormalizedStatus)
		if !ok {
			continue
		}
		pm := item.ProviderMessageID
		lid := item.LocalID
		obs := res.ObservedAt
		if obs.IsZero() {
			obs = now
		}
		if _, err := s.repo.ReconcileDLR(ctx, DLRReconcileInput{
			ProviderID:         item.ProviderID,
			ProviderCode:       item.ProviderCode,
			IngestSource:       "POLL",
			ProviderMessageID:  &pm,
			LocalID:            &lid,
			ProviderStatusCode: res.NormalizedStatus,
			NormalizedStatus:   normStatus,
			ProviderReportedAt: &obs,
			ObservedAt:         now,
		}); err == nil {
			reconciled++
		}
	}
	return reconciled, nil
}

func slugToProviderCode(slug string) (ports.ProviderCode, bool) {
	switch strings.ToLower(strings.TrimSpace(slug)) {
	case "kavenegar":
		return ports.ProviderKavenegar, true
	case "melipayamak":
		return ports.ProviderMeliPayamak, true
	case "farazsms-ippanel":
		return ports.ProviderFarazSMSIPPanel, true
	case "sms-ir":
		return ports.ProviderSMSIR, true
	case "ghasedak":
		return ports.ProviderGhasedak, true
	case "asanak":
		return ports.ProviderAsanak, true
	default:
		return "", false
	}
}

func mapWebhookStatusCode(provider ports.ProviderCode, code string) (string, bool) {
	upper := strings.ToUpper(strings.TrimSpace(code))
	switch upper {
	case "DELIVERED", "FAILED_BLACKLIST", "FAILED_INVALID_NUMBER", "FAILED_OPERATOR", "FAILED_PROVIDER", "EXPIRED", "ACCEPTED_BY_PROVIDER":
		return upper, true
	case "BLACKLISTED":
		return "FAILED_BLACKLIST", true
	case "UNDELIVERED", "REJECTED", "FAILED_FINAL":
		return "FAILED_OPERATOR", true
	}
	if provider == ports.ProviderAsanak {
		switch upper {
		case "6":
			return "DELIVERED", true
		case "7", "8", "10", "11":
			return "FAILED_OPERATOR", true
		case "9", "BLACKLIST":
			return "FAILED_BLACKLIST", true
		case "1", "4":
			return "ACCEPTED_BY_PROVIDER", true
		case "2", "3", "5":
			return "FAILED_PROVIDER", true
		}
	}
	return "", false
}

func mapPolledStatus(norm string) (string, bool) {
	switch strings.ToUpper(strings.TrimSpace(norm)) {
	case "DELIVERED":
		return "DELIVERED", true
	case "BLACKLISTED", "FAILED_BLACKLIST":
		return "FAILED_BLACKLIST", true
	case "EXPIRED":
		return "EXPIRED", true
	case "UNDELIVERED", "FAILED_OPERATOR":
		return "FAILED_OPERATOR", true
	case "REJECTED", "FAILED_FINAL", "FAILED_PROVIDER":
		return "FAILED_PROVIDER", true
	case "FAILED_INVALID_NUMBER":
		return "FAILED_INVALID_NUMBER", true
	default:
		return "", false
	}
}

func isTerminalDLRStatus(status string) bool {
	switch status {
	case "DELIVERED", "FAILED_BLACKLIST", "FAILED_INVALID_NUMBER", "FAILED_OPERATOR", "FAILED_PROVIDER", "EXPIRED":
		return true
	default:
		return false
	}
}

func computeDLRDedupHex(in DLRReconcileInput) string {
	ref := ""
	if in.ProviderMessageID != nil && *in.ProviderMessageID != "" {
		ref = "pmid:" + *in.ProviderMessageID
	} else if in.LocalID != nil && *in.LocalID != "" {
		ref = "lid:" + *in.LocalID
	}
	evID := ""
	if in.ProviderEventID != nil && *in.ProviderEventID != "" {
		evID = *in.ProviderEventID
	} else {
		evID = in.ProviderStatusCode
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("DLR_CAMPAIGN|%s|%s|%s|%s", in.ProviderID, ref, evID, in.IngestSource)))
	return hex.EncodeToString(sum[:])
}

func ipAllowed(remoteIP string, allow []string) bool {
	host := strings.TrimSpace(remoteIP)
	if idx := strings.LastIndex(host, ":"); idx > 0 && !strings.Contains(host, "]") {
		host = host[:idx]
	}
	host = strings.Trim(host, "[]")
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	for _, entry := range allow {
		entry = strings.TrimSpace(entry)
		if pfx, err := netip.ParsePrefix(entry); err == nil && pfx.Contains(addr) {
			return true
		}
		if a, err := netip.ParseAddr(entry); err == nil && a == addr {
			return true
		}
	}
	return false
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}
