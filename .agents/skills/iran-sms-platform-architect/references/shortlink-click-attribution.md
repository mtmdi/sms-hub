# Unique Short Links, Click Attribution, and Analytics Integration

Domain and architectural rules for embedding unique per-recipient short links in SMS messages, matching clicks back to contact profiles, filtering fake preview clicks, and integrating with Matomo or Google Analytics (GA4).

## 1. Per-Recipient Unique Short Link Design

### Minimizing SMS Character Cost

Every character in an SMS short URL consumes precious UCS-2 budget (70 chars single part / 67 chars multi-part):

- Use a short dedicated branded domain (e.g., `ex.ir/aB3x9K` = 12 chars without protocol, or `https://ex.ir/aB3x9K` = 20 chars).
- Keep short codes to 6-8 characters using URL-safe Base62 (`a-z`, `A-Z`, `0-9`), excluding visually confusing characters only if humans ever type them (not strictly required for tappable SMS links).
- **Never use sequential integer IDs** (e.g., `/1001`, `/1002`). Sequential codes let anyone enumerate links, trigger fake clicks on other users' recipients, and corrupt attribution data. Use cryptographically random or Feistel-obfuscated tokens.

### Mapping Model

Store a dedicated `short_links` mapping per campaign recipient:

- `short_code` (unique indexed primary lookup key)
- `campaign_id`
- `campaign_recipient_id`
- `contact_id`
- `destination_url` (validated `http://` or `https://` URL to prevent open-redirect abuse)
- `utm_params` (resolved campaign UTM metadata)
- `expires_at` (optional link TTL, with graceful fallback page after expiry)
- `created_at`

## 2. High-Throughput Redirector Architecture

The redirector (`GET /{short_code}`) sits on the public internet and experiences sharp traffic bursts immediately after a bulk SMS blast:

1. **Lookup:** Read `short_code -> destination` from a fast read cache first, falling back to primary storage.
2. **Non-Blocking Event Capture:** Capture request metadata (`short_code`, `clicked_at`, `client_ip_hash`, `user_agent`, `http_method`, `referer`, `accept_language`) and emit the raw click event asynchronously (queue/stream/non-blocking worker) so analytics writes never slow down the user's redirect.
3. **HTTP 302 Redirect:** Always return `302 Found` (or `307`) with `Cache-Control: no-store, no-cache, must-revalidate`. Never return `301 Moved Permanently`, because mobile browsers cache `301` responses and bypass the redirector on subsequent clicks.
4. **Open-Redirect Protection:** Only redirect to URLs registered and validated during campaign creation; never accept arbitrary destination URLs as query parameters.

## 3. Filtering SMS Link-Preview Bots and Scanners

Modern mobile OS messaging apps (iOS Messages, Android/Google Messages, Samsung Messages) and carrier security scanners automatically fetch URLs inside incoming SMS messages to render link previews. Without filtering, click metrics can be inflated by 30% to 70% with fake clicks.

Implement a multi-signal classification pipeline on every click event (`is_suspected_bot`, `bot_reason`):

- **HTTP Method Filter:** Ignore or tag `HEAD` and `OPTIONS` requests as non-human preview fetches.
- **User-Agent Rules:** Flag known previewers, bots, and headless crawlers (`Applebot`, `facebookexternalhit`, `WhatsApp`, `TelegramBot`, `Google-PageRenderer`, `Slackbot`, `curl`, `python-requests`, `LinkPreview`, etc.).
- **Click-Latency Heuristic:** Measure `delta_seconds = clicked_at - sms_dispatched_at`. Sub-second or <2-second clicks originating from known cloud/datacenter IP ranges (Apple iCloud Private Relay/preview servers, Google/AWS ASNs) are strong indicators of automated prefetching.
- **Metrics Separation:** Always store raw events, but expose three distinct metrics in all reports and APIs:
  1. `raw_clicks` (all hits)
  2. `verified_human_clicks` (bot-filtered total clicks)
  3. `unique_human_clickers` (distinct `contact_id` with at least one verified human click)

## 4. Click-to-Profile Attribution

Because each short code maps 1-to-1 to `(campaign_id, campaign_recipient_id, contact_id)`:

- Join `click_events` (filtered to verified human clicks) with `campaign_recipients` (frozen profile snapshot) and `contacts` (current profile).
- Support core analytical breakdowns out of the box:
  - Campaign CTR (`unique_human_clickers / delivered_recipients`)
  - Demographic attribution: clicks and CTR by `city`, `province`, `gender`, `age_bucket`, and any filterable `custom_attribute`
  - Behavioral attribution: time-to-first-click distribution (click decay curve after dispatch), repeat clickers, device/OS breakdown (Android vs. iOS)
  - Retargeting loop: feed "clicked Campaign X" or "did not click Campaign X" back into the Audience Segmentation Engine for follow-up campaigns.

## 5. External Analytics Integration (Matomo and GA4)

### Dual-Layer Tracking Strategy

Never rely solely on third-party client-side analytics (GA4/Matomo JS tags) as the primary click store, because ad-blockers, slow mobile networks, or redirects to external pages without your tracking script cause data loss.

1. **Layer 1 - First-Party Click Ledger (Source of Truth):** Captured at the redirector; guarantees 100% visibility into SMS clicks and enables direct SQL/BI joins with contact profiles.
2. **Layer 2 - Downstream Web Analytics (Post-Click Behavior):** Tracks what the user does on the landing page (pageviews, scroll, add-to-cart, conversions) and connects it back to the SMS campaign.

### UTM Tagging and Strict PII Hygiene

Append standardized UTM parameters when redirecting:

- `utm_source=sms`
- `utm_medium=campaign`
- `utm_campaign={campaign_slug_or_id}`
- `utm_content={link_label_or_variant}`

**CRITICAL PII RULE:** Never append phone numbers, names, emails, or raw guessable `contact_id` values to redirect URLs or Google Analytics events. Passing PII to GA4 violates Google Analytics Terms of Service and risks property termination.

- If post-click conversion attribution back to a recipient is needed, pass an opaque, non-reversible token (e.g., `sms_cid={opaque_click_token}`) stored in the first-party click ledger, and perform the recipient-profile join strictly inside your internal backend or BI layer.

### Matomo vs. Google Analytics (GA4) in the Iran Market

Document this trade-off explicitly in the design ADR:

- **Matomo (Recommended Primary for Iran):** Self-hosted inside Iran or private infrastructure; zero sanction or network filtering risk for Iranian mobile users; full data ownership; supports server-side HTTP Tracking API directly from the redirector plus client-side JS on landing pages; supports internal pseudonymous User IDs without third-party ToS risk.
- **Google Analytics 4 (GA4):** Widely familiar to marketing teams, but client-side `gtag.js` requests from Iranian user IPs frequently suffer from Google sanction blocks or ISP disruption, causing significant under-counting. If GA4 is required, combine UTM parameters with optional server-side Measurement Protocol forwarding (using non-PII `client_id` / event payloads) and always treat the first-party click ledger as authoritative for SMS CTR.
