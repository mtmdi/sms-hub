# Asanak SMS API v2 REST — Verified Live Wire Contract

- **Verification Date:** `2026-12-18`
- **Primary Sources Fetched:**
  - `https://asanak.com/api-docs/sms`
  - `https://asanak.com/api-docs/sms/single`
  - `https://asanak.com/api-docs/sms/multiple`
  - `https://asanak.com/api-docs/sms/template-send`
  - `https://asanak.com/api-docs/sms/template-list`
  - `https://asanak.com/api-docs/sms/msg-status`
  - `https://asanak.com/api-docs/sms/get-credit`
  - `https://asanak.com/api-docs/sms/get-rial-credit`
  - `https://asanak.com/api-docs/sms/error-list`
  - Official Postman Collection: `https://sms.asanak.ir/docs/v2/Asanak_SMS_API.postman_collection.json`

## 1. Base URL, Transport & Authentication

- **Base URL:** `https://sms.asanak.ir/webservice/v2rest`
- **Method & Encoding:** `POST` with `Content-Type: application/json` and `Accept: application/json`.
- **Authentication:** `username` (string, required) and `password` (string, required) supplied inside the request payload on every call. Never logged or persisted outside secret store references (`credentials_ref`).
- **Destination Phone Format:** Local Iranian mobile format `09XXXXXXXXX` (converted strictly inside the adapter from canonical `+989XXXXXXXXX` via `internal/domain/phone.ToLocal09`).

## 2. Verified Endpoints & Wire Shapes

### A. Single / Source-Routed SMS (`POST /sendsms`)
Supports explicit sender line selection (`source`) for 2-service-line OTP routing (`asanak_service_1`, `asanak_service_2`) as well as promotional bulk dispatch (`asanak_promo_1`).
- **Request fields:** `username`, `password`, `source` (sender line number), `destination` (`09XXXXXXXXX`), `message` (rendered SMS text), `send_to_blacklist` (`0` = skip blacklist, `1` = send regardless, default `1`).
- **Success response:**
  ```json
  { "meta": { "status": 200, "message": "success" }, "data": [123456] }
  ```

### B. Service Pattern Template Send (`POST /template`)
Supports sending approved service-line OTP templates by panel-assigned integer `template_id` (note: `/template` uses panel-configured template routing and does not take a `source` parameter).
- **Request fields:** `username`, `password`, `template_id` (int), `destination` (`09XXXXXXXXX`), `parameters` (JSON object), `send_to_blacklist` (`0` or `1`).
- **Success response:** `meta.status == 200`, `data: [123456]`.

### C. Delivery Status (`POST /msgstatus`)
- **Request fields:** `username`, `password`, `msgid` (comma-separated Asanak message IDs).
- **Success response:**
  ```json
  {
    "meta": { "status": 200, "message": "success" },
    "data": [
      { "MsgID": "1234567890", "Status": "6", "SendTime": "2025-01-01 12:00:00", "DeliverTime": "2025-01-01 12:00:03" },
      { "MsgID": "1234567891", "Status": "5", "SendTime": "2025-01-01 12:00:00", "DeliverTime": "0000-00-00 00:00:00" }
    ]
  }
  ```
- **Client-side `local_id` / `udid` Verdict:** **NOT SUPPORTED.** None of `/sendsms`, `/multiple`, `/p2psendsms`, `/template`, or `/msgstatus` accept or query by a client-generated `local_id`/`udid`. Therefore `SupportsLocalIDLookup()` MUST return `false`, and `LookupByLocalID` MUST return `ports.ErrLocalIDLookupUnsupported` (`ADR-004`).

### D. Account Rial Balance (`POST /getrialcredit`) & Unit Credit (`POST /getcredit`)
- `/getrialcredit` returns `{ "meta": { "status": 200, "message": "success" }, "data": { "credit": 12928 } }` in **IRR (Rial)**. Used by `GetAccountBalance`.

## 3. Documented Error Code & Envelope Mapping (`ADR-004`)

Note: Official Asanak docs & Postman fixtures show `meta.status` as either an integer (`1008`, `429`, `500`) or a string (`"1012"`). The adapter unmarshals `meta.status` flexibly.

| HTTP | `meta.status` | Documented Message | Normalized Class | `ConfirmedNotEnqueued` | `Ambiguous` |
| --- | --- | --- | --- | --- | --- |
| `400` | `1008` | `Bad Request, Validation Data Error` | `INVALID_RECIPIENT` | `true` | `false` |
| `401` | `1008` / `1012` / `1015` | Invalid credentials or expired password | `AUTH_ERROR` | `true` | `false` |
| `400` | `1014` | `This source number can not send link.` | `TEMPLATE_NOT_APPROVED` | `true` | `false` |
| `402` | `1005` / `1006` | `Credit is not enough` / `Reseller Credit is not enough` | `INSUFFICIENT_CREDIT` | `true` | `false` |
| `403` | `1013` | `promotional SMS messages is not permitted during this time period` | `PROVIDER_UNAVAILABLE` | `true` | `false` |
| `406` | `1002` | `Source number is not active` | `PROVIDER_UNAVAILABLE` | `true` | `false` |
| `406` | `1003` / `1010` | `Message reference list has some errors.` / `Destination list is not valid.` | `INVALID_RECIPIENT` | `true` | `false` |
| `412` | `1009` | `Your webservice credit for this day is not enough.` | `RATE_LIMITED` | `true` | `false` |
| `429` | `429` | `Request limit reached. Too Many Request` | `RATE_LIMITED` | `true` | `false` |
| `5xx` | `1004` / `500` | `Internal Server Error` / transport read timeout | `PROVIDER_UNAVAILABLE` / `TIMEOUT` | `false` | `true` |
