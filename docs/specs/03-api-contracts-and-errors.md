# 03 — قراردادهای REST، لبه و کاتالوگ خطا

## 1. فراداده و قرارداد عمومی

| کلید | مقدار |
| --- | --- |
| Document ID | `SPEC-03` |
| Version | `1.0.0` |
| Status | `Draft` |
| محدوده | `AUTH/SYS`، `CRM`، `CMP`، `SMS`، `OTP`، `LNK`، `OCR` |
| مراجع | [SPEC-00](00-system-overview-and-glossary.md)، [SPEC-01](01-hld-architecture-and-adrs.md)، [SPEC-02](02-data-model-and-lifecycles.md)، [ADR-004](../adrs/ADR-004-iranian-sms-provider-adapter-and-failover.md)، [ADR-007](../adrs/ADR-007-deployment-and-shortlink-edge-topology.md) |

| مقصد شبکه | مسیر | احراز هویت و جداسازی |
| --- | --- | --- |
| Private Control Plane | `https://admin.example.invalid/api/v1/...` | VPN/شبکهٔ سازمان. `Authorization: Bearer <JWT>` با بررسی نقش و مالکیت. مسیرهای مدیریتی `/api/v1/otp/client-apps`، `/api/v1/otp/client-apps/{client_app_id}` و `/api/v1/otp/templates` در همین Plane هستند. |
| Private OTP Gateway Plane | `https://otp.example.invalid/api/v1/otp/...` | `X-API-Key` با هویت مستقل `client_app_id` و `otp:send`. کلید یک header واحد، opaque و با ۳۲ تا ۲۵۶ کاراکتر ASCII چاپ‌پذیرِ بدون فاصله است. مسیرهای `send` و `dispatches` فقط در این Plane هستند. مسیر `/api/v1/otp/send` قرارداد HTTP این مرحله برای جریان A است. |
| Bulk Campaign & OCR Plane | `https://hooks.example.invalid/webhooks/v1/sms/{provider_slug}/dlr` | تنها ورودی عمومی این مسیر DLR است. allowlist آی‌پی و HMAC قرارداد فعال‌سازی این API هستند. Bulk و OCR از شبکهٔ خصوصی و صف‌های جدا استفاده می‌کنند و رابط staging worker پشت شبکهٔ خصوصی Core است. |
| Public Redirector & Analytics Plane | `https://s.example.invalid/{short_code}` | بدون احراز هویت. عمومی فقط همان سطح resolve پیوند و رسیدگی `HEAD` در همان مسیر است. تحلیل، Matomo و view لبه خصوصی‌اند. Edge به پایگاه تراکنشی یا API مدیریت دسترسی ندارد. |

### 1.1. شکل داده و هدرها

- `API-SYS-01` درخواست‌های JSON با `Content-Type: application/json` و UTF-8 دریافت می‌شوند. نام کلید تکراری، کلید ناشناخته و ورودی خارج از DTO خطای اعتبارسنجی دارند. در `PATCH` فقط فیلدهای ارسال‌شده تغییر می‌کنند. `null` صرفاً برای فیلد nullable و با معنای پاک‌کردن مقدار مجاز است. شیءهای JSON درج‌شده در PATCH جایگزین کاملند، مگر نقشهٔ فیلدی با رفتار صریح مانند `reviewer_edits`. `PATCH` و actionهای تغییر نسخه با `If-Match` دقیق روی ETag جاری اجرا می‌شوند. نبود header برابر `428` و اختلاف برابر `412` است. مقایسه و update در یک تراکنش انجام می‌شوند.
- `API-SYS-02` همهٔ زمان‌ها UTC RFC 3339 با `Z` و تا ۶ رقم اعشارند. `Asia/Tehran` برای زمان‌بندی کسب‌وکار و نمایش است. `quiet_start_local` و `quiet_end_local` فقط `HH:mm:ss` محلی‌اند. حدود quiet hours از شروع شامل تا پایان غیرشامل در روز بعد در حالت عبور از نیمه‌شب است. تاریخ تولد `YYYY-MM-DD` میلادی است. مبالغ با نام‌های `*_irr` و JSON integer دقیق نوع `int64` در محدودهٔ `-9223372036854775808..9223372036854775807` مبادله می‌شوند. دامنهٔ غیرمنفی در هر فیلد مشخص است. React مقدار خارج از safe integer را با JSON decoder/encoder بدون گردکردن به `bigint` تبدیل می‌کند. تبدیل به `Number` یا float برای مبلغ مجاز نیست.
- `API-SYS-03` شناسهٔ موجودیت UUIDv7 با الگوی `^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$` است. `Idempotency-Key` یک UUIDv4 مطابق `^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$` است. هر regex با مقایسهٔ ASCII اجرا می‌شود. شماره با تبدیل ارقام فارسی و عربی به ASCII، حذف جداکننده‌های مجاز و `ZWNJ/LRM/RLM/BOM` و تبدیل `09…`، `989…`، `00989…`، `+989…` یا `9…` ده‌رقمی به RFC داخلی `^\+989[0-9]{9}$` نرمال می‌شود. تلفن ثابت و پیشوند غیرمجاز رد می‌شوند. نام `phone_e164` در CRM پذیرای ورودی قابل نرمال‌سازی و در پاسخ همواره canonical است. `recipient_phone` در OTP alias ورودی همان فیلد است.
- `API-SYS-04` صفحه‌بندی keyset با `cursor` اختیاری (توکن AEAD و base64url، حداکثر ۱۰۲۴ نویسه) و `limit` عدد صحیح `1..100` با پیش‌فرض `20` است. ترتیب پایه در هر endpoint همراه شناسهٔ یکتا ثابت است. cursor به مقصد، principal، فیلتر نرمال و آخرین tuple متصل است. cursor نادرست یا تغییر فیلتر `400` می‌دهد. پاسخ `{"data":[],"meta":{"next_cursor":null,"has_more":false}}` شکل صفحهٔ خالی است. `next_cursor` تنها وقتی پر است که `has_more=true`. از `OFFSET` استفاده نمی‌شود.
- `API-SYS-05` هدر `X-Request-Id` می‌تواند UUID با شکل معتبر باشد. در نبود یا عدم اعتبار، ورودی شناسهٔ جدید معتبر می‌سازد و آن را در پاسخ و `trace_id` خطا بازمی‌گرداند. در عملیات محدود، `X-RateLimit-Limit` و `X-RateLimit-Remaining` شمار صحیح پنجره یا ظرفیت فعال و `X-RateLimit-Reset` epoch seconds UTC زمان باز شدن همان محدودیت‌اند. در `429`، `Retry-After` تعداد ثانیه تا امکان تلاش بعد است. در `503` فقط با مهلت قابل محاسبه ارسال می‌شود. زمان reset در OTP دقیقاً برای محدودیت مؤثر گزارش می‌شود، بدون افشای شماره یا وضعیت برنامهٔ دیگر. پاسخ خصوصی، خطا و پاسخ حاوی راز `Cache-Control: no-store` دارند.
- `API-SYS-06` `read` برابر `120/min` به‌ازای principal و عملیات، `write` برابر `30/min`، `preview` برابر `20/min`، `report` برابر `30/min`، `identity` برابر `10/min` به‌ازای IP مورد اعتماد و شناسهٔ ثبت‌شده در صورت وجود، `upload` برابر `6/min` و `webhook` برابر `300/min` به‌ازای حساب/مبدأ معتبر است. `edge` بودجهٔ `1000/s` به‌ازای نمونه و `120/min` برای هر کلید شبکهٔ محدودِ اتصال قابل‌اعتماد در نقطهٔ ورود دارد. `otp-read` سهمیهٔ پیشنهادی `60/min` برای هر برنامه است. `otp-send` جداگانه مطابق `BR-OTP-203` در SPEC-02 و `rps_limit` هر برنامه اعمال می‌شود. پیش‌فرض‌هایی که در SPEC-02 تعیین نشده‌اند تحت `API-ASM-01` برای آزمون پیشنهاد شده‌اند و با پیکربندی تغییر می‌کنند. پاسخ OTP بار پذیرش، کانال Edge و ظرفیت bulk را مستقل نگه می‌دارد.
- `API-SYS-07` در POST تغییردهنده، `Idempotency-Key` اجباری است. scope برابر principal معتبر، method، مسیر کانونی شامل شناسهٔ منبع و کلید است. fingerprint از payload معتبر نرمال‌شده، query مؤثر و شرط‌های مؤثر با HMAC سرور ساخته می‌شود. تطابق در پنجرهٔ `24 h` همان عملیات و شناسهٔ نتیجه را برمی‌گرداند. کلید یکسان با fingerprint دیگر `409` است. اگر مالک اولیه در حال ثبت باشد، `409` با `Retry-After` قابل تلاش مجدد با همان کلید است. replay مجاز بعد از احراز هویت و قبل از guard نسخهٔ تغییرکرده بررسی می‌شود. OTP طبق `BR-OTP-201` از رجیستری اختصاصی و DLR از کلید رخداد `BR-SYS-201` استفاده می‌کند. در Core، دو نشانگر فقط‌افزودنی با `audit_logs.operation_key` کلیددار ثبت می‌شوند: نشانگر عمل از scope و کلید، و نشانگر تطابق از همان هویت و fingerprint. اثر، نشانگرها و meta حداقلی نتیجه در همان commit ثبت می‌شوند. meta فقط کد، شناسه و نسخهٔ نتیجه را نگه می‌دارد. پاسخ عادی در replay پس از کنترل مجوز از نمای جاری همان منبع قابل بازسازی است. کلید مصرف‌شدهٔ عملیات رازدار بعد از اتمام مهلت بازنمایی، عملیات دوباره اجرا نمی‌کند. POST صرفاً خواندنی از این شرط استثناست.
- `API-SYS-08` OTP دقیقاً از `redis-otp` با `noeviction`، `otp:idem:{app}:{key_hmac}`، `otp:sealed:{dispatch_id}`، `otp:cd:{app}:{purpose}:{phone_hmac}`، `otp:hour:{phone_hmac}`، `otp:day:{phone_hmac}`، overrideهای `otp:hour:app:{app}:{phone_hmac}` و `otp:day:app:{app}:{phone_hmac}`، `otp:rps:{app}` و `otp:cb:{provider_id}` استفاده می‌کند. اعتبار hash تکرارپذیری `24 h`، سقف رزرو `30 s`، پنجره‌ها `3600/86400 s` لغزان و TTL bucket برابر `2 s` است. بازپخش معتبر بدون کاهش سهمیهٔ ارسال برمی‌گردد. Redis OTP یا commit نامطمئن، پذیرش تازه را متوقف می‌کند. ثبت راز پوشش‌شده و مرجع DB طبق `SPEC-02` انجام می‌شود. `redis-edge` با `allkeys-lru` و `sl:{short_code}`، سقف TTL `60 s` دارد. این مقدار و پیش‌فرض‌های حجم و retention `SPEC-02` بنا بر رأی سرپرست، مبنای قابل تنظیم MVP هستند.
- `API-SYS-09` کاربردهای مدیریت در سطح نقش‌های ثابت `PLATFORM_ADMIN`، `CAMPAIGN_MANAGER`، `CRM_OCR_OPERATOR` و `ANALYST` کنترل می‌شوند. مقادیر حساس در TLS انتقال و در محل مطابق کلاس `SPEC-02` محافظت می‌شوند. درخواست OTP، عکس، شمارهٔ کامل، JWT، کوکی، کلید و credential در لاگ یا trace ثبت نمی‌شوند. SDK کلید idempotency یک اقدام جدید را یک‌بار می‌سازد و در retry همان مقدار را می‌فرستد. سرویس OTP بدون دسترسی زبان‌مندی به CRM کار می‌کند.

## 2. قرارداد خطای استاندارد

تمام پاسخ‌های `4xx/5xx` دارای `Content-Type: application/problem+json` هستند. `HEAD` مانند HTTP استاندارد بدنه ندارد و همان status و headerهای لازم معادل GET را دارد. `type` دقیقاً از کاتالوگ ساخته می‌شود. `instance` یک شناسهٔ رخداد غیرحساس به شکل `urn:request:<trace_id>` است. `status` با HTTP یکسان است. `detail` و `errors[].reason` محصول متن‌های بازبینی‌شدهٔ سرور هستند. بدنهٔ خطا هرگز OTP خوانا، API secret، JWT، دادهٔ خام ورودی، stack trace یا خطای SQL خام را منعکس نمی‌کند. مسیر خطای فیلدها JSON Pointer است. [RFC 7807](https://www.rfc-editor.org/rfc/rfc7807)

```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "type": "object",
  "additionalProperties": false,
  "required": ["type", "title", "status", "detail", "instance", "error_code", "trace_id"],
  "properties": {
    "type": {"type": "string", "format": "uri"},
    "title": {"type": "string", "minLength": 1, "maxLength": 120},
    "status": {"type": "integer", "minimum": 400, "maximum": 599},
    "detail": {"type": "string", "minLength": 1, "maxLength": 512},
    "instance": {"type": "string", "format": "uri", "pattern": "^urn:request:"},
    "error_code": {"type": "string", "pattern": "^ERR-(AUTH|CRM|CMP|SMS|OTP|LNK|OCR|SYS)-[0-9]{3}$"},
    "trace_id": {"type": "string", "format": "uuid"},
    "errors": {
      "type": "array", "minItems": 1, "maxItems": 50,
      "items": {
        "type": "object", "additionalProperties": false,
        "required": ["field", "reason", "code"],
        "properties": {
          "field": {"type": "string", "maxLength": 256, "pattern": "^/"},
          "reason": {"type": "string", "minLength": 1, "maxLength": 240},
          "code": {"type": "string", "pattern": "^[A-Z][A-Z0-9_]{0,63}$"}
        }
      }
    }
  }
}
```

نمونهٔ پاسخ `409 Conflict` برای کلید تکرارپذیری بازاستفاده‌شده با payload متفاوت.

```json
{
  "type": "urn:crm:problem:sys:002",
  "title": "Idempotency Conflict",
  "status": 409,
  "detail": "کلید تکرارپذیری با درخواست دیگری ثبت شده است.",
  "instance": "urn:request:7c38cddc-dbab-4f66-8bf5-f2211c6f0038",
  "error_code": "ERR-SYS-002",
  "trace_id": "7c38cddc-dbab-4f66-8bf5-f2211c6f0038"
}
```

## 3. قرارداد عملیات بر اساس ماژول

در جدول هر عملیات `Y` یعنی الزامی، `N` یعنی اختیاری، و `C` یعنی مشروط به قاعدهٔ همان سطر. نام DTO کنار پاسخ و نمونهٔ کامل آن، کلیدهای مجاز را مشخص می‌کند. در پاسخ، کلیدهای نمایش‌داده‌شده اجباری هستند و فیلد nullable به‌صورت `null` می‌آید، مگر شرط ویژهٔ صدور credential. قواعد مشترک فیلدهای تکرارشونده در جدول DTO همان ماژول وجود دارند. نمونه‌ها دادهٔ ساختگی دارند. headerهای استاندارد بخش ۱ برای همهٔ endpointهای مناسب لازم‌اند.

### A. احراز هویت و نقش‌های مدیریتی

`API-ASM-02` پیشنهاد احراز هویت انسانی، OIDC authorization code همراه PKCE S256 و صادرکنندهٔ سازمانی است. کلاینت state و nonce را هنگام callback با تراکنش مرورگر بررسی می‌کند. Core کد را در backchannel سازمانی با PKCE و redirect ثبت‌شده مبادله می‌کند، امضا، `iss`، `aud` و مهلت را بررسی و هویت را با `admin_users.identity_issuer/identity_subject` و نقش فعال تطبیق می‌دهد. پیش‌فرض پیشنهادی access token برابر `900 s` و refresh session برابر `8 h` است. `refresh` کوکی `__Host-admin_refresh` با `Secure; HttpOnly; SameSite=Strict; Path=/` دارد. عملیات مرورگر از Origin allowlist و اثبات CSRF مطابق header لازم در جدول استفاده می‌کنند. Access JWT آن‌قدر معتبر است که هم امضا و زمان معتبر باشند و هم نقش و هویت هنوز فعال باشند.

#### `POST /api/v1/auth/login`

`API-AUTH-01` · مرجع `admin_users` و `ACT-01` تا `ACT-04`

- **Auth/RBAC** خصوصی، code سازمانی و Origin مجاز.
- **Rate limit** `identity`، طبق بخش ۱
- **Idempotency** الزامی با UUIDv4.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `code` | string | Y | کد OIDC تک‌مصرف، ۱ تا ۲۰۴۸ نویسه |
| `code_verifier` | string | Y | ۴۳ تا ۱۲۸ نویسه از `[A-Za-z0-9._~-]` با PKCE S256 |
| `redirect_uri` | string/uri | Y | HTTPS خصوصی و تطابق دقیق با allowlist ثبت‌شده |
| `Origin` | header | Y | مبدأ دقیق پنل، از request به IdP ارسال نمی‌شود |

```json
{
  "code": "oidc-example-code",
  "code_verifier": "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx",
  "redirect_uri": "https://admin.example.invalid/auth/callback"
}
```

در ورود، `Set-Cookie` هم کوکی محرمانهٔ `__Host-admin_refresh` و هم `__Host-admin_csrf` قابل خواندن در JS همان Origin با `Secure; SameSite=Strict; Path=/` را تنظیم می‌کند. مقدار CSRF به نشست مرتبط است و در refresh به header تبدیل می‌شود. برای ورود پیش از شناسایی principal، scope رسید HMAC کد و verifier، Origin معتبر و redirect مجاز است. receipt تکرار همان کلید فقط با تطابق این زمینه و پاسخ کوتاه‌عمر رمز‌شده تا ۶۰ ثانیه قابل بازنمایی است. پس از این مهلت، کلید مصرف‌شده عملیات را دوباره اجرا نمی‌کند و کاربر جریان ورود تازه را طی می‌کند.

**`200 OK`** `AdminSession` همراه `Set-Cookie` و `Cache-Control: no-store`.

```json
{
  "access_token": "eyJhbGciOiJSUzI1NiJ9.eyJzdWIiOiJleGFtcGxlIn0.ZHVtbXk",
  "token_type": "Bearer",
  "expires_in": 900,
  "user": {
    "admin_user_id": "0193a7b0-1000-7000-8000-000000000001",
    "display_name": "اپراتور نمونه",
    "roles": [
      "PLATFORM_ADMIN"
    ],
    "is_active": true
  }
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-AUTH-003`، `ERR-AUTH-002`، `ERR-SYS-002`، `ERR-SYS-003`

#### `POST /api/v1/auth/refresh`

`API-AUTH-02` · مرجع `admin_users` و `audit_logs`

- **Auth/RBAC** کوکی چرخشی، Origin مجاز و CSRF هم‌جلسه.
- **Rate limit** `identity`، طبق بخش ۱
- **Idempotency** الزامی با UUIDv4.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `Cookie` | header | Y | شامل `__Host-admin_refresh` مربوط به نشست معتبر، با کوکی CSRF هم‌نشست |
| `X-CSRF-Token` | header | Y | رشتهٔ base64url حداقل ۳۲ بایت تصادفی، وابسته به نشست، از کوکی CSRF جداگانهٔ same-origin |
| `Origin` | header | Y | تطابق دقیق مبدأ پنل |

بدنه ندارد.

کوکی refresh و CSRF در header چرخانده می‌شوند. receipt تکرار کلید با احراز همان زمینه و پاسخ کوتاه‌عمر رمز‌شده تا ۶۰ ثانیه قابل بازنمایی است. پس از این مهلت، کلید مصرف‌شده عملیات را دوباره اجرا نمی‌کند و کاربر جریان ورود تازه را طی می‌کند. چرخش refresh اتمیک و نسل قبلی پس از صدور نسل جدید باطل می‌شود. replay با همان کلید فقط به receipt گذرای همان نسل دسترسی دارد.

**`200 OK`** `AdminSession` همراه `Set-Cookie` چرخیده.

```json
{
  "access_token": "eyJhbGciOiJSUzI1NiJ9.eyJzdWIiOiJleGFtcGxlIn0.ZHVtbXk",
  "token_type": "Bearer",
  "expires_in": 900,
  "user": {
    "admin_user_id": "0193a7b0-1000-7000-8000-000000000001",
    "display_name": "اپراتور نمونه",
    "roles": [
      "PLATFORM_ADMIN"
    ],
    "is_active": true
  }
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-AUTH-004`، `ERR-AUTH-002`، `ERR-SYS-002`، `ERR-SYS-003`

#### `GET /api/v1/auth/me`

`API-AUTH-03` · مرجع `admin_users`

- **Auth/RBAC** Bearer JWT، نقش یکی از نقش‌های فعال سازمان
- **Rate limit** `read`، طبق بخش ۱
- **Idempotency** ندارد، خواندنی.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `Authorization` | header | Y | JWT سازمانی با نقش فعال |

بدنه ندارد.

**`200 OK`** `AdminUser`

```json
{
  "admin_user_id": "0193a7b0-1000-7000-8000-000000000001",
  "display_name": "اپراتور نمونه",
  "roles": [
    "PLATFORM_ADMIN"
  ],
  "is_active": true
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`

### B. مخاطبان، ویژگی سفارشی و بخش‌بندی

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `phone_e164` | string | در ایجاد Y | پس از تبدیل، regex بخش ۱، شمارهٔ حذف نرم همچنان رزرو است. |
| `first_name` / `last_name` | string or null | N | پس از trim، در صورت وجود ۱ تا ۱۰۰ نویسه. |
| `gender` | enum | N | `MALE`، `FEMALE`، `OTHER`، `UNKNOWN`. پیش‌فرض `UNKNOWN`. |
| `birth_date` | string/date or null | N | میلادی و بدون تاریخ آینده. |
| `birth_year` | integer or null | N | `1..9999` و در حضور تاریخ کامل برابر سال آن. |
| `age_recorded_at` | string/date-time or null | C | تنها برای سال برآوردی با `birth_year` موجود و `birth_date=null`. ستون سن ثابت وجود ندارد و درخواست حاوی `age` رد می‌شود. |
| `province_id` / `city_id` | integer or null | N | اولی `1..32767`، دومی `1..2147483647`. شهر پر نیازمند تطابق با استان معتبر است. |
| `custom_attributes` | object | N | پیش‌فرض `{}`. کلید رجیستری فعال، نوع و گزینهٔ معتبر. `STRING_ARRAY` فقط رشته، `DATE` رشتهٔ میلادی، `NUMBER` عدد JSON، `ENUM` عضو فهرست. حذف کلید با حذف از شیء جایگزین کامل. مقدار JSON null برای ویژگی رد می‌شود. |
| `opt_out_marketing` / `telecom_blacklisted` | boolean | پاسخ | سیگنال‌های جدا. ویرایش مستقیم از DTO مخاطب ممکن نیست. |
| `opt_out_at` / `telecom_blacklisted_at` | UTC or null | پاسخ | همبسته با وضعیت پرچم همان داده. |
| `source_type` / `source_batch_id` | enum / UUIDv7 or null | پاسخ | مقادیر `MANUAL`، `CSV_IMPORT`، `IMAGE_OCR` و `API` مطابق منشأ واقعی. Core هنگام ایجاد پنلی `MANUAL` و بدون batch ثبت می‌کند. |
| `row_version` / `created_at` / `updated_at` | int64 / UTC / UTC | پاسخ | نسخهٔ مثبت و زمان‌های تغییر. ETag مشتق از نسخه است. |

**Filter AST v1** بر اساس `BR-CRM-203` از اشیای بسته تشکیل می‌شود. شاخه `{"op":"AND","children":[...]}` یا `OR` یک تا ۲۰ فرزند دارد و `NOT` دقیقاً یک فرزند دارد. برگ `{"field":"gender","operator":"EQ","value":"FEMALE"}` است. `EQ/NE/IN` برای enum، رشته و مقادیر مرجع نوع‌دار، `GT/GTE/LT/LTE` برای عدد/تاریخ، `CONTAINS` برای عضویت نوع `STRING_ARRAY` و `EXISTS` با مقدار boolean برای حضور تعریف می‌شوند. `IN` ۱ تا ۱۰۰ مقدار هم‌نوع دارد. فیلدهای پایه `gender`، `birth_date`، `birth_year`، `province_id`، `city_id` و `computed_age` و فیلدهای `custom.<attribute_key>` فعال و filterable هستند. `computed_age` از تاریخ مرجع تهران محاسبه می‌شود. برای predicate نسخهٔ ۱، بردار `{"predicate":"clicked_campaign","campaign_id":"0193a7b0-1000-7000-8000-000000000004"}` کلیک انسانی first-party و `not_sent_sms_in_last_days` با `days` عدد `1..365` سابقهٔ ارسال را بررسی می‌کند. مقدار مفقود در مقایسه‌ها نتیجهٔ false دارد. `NOT` پس از همین ارزیابی بولی اعمال می‌شود. حداکثر عمق ۸ و ۱۰۰ گره، پیش‌فرض پیشنهادی `API-ASM-03` است. SQL از ستون و عملگر allowlist و مقدار bindشده ساخته می‌شود.

`Segment` کلیدهای `segment_id`، `name`، `filter_ast`، `ast_schema_version`، `segment_version`، `last_preview_stats`، `last_preview_at`، `created_at` و `updated_at` را برمی‌گرداند. stats یا null است یا شیء پنج‌فیلدی `segment_version/matched_count/opted_out_count/known_blacklisted_count/reachable_count` با شمار غیرمنفی. aliasهای پاسخ پیش‌نمایش مستقیم در API طبق جدول عملیات به نام‌های داده‌ای نگاشت می‌شوند. preview مستقیم بدون اثر روی یک قطعهٔ ذخیره‌شده اجرا می‌شود.

#### `POST /api/v1/custom-attributes`

`API-CRM-01` · مرجع `custom_attribute_definitions` · `BR-CRM-202`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN`
- **Rate limit** `write`، طبق بخش ۱
- **Idempotency** الزامی با UUIDv4.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `attribute_key` | string | Y | `^[a-z][a-z0-9_]{0,63}$`، تغییرناپذیر |
| `display_label_fa` | string | Y | trim، ۱ تا ۱۲۰ |
| `data_type` | enum | Y | STRING، NUMBER، BOOLEAN، DATE، ENUM، STRING_ARRAY |
| `enum_options` | array<string> or null | C | برای ENUM غیرخالی، رشتهٔ‌ یکتا، برای نوع دیگر null یا غایب |
| `is_filterable` | boolean | N | پیش‌فرض false |
| `is_active` | boolean | N | پیش‌فرض true |

```json
{
  "attribute_key": "loyalty_tier",
  "display_label_fa": "ردهٔ وفاداری",
  "data_type": "ENUM",
  "enum_options": [
    "GOLD",
    "SILVER"
  ],
  "is_filterable": true
}
```

**`201 Created`** `CustomAttribute` پاسخ `ETag` جاری دارد.

```json
{
  "attribute_key": "loyalty_tier",
  "display_label_fa": "ردهٔ وفاداری",
  "data_type": "ENUM",
  "enum_options": [
    "GOLD",
    "SILVER"
  ],
  "is_filterable": true,
  "is_active": true,
  "definition_version": 1,
  "created_at": "2026-12-15T09:00:00Z",
  "updated_at": "2026-12-15T09:00:00Z"
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-002`، `ERR-SYS-003`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-CRM-001`

#### `GET /api/v1/custom-attributes`

`API-CRM-02` · مرجع `custom_attribute_definitions`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CAMPAIGN_MANAGER` یا `CRM_OCR_OPERATOR`
- **Rate limit** `read`، طبق بخش ۱
- **Idempotency** ندارد، خواندنی.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `cursor` | string | N | توکن پیوستگی همان فیلتر و مرتب‌سازی |
| `limit` | integer | N | ۱ تا ۱۰۰، پیش‌فرض ۲۰ |
| `is_active` | boolean | N | غایب یعنی بدون فیلتر |



`?is_active=true&limit=20`، ترتیب `attribute_key ASC`.

**`200 OK`** `Page<CustomAttribute>`

```json
{
  "data": [
    {
      "attribute_key": "loyalty_tier",
      "display_label_fa": "ردهٔ وفاداری",
      "data_type": "ENUM",
      "enum_options": [
        "GOLD",
        "SILVER"
      ],
      "is_filterable": true,
      "is_active": true,
      "definition_version": 1,
      "created_at": "2026-12-15T09:00:00Z",
      "updated_at": "2026-12-15T09:00:00Z"
    }
  ],
  "meta": {
    "next_cursor": null,
    "has_more": false
  }
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`

#### `PATCH /api/v1/custom-attributes/{attribute_key}`

`API-CRM-03` · مرجع `custom_attribute_definitions` · `BR-CRM-202`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN`
- **Rate limit** `write`، طبق بخش ۱
- **Idempotency** اثر با `If-Match` و compare-and-swap کنترل می‌شود.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `attribute_key` | string | Y | مسیر و regex همان کلید رجیستری |
| `If-Match` | header | Y | ETag جاری، مقایسهٔ دقیق با نسخهٔ ذخیره‌شده |
| `display_label_fa` | string | N | trim، ۱ تا ۱۲۰ |
| `data_type` | enum | N | فقط پیش از اولین مصرف. |
| `enum_options` | array<string> or null | N | پس از مصرف، گزینه‌های قبلی حذف نمی‌شوند. |
| `is_filterable` | boolean | N | پیش‌فرض false |
| `is_active` | boolean | N | پیش‌فرض true |

```json
{
  "is_active": false
}
```

حداقل یک تغییر. فیلترهای قبلی به‌صورت تاریخی خواندنی می‌مانند ولی guard رجیستری روی اجرای تازه اعمال می‌شود.

**`200 OK`** `CustomAttribute` پاسخ `ETag` جاری دارد.

```json
{
  "attribute_key": "loyalty_tier",
  "display_label_fa": "ردهٔ وفاداری",
  "data_type": "ENUM",
  "enum_options": [
    "GOLD",
    "SILVER"
  ],
  "is_filterable": true,
  "is_active": false,
  "definition_version": 2,
  "created_at": "2026-12-15T09:00:00Z",
  "updated_at": "2026-12-15T09:15:00Z"
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-004`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-007`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-CRM-002`، `ERR-CRM-003`

#### `POST /api/v1/contacts`

`API-CRM-04` · مرجع `contacts` · `BR-CRM-201/202`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CRM_OCR_OPERATOR`
- **Rate limit** `write`، طبق بخش ۱
- **Idempotency** الزامی با UUIDv4.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `phone_e164` | string | Y | شماره مطابق قاعدهٔ نرمال‌سازی بخش ۱ |
| `first_name, last_name` | string or null | N | هر نام ۱ تا ۱۰۰ نویسه پس از trim |
| `gender` | enum | N | contact_gender، پیش‌فرض UNKNOWN |
| `birth_date, birth_year, age_recorded_at` | date, integer, UTC or null | N | سازگاری تقویم و منشأ برآورد مطابق DTO |
| `province_id, city_id` | integer or null | N | تطابق جغرافیای کاننیکال و FK مرکب |
| `custom_attributes` | object | N | شیء مقید به رجیستری |

```json
{
  "phone_e164": "۰۹۱۲۰۰۰۱۲۳۴",
  "first_name": "نگار",
  "gender": "FEMALE",
  "birth_date": "1992-06-01",
  "birth_year": 1992,
  "province_id": 8,
  "city_id": 801,
  "custom_attributes": {
    "loyalty_tier": "GOLD"
  }
}
```

**`201 Created`** `Contact` پاسخ `ETag` جاری دارد.

```json
{
  "contact_id": "0193a7b0-1000-7000-8000-000000000002",
  "phone_e164": "+989120001234",
  "first_name": "نگار",
  "last_name": null,
  "gender": "FEMALE",
  "birth_date": "1992-06-01",
  "birth_year": 1992,
  "age_recorded_at": null,
  "province_id": 8,
  "city_id": 801,
  "opt_out_marketing": false,
  "opt_out_at": null,
  "telecom_blacklisted": false,
  "telecom_blacklisted_at": null,
  "source_type": "MANUAL",
  "source_batch_id": null,
  "custom_attributes": {
    "loyalty_tier": "GOLD"
  },
  "row_version": 1,
  "created_at": "2026-12-15T09:00:00Z",
  "updated_at": "2026-12-15T09:00:00Z"
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-002`، `ERR-SYS-003`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-CRM-004`، `ERR-CRM-003`

#### `GET /api/v1/contacts`

`API-CRM-05` · مرجع `contacts`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CRM_OCR_OPERATOR`
- **Rate limit** `read`، طبق بخش ۱
- **Idempotency** ندارد، خواندنی.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `cursor` | string | N | توکن پیوستگی همان فیلتر و مرتب‌سازی |
| `limit` | integer | N | ۱ تا ۱۰۰، پیش‌فرض ۲۰ |
| `province_id, city_id` | integer | N | فیلتر شناسهٔ canonical و جفت معتبر |
| `gender` | enum | N | contact_gender |
| `opt_out_marketing` | boolean | N | true یا false |



`?province_id=8&gender=FEMALE&limit=20`، ترتیب `(created_at DESC, contact_id DESC)`. ردیف حذف نرم‌شده در نتیجه نیست.

**`200 OK`** `Page<Contact>`

```json
{
  "data": [
    {
      "contact_id": "0193a7b0-1000-7000-8000-000000000002",
      "phone_e164": "+989120001234",
      "first_name": "نگار",
      "last_name": null,
      "gender": "FEMALE",
      "birth_date": "1992-06-01",
      "birth_year": 1992,
      "age_recorded_at": null,
      "province_id": 8,
      "city_id": 801,
      "opt_out_marketing": false,
      "opt_out_at": null,
      "telecom_blacklisted": false,
      "telecom_blacklisted_at": null,
      "source_type": "MANUAL",
      "source_batch_id": null,
      "custom_attributes": {
        "loyalty_tier": "GOLD"
      },
      "row_version": 1,
      "created_at": "2026-12-15T09:00:00Z",
      "updated_at": "2026-12-15T09:00:00Z"
    }
  ],
  "meta": {
    "next_cursor": null,
    "has_more": false
  }
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-CRM-003`

#### `GET /api/v1/contacts/{contact_id}`

`API-CRM-06` · مرجع `contacts`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CRM_OCR_OPERATOR`
- **Rate limit** `read`، طبق بخش ۱
- **Idempotency** ندارد، خواندنی.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `contact_id` | string/uuidv7 | Y | شناسهٔ path با الگوی بخش ۱ |

بدنه ندارد.

**`200 OK`** `Contact` پاسخ `ETag` جاری دارد.

```json
{
  "contact_id": "0193a7b0-1000-7000-8000-000000000002",
  "phone_e164": "+989120001234",
  "first_name": "نگار",
  "last_name": null,
  "gender": "FEMALE",
  "birth_date": "1992-06-01",
  "birth_year": 1992,
  "age_recorded_at": null,
  "province_id": 8,
  "city_id": 801,
  "opt_out_marketing": false,
  "opt_out_at": null,
  "telecom_blacklisted": false,
  "telecom_blacklisted_at": null,
  "source_type": "MANUAL",
  "source_batch_id": null,
  "custom_attributes": {
    "loyalty_tier": "GOLD"
  },
  "row_version": 1,
  "created_at": "2026-12-15T09:00:00Z",
  "updated_at": "2026-12-15T09:00:00Z"
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-CRM-005`

#### `PATCH /api/v1/contacts/{contact_id}`

`API-CRM-07` · مرجع `contacts` · `BR-CRM-201/202`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CRM_OCR_OPERATOR`
- **Rate limit** `write`، طبق بخش ۱
- **Idempotency** اثر با `If-Match` و compare-and-swap کنترل می‌شود.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `contact_id` | string/uuidv7 | Y | شناسهٔ path با الگوی بخش ۱ |
| `If-Match` | header | Y | ETag جاری، مقایسهٔ دقیق با نسخهٔ ذخیره‌شده |
| `phone_e164` | string | N | شماره مطابق قاعدهٔ نرمال‌سازی بخش ۱ |
| `first_name, last_name` | string or null | N | هر نام ۱ تا ۱۰۰ نویسه پس از trim |
| `gender` | enum | N | contact_gender، پیش‌فرض UNKNOWN |
| `birth_date, birth_year, age_recorded_at` | date, integer, UTC or null | N | سازگاری تقویم و منشأ برآورد مطابق DTO |
| `province_id, city_id` | integer or null | N | تطابق جغرافیای کاننیکال و FK مرکب |
| `custom_attributes` | object | N | شیء مقید به رجیستری |

```json
{
  "last_name": "نمونه"
}
```

حداقل یک فیلد. تغییر شماره نیازمند ممیزی و یکتایی پس از نرمال‌سازی است. snapshot منتشرشده تغییر نمی‌کند. وضعیت رضایت و blacklist از payload خوانده نمی‌شوند.

**`200 OK`** `Contact` پاسخ `ETag` جاری دارد.

```json
{
  "contact_id": "0193a7b0-1000-7000-8000-000000000002",
  "phone_e164": "+989120001234",
  "first_name": "نگار",
  "last_name": "نمونه",
  "gender": "FEMALE",
  "birth_date": "1992-06-01",
  "birth_year": 1992,
  "age_recorded_at": null,
  "province_id": 8,
  "city_id": 801,
  "opt_out_marketing": false,
  "opt_out_at": null,
  "telecom_blacklisted": false,
  "telecom_blacklisted_at": null,
  "source_type": "MANUAL",
  "source_batch_id": null,
  "custom_attributes": {
    "loyalty_tier": "GOLD"
  },
  "row_version": 2,
  "created_at": "2026-12-15T09:00:00Z",
  "updated_at": "2026-12-15T09:15:00Z"
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-004`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-007`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-CRM-003`، `ERR-CRM-004`، `ERR-CRM-005`

#### `POST /api/v1/contacts/{contact_id}/opt-out`

`API-CRM-08` · مرجع `contacts`، `consent_audit_logs` · `BR-CRM-204`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CRM_OCR_OPERATOR`
- **Rate limit** `write`، طبق بخش ۱
- **Idempotency** الزامی با UUIDv4.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `contact_id` | string/uuidv7 | Y | شناسهٔ path با الگوی بخش ۱ |

```json
{}
```

سرور `event_type=OPT_OUT`، `source=ADMIN` و زمان معتبر ثبت می‌کند. append رخداد و بروزرسانی مخاطب اتمیک‌اند. تکرار کلید رخداد تازه نمی‌نویسد. وضعیت تبلیغاتی بر واجدشرایط‌بودن OTP هیچ اثری ندارد.

**`200 OK`** `ConsentReceipt`

```json
{
  "contact_id": "0193a7b0-1000-7000-8000-000000000002",
  "consent_event_id": "0193a7b0-1000-7000-8000-000000000016",
  "opt_out_marketing": true,
  "opt_out_at": "2026-12-15T09:00:00Z"
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-002`، `ERR-SYS-003`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-CRM-005`

#### `POST /api/v1/segments/preview`

`API-CRM-09` · مرجع `segments`، `contacts` · `BR-CRM-203`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CAMPAIGN_MANAGER` یا `CRM_OCR_OPERATOR`
- **Rate limit** `preview`، طبق بخش ۱
- **Idempotency** ندارد، خواندنی.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `filter_ast` | object | Y | قواعد Filter AST v1 |
| `ast_schema_version` | integer | N | فقط 1، پیش‌فرض 1 |

```json
{
  "filter_ast": {
    "op": "AND",
    "children": [
      {
        "field": "gender",
        "operator": "EQ",
        "value": "FEMALE"
      },
      {
        "field": "custom.loyalty_tier",
        "operator": "EQ",
        "value": "GOLD"
      }
    ]
  },
  "ast_schema_version": 1
}
```

شمار opted_out از matched کم می‌شود. blacklist روی بقیه برای reachable به‌شکل محافظه‌کارانه کسر می‌شود و به معنی سیاست فوراً مسدودکنندهٔ کمپین نیست. `known_blacklisted_count` برای همین جمعیت پس از opt-out است و دوباره‌شماری ندارد. `matched_total↔matched_count`، `opted_out_excluded↔opted_out_count` و `reachable_estimate↔reachable_count` alias پاسخ هستند.

**`200 OK`** `SegmentPreview`

```json
{
  "matched_total": 120,
  "opted_out_excluded": 10,
  "known_blacklisted_count": 4,
  "reachable_estimate": 106
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-CRM-006`

#### `POST /api/v1/segments`

`API-CRM-10` · مرجع `segments` · `BR-CRM-203`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CAMPAIGN_MANAGER` یا `CRM_OCR_OPERATOR`
- **Rate limit** `write`، طبق بخش ۱
- **Idempotency** الزامی با UUIDv4.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `name` | string | Y | trim، ۱ تا ۱۲۰ نویسه |
| `filter_ast` | object | Y | Filter AST v1 |
| `ast_schema_version` | integer | N | فقط 1، پیش‌فرض 1 |

```json
{
  "name": "مخاطبان وفادار",
  "filter_ast": {
    "op": "AND",
    "children": [
      {
        "field": "gender",
        "operator": "EQ",
        "value": "FEMALE"
      },
      {
        "field": "custom.loyalty_tier",
        "operator": "EQ",
        "value": "GOLD"
      }
    ]
  },
  "ast_schema_version": 1
}
```

**`201 Created`** `Segment` پاسخ `ETag` جاری دارد.

```json
{
  "segment_id": "0193a7b0-1000-7000-8000-000000000003",
  "name": "مخاطبان وفادار",
  "filter_ast": {
    "op": "AND",
    "children": [
      {
        "field": "gender",
        "operator": "EQ",
        "value": "FEMALE"
      },
      {
        "field": "custom.loyalty_tier",
        "operator": "EQ",
        "value": "GOLD"
      }
    ]
  },
  "ast_schema_version": 1,
  "segment_version": 1,
  "last_preview_stats": null,
  "last_preview_at": null,
  "created_at": "2026-12-15T09:00:00Z",
  "updated_at": "2026-12-15T09:00:00Z"
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-002`، `ERR-SYS-003`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-CRM-006`

#### `GET /api/v1/segments`

`API-CRM-11` · مرجع `segments`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CAMPAIGN_MANAGER` یا `CRM_OCR_OPERATOR`
- **Rate limit** `read`، طبق بخش ۱
- **Idempotency** ندارد، خواندنی.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `cursor` | string | N | توکن پیوستگی همان فیلتر و مرتب‌سازی |
| `limit` | integer | N | ۱ تا ۱۰۰، پیش‌فرض ۲۰ |



`?limit=20`، ترتیب `(updated_at DESC, segment_id DESC)`.

**`200 OK`** `Page<Segment>`

```json
{
  "data": [
    {
      "segment_id": "0193a7b0-1000-7000-8000-000000000003",
      "name": "مخاطبان وفادار",
      "filter_ast": {
        "op": "AND",
        "children": [
          {
            "field": "gender",
            "operator": "EQ",
            "value": "FEMALE"
          },
          {
            "field": "custom.loyalty_tier",
            "operator": "EQ",
            "value": "GOLD"
          }
        ]
      },
      "ast_schema_version": 1,
      "segment_version": 1,
      "last_preview_stats": null,
      "last_preview_at": null,
      "created_at": "2026-12-15T09:00:00Z",
      "updated_at": "2026-12-15T09:00:00Z"
    }
  ],
  "meta": {
    "next_cursor": null,
    "has_more": false
  }
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`

#### `PATCH /api/v1/segments/{segment_id}`

`API-CRM-12` · مرجع `segments` · `BR-CRM-203`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CAMPAIGN_MANAGER` یا `CRM_OCR_OPERATOR`
- **Rate limit** `write`، طبق بخش ۱
- **Idempotency** اثر با `If-Match` و compare-and-swap کنترل می‌شود.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `segment_id` | string/uuidv7 | Y | شناسهٔ path با الگوی بخش ۱ |
| `If-Match` | header | Y | ETag جاری، مقایسهٔ دقیق با نسخهٔ ذخیره‌شده |
| `name` | string | N | trim، ۱ تا ۱۲۰ نویسه |
| `filter_ast` | object | N | Filter AST v1 |
| `ast_schema_version` | integer | N | فقط 1، پیش‌فرض 1 |

```json
{
  "filter_ast": {
    "field": "gender",
    "operator": "EQ",
    "value": "FEMALE"
  }
}
```

حداقل یک تغییر. تغییر AST نسخهٔ بخش را افزایش می‌دهد و آمار پیش‌نمایش قبلی را null می‌کند. snapshot کمپین ثابت است.

**`200 OK`** `Segment` پاسخ `ETag` جاری دارد.

```json
{
  "segment_id": "0193a7b0-1000-7000-8000-000000000003",
  "name": "مخاطبان وفادار",
  "filter_ast": {
    "field": "gender",
    "operator": "EQ",
    "value": "FEMALE"
  },
  "ast_schema_version": 1,
  "segment_version": 2,
  "last_preview_stats": null,
  "last_preview_at": null,
  "created_at": "2026-12-15T09:00:00Z",
  "updated_at": "2026-12-15T09:15:00Z"
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-004`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-007`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-CRM-006`، `ERR-CRM-007`

### C. کمپین، محاسبهٔ قطعه، هزینه و ارائه‌دهندگان

`Campaign` فیلدهای ارادهٔ کاربر `campaign_id/segment_id/name/message_template/opt_out_suffix/landing_url/utm_config/provider_id/line_id/line_type/timezone/quiet_start_local/quiet_end_local/budget_cap_irr`، وضعیت و نسخه `status/row_version/created_at/updated_at/scheduled_at/next_run_at/pause_reason` و متادیتای آماده‌سازی `snapshot_revision/snapshot_at/snapshot_recipient_count/snapshot_part_count/estimated_cost_irr/segment_version/approval_revision/approval_mode/approved_at/projection_ready_at` را برمی‌گرداند. کلیدها اجباری و مقدار قبل از تحقق رویداد `null` است. `snapshot_revision` از صفر شروع می‌شود. وضعیت دقیقاً `CampaignStatus` در `SPEC-02` است. `pause_reason` فقط در `PAUSED` یکی از `QUIET_HOURS`، `MANUAL` یا `OPERATIONAL` است. `approval_mode` یکی از `STANDARD` یا `WITH_OVERRIDE` است، اما حالت override تا تصمیم `API-OQ-03` در این رابط فعال نیست.

`UtmConfig` شیء بسته با `utm_campaign` و `utm_content` اختیاری است. مقادیر، slug سطح کمپین از رجیستری مجاز و با الگوی `^[A-Za-z0-9._-]{1,80}$` هستند. `utm_source=sms` و `utm_medium=campaign` فقط در سرور تنظیم می‌شوند. مقصد HTTPS تا ۲۰۴۸ بایت با host/path و query مجاز سازمان بررسی می‌شود. PII، شناسهٔ فردی و مقصد ورودی از Edge ممنوع است. `message_template` UTF-8 غیرخالی تا ۴۰۹۶ بایت، فقط placeholder پایه یا custom فعال تأییدشده با fallback و در صورت داشتن لینک یک `{{short_link}}` دارد. `opt_out_suffix` از سیاست خط معتبر و به‌عنوان بخش آخر متن نهایی اعمال می‌شود. تغییر الگو پیش از release، برآورد و مجوز قبلی را نامعتبر می‌کند.

چهار فیلد جدول در DTO مشترک ایجاد، ویرایش و پاسخ `Campaign` اختیاری‌اند. پاسخ جدید مقدار مؤثر را می‌دهد و کلاینت سازگار با پاسخ قبلی مقدار غایب را مطابق پیش‌فرض می‌خواند. در PATCH فیلد غایب مقدار قبلی را حفظ می‌کند و اعتبارسنجی روی حالت ادغام‌شده انجام می‌شود.

| Field | OpenAPI 3.1 type | Create default | Validation |
| --- | --- | --- | --- |
| `exclude_known_blacklisted` | `boolean` | `true` | `false` برای `CAMPAIGN_MANAGER` یا `PLATFORM_ADMIN`، مشروط به تأیید هشدار همان revision در launch |
| `override_frequency_cap` | `boolean` | `false` | ثبت `true` فقط برای `PLATFORM_ADMIN`. درخواست نقش دیگر `403 ERR-AUTH-002` می‌گیرد. |
| `override_reason` | `["string","null"]` | `null` | برای override مؤثر، دلیل trim‌شده با `minLength: 10` لازم است. ورودی نامعتبر `422 ERR-CMP-001` می‌گیرد. دلیل در پاسخ برای `PLATFORM_ADMIN` قابل خواندن است و برای سایر نقش‌ها `null` است. |
| `attach_opaque_click_token` | `boolean` | `false` | `true` فقط با مقصد HTTPS فعال در `first_party_tracking_domains` و مسیر landing مجاز First-Party Matomo. مقصد غایب، ثالث یا خارج allowlist با `422 ERR-CMP-001` و `errors[].field=/attach_opaque_click_token` رد می‌شود. |

در JSON Schema ایجاد، `if/then` برای flag صریحاً true، وجود دلیل رشته‌ای با `minLength: 10` را کنترل می‌کند. trim و نقش در سرویس کنترل می‌شوند. در PATCH، دلیل بر اساس وضعیت ادغام‌شده سنجیده می‌شود. تغییر کنترل یا مقصد پیش از release، تأیید revision را باطل می‌کند. سقف بودجه، مانده، رضایت بازاریابی و ساعات سکوت برقرارند.

هنگام `exclude_known_blacklisted=false`، پاسخ `Campaign` پس از آماده‌شدن snapshot، `blacklist_warning` را برای نقش مدیریتی برمی‌گرداند. شیء شامل `snapshot_revision` مثبت، `known_blacklisted_count` صحیح غیرمنفی و `projected_waste_irr` از نوع `int64` غیرمنفی است. هدررفت از هزینهٔ رندر گیرندگان blacklist واجد سایر شروط محاسبه می‌شود. در نبود snapshot آماده، هشدار غایب است. پنل باید هر دو عدد را قبل از تأیید launch همان revision نشان دهد.

#### `POST /api/v1/sms/preview-encoding`

`API-SMS-01` · مرجع `campaign_recipients.rendered_text_length/encoding/part_count` · `DM-003`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CAMPAIGN_MANAGER`
- **Rate limit** `preview`، طبق بخش ۱
- **Idempotency** ندارد، خواندنی.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `message_template` | string | Y | قرارداد الگوی بالا |
| `sample_contact` | object | N | پروفایل نمونه با فیلدهای قالب از DTO مخاطب، بدون شمارهٔ واقعی |
| `short_link_length` | integer | C | با {{short_link}} لازم، ۱ تا ۲۰۴۸ کاراکتر ASCII GSM7 پایه |
| `opt_out_suffix` | string | C | فقط مقدار معتبر و نسخهٔ خط، اگر غایب سیاست پیش‌فرض معتبر |

```json
{
  "message_template": "سلام {{first_name|دوست}} {{short_link}}",
  "sample_contact": {
    "first_name": "ن‌گار"
  },
  "short_link_length": 20,
  "opt_out_suffix": "\nلغو11"
}
```

preview با نمایندهٔ ASCII هم‌طول برای پیوند محاسبه می‌شود. `char_count` شمار code point متن نهایی و `rendered_text_length` شمار سپتت یا واحد UTF-16 است. `warnings` آرایهٔ کد `ZWNJ_DETECTED`، `NON_GSM_CHARACTER`، `GSM7_EXTENSION_USED` یا `MULTIPART` است. تخمین ارسال از متن واقعی هر گیرنده در snapshot و مطابق سقف 160/153 و 70/67 انجام می‌شود.

**`200 OK`** `EncodingPreview`

```json
{
  "encoding": "UCS2",
  "char_count": 37,
  "rendered_text_length": 37,
  "part_count": 1,
  "contains_hidden_ucs2_chars": true,
  "warnings": [
    "ZWNJ_DETECTED",
    "NON_GSM_CHARACTER"
  ]
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SMS-001`

#### `POST /api/v1/campaigns`

`API-CMP-01` · مرجع `campaigns` · `BR-CMP-210`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CAMPAIGN_MANAGER`
- **Rate limit** `write`، طبق بخش ۱
- **Idempotency** الزامی با UUIDv4.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `name` | string | Y | trim، ۱ تا ۱۲۰ |
| `segment_id` | uuidv7 | Y | بخش فعال قابل دسترسی |
| `message_template` | string | Y | قرارداد الگو، حداکثر ۴۰۹۶ بایت |
| `landing_url` | uri or null | C | هم‌حضوری با {{short_link}}، HTTPS مجاز |
| `utm_config` | UtmConfig | N | شیء بسته، فقط برای پیونددار |
| `exclude_known_blacklisted` | boolean | N | قاعدهٔ مشترک Campaign و تأیید هشدار launch |
| `override_frequency_cap` | boolean | N | طبق قاعدهٔ مشترک Campaign، true فقط برای PLATFORM_ADMIN |
| `override_reason` | string or null | C | برای override مؤثر، رشتهٔ trim‌شده با حداقل 10 نویسه |
| `attach_opaque_click_token` | boolean | N | پیش‌فرض false، true فقط برای مقصد مجاز طبق `API-OQ-01` |
| `provider_id, line_id` | uuidv7 or null | N | هر دو پر یا هر دو تهی، حساب و خط PROMOTIONAL فعال در شروع |
| `quiet_start_local, quiet_end_local` | string/time | N | ساعت محلی متفاوت، پیش‌فرض 22:00:00 و 08:00:00 |
| `budget_cap_irr` | int64 | Y | >= 0 |

```json
{
  "name": "فروش زمستان",
  "segment_id": "0193a7b0-1000-7000-8000-000000000003",
  "message_template": "سلام {{first_name|دوست}} {{short_link}}",
  "landing_url": "https://shop.example.invalid/winter",
  "utm_config": {
    "utm_campaign": "winter",
    "utm_content": "offer"
  },
  "provider_id": "0193a7b0-1000-7000-8000-000000000005",
  "line_id": "0193a7b0-1000-7000-8000-000000000006",
  "budget_cap_irr": 4000000,
  "exclude_known_blacklisted": true,
  "override_frequency_cap": false,
  "override_reason": null,
  "attach_opaque_click_token": false
}
```

Core پسوند و نوع خط را از پیکربندی تعیین می‌کند و پیش‌نویس می‌سازد. زمان‌بندی در PATCH انجام می‌شود.

**`201 Created`** `Campaign` همراه `ETag` جاری.

```json
{
  "campaign_id": "0193a7b0-1000-7000-8000-000000000004",
  "segment_id": "0193a7b0-1000-7000-8000-000000000003",
  "name": "فروش زمستان",
  "message_template": "سلام {{first_name|دوست}} {{short_link}}",
  "opt_out_suffix": "\nلغو11",
  "landing_url": "https://shop.example.invalid/winter",
  "utm_config": {
    "utm_campaign": "winter",
    "utm_content": "offer"
  },
  "provider_id": "0193a7b0-1000-7000-8000-000000000005",
  "line_id": "0193a7b0-1000-7000-8000-000000000006",
  "line_type": "PROMOTIONAL",
  "timezone": "Asia/Tehran",
  "quiet_start_local": "22:00:00",
  "quiet_end_local": "08:00:00",
  "budget_cap_irr": 4000000,
  "status": "DRAFT",
  "row_version": 1,
  "created_at": "2026-12-15T09:00:00Z",
  "updated_at": "2026-12-15T09:00:00Z",
  "scheduled_at": null,
  "next_run_at": null,
  "pause_reason": null,
  "snapshot_revision": 0,
  "snapshot_at": null,
  "snapshot_recipient_count": null,
  "snapshot_part_count": null,
  "estimated_cost_irr": null,
  "segment_version": null,
  "approval_revision": null,
  "approval_mode": null,
  "approved_at": null,
  "projection_ready_at": null
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-002`، `ERR-SYS-003`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-CMP-001`

#### `GET /api/v1/campaigns`

`API-CMP-02` · مرجع `campaigns`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CAMPAIGN_MANAGER` یا `ANALYST`
- **Rate limit** `read`، طبق بخش ۱
- **Idempotency** ندارد، خواندنی.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `cursor` | string | N | توکن پیوستگی همان فیلتر و مرتب‌سازی |
| `limit` | integer | N | ۱ تا ۱۰۰، پیش‌فرض ۲۰ |
| `status` | CampaignStatus | N | فیلتر یک وضعیت دقیق |
| `segment_id` | uuidv7 | N | فیلتر بخش |



`?status=RUNNING&limit=20`، ترتیب `(created_at DESC,campaign_id DESC)`.

**`200 OK`** `Page<Campaign>`

```json
{
  "data": [
    {
      "campaign_id": "0193a7b0-1000-7000-8000-000000000004",
      "segment_id": "0193a7b0-1000-7000-8000-000000000003",
      "name": "فروش زمستان",
      "message_template": "سلام {{first_name|دوست}} {{short_link}}",
      "opt_out_suffix": "\nلغو11",
      "landing_url": "https://shop.example.invalid/winter",
      "utm_config": {
        "utm_campaign": "winter",
        "utm_content": "offer"
      },
      "provider_id": "0193a7b0-1000-7000-8000-000000000005",
      "line_id": "0193a7b0-1000-7000-8000-000000000006",
      "line_type": "PROMOTIONAL",
      "timezone": "Asia/Tehran",
      "quiet_start_local": "22:00:00",
      "quiet_end_local": "08:00:00",
      "budget_cap_irr": 4000000,
      "status": "RUNNING",
      "row_version": 6,
      "created_at": "2026-12-15T09:00:00Z",
      "updated_at": "2026-12-15T09:15:00Z",
      "scheduled_at": "2026-12-15T09:15:00Z",
      "next_run_at": null,
      "pause_reason": null,
      "snapshot_revision": 1,
      "snapshot_at": "2026-12-15T09:00:00Z",
      "snapshot_recipient_count": 100,
      "snapshot_part_count": 100,
      "estimated_cost_irr": 150000,
      "segment_version": 1,
      "approval_revision": 1,
      "approval_mode": "STANDARD",
      "approved_at": "2026-12-15T09:15:00Z",
      "projection_ready_at": "2026-12-15T09:15:00Z"
    }
  ],
  "meta": {
    "next_cursor": null,
    "has_more": false
  }
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`

#### `GET /api/v1/campaigns/{campaign_id}`

`API-CMP-03` · مرجع `campaigns`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CAMPAIGN_MANAGER` یا `ANALYST`
- **Rate limit** `read`، طبق بخش ۱
- **Idempotency** ندارد، خواندنی.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `campaign_id` | string/uuidv7 | Y | شناسهٔ path با الگوی بخش ۱ |

بدنه ندارد.

**`200 OK`** `Campaign` همراه `ETag` جاری.

```json
{
  "campaign_id": "0193a7b0-1000-7000-8000-000000000004",
  "segment_id": "0193a7b0-1000-7000-8000-000000000003",
  "name": "فروش زمستان",
  "message_template": "سلام {{first_name|دوست}} {{short_link}}",
  "opt_out_suffix": "\nلغو11",
  "landing_url": "https://shop.example.invalid/winter",
  "utm_config": {
    "utm_campaign": "winter",
    "utm_content": "offer"
  },
  "provider_id": "0193a7b0-1000-7000-8000-000000000005",
  "line_id": "0193a7b0-1000-7000-8000-000000000006",
  "line_type": "PROMOTIONAL",
  "timezone": "Asia/Tehran",
  "quiet_start_local": "22:00:00",
  "quiet_end_local": "08:00:00",
  "budget_cap_irr": 4000000,
  "status": "READY_FOR_APPROVAL",
  "row_version": 4,
  "created_at": "2026-12-15T09:00:00Z",
  "updated_at": "2026-12-15T09:00:00Z",
  "scheduled_at": "2026-12-15T09:15:00Z",
  "next_run_at": null,
  "pause_reason": null,
  "snapshot_revision": 1,
  "snapshot_at": "2026-12-15T09:00:00Z",
  "snapshot_recipient_count": 100,
  "snapshot_part_count": 100,
  "estimated_cost_irr": 150000,
  "segment_version": 1,
  "approval_revision": null,
  "approval_mode": null,
  "approved_at": null,
  "projection_ready_at": null
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-CMP-002`

#### `PATCH /api/v1/campaigns/{campaign_id}`

`API-CMP-04` · مرجع `campaigns` · `BR-CMP-211/214`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CAMPAIGN_MANAGER`
- **Rate limit** `write`، طبق بخش ۱
- **Idempotency** نسخه‌دار با `If-Match`.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `campaign_id` | string/uuidv7 | Y | شناسهٔ path با الگوی بخش ۱ |
| `If-Match` | header | Y | ETag جاری همان کمپین |
| `name` | string | N | trim، ۱ تا ۱۲۰ |
| `segment_id` | uuidv7 | N | بخش فعال قابل دسترسی |
| `message_template` | string | N | قرارداد الگو، حداکثر ۴۰۹۶ بایت |
| `landing_url` | uri or null | N | هم‌حضوری با {{short_link}}، HTTPS مجاز |
| `utm_config` | UtmConfig | N | شیء بسته، فقط برای پیونددار |
| `exclude_known_blacklisted` | boolean | N | قاعدهٔ مشترک Campaign و تأیید هشدار launch |
| `override_frequency_cap` | boolean | N | طبق قاعدهٔ مشترک Campaign، true فقط برای PLATFORM_ADMIN |
| `override_reason` | string or null | C | برای override مؤثر، رشتهٔ trim‌شده با حداقل 10 نویسه |
| `attach_opaque_click_token` | boolean | N | حذف یعنی حفظ مقدار فعلی، true فقط برای مقصد مؤثر مجاز طبق `API-OQ-01` |
| `provider_id, line_id` | uuidv7 or null | N | هر دو پر یا هر دو تهی، حساب و خط PROMOTIONAL فعال در شروع |
| `quiet_start_local, quiet_end_local` | string/time | N | ساعت محلی متفاوت، پیش‌فرض 22:00:00 و 08:00:00 |
| `budget_cap_irr` | int64 | N | >= 0 |
| `scheduled_at` | UTC | C | زمان آینده، تعیین آن DRAFT را به SCHEDULED می‌برد |

```json
{
  "scheduled_at": "2026-12-15T09:15:00Z"
}
```

ویرایش محتوا در DRAFT یا SCHEDULED مجاز است. تغییر متن، مقصد یا کنترل‌های چهارگانهٔ نسخهٔ READY_FOR_APPROVAL قبل از release با بازآماده‌سازی همان تراکنش به PREPARING_SNAPSHOT می‌رود، مجوز قبلی را بی‌اعتبار می‌کند. تغییر مستقیم status مجاز نیست.

**`200 OK`** `Campaign` همراه `ETag` جاری.

```json
{
  "campaign_id": "0193a7b0-1000-7000-8000-000000000004",
  "segment_id": "0193a7b0-1000-7000-8000-000000000003",
  "name": "فروش زمستان",
  "message_template": "سلام {{first_name|دوست}} {{short_link}}",
  "opt_out_suffix": "\nلغو11",
  "landing_url": "https://shop.example.invalid/winter",
  "utm_config": {
    "utm_campaign": "winter",
    "utm_content": "offer"
  },
  "provider_id": "0193a7b0-1000-7000-8000-000000000005",
  "line_id": "0193a7b0-1000-7000-8000-000000000006",
  "line_type": "PROMOTIONAL",
  "timezone": "Asia/Tehran",
  "quiet_start_local": "22:00:00",
  "quiet_end_local": "08:00:00",
  "budget_cap_irr": 4000000,
  "status": "SCHEDULED",
  "row_version": 2,
  "created_at": "2026-12-15T09:00:00Z",
  "updated_at": "2026-12-15T09:00:00Z",
  "scheduled_at": "2026-12-15T09:15:00Z",
  "next_run_at": "2026-12-15T09:00:00Z",
  "pause_reason": null,
  "snapshot_revision": 0,
  "snapshot_at": null,
  "snapshot_recipient_count": null,
  "snapshot_part_count": null,
  "estimated_cost_irr": null,
  "segment_version": null,
  "approval_revision": null,
  "approval_mode": null,
  "approved_at": null,
  "projection_ready_at": null
}
```

**`202 Accepted`** `Campaign` همراه `ETag` جاری.

```json
{
  "campaign_id": "0193a7b0-1000-7000-8000-000000000004",
  "segment_id": "0193a7b0-1000-7000-8000-000000000003",
  "name": "فروش زمستان",
  "message_template": "سلام {{first_name|دوست}} {{short_link}}",
  "opt_out_suffix": "\nلغو11",
  "landing_url": "https://shop.example.invalid/winter",
  "utm_config": {
    "utm_campaign": "winter",
    "utm_content": "offer"
  },
  "provider_id": "0193a7b0-1000-7000-8000-000000000005",
  "line_id": "0193a7b0-1000-7000-8000-000000000006",
  "line_type": "PROMOTIONAL",
  "timezone": "Asia/Tehran",
  "quiet_start_local": "22:00:00",
  "quiet_end_local": "08:00:00",
  "budget_cap_irr": 4000000,
  "status": "PREPARING_SNAPSHOT",
  "row_version": 5,
  "created_at": "2026-12-15T09:00:00Z",
  "updated_at": "2026-12-15T09:00:00Z",
  "scheduled_at": "2026-12-15T09:15:00Z",
  "next_run_at": null,
  "pause_reason": null,
  "snapshot_revision": 2,
  "snapshot_at": null,
  "snapshot_recipient_count": null,
  "snapshot_part_count": null,
  "estimated_cost_irr": null,
  "segment_version": null,
  "approval_revision": null,
  "approval_mode": null,
  "approved_at": null,
  "projection_ready_at": null
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-004`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-007`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-CMP-001`، `ERR-CMP-002`، `ERR-CMP-003`

#### `POST /api/v1/campaigns/{campaign_id}/prepare-snapshot`

`API-CMP-05` · مرجع `campaigns`، `campaign_recipients`، `short_links` · `BR-CMP-212/213`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CAMPAIGN_MANAGER`
- **Rate limit** `write`، طبق بخش ۱
- **Idempotency** الزامی با UUIDv4.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `campaign_id` | string/uuidv7 | Y | شناسهٔ path با الگوی بخش ۱ |
| `If-Match` | header | Y | ETag جاری همان کمپین |

```json
{}
```

فقط SCHEDULED با رسیدن موعد آماده‌سازی یا بازسازی مجازِ READY_FOR_APPROVAL پیش از release. claim, revision و outbox یک‌بار ثبت می‌شوند. worker گیرندگان و کدهای واقعی را فریز و حجم/هزینه را از متن اختصاصی محاسبه می‌کند، سپس وضعیت READY_FOR_APPROVAL. کلاینت وضعیت را از GET می‌خواند.

**`202 Accepted`** `Campaign` همراه `ETag` جاری.

```json
{
  "campaign_id": "0193a7b0-1000-7000-8000-000000000004",
  "segment_id": "0193a7b0-1000-7000-8000-000000000003",
  "name": "فروش زمستان",
  "message_template": "سلام {{first_name|دوست}} {{short_link}}",
  "opt_out_suffix": "\nلغو11",
  "landing_url": "https://shop.example.invalid/winter",
  "utm_config": {
    "utm_campaign": "winter",
    "utm_content": "offer"
  },
  "provider_id": "0193a7b0-1000-7000-8000-000000000005",
  "line_id": "0193a7b0-1000-7000-8000-000000000006",
  "line_type": "PROMOTIONAL",
  "timezone": "Asia/Tehran",
  "quiet_start_local": "22:00:00",
  "quiet_end_local": "08:00:00",
  "budget_cap_irr": 4000000,
  "status": "PREPARING_SNAPSHOT",
  "row_version": 3,
  "created_at": "2026-12-15T09:00:00Z",
  "updated_at": "2026-12-15T09:00:00Z",
  "scheduled_at": "2026-12-15T09:15:00Z",
  "next_run_at": null,
  "pause_reason": null,
  "snapshot_revision": 1,
  "snapshot_at": null,
  "snapshot_recipient_count": null,
  "snapshot_part_count": null,
  "estimated_cost_irr": null,
  "segment_version": null,
  "approval_revision": null,
  "approval_mode": null,
  "approved_at": null,
  "projection_ready_at": null
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-002`، `ERR-SYS-003`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-SYS-004`، `ERR-SYS-007`، `ERR-CMP-001`، `ERR-CMP-002`، `ERR-CMP-003`

#### `POST /api/v1/campaigns/{campaign_id}/approve-and-launch`

`API-CMP-06` · مرجع `campaigns`، `provider_tariffs` · `BR-CMP-215`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CAMPAIGN_MANAGER`
- **Rate limit** `write`، طبق بخش ۱
- **Idempotency** الزامی با UUIDv4.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `campaign_id` | string/uuidv7 | Y | شناسهٔ path با الگوی بخش ۱ |
| `If-Match` | header | Y | ETag جاری همان کمپین |
| `snapshot_revision` | integer | Y | مثبت، برابر نسخهٔ READY_FOR_APPROVAL |
| `acknowledge_blacklist_warning` | boolean | C | true برای snapshot با exclude_known_blacklisted=false، محدود به همین revision |

```json
{
  "snapshot_revision": 1
}
```

نسخه، تایید، موجودی تازه، سقف بودجه، مسیر و زمان release بررسی می‌شوند. برای `exclude_known_blacklisted=false`، هشدار همان revision و `acknowledge_blacklist_warning=true` شرط گذار هستند. هشدار غایب، بدون تأیید یا تغییر هشدار پس از بازبینی با `409 ERR-CMP-003` به بازخوانی یا آماده‌سازی تازه نیاز دارد. تأیید همراه عامل، revision و مقادیر هشدار در audit ثبت می‌شود. برای snapshot قدیمی `409` و برای بودجه یا موجودی ناکافی `422`. commit مجوز و job release اتمیک است. worker پیش از RUNNING دوباره موجودی، ساعت مجاز/زمان schedule و انتشار mapping را کنترل می‌کند. شکست guard بعدی در وضعیت آماده باقی می‌ماند، با audit و بدون احیای مجوز نامعتبر. فقط پس از موفقیت guard انتشار و صف ارسال انجام می‌شود.

**`202 Accepted`** `Campaign` همراه `ETag` جاری.

```json
{
  "campaign_id": "0193a7b0-1000-7000-8000-000000000004",
  "segment_id": "0193a7b0-1000-7000-8000-000000000003",
  "name": "فروش زمستان",
  "message_template": "سلام {{first_name|دوست}} {{short_link}}",
  "opt_out_suffix": "\nلغو11",
  "landing_url": "https://shop.example.invalid/winter",
  "utm_config": {
    "utm_campaign": "winter",
    "utm_content": "offer"
  },
  "provider_id": "0193a7b0-1000-7000-8000-000000000005",
  "line_id": "0193a7b0-1000-7000-8000-000000000006",
  "line_type": "PROMOTIONAL",
  "timezone": "Asia/Tehran",
  "quiet_start_local": "22:00:00",
  "quiet_end_local": "08:00:00",
  "budget_cap_irr": 4000000,
  "status": "READY_FOR_APPROVAL",
  "row_version": 5,
  "created_at": "2026-12-15T09:00:00Z",
  "updated_at": "2026-12-15T09:15:00Z",
  "scheduled_at": "2026-12-15T09:15:00Z",
  "next_run_at": null,
  "pause_reason": null,
  "snapshot_revision": 1,
  "snapshot_at": "2026-12-15T09:00:00Z",
  "snapshot_recipient_count": 100,
  "snapshot_part_count": 100,
  "estimated_cost_irr": 150000,
  "segment_version": 1,
  "approval_revision": 1,
  "approval_mode": "STANDARD",
  "approved_at": "2026-12-15T09:15:00Z",
  "projection_ready_at": null
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-002`، `ERR-SYS-003`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-SYS-004`، `ERR-SYS-007`، `ERR-CMP-002`، `ERR-CMP-003`، `ERR-CMP-004`، `ERR-CMP-005`، `ERR-CMP-006`

#### `POST /api/v1/campaigns/{campaign_id}/pause`

`API-CMP-07` · مرجع `campaigns` · `BR-CMP-216`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CAMPAIGN_MANAGER`
- **Rate limit** `write`، طبق بخش ۱
- **Idempotency** الزامی با UUIDv4.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `campaign_id` | string/uuidv7 | Y | شناسهٔ path با الگوی بخش ۱ |
| `If-Match` | header | Y | ETag جاری همان کمپین |

```json
{}
```

فقط RUNNING. claim تازه متوقف می‌شود و تلاش در جریان برای تطبیق حفظ می‌شود.

**`200 OK`** `Campaign` همراه `ETag` جاری.

```json
{
  "campaign_id": "0193a7b0-1000-7000-8000-000000000004",
  "segment_id": "0193a7b0-1000-7000-8000-000000000003",
  "name": "فروش زمستان",
  "message_template": "سلام {{first_name|دوست}} {{short_link}}",
  "opt_out_suffix": "\nلغو11",
  "landing_url": "https://shop.example.invalid/winter",
  "utm_config": {
    "utm_campaign": "winter",
    "utm_content": "offer"
  },
  "provider_id": "0193a7b0-1000-7000-8000-000000000005",
  "line_id": "0193a7b0-1000-7000-8000-000000000006",
  "line_type": "PROMOTIONAL",
  "timezone": "Asia/Tehran",
  "quiet_start_local": "22:00:00",
  "quiet_end_local": "08:00:00",
  "budget_cap_irr": 4000000,
  "status": "PAUSED",
  "row_version": 7,
  "created_at": "2026-12-15T09:00:00Z",
  "updated_at": "2026-12-15T09:15:00Z",
  "scheduled_at": "2026-12-15T09:15:00Z",
  "next_run_at": null,
  "pause_reason": "MANUAL",
  "snapshot_revision": 1,
  "snapshot_at": "2026-12-15T09:00:00Z",
  "snapshot_recipient_count": 100,
  "snapshot_part_count": 100,
  "estimated_cost_irr": 150000,
  "segment_version": 1,
  "approval_revision": 1,
  "approval_mode": "STANDARD",
  "approved_at": "2026-12-15T09:15:00Z",
  "projection_ready_at": "2026-12-15T09:15:00Z"
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-002`، `ERR-SYS-003`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-SYS-004`، `ERR-SYS-007`، `ERR-CMP-002`، `ERR-CMP-003`

#### `POST /api/v1/campaigns/{campaign_id}/resume`

`API-CMP-08` · مرجع `campaigns` · `BR-CMP-217`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CAMPAIGN_MANAGER`
- **Rate limit** `write`، طبق بخش ۱
- **Idempotency** الزامی با UUIDv4.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `campaign_id` | string/uuidv7 | Y | شناسهٔ path با الگوی بخش ۱ |
| `If-Match` | header | Y | ETag جاری همان کمپین |

```json
{}
```

فقط PAUSED با رفع علت و زمان مجاز تهران. گیرندهٔ قبلاً پذیرفته‌شده دوباره صف نمی‌شود.

**`200 OK`** `Campaign` همراه `ETag` جاری.

```json
{
  "campaign_id": "0193a7b0-1000-7000-8000-000000000004",
  "segment_id": "0193a7b0-1000-7000-8000-000000000003",
  "name": "فروش زمستان",
  "message_template": "سلام {{first_name|دوست}} {{short_link}}",
  "opt_out_suffix": "\nلغو11",
  "landing_url": "https://shop.example.invalid/winter",
  "utm_config": {
    "utm_campaign": "winter",
    "utm_content": "offer"
  },
  "provider_id": "0193a7b0-1000-7000-8000-000000000005",
  "line_id": "0193a7b0-1000-7000-8000-000000000006",
  "line_type": "PROMOTIONAL",
  "timezone": "Asia/Tehran",
  "quiet_start_local": "22:00:00",
  "quiet_end_local": "08:00:00",
  "budget_cap_irr": 4000000,
  "status": "RUNNING",
  "row_version": 8,
  "created_at": "2026-12-15T09:00:00Z",
  "updated_at": "2026-12-15T09:15:00Z",
  "scheduled_at": "2026-12-15T09:15:00Z",
  "next_run_at": null,
  "pause_reason": null,
  "snapshot_revision": 1,
  "snapshot_at": "2026-12-15T09:00:00Z",
  "snapshot_recipient_count": 100,
  "snapshot_part_count": 100,
  "estimated_cost_irr": 150000,
  "segment_version": 1,
  "approval_revision": 1,
  "approval_mode": "STANDARD",
  "approved_at": "2026-12-15T09:15:00Z",
  "projection_ready_at": "2026-12-15T09:15:00Z"
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-002`، `ERR-SYS-003`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-SYS-004`، `ERR-SYS-007`، `ERR-CMP-002`، `ERR-CMP-003`، `ERR-CMP-007`

#### `POST /api/v1/campaigns/{campaign_id}/cancel`

`API-CMP-09` · مرجع `campaigns` · `BR-CMP-219`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CAMPAIGN_MANAGER`
- **Rate limit** `write`، طبق بخش ۱
- **Idempotency** الزامی با UUIDv4.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `campaign_id` | string/uuidv7 | Y | شناسهٔ path با الگوی بخش ۱ |
| `If-Match` | header | Y | ETag جاری همان کمپین |

```json
{}
```

از حالت غیرنهایی طبق SPEC-02، لغو فقط بر کار ارسال‌نشده اثر دارد و تطبیق مالی/DLR ادامه می‌یابد.

**`200 OK`** `Campaign` همراه `ETag` جاری.

```json
{
  "campaign_id": "0193a7b0-1000-7000-8000-000000000004",
  "segment_id": "0193a7b0-1000-7000-8000-000000000003",
  "name": "فروش زمستان",
  "message_template": "سلام {{first_name|دوست}} {{short_link}}",
  "opt_out_suffix": "\nلغو11",
  "landing_url": "https://shop.example.invalid/winter",
  "utm_config": {
    "utm_campaign": "winter",
    "utm_content": "offer"
  },
  "provider_id": "0193a7b0-1000-7000-8000-000000000005",
  "line_id": "0193a7b0-1000-7000-8000-000000000006",
  "line_type": "PROMOTIONAL",
  "timezone": "Asia/Tehran",
  "quiet_start_local": "22:00:00",
  "quiet_end_local": "08:00:00",
  "budget_cap_irr": 4000000,
  "status": "CANCELLED",
  "row_version": 7,
  "created_at": "2026-12-15T09:00:00Z",
  "updated_at": "2026-12-15T09:15:00Z",
  "scheduled_at": "2026-12-15T09:15:00Z",
  "next_run_at": null,
  "pause_reason": null,
  "snapshot_revision": 1,
  "snapshot_at": "2026-12-15T09:00:00Z",
  "snapshot_recipient_count": 100,
  "snapshot_part_count": 100,
  "estimated_cost_irr": 150000,
  "segment_version": 1,
  "approval_revision": 1,
  "approval_mode": "STANDARD",
  "approved_at": "2026-12-15T09:15:00Z",
  "projection_ready_at": "2026-12-15T09:15:00Z"
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-002`، `ERR-SYS-003`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-SYS-004`، `ERR-SYS-007`، `ERR-CMP-002`، `ERR-CMP-003`

#### `GET /api/v1/providers`

`API-SMS-02` · مرجع `sms_providers`، `sms_sender_lines`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CAMPAIGN_MANAGER`
- **Rate limit** `read`، طبق بخش ۱
- **Idempotency** ندارد، خواندنی.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `cursor` | string | N | توکن پیوستگی همان فیلتر و مرتب‌سازی |
| `limit` | integer | N | ۱ تا ۱۰۰، پیش‌فرض ۲۰ |
| `account_line_type` | sms_line_type | N | PROMOTIONAL یا SERVICE_PATTERN، حساب خدماتی فقط PLATFORM_ADMIN |
| `is_active` | boolean | N | غایب یعنی بدون فیلتر |



`?account_line_type=PROMOTIONAL&limit=20`، ترتیب `(provider_code, account_key, provider_id)`. هیچ credential reference یا secret برنمی‌گردد.

**`200 OK`** `Page<ProviderAccount>`

```json
{
  "data": [
    {
      "provider_id": "0193a7b0-1000-7000-8000-000000000005",
      "provider_code": "KAVENEGAR",
      "account_key": "bulk-main",
      "account_line_type": "PROMOTIONAL",
      "is_active": true,
      "supports_deterministic_local_id_lookup": false,
      "supports_signed_webhook": true,
      "low_balance_threshold_irr": 1000000,
      "wallet_balance_irr": 9800000,
      "wallet_observed_at": "2026-12-15T09:00:00Z",
      "sender_lines": [
        {
          "line_id": "0193a7b0-1000-7000-8000-000000000006",
          "line_number": "30000001",
          "line_type": "PROMOTIONAL",
          "sender_label": "خط تبلیغاتی نمونه",
          "is_active": true
        }
      ]
    }
  ],
  "meta": {
    "next_cursor": null,
    "has_more": false
  }
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`

#### `GET /api/v1/providers/{provider_id}/balance`

`API-SMS-03` · مرجع `sms_providers.wallet_balance_irr/wallet_observed_at`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CAMPAIGN_MANAGER`، دسترسی خدماتی فقط `PLATFORM_ADMIN`.
- **Rate limit** `read`، طبق بخش ۱
- **Idempotency** ندارد، خواندنی.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `provider_id` | string/uuidv7 | Y | شناسهٔ path با الگوی بخش ۱ |

بدنه ندارد.

snapshot کیف پول، زمان مشاهده و وضعیت نسبت به آستانه را برمی‌گرداند. `low_balance` با balance null مقدار null دارد. نبود یا کهنگی snapshot جدید به معنی ماندهٔ صفر نیست.

**`200 OK`** `ProviderBalance`

```json
{
  "provider_id": "0193a7b0-1000-7000-8000-000000000005",
  "wallet_balance_irr": 9800000,
  "wallet_observed_at": "2026-12-15T09:00:00Z",
  "low_balance_threshold_irr": 1000000,
  "low_balance": false
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-SMS-002`

#### `POST /api/v1/provider-tariffs`

`API-SMS-04` · مرجع `provider_tariffs` · `BR-SMS-202`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN`
- **Rate limit** `write`، طبق بخش ۱
- **Idempotency** الزامی با UUIDv4.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `provider_id` | uuidv7 | Y | حساب معتبر |
| `encoding` | sms_encoding | Y | GSM7 یا UCS2 |
| `operator_code` | string | N | کد اپراتور مجاز تا ۳۲ نویسه یا *، پیش‌فرض * |
| `phone_prefix` | string | N | تهی یا حداکثر ۱۲ رقم ASCII شماره بدون + |
| `effective_from` | UTC | Y | اکنون یا آینده و کران شامل |
| `effective_to` | UTC or null | N | بعد از effective_from، کران غیرشامل |
| `unit_tariff_irr` | int64 | Y | >= 0 |

```json
{
  "provider_id": "0193a7b0-1000-7000-8000-000000000005",
  "encoding": "UCS2",
  "operator_code": "*",
  "phone_prefix": "",
  "effective_from": "2026-12-15T09:15:00Z",
  "effective_to": null,
  "unit_tariff_irr": 1500
}
```

تنها بستن بازهٔ نسخهٔ باز برای آینده و درج نسخهٔ جدید به‌صورت اتمیک مجاز است. نسخه‌های قطعی تاریخی بازنویسی نمی‌شوند.

**`201 Created`** `ProviderTariff`

```json
{
  "tariff_id": "0193a7b0-1000-7000-8000-000000000017",
  "provider_id": "0193a7b0-1000-7000-8000-000000000005",
  "encoding": "UCS2",
  "operator_code": "*",
  "phone_prefix": "",
  "effective_from": "2026-12-15T09:15:00Z",
  "effective_to": null,
  "unit_tariff_irr": 1500,
  "created_at": "2026-12-15T09:00:00Z"
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-002`، `ERR-SYS-003`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-SMS-002`، `ERR-SMS-003`

#### `GET /api/v1/reports/costs`

`API-SMS-05` · مرجع `sms_cost_ledger` · `BR-SMS-205`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CAMPAIGN_MANAGER` یا `ANALYST`، دادهٔ OTP فقط `PLATFORM_ADMIN` یا `ANALYST` مجاز.
- **Rate limit** `report`، طبق بخش ۱
- **Idempotency** ندارد، خواندنی.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `from, to` | UTC | Y | بازه [from,to)، from < to، حداکثر ۳۶۶ روز |
| `traffic_type` | traffic_type | N | CAMPAIGN یا OTP، در نبود فقط نوع‌های مجاز |
| `campaign_id` | uuidv7 | N | فقط CAMPAIGN و ناسازگار با client_app_id |
| `client_app_id` | uuidv7 | N | فقط OTP و ناسازگار با campaign_id |
| `provider_id` | uuidv7 | N | فیلتر حساب |



`?from=2026-12-15T00:00:00Z&to=2026-12-16T00:00:00Z&traffic_type=CAMPAIGN`

بازه بر `created_at` دفتر است. `estimated_cost_irr` فقط جمع ESTIMATE. `reconciled_billed_cost_irr` جمع دلتاهای تطبیق پیش از REFUND، `refunded_cost_irr` مجموع قدرمطلق دلتاهای REFUND و `net_billed_cost_irr` حاصل تفاضل‌اند. تغییر خالص بازه ممکن است منفی باشد. `total_parts` فقط از ESTIMATE هر کوشش می‌آید. هر دو کوشش OTP هزینه‌زا مستقل لحاظ می‌شوند. نمونهٔ بازهٔ بدون سطر همهٔ شمار و مبالغ را صفر دارد.

**`200 OK`** `CostReport`

```json
{
  "from": "2026-12-15T00:00:00Z",
  "to": "2026-12-16T00:00:00Z",
  "traffic_type": "CAMPAIGN",
  "campaign_id": null,
  "client_app_id": null,
  "provider_id": null,
  "estimated_cost_irr": 150000,
  "reconciled_billed_cost_irr": 144000,
  "refunded_cost_irr": 6000,
  "net_billed_cost_irr": 138000,
  "total_parts": 100,
  "ledger_entry_count": 175
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-SMS-004`

#### `POST /webhooks/v1/sms/{provider_slug}/dlr`

`API-SMS-06` · مرجع `sms_dlr_events`، `event_dedup_keys` · `BR-SMS-204` و `BR-SYS-201`

- **Auth/RBAC** TLS، IP allowlist و HMAC حساب. حساب بدون هر دو کنترل برای این سطح فعال نمی‌شود و poller مسیر تطبیقش است.
- **Rate limit** `webhook`، طبق بخش ۱
- **Idempotency** کلید پایدار DLR در رجیستری، سربرگ UUIDv4 لازم نیست.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `provider_slug` | string | Y | kavenegar، melipayamak، farazsms-ippanel، sms-ir، ghasedak، asanak، نگاشت به provider_code مصوب |
| `X-DLR-Account` | header | Y | account_key ثبت‌شده تا ۶۴ نویسه |
| `X-DLR-Timestamp` | header | Y | epoch seconds، تلورانس ±300 s پیشنهادی |
| `X-DLR-Signature` | header | Y | v1= با ۶۴ رقم hex کوچک HMAC-SHA-256 |
| `provider_event_id` | string or null | N | حداکثر ۱۶۰ نویسه، شناسهٔ رخداد |
| `provider_message_id, local_id` | string or null | C | حداقل یکی، ۱۶۰ یا ۱۰۰ نویسه مطابق SPEC-02 |
| `provider_status_code` | string | Y | ۱ تا ۶۴ نویسه، نگاشت آداپتور |
| `provider_reported_at` | UTC or null | N | زمان اظهار گزارش، نه زمان MAC |

```json
{
  "provider_event_id": "event-demo-451",
  "provider_message_id": "provider-msg-451",
  "local_id": null,
  "provider_status_code": "DELIVERED",
  "provider_reported_at": "2026-12-15T09:15:00Z"
}
```

نمونه پروفایل JSON نرمال پذیرش است. برای شکل vendor-native، آداپتور قبل از حفظ رخداد به همین DTO منتقل می‌کند و fixture حساب شرط فعال‌سازی است. امضا روی بایت خام با اتصال `timestamp + LF + provider_slug + LF + account_key + LF + raw_body` و secret همان حساب محاسبه و constant-time بررسی می‌شود. ابتدا IP اتصال معتبر و شناسهٔ حساب، سپس امضا و timestamp، سپس parse انجام می‌شود. `traffic_type` از حساب/خط مشتق می‌شود. `reported_status` فقط عضو SmsDeliveryStatus قابل نگاشت است. ثبت دیررس وضعیت نهایی را پس نمی‌زند. رخداد نامنتسب معتبر با `QUARANTINED` بازمی‌گردد. رسید عمومی شمارهٔ تماس، کوشش، حساب و هزینه برنمی‌گرداند.

**`202 Accepted`** `DlrReceipt`

```json
{
  "dlr_event_id": "0193a7b0-1000-7000-8000-000000000018",
  "reported_status": "DELIVERED",
  "processing_status": "PENDING",
  "duplicate": false
}
```

**`202 Accepted`** `DlrReceipt`

```json
{
  "dlr_event_id": "0193a7b0-1000-7000-8000-000000000018",
  "reported_status": "DELIVERED",
  "processing_status": "QUARANTINED",
  "duplicate": false
}
```

**`200 OK`** `DlrReceipt`

```json
{
  "dlr_event_id": "0193a7b0-1000-7000-8000-000000000018",
  "reported_status": "DELIVERED",
  "processing_status": "APPLIED",
  "duplicate": true
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-SMS-005`، `ERR-SMS-006`، `ERR-SMS-007`، `ERR-SMS-008`

### D. درگاه OTP سازمانی

`OtpReceipt` دارای `dispatch_id`، `status`، `masked_phone`، `provider_used`، `failover_triggered` و `ambiguous_duplicate_risk` است. `OtpDispatchStatus` فقط `QUEUED`، `DISPATCHING`، `FAILOVER_ATTEMPTING`، `AMBIGUOUS_PENDING_DLR`، `ACCEPTED_BY_PROVIDER`، `FAILED` و `EXPIRED` است. `masked_phone` رشتهٔ مطابق `^\+989\*{6}[0-9]{2}$` است. `provider_used` alias نتیجهٔ قطعی و نگاشت `final_provider_id` به `provider_code` است و تا نخستین پذیرش قطعی null می‌ماند. flagها boolean یکنواخت‌اند. هیچ پاسخ OTP پارامتر پترن، شمارهٔ خام یا کد OTP برنمی‌گرداند.

`API-OTP-00` برنامه OTP را تأمین می‌کند. worker تلاش نخست را با `local_id` ثبت می‌کند. خرابی اتصال/DNS/TLS پیش از ارسال، `INSUFFICIENT_CREDIT`، `PROVIDER_UNAVAILABLE` قطعی و مدار باز به failover فوری مجاز منتهی می‌شوند. `RATE_LIMITED` ارائه‌دهنده فقط با شاهد قطعی عدم enqueue در همین شاخه است. در read timeout بیش از `3 s`، `5xx` مبهم یا `RATE_LIMITED` با پذیرش نامعلوم، روی همان تلاش `ambiguous_duplicate_risk=true` ثبت می‌شود. استعلام قطعی `local_id` در صورت قابلیت و بودجهٔ زمانی با `min(remaining_budget, provider_cap_ms)` و پیش‌فرض مصوب `250 ms` در بازهٔ `250–500 ms` برای هر ارائه‌دهنده اجرا می‌شود. نتیجهٔ پذیرش قطعی مسیر موجود را تثبیت می‌کند. رد قطعی مسیر ثانویه را مجاز می‌کند، مگر `INVALID_RECIPIENT` یا `TEMPLATE_NOT_APPROVED` که failover ندارند. در نبود استعلام یا نتیجهٔ قطعی، سیاست تصویرشدهٔ برنامه اعمال می‌شود. `FAILOVER_ON_AMBIGUOUS_TIMEOUT` پیش‌فرض یک تلاش ثانویه با همان کد برنامه است. `HOLD_ON_AMBIGUOUS_TIMEOUT` نتیجه را در `AMBIGUOUS_PENDING_DLR` برای تطبیق می‌گذارد. پذیرش دوبارهٔ درخواست کلاینت، ارسال تازه ایجاد نمی‌کند. هر کوشش مستقل برای هزینه و DLR تطبیق می‌شود. [ADR-004](../adrs/ADR-004-iranian-sms-provider-adapter-and-failover.md)

`OTPApp` کلیدهای `client_app_id/app_key/scopes/rps_limit/phone_cooldown_seconds/phone_hourly_cap/phone_daily_cap/ambiguous_timeout_policy/is_active/created_at/updated_at` را دارد و هیچ سرّ یا digest را در GET برنمی‌گرداند. در ایجاد و چرخش مجاز فقط، `api_key` روی کانال خصوصی و پاسخ no-store یک‌بار برای تحویل ظاهر می‌شود. hash کلید با pepper خارج DB ذخیره می‌شود. برای ابهام شبکهٔ پاسخ صدور، رسید AEAD محدود به `60 s` همراه همان principal و همان کلید idempotency است و بعد از آن کلید قبلی دوباره صادر نمی‌شود. کلید قدیم از commit چرخش باطل است. API key نمونه ساختگی است.

#### `POST /api/v1/otp/send`

`API-OTP-01` · مرجع `otp_dispatches`، `otp_dispatch_keys`، `sms_dispatch_attempts` · `BR-OTP-201/203/215/224`

- **Auth/RBAC** کلید API برنامه و scope `otp:send`
- **Rate limit** `otp-send`، طبق بخش ۱
- **Idempotency** الزامی با UUIDv4.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `X-API-Key` | header | Y | کلید فعال همان ACT-06 |
| `Idempotency-Key` | header/UUIDv4 | Y | scope برنامه همراه fingerprint کلیددار |
| `recipient_phone` | string | Y | فقط شمارهٔ همراه نرمال‌شدنی، حداکثر ۶۴ نویسه ورودی |
| `template_key` | string | Y | slug تا ۶۴ نویسه، نگاشت نسخهٔ تأییدشده و مجاز برای برنامه و purpose |
| `tokens` | object | Y | نام‌ها طبق parameter_schema تأییدشده، ۱ تا ۱۶ عضو، بدون کلید اضافه و بدون log |
| `purpose` | string | Y | slug تا ۶۴ نویسه، allowlist برنامه |

```json
{
  "recipient_phone": "۰۹۱۲۰۰۰۱۲۳۴",
  "template_key": "login",
  "tokens": {
    "code": "123456"
  },
  "purpose": "login"
}
```

`202` فقط پس از commit dispatch، رجیستری و outbox و داشتن پوشش معتبر. response برابر رسید منطقی است. تکرار یکسان `200` با وضعیت جاری همان `dispatch_id`، بدون تماس یا مصرف سهمیهٔ دوم. سقف RPS، cooldown و پنجره‌های شماره در Redis طبق SPEC-02 اتمیک‌اند. `429` پیش از پذیرش، no enqueue و `Retry-After` بر اساس قید مؤثر.

**`202 Accepted`** `OtpReceipt` `Location: /api/v1/otp/dispatches/0193a7b0-1000-7000-8000-000000000011`.

```json
{
  "dispatch_id": "0193a7b0-1000-7000-8000-000000000011",
  "status": "QUEUED",
  "masked_phone": "+989******34",
  "provider_used": null,
  "failover_triggered": false,
  "ambiguous_duplicate_risk": false
}
```

**`200 OK`** `OtpReceipt`

```json
{
  "dispatch_id": "0193a7b0-1000-7000-8000-000000000011",
  "status": "ACCEPTED_BY_PROVIDER",
  "masked_phone": "+989******34",
  "provider_used": "SMS_IR",
  "failover_triggered": true,
  "ambiguous_duplicate_risk": true
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-002`، `ERR-SYS-003`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-OTP-001`، `ERR-OTP-002`، `ERR-OTP-003`، `ERR-OTP-004`، `ERR-OTP-005`

#### `GET /api/v1/otp/dispatches/{dispatch_id}`

`API-OTP-02` · مرجع `otp_dispatches`، `otp_dispatch_keys`

- **Auth/RBAC** کلید API برنامه و scope `otp:send` و فقط مالک dispatch، مالک دیگر مانند ناموجود.
- **Rate limit** `otp-read`، طبق بخش ۱
- **Idempotency** ندارد، خواندنی.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `dispatch_id` | string/uuidv7 | Y | شناسهٔ path با الگوی بخش ۱ |
| `X-API-Key` | header | Y | کلید همان برنامهٔ مالک |

بدنه ندارد.

**`200 OK`** `OtpDispatch`

```json
{
  "dispatch_id": "0193a7b0-1000-7000-8000-000000000011",
  "status": "ACCEPTED_BY_PROVIDER",
  "masked_phone": "+989******34",
  "provider_used": "SMS_IR",
  "failover_triggered": true,
  "ambiguous_duplicate_risk": true,
  "created_at": "2026-12-15T09:00:00Z",
  "updated_at": "2026-12-15T09:00:04Z",
  "expires_at": "2026-12-15T09:02:00Z",
  "latency_ms": 3820,
  "purpose": "login"
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-OTP-006`

#### `POST /api/v1/otp/client-apps`

`API-OTP-03` · مرجع `otp_client_apps` · `BR-OTP-203`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` در Control Plane.
- **Rate limit** `write`، طبق بخش ۱
- **Idempotency** الزامی با UUIDv4.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `app_key` | string | Y | `^[a-z][a-z0-9_-]{0,63}$`، یکتا و ثابت پس از ایجاد |
| `scopes` | array<string> | N | فقط `otp:send` بدون تکرار، پیش‌فرض یک عضو |
| `rps_limit` | integer/int32 | Y | مثبت و تا سقف ظرفیت اختصاص‌یافته |
| `phone_cooldown_seconds, phone_hourly_cap, phone_daily_cap` | integer/int32 or null | N | عدد مثبت یا null برای حد پایه، روزانه حداقل ساعتی |
| `ambiguous_timeout_policy` | otp_timeout_policy | N | FAILOVER_ON_AMBIGUOUS_TIMEOUT یا HOLD_ON_AMBIGUOUS_TIMEOUT، پیش‌فرض اول |
| `is_active` | boolean | N | پیش‌فرض false، فعال‌سازی مستلزم اعتبارنامه و مسیر مجاز |

```json
{
  "app_key": "customer-login",
  "scopes": [
    "otp:send"
  ],
  "rps_limit": 20,
  "phone_cooldown_seconds": 60,
  "phone_hourly_cap": 5,
  "phone_daily_cap": 10,
  "ambiguous_timeout_policy": "FAILOVER_ON_AMBIGUOUS_TIMEOUT",
  "is_active": true
}
```

**`201 Created`** `OTPAppWithKey` همراه `ETag` و `Cache-Control: no-store`.

```json
{
  "client_app_id": "0193a7b0-1000-7000-8000-000000000009",
  "app_key": "customer-login",
  "scopes": [
    "otp:send"
  ],
  "rps_limit": 20,
  "phone_cooldown_seconds": 60,
  "phone_hourly_cap": 5,
  "phone_daily_cap": 10,
  "ambiguous_timeout_policy": "FAILOVER_ON_AMBIGUOUS_TIMEOUT",
  "is_active": true,
  "created_at": "2026-12-15T09:00:00Z",
  "updated_at": "2026-12-15T09:00:00Z",
  "api_key": "example_otp_credential_only_for_documentation"
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-002`، `ERR-SYS-003`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-OTP-007`

#### `GET /api/v1/otp/client-apps`

`API-OTP-04` · مرجع `otp_client_apps`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN`
- **Rate limit** `read`، طبق بخش ۱
- **Idempotency** ندارد، خواندنی.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `cursor` | string | N | توکن پیوستگی همان فیلتر و مرتب‌سازی |
| `limit` | integer | N | ۱ تا ۱۰۰، پیش‌فرض ۲۰ |
| `is_active` | boolean | N | true یا false |



`?is_active=true&limit=20`، ترتیب `(app_key,client_app_id)`.

**`200 OK`** `Page<OTPApp>`. برای `If-Match` روی یک برنامه، `ETag` منبع را از `API-OTP-08` بگیرید. نسخهٔ فهرست نمایندهٔ نسخهٔ برنامه نیست.

```json
{
  "data": [
    {
      "client_app_id": "0193a7b0-1000-7000-8000-000000000009",
      "app_key": "customer-login",
      "scopes": [
        "otp:send"
      ],
      "rps_limit": 20,
      "phone_cooldown_seconds": 60,
      "phone_hourly_cap": 5,
      "phone_daily_cap": 10,
      "ambiguous_timeout_policy": "FAILOVER_ON_AMBIGUOUS_TIMEOUT",
      "is_active": true,
      "created_at": "2026-12-15T09:00:00Z",
      "updated_at": "2026-12-15T09:00:00Z"
    }
  ],
  "meta": {
    "next_cursor": null,
    "has_more": false
  }
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`

#### `GET /api/v1/otp/client-apps/{client_app_id}`

`API-OTP-08` · مرجع `otp_client_apps` · `BR-OTP-203`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` در Control Plane.
- **Rate limit** `read`، طبق بخش ۱
- **Idempotency** ندارد، خواندنی.

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `client_app_id` | string/uuidv7 | Y | شناسهٔ path با الگوی بخش ۱، بدون بدنه |

**`200 OK`** `OTPApp` همراه `ETag` جاری و `Cache-Control: no-store`. `ETag` قوی، opaque و محدود به شناسه و نسخهٔ همین رکورد است. هر تغییر پیکربندی، چرخش یا ابطال کلید تحت قفل رکورد، `updated_at` را حداقل یک میکروثانیه جلو می‌برد. `GET` و `PATCH` از همان نسخه و محاسبهٔ `ETag` استفاده می‌کنند. hash و کلید اعتبارنامه در خروجی جایی ندارند.

```json
{
  "client_app_id": "0193a7b0-1000-7000-8000-000000000009",
  "app_key": "customer-login",
  "scopes": [
    "otp:send"
  ],
  "rps_limit": 20,
  "phone_cooldown_seconds": 60,
  "phone_hourly_cap": 5,
  "phone_daily_cap": 10,
  "ambiguous_timeout_policy": "FAILOVER_ON_AMBIGUOUS_TIMEOUT",
  "is_active": true,
  "created_at": "2026-12-15T09:00:00Z",
  "updated_at": "2026-12-15T09:00:00Z"
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-OTP-006`

#### `PATCH /api/v1/otp/client-apps/{client_app_id}`

`API-OTP-05` · مرجع `otp_client_apps` · `BR-OTP-201/203`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN`
- **Rate limit** `write`، طبق بخش ۱
- **Idempotency** اجباری با UUIDv4 برای همهٔ PATCHهای این مسیر به‌خاطر چرخش کلید.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `client_app_id` | string/uuidv7 | Y | شناسهٔ path با الگوی بخش ۱ |
| `If-Match` | header | Y | ETag فعلی همان منبع از `API-OTP-08` یا رسید نوشتن، بدون افشای credential digest |
| `scopes` | array<string> | N | فقط `otp:send` بدون تکرار، پیش‌فرض یک عضو |
| `rps_limit` | integer/int32 | N | مثبت و تا سقف ظرفیت اختصاص‌یافته |
| `phone_cooldown_seconds, phone_hourly_cap, phone_daily_cap` | integer/int32 or null | N | عدد مثبت یا null برای حد پایه، روزانه حداقل ساعتی |
| `ambiguous_timeout_policy` | otp_timeout_policy | N | FAILOVER_ON_AMBIGUOUS_TIMEOUT یا HOLD_ON_AMBIGUOUS_TIMEOUT، حذف یعنی حفظ سیاست فعلی |
| `is_active` | boolean | N | پیش‌فرض false، فعال‌سازی مستلزم اعتبارنامه و مسیر مجاز |
| `rotate_api_key` | boolean | N | فرمان API، پیش‌فرض false، true همراه ثبت audit و ابطال کلید سابق |

```json
{
  "ambiguous_timeout_policy": "HOLD_ON_AMBIGUOUS_TIMEOUT",
  "rotate_api_key": true
}
```

سیاست تازه بر dispatch بعدی اثر می‌گذارد. dispatch موجود از نسخهٔ ثابت خودش استفاده می‌کند. دست‌کم یک ویرایش یا فرمان چرخش لازم است.

**`200 OK`** `OTPApp` ویرایش بدون چرخش، همراه `ETag`.

```json
{
  "client_app_id": "0193a7b0-1000-7000-8000-000000000009",
  "app_key": "customer-login",
  "scopes": [
    "otp:send"
  ],
  "rps_limit": 20,
  "phone_cooldown_seconds": 60,
  "phone_hourly_cap": 5,
  "phone_daily_cap": 10,
  "ambiguous_timeout_policy": "HOLD_ON_AMBIGUOUS_TIMEOUT",
  "is_active": true,
  "created_at": "2026-12-15T09:00:00Z",
  "updated_at": "2026-12-15T09:15:00Z"
}
```

**`200 OK`** `OTPAppWithKey` ویرایش همراه چرخش، `ETag` و `Cache-Control: no-store`.

```json
{
  "client_app_id": "0193a7b0-1000-7000-8000-000000000009",
  "app_key": "customer-login",
  "scopes": [
    "otp:send"
  ],
  "rps_limit": 20,
  "phone_cooldown_seconds": 60,
  "phone_hourly_cap": 5,
  "phone_daily_cap": 10,
  "ambiguous_timeout_policy": "HOLD_ON_AMBIGUOUS_TIMEOUT",
  "is_active": true,
  "created_at": "2026-12-15T09:00:00Z",
  "updated_at": "2026-12-15T09:15:00Z",
  "api_key": "example_rotated_credential_only_for_documentation"
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-004`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-007`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-SYS-002`، `ERR-SYS-003`، `ERR-OTP-006`، `ERR-OTP-007`

#### `POST /api/v1/otp/templates`

`API-OTP-06` · مرجع `otp_templates`، `sms_sender_lines` · `BR-OTP-202`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN`
- **Rate limit** `write`، طبق بخش ۱
- **Idempotency** الزامی با UUIDv4.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `template_key` | string | Y | slug ASCII ۱ تا ۶۴ |
| `template_version` | integer/int32 | Y | مثبت و یکتا در قلمرو نگاشت |
| `provider_id, line_id` | uuidv7 | Y | جفت معتبر SERVICE_PATTERN |
| `provider_pattern_id` | string | Y | ۱ تا ۱۶۰ نویسه |
| `template_body` | string | Y | متن ثابت با placeholder و تا ۴۰۹۶ بایت، فقط مقادیر ثابت غیرشخصی |
| `parameter_schema` | object | Y | JSON Schema شیء بسته، ۱ تا ۱۶ کلید رشته‌ای با regex/length و required مشخص |

```json
{
  "template_key": "login",
  "template_version": 1,
  "provider_id": "0193a7b0-1000-7000-8000-000000000007",
  "line_id": "0193a7b0-1000-7000-8000-000000000008",
  "provider_pattern_id": "LOGIN_V1",
  "template_body": "کد ورود {{code}}",
  "parameter_schema": {
    "type": "object",
    "additionalProperties": false,
    "required": [
      "code"
    ],
    "properties": {
      "code": {
        "type": "string",
        "pattern": "^[0-9]{6}$"
      }
    }
  }
}
```

ثبت نگاشت وضعیت تایید ارائه‌دهنده نمی‌سازد. `approved_at` تنها پس از تایید معتبر سیستم یکپارچه‌سازی و نه از ورودی مدیریت پر می‌شود. پارامتر code عضو schema است، مقدار واقعی آن فقط در `send` و کوتاه‌عمر است.

**`201 Created`** `OtpTemplate`

```json
{
  "template_id": "0193a7b0-1000-7000-8000-000000000010",
  "template_key": "login",
  "template_version": 1,
  "provider_id": "0193a7b0-1000-7000-8000-000000000007",
  "line_id": "0193a7b0-1000-7000-8000-000000000008",
  "line_type": "SERVICE_PATTERN",
  "provider_pattern_id": "LOGIN_V1",
  "template_body": "کد ورود {{code}}",
  "parameter_schema": {
    "type": "object",
    "additionalProperties": false,
    "required": [
      "code"
    ],
    "properties": {
      "code": {
        "type": "string",
        "pattern": "^[0-9]{6}$"
      }
    }
  },
  "approved_at": null,
  "retired_at": null,
  "created_at": "2026-12-15T09:00:00Z"
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-002`، `ERR-SYS-003`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-OTP-003`، `ERR-OTP-008`

#### `GET /api/v1/otp/templates`

`API-OTP-07` · مرجع `otp_templates`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN`
- **Rate limit** `read`، طبق بخش ۱
- **Idempotency** ندارد، خواندنی.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `cursor` | string | N | توکن پیوستگی همان فیلتر و مرتب‌سازی |
| `limit` | integer | N | ۱ تا ۱۰۰، پیش‌فرض ۲۰ |
| `template_key` | string | N | slug ASCII ۱ تا ۶۴ |
| `provider_id` | uuidv7 | N | فیلتر حساب |
| `approved_only` | boolean | N | true یعنی approved_at پر و retired_at تهی |



`?template_key=login&limit=20`، ترتیب `(template_key ASC,template_version DESC,template_id ASC)`.

**`200 OK`** `Page<OtpTemplate>`

```json
{
  "data": [
    {
      "template_id": "0193a7b0-1000-7000-8000-000000000010",
      "template_key": "login",
      "template_version": 1,
      "provider_id": "0193a7b0-1000-7000-8000-000000000007",
      "line_id": "0193a7b0-1000-7000-8000-000000000008",
      "line_type": "SERVICE_PATTERN",
      "provider_pattern_id": "LOGIN_V1",
      "template_body": "کد ورود {{code}}",
      "parameter_schema": {
        "type": "object",
        "additionalProperties": false,
        "required": [
          "code"
        ],
        "properties": {
          "code": {
            "type": "string",
            "pattern": "^[0-9]{6}$"
          }
        }
      },
      "approved_at": null,
      "retired_at": null,
      "created_at": "2026-12-15T09:00:00Z"
    }
  ],
  "meta": {
    "next_cursor": null,
    "has_more": false
  }
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`

### E. تغییرمسیر عمومی و تحلیل انتساب

در پاسخ `302`، پیش‌فرض اجباری MVP، مقصد از پیش تأییدشده، `utm_source=sms`، `utm_medium=campaign` و `utm_campaign/utm_content` اختیاری و فاقد PII سطح کمپین است. query ورودی Edge به مقصد منتقل نمی‌شود. `Referrer-Policy: no-referrer` در همهٔ حالت‌ها برقرار است. تنها در صورت `attach_opaque_click_token=true` و allowlist فعال مقصد داخلی First-Party با Self-Hosted Matomo، `Location` می‌تواند `sms_cid=<opaque_click_token>` را با توکن تصادفی، غیرترتیبی و غیرقابل معکوس، دقیقاً `32` نویسهٔ Base64url بدون padding و مطابق `^[A-Za-z0-9_-]{32}$` اضافه کند. Edge مقدار جاری را از `v_edge_short_links` می‌گیرد. ارتباط با هویت فقط در دادهٔ انتساب داخلی و دفتر دست‌اول نگهداری می‌شود. شماره، نام، ایمیل، `contact_id` خام و کد گیرنده از URL، UTM و payload تحلیلی حذف می‌شوند. `sms_cid` فقط به landing اول‌شخص مجاز می‌رسد. landing توکن را پیش از اسکریپت و رویداد تحلیلی مصرف و URL را پاک می‌کند. توکن یا URL دارای آن وارد لاگ، Matomo یا GA4 نمی‌شود. [سیاست Referrer-Policy](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Referrer-Policy)

`AnalyticsSummary` و `AnalyticsBreakdown` بر اساس دفتر دست‌اول و تصویر ثابت همان کمپین‌اند. `delivered_count` گیرندگان متمایز با `dlr_status=DELIVERED` است. `dlr_reconciliation_pending_count` گیرندگان پذیرفته‌شدهٔ بدون نتیجهٔ نهایی‌اند. `raw_clicks` همهٔ رخدادهای معتبر ثبت‌شده، `verified_human_clicks` شمار بدون suspected bot و `unique_human_clickers` شمار contact متمایز در کلیک انسانی‌اند. `human_ctr_pct` برابر `100 × unique_human_clickers / delivered_count` با دو رقم اعشار و در مخرج صفر null است. در دورهٔ تأخیر DLR این نسبت می‌تواند از صد عبور کند. `cost_per_human_click_irr` برابر گرد کردن نیم‌به‌بالا از هزینهٔ خالص قطعی کمپین تقسیم بر `verified_human_clicks` و در مخرج صفر یا نبود هزینهٔ قطعی null است. Matomo منبع وب پس از تغییرمسیر است. دادهٔ دست‌اول، پاسخ resolve و منبع CTR به موفقیت Matomo وابسته نیستند.

#### `GET /{short_code}`

`API-LNK-01` · مرجع `v_edge_short_links`، `click_events` · `BR-LNK-201/202/203/204`

- **Auth/RBAC** عمومی، بدون auth.
- **Rate limit** `edge`، طبق بخش ۱
- **Idempotency** بدون کلید. هر بار hit معتبر event_id مستقل دارد و به‌صورت ناهم‌زمان ضبط می‌شود.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `short_code` | string | Y | `^[0-9A-Za-z]{6,8}$`، حساس به بزرگی حروف، غیرترتیبی، شکل نامعتبر 404 |



```http
GET /aB3x9K HTTP/1.1
Host: s.example.invalid

HTTP/1.1 302 Found
Location: https://shop.example.invalid/winter?utm_source=sms&utm_medium=campaign&utm_campaign=winter&utm_content=offer
Cache-Control: no-store, no-cache, must-revalidate
Referrer-Policy: no-referrer
Content-Length: 0
```

lookup از Redis لبه سپس view خصوصی لبه. فقدان منبع یا کد لغوشده `404`، کد فعال با expires_at منقضی `410` و عدم دسترسی به view همراه نبود cache معتبر `503`. برای preview ثبت رویداد به broker مستقل و بدون wait در پاسخ انجام می‌شود. query درخواست وارد `Location` یا لاگ نمی‌شود.

**`302 Found`** `Redirect` `Location`، `Cache-Control: no-store, no-cache, must-revalidate` و `Referrer-Policy: no-referrer`، بدنه تهی.

بدنه تهی است.

**خطاهای عملیات** `ERR-SYS-008`، `ERR-SYS-009`، `ERR-LNK-001`، `ERR-LNK-002`، `ERR-LNK-003`، `ERR-SYS-011`

#### `HEAD /{short_code}`

`API-LNK-02` · مرجع `v_edge_short_links`، `click_events.http_method/is_suspected_bot` · `BR-LNK-202`

- **Auth/RBAC** عمومی، همان سطح GET.
- **Rate limit** `edge`، طبق بخش ۱
- **Idempotency** بدون کلید و ثبت raw preview با روش HEAD.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `short_code` | string | Y | همان regex و بررسی GET |



```http
HEAD /aB3x9K HTTP/1.1
Host: s.example.invalid
```

همان status و هدرهای GET، بدون بدنه در همهٔ حالت‌ها. hit معتبر در raw قابل شمارش است و `is_suspected_bot=true` دارد. روش‌های دیگر روی resolver پاسخ 405 می‌گیرند.

**`302 Found`** `RedirectHead` `Location`، `Cache-Control: no-store, no-cache, must-revalidate` و `Referrer-Policy: no-referrer`، بدنه تهی.

بدنه تهی است.

**خطاهای عملیات** `ERR-SYS-008`، `ERR-SYS-009`، `ERR-LNK-001`، `ERR-LNK-002`، `ERR-LNK-003`، `ERR-SYS-011`

#### `GET /api/v1/campaigns/{campaign_id}/analytics/summary`

`API-LNK-03` · مرجع `click_events`، `campaign_recipients`، `sms_cost_ledger` · `BR-LNK-202`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CAMPAIGN_MANAGER` یا `ANALYST`
- **Rate limit** `report`، طبق بخش ۱
- **Idempotency** ندارد، خواندنی.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `campaign_id` | string/uuidv7 | Y | شناسهٔ path با الگوی بخش ۱ |

بدنه ندارد.

scope کمپین و snapshot انتشار بررسی می‌شود. پیش از ارسال شمارها صفر و نسبت‌های بدون مخرج یا هزینه null هستند. `click_capture_partial` پوشش ناقص شناخته‌شده در بازه را نشان می‌دهد.

**`200 OK`** `AnalyticsSummary`

```json
{
  "campaign_id": "0193a7b0-1000-7000-8000-000000000004",
  "as_of": "2026-12-15T09:15:00Z",
  "delivered_count": 90,
  "raw_clicks": 30,
  "verified_human_clicks": 20,
  "unique_human_clickers": 18,
  "human_ctr_pct": 20,
  "cost_per_human_click_irr": 6900,
  "dlr_reconciliation_pending_count": 6,
  "click_capture_partial": false
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-CMP-002`

#### `GET /api/v1/campaigns/{campaign_id}/analytics/breakdown`

`API-LNK-04` · مرجع `click_events` و `campaign_recipients.profile_snapshot` · `BR-LNK-202`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CAMPAIGN_MANAGER` یا `ANALYST`
- **Rate limit** `report`، طبق بخش ۱
- **Idempotency** ندارد، خواندنی.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `campaign_id` | string/uuidv7 | Y | شناسهٔ path با الگوی بخش ۱ |
| `cursor` | string | N | توکن پیوستگی همان فیلتر و مرتب‌سازی |
| `limit` | integer | N | ۱ تا ۱۰۰، پیش‌فرض ۲۰ |
| `group_by` | string | Y | city، province، gender، age_bucket، device_family، os_family یا custom.<attribute_key> فعال و مجاز برای گزارش |



`?group_by=city&limit=20`، ترتیب `group_key ASC` با گروه نامعلوم ثابت در انتها.

جغرافیا، جنسیت، سن گروهی و custom از snapshot انتشار می‌آیند. device/os از اولین کلیک انسانی برای unique و مجموع رخدادهای گروه‌بندی‌شده برای clickها به دست می‌آیند. هر گروه شامل `group_key`, `group_label`, `raw_clicks`, `verified_human_clicks`, `unique_human_clickers` است. بدون مقدار معتبر، group_key برابر `unknown` است. histogram در همهٔ صفحات به‌ازای کل کمپین ثابت است. اولین زمان از `dispatched_at` با نخستین کلیک انسانی غیرمنفی سنجیده می‌شود. کلیک بدون زمان معتبر در `histogram_missing_count` می‌رود. بازه‌ها [0,60)، [60,300)، [300,3600)، [3600,86400) و [86400,∞) ثانیه هستند.

**`200 OK`** `AnalyticsBreakdown`

```json
{
  "campaign_id": "0193a7b0-1000-7000-8000-000000000004",
  "as_of": "2026-12-15T09:15:00Z",
  "group_by": "city",
  "data": [
    {
      "group_key": "801",
      "group_label": "شهر نمونه",
      "raw_clicks": 30,
      "verified_human_clicks": 20,
      "unique_human_clickers": 18
    }
  ],
  "meta": {
    "next_cursor": null,
    "has_more": false
  },
  "time_to_first_click_histogram": [
    {
      "from_sec": 0,
      "to_sec": 60,
      "count": 3
    },
    {
      "from_sec": 60,
      "to_sec": 300,
      "count": 10
    },
    {
      "from_sec": 300,
      "to_sec": 3600,
      "count": 2
    },
    {
      "from_sec": 3600,
      "to_sec": 86400,
      "count": 2
    },
    {
      "from_sec": 86400,
      "to_sec": null,
      "count": 0
    }
  ],
  "histogram_missing_count": 1
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-CMP-002`، `ERR-LNK-004`

### F. ورود عکس و بازبینی OCR محلی

`API-OCR-00` نمایهٔ اصلی MVP عکس گوشی از شبکهٔ مانیتور با `DBEAVER_GRID_12COL` و حداکثر `80` ردیف داده در هر فریم است. قواعد عمومی DTO قالب ثابت می‌مانند. نگاشت دقیق دوازده ستون در [SPEC-04E](04-module-ocr-ingestion-spec.md) است. `layout.schema_version=1`، عرض و ارتفاع مرجع عدد صحیح مثبت، `body_top` در ارتفاع و `row_height` مثبت و در تصویر است. آرایهٔ `columns` ۱ تا ۶۴ ستون با `column_key` یکتای ASCII و `0 <= x1 < x2 <= reference_width` دارد. `field_mapping` شیء بسته برای همین ستون‌هاست و هر مقدار `target` یکتا از مسیرهای مخاطب یا `custom.<attribute_key>` و `recognition_profile` یکی از `NUMERIC_PHONE`، `NUMERIC_AGE` یا `PERSIAN_TEXT` است. دقیقاً یک مقصد شماره لازم است. برای سن موجود در عکس، مقصد ورودی `birth_year` با `NUMERIC_AGE` است و Core سال تخمینی و `age_recorded_at` را می‌سازد. حداکثر اندازه و MIME در ingest و با بررسی بایت‌های واقعی کنترل می‌شود. فایل یا محتوای استخراج از شبکهٔ خصوصی خارج نمی‌شود.

نام `batch_id` در path و پاسخ alias صریح `import_batch_id` در SPEC-02 است. `staged_row_id` در path به `staged_contact_id` اشاره می‌کند. `BatchStatus` فقط `UPLOADED`، `PREPROCESSING`، `EXTRACTING`، `READY_FOR_REVIEW`، `COMMITTING`، `COMPLETED`، `FAILED`، `CANCELLED` است. `row_classification` فقط `NEW`، `IN_BATCH_DUPLICATE`، `EXACT_DUPLICATE`، `CONFLICT_UPDATE` یا `INVALID` است. `approval_decision` فقط `PENDING`، `APPROVED` یا `REJECTED` است. خروجی خام فقط به بازبین همان دسته و URL پیش‌نمایش فقط در API خصوصی عرضه می‌شود. `image_preview_ref` مسیر Core است و کلید MinIO یا URL عمومی/امضاشدهٔ مخزن در پاسخ HTTP وجود ندارد.

#### `POST /api/v1/ocr/templates`

`API-OCR-01` · مرجع `ocr_table_templates` · `BR-OCR-201`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN`
- **Rate limit** `write`، طبق بخش ۱
- **Idempotency** الزامی با UUIDv4.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `template_key` | string | Y | slug ASCII ۱ تا ۶۴ |
| `name_fa` | string | Y | trim، ۱ تا ۱۲۰ نویسه |
| `layout` | object | Y | شِمای layout نسخهٔ ۱ و حدود هندسی فوق |
| `field_mapping` | object | Y | رابطهٔ کامل و یکتای ستون‌ها و پروفایل تشخیص |

```json
{
  "template_key": "printed_contacts",
  "name_fa": "جدول شماره همراه",
  "layout": {
    "schema_version": 1,
    "reference_width": 1000,
    "reference_height": 800,
    "body_top": 120,
    "row_height": 30,
    "columns": [
      {
        "column_key": "mobile",
        "x1": 700,
        "x2": 980
      },
      {
        "column_key": "name",
        "x1": 350,
        "x2": 680
      },
      {
        "column_key": "age_source",
        "x1": 280,
        "x2": 340
      }
    ]
  },
  "field_mapping": {
    "mobile": {
      "target": "phone_e164",
      "recognition_profile": "NUMERIC_PHONE"
    },
    "name": {
      "target": "first_name",
      "recognition_profile": "PERSIAN_TEXT"
    },
    "age_source": {
      "target": "birth_year",
      "recognition_profile": "NUMERIC_AGE"
    }
  }
}
```

نسخهٔ اول را می‌سازد. کلید موجود فقط از طریق نسخه‌سازی PATCH قابل تغییر است.

**`201 Created`** `OcrTableTemplate` همراه `ETag` جاری.

```json
{
  "template_id": "0193a7b0-1000-7000-8000-000000000015",
  "template_key": "printed_contacts",
  "template_version": 1,
  "name_fa": "جدول شماره همراه",
  "layout": {
    "schema_version": 1,
    "reference_width": 1000,
    "reference_height": 800,
    "body_top": 120,
    "row_height": 30,
    "columns": [
      {
        "column_key": "mobile",
        "x1": 700,
        "x2": 980
      },
      {
        "column_key": "name",
        "x1": 350,
        "x2": 680
      },
      {
        "column_key": "age_source",
        "x1": 280,
        "x2": 340
      }
    ]
  },
  "field_mapping": {
    "mobile": {
      "target": "phone_e164",
      "recognition_profile": "NUMERIC_PHONE"
    },
    "name": {
      "target": "first_name",
      "recognition_profile": "PERSIAN_TEXT"
    },
    "age_source": {
      "target": "birth_year",
      "recognition_profile": "NUMERIC_AGE"
    }
  },
  "created_at": "2026-12-15T09:00:00Z",
  "retired_at": null
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-002`، `ERR-SYS-003`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-OCR-001`

#### `GET /api/v1/ocr/templates`

`API-OCR-02` · مرجع `ocr_table_templates`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CRM_OCR_OPERATOR`
- **Rate limit** `read`، طبق بخش ۱
- **Idempotency** ندارد، خواندنی.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `cursor` | string | N | توکن پیوستگی همان فیلتر و مرتب‌سازی |
| `limit` | integer | N | ۱ تا ۱۰۰، پیش‌فرض ۲۰ |
| `template_key` | string | N | slug ASCII تا ۶۴ |
| `active_only` | boolean | N | true پیش‌فرض، false شامل نسخهٔ بازنشسته |



`?active_only=true&limit=20`، ترتیب `(template_key ASC,template_version DESC,template_id ASC)`.

**`200 OK`** `Page<OcrTableTemplate>`

```json
{
  "data": [
    {
      "template_id": "0193a7b0-1000-7000-8000-000000000015",
      "template_key": "printed_contacts",
      "template_version": 1,
      "name_fa": "جدول شماره همراه",
      "layout": {
        "schema_version": 1,
        "reference_width": 1000,
        "reference_height": 800,
        "body_top": 120,
        "row_height": 30,
        "columns": [
          {
            "column_key": "mobile",
            "x1": 700,
            "x2": 980
          },
          {
            "column_key": "name",
            "x1": 350,
            "x2": 680
          },
          {
            "column_key": "age_source",
            "x1": 280,
            "x2": 340
          }
        ]
      },
      "field_mapping": {
        "mobile": {
          "target": "phone_e164",
          "recognition_profile": "NUMERIC_PHONE"
        },
        "name": {
          "target": "first_name",
          "recognition_profile": "PERSIAN_TEXT"
        },
        "age_source": {
          "target": "birth_year",
          "recognition_profile": "NUMERIC_AGE"
        }
      },
      "created_at": "2026-12-15T09:00:00Z",
      "retired_at": null
    }
  ],
  "meta": {
    "next_cursor": null,
    "has_more": false
  }
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`

#### `PATCH /api/v1/ocr/templates/{template_id}`

`API-OCR-03` · مرجع `ocr_table_templates` · `BR-OCR-201`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN`
- **Rate limit** `write`، طبق بخش ۱
- **Idempotency** برای نسخه‌سازی با `If-Match` و کلید UUIDv4 لازم.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `template_id` | string/uuidv7 | Y | شناسهٔ path با الگوی بخش ۱ |
| `If-Match` | header | Y | ETag فعلی تصور بازبینی یا قالب |
| `name_fa` | string | N | trim، ۱ تا ۱۲۰ نویسه |
| `layout` | object | N | شِمای layout نسخهٔ ۱ و حدود هندسی فوق |
| `field_mapping` | object | N | رابطهٔ کامل و یکتای ستون‌ها و پروفایل تشخیص |

```json
{
  "name_fa": "جدول شماره همراه و سن"
}
```

حداقل یک تغییر. Core نسخهٔ تازه با شناسهٔ تازه می‌سازد، نسخهٔ فعلی را در همان تراکنش بازنشسته می‌کند و دادهٔ batch قبلی دست‌نخورده می‌ماند. قفل کلید قالب جلوی نسخه‌سازی هم‌زمان را می‌گیرد.

**`201 Created`** `OcrTableTemplate` همراه `ETag` جاری.

```json
{
  "template_id": "0193a7b0-1000-7000-8000-000000000019",
  "template_key": "printed_contacts",
  "template_version": 2,
  "name_fa": "جدول شماره همراه و سن",
  "layout": {
    "schema_version": 1,
    "reference_width": 1000,
    "reference_height": 800,
    "body_top": 120,
    "row_height": 30,
    "columns": [
      {
        "column_key": "mobile",
        "x1": 700,
        "x2": 980
      },
      {
        "column_key": "name",
        "x1": 350,
        "x2": 680
      },
      {
        "column_key": "age_source",
        "x1": 280,
        "x2": 340
      }
    ]
  },
  "field_mapping": {
    "mobile": {
      "target": "phone_e164",
      "recognition_profile": "NUMERIC_PHONE"
    },
    "name": {
      "target": "first_name",
      "recognition_profile": "PERSIAN_TEXT"
    },
    "age_source": {
      "target": "birth_year",
      "recognition_profile": "NUMERIC_AGE"
    }
  },
  "created_at": "2026-12-15T09:15:00Z",
  "retired_at": null
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-004`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-007`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-SYS-002`، `ERR-SYS-003`، `ERR-OCR-001`، `ERR-OCR-002`

#### `POST /api/v1/ocr/batches`

`API-OCR-04` · مرجع `import_batches`، `import_source_images` · `BR-OCR-210`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CRM_OCR_OPERATOR`
- **Rate limit** `upload`، طبق بخش ۱
- **Idempotency** الزامی با UUIDv4.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `template_id` | multipart text / uuidv7 | Y | نسخهٔ فعال قالب |
| `images` | multipart binary[] | Y | ۱ تا ۱۰ فایل با MIME `image/jpeg`، `image/png`، `image/webp`، `image/heic` یا `image/heif`، حداکثر ۱۰ MiB برای هر فایل و ۵۰ MiB مجموع |
| `Idempotency-Key` | header/UUIDv4 | Y | fingerprint از قالب و ترتیب SHA-256 بایت فایل‌ها |



```http
POST /api/v1/ocr/batches HTTP/1.1
Content-Type: multipart/form-data; boundary=ocr-example
Idempotency-Key: 7c38cddc-dbab-4f66-8bf5-f2211c6f0038

--ocr-example
Content-Disposition: form-data; name="template_id"

0193a7b0-1000-7000-8000-000000000015
--ocr-example
Content-Disposition: form-data; name="images"; filename="table.jpg"
Content-Type: image/jpeg

<JPEG bytes>
--ocr-example--
```

محدودیت‌ها پیش‌فرض پیشنهادی API-ASM-03 هستند. محتوای ناسازگار با MIME رد می‌شود. `HEIC/HEIF` پس از بررسی نوع واقعی و کران decode، در شبکهٔ داخلی decode و برای preview به JPEG/PNG تبدیل می‌شود. تماس بیرونی یا بارگذاری در سرویس تبدیل مجاز نیست. هش یکسان در batch دوباره وارد صف نمی‌شود و به همان تصویر نسبت داده می‌شود. تکرار بین batch به شکل `duplicate_image_warnings` و فقط با شناسهٔ مجاز نشان داده می‌شود. ذخیرهٔ خصوصی تصویر، ثبت دسته و outbox پیش از 202 هستند.

**`202 Accepted`** `OcrBatch` با `Location` خصوصی جزئیات همان batch.

```json
{
  "batch_id": "0193a7b0-1000-7000-8000-000000000013",
  "template_id": "0193a7b0-1000-7000-8000-000000000015",
  "status": "UPLOADED",
  "source_image_count": 1,
  "staged_row_count": 0,
  "approved_row_count": 0,
  "review_revision": 1,
  "approved_revision": null,
  "merge_policy": null,
  "committed_at": null,
  "created_at": "2026-12-15T09:00:00Z",
  "updated_at": "2026-12-15T09:00:00Z",
  "failure_reason_code": null,
  "duplicate_image_warnings": [
    {
      "source_image_id": "0193a7b0-1000-7000-8000-000000000012",
      "duplicate_of_image_id": null,
      "code": "DUPLICATE_IMAGE"
    }
  ]
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-002`، `ERR-SYS-003`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-OCR-002`، `ERR-OCR-003`

#### `GET /api/v1/ocr/batches/{batch_id}`

`API-OCR-05` · مرجع `import_batches`، `import_source_images`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CRM_OCR_OPERATOR` و ACL همان batch.
- **Rate limit** `read`، طبق بخش ۱
- **Idempotency** ندارد، خواندنی.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `batch_id` | string/uuidv7 | Y | شناسهٔ path با الگوی بخش ۱ |

بدنه ندارد.

شمار پیشرفت از خود batch و نتیجهٔ staging است. هشدار تکرار دارای `source_image_id`، `duplicate_of_image_id` قابل رویت یا null و `code=DUPLICATE_IMAGE` است. برای batch حذف یا خارج ACL پاسخ 404.

**`200 OK`** `OcrBatch` همراه `ETag` جاری.

```json
{
  "batch_id": "0193a7b0-1000-7000-8000-000000000013",
  "template_id": "0193a7b0-1000-7000-8000-000000000015",
  "status": "READY_FOR_REVIEW",
  "source_image_count": 1,
  "staged_row_count": 1,
  "approved_row_count": 0,
  "review_revision": 1,
  "approved_revision": null,
  "merge_policy": null,
  "committed_at": null,
  "created_at": "2026-12-15T09:00:00Z",
  "updated_at": "2026-12-15T09:15:00Z",
  "failure_reason_code": null,
  "duplicate_image_warnings": []
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-OCR-004`

#### `GET /api/v1/ocr/batches/{batch_id}/staged-contacts`

`API-OCR-06` · مرجع `staged_contacts`، `import_source_images` · `BR-OCR-202`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CRM_OCR_OPERATOR` و مجوز بازبینی batch.
- **Rate limit** `read`، طبق بخش ۱
- **Idempotency** ندارد، خواندنی.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `batch_id` | string/uuidv7 | Y | شناسهٔ path با الگوی بخش ۱ |
| `cursor` | string | N | توکن پیوستگی همان فیلتر و مرتب‌سازی |
| `limit` | integer | N | ۱ تا ۱۰۰، پیش‌فرض ۲۰ |
| `row_classification` | ocr_row_classification | N | یکی از پنج enum SPEC-02 |
| `low_confidence_only` | boolean | N | true یعنی حداقل یک امتیاز پایین‌تر از آستانهٔ قابل تنظیم، پیشنهادی 0.85 |



`?row_classification=CONFLICT_UPDATE&low_confidence_only=false&limit=20`، ترتیب `(source_image_id,source_row_index,staged_contact_id)`.

بلوک `normalized` همان قواعد مخاطب و مقادیر nullable staging دارد. `field_confidence` شیء از کلید فیلد به عدد 0..1 است. `validation_errors` رشتهٔ field و code و severity (ERROR یا WARNING) دارد. `conflict_diff` فقط زیرمجموعهٔ فیلدهای قابل ویرایش با current_value و staged_value هم‌نوع یا null است. وضعیت PII خام فقط در همین مرز خصوصی و با no-store است.

**`200 OK`** `Page<StagedContact>`

```json
{
  "data": [
    {
      "staged_contact_id": "0193a7b0-1000-7000-8000-000000000014",
      "batch_id": "0193a7b0-1000-7000-8000-000000000013",
      "source_image_id": "0193a7b0-1000-7000-8000-000000000012",
      "source_row_index": 0,
      "image_preview_ref": "/api/v1/ocr/batches/0193a7b0-1000-7000-8000-000000000013/images/0193a7b0-1000-7000-8000-000000000012",
      "source_regions": {
        "mobile": {
          "x": 700,
          "y": 120,
          "width": 280,
          "height": 30
        }
      },
      "raw_extracted_payload": {
        "schema_version": 1,
        "raw_phone": "۰۹۱۲۰۰۰۱۲۳۴",
        "raw_first_name": "نگار",
        "raw_age_or_birth": "۳۴"
      },
      "normalized": {
        "phone_e164": "+989120001234",
        "first_name": "نگار",
        "last_name": null,
        "gender": null,
        "birth_date": null,
        "birth_year": 1992,
        "age_recorded_at": "2026-12-15T09:00:00Z",
        "province_id": null,
        "city_id": null,
        "custom_attributes": {}
      },
      "field_confidence": {
        "phone_e164": 0.98,
        "first_name": 0.97,
        "birth_year": 0.93
      },
      "row_classification": "CONFLICT_UPDATE",
      "validation_errors": [],
      "matched_contact_id": "0193a7b0-1000-7000-8000-000000000002",
      "matched_contact_version": 1,
      "conflict_diff": [
        {
          "field": "first_name",
          "current_value": "نگین",
          "staged_value": "نگار"
        }
      ],
      "reviewer_edits": {},
      "approval_decision": "PENDING",
      "reviewed_revision": null,
      "reviewed_by": null,
      "reviewed_at": null
    }
  ],
  "meta": {
    "next_cursor": null,
    "has_more": false
  }
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-OCR-004`

#### `GET /api/v1/ocr/batches/{batch_id}/images/{source_image_id}`

`API-OCR-07` · مرجع `import_source_images` · `BR-OCR-230`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CRM_OCR_OPERATOR` و مجوز بازبینی همان batch و تصویر.
- **Rate limit** `read`، طبق بخش ۱
- **Idempotency** ندارد، خواندنی.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `batch_id` | string/uuidv7 | Y | شناسهٔ path با الگوی بخش ۱ |
| `source_image_id` | string/uuidv7 | Y | شناسهٔ path با الگوی بخش ۱ |



```http
GET /api/v1/ocr/batches/0193a7b0-1000-7000-8000-000000000013/images/0193a7b0-1000-7000-8000-000000000012 HTTP/1.1
Accept: image/jpeg
```

Core پس از کنترل رابطهٔ تصویر و دسته، فایل خصوصی بررسی‌شده را stream می‌کند. برای منبع `HEIC/HEIF`، preview فقط مشتق JPEG/PNG بررسی‌شده است. تراکنش `COMPLETED` یا `CANCELLED` preview را فوراً می‌بندد. تا احراز حذف، preview پاسخ `404 ERR-OCR-004` می‌دهد. پس از احراز حذف برای عامل مجاز، پاسخ `410 ERR-OCR-005` است. خروجی مستقیم MinIO یا presigned URL به مرورگر داده نمی‌شود.

**`200 OK`** `OcrImage` بایت تصویر با `Content-Type: image/jpeg`, `image/png` یا `image/webp` و `Cache-Control: no-store` مطابق فایل تأییدشده.

نمونهٔ wire در بخش نمونهٔ این عملیات آمده است.

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-OCR-004`، `ERR-OCR-005`

#### `PATCH /api/v1/ocr/batches/{batch_id}/staged-contacts/{staged_row_id}`

`API-OCR-08` · مرجع `staged_contacts`، `import_batches` · `BR-OCR-202/216/217`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CRM_OCR_OPERATOR` و مجوز بازبین همان batch.
- **Rate limit** `write`، طبق بخش ۱
- **Idempotency** کنترل idempotent با نسخهٔ batch و `If-Match`.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `batch_id` | string/uuidv7 | Y | شناسهٔ path با الگوی بخش ۱ |
| `staged_row_id` | string/uuidv7 | Y | شناسهٔ path با الگوی بخش ۱ |
| `If-Match` | header | Y | ETag فعلی تصور بازبینی یا قالب |
| `review_revision` | int64 | Y | مثبت و برابر آخرین revision دسته |
| `reviewer_edits` | object | N | حداقل یک فیلد Core/عرف custom قابل ویرایش، patch بر فیلدهای موجود، بدون اثر بر contacts |
| `approval_decision` | enum | N | PENDING، APPROVED یا REJECTED، REJECTED یعنی کنار گذاشتن |

```json
{
  "review_revision": 1,
  "reviewer_edits": {
    "first_name": "نگار"
  },
  "approval_decision": "APPROVED"
}
```

حداقل یک edit یا decision. فقط READY_FOR_REVIEW. تغییر محتوا revision دسته را جلو می‌برد و تصمیم ردیف‌های متأثر را PENDING می‌کند. تصمیم قبلی ردیف‌های بی‌تغییر فقط پس از کنترل عدم تغییر داده و تعارض، به revision تازه منتقل می‌شود. decision بدون تغییر محتوا در همان revision ثبت می‌شود. INVALID یا خطای ERROR قابل APPROVED نیست. ETag از نسخهٔ دسته و تغییرات بازبینی تحت قفل محاسبه می‌شود.

**`200 OK`** `StagedReview` همراه `ETag` جاری.

```json
{
  "review_revision": 2,
  "staged_contact": {
    "staged_contact_id": "0193a7b0-1000-7000-8000-000000000014",
    "batch_id": "0193a7b0-1000-7000-8000-000000000013",
    "source_image_id": "0193a7b0-1000-7000-8000-000000000012",
    "source_row_index": 0,
    "image_preview_ref": "/api/v1/ocr/batches/0193a7b0-1000-7000-8000-000000000013/images/0193a7b0-1000-7000-8000-000000000012",
    "source_regions": {
      "mobile": {
        "x": 700,
        "y": 120,
        "width": 280,
        "height": 30
      }
    },
    "raw_extracted_payload": {
      "schema_version": 1,
      "raw_phone": "۰۹۱۲۰۰۰۱۲۳۴",
      "raw_first_name": "نگار",
      "raw_age_or_birth": "۳۴"
    },
    "normalized": {
      "phone_e164": "+989120001234",
      "first_name": "نگار",
      "last_name": null,
      "gender": null,
      "birth_date": null,
      "birth_year": 1992,
      "age_recorded_at": "2026-12-15T09:00:00Z",
      "province_id": null,
      "city_id": null,
      "custom_attributes": {}
    },
    "field_confidence": {
      "phone_e164": 0.98,
      "first_name": 0.97,
      "birth_year": 0.93
    },
    "row_classification": "CONFLICT_UPDATE",
    "validation_errors": [],
    "matched_contact_id": "0193a7b0-1000-7000-8000-000000000002",
    "matched_contact_version": 1,
    "conflict_diff": [
      {
        "field": "first_name",
        "current_value": "نگین",
        "staged_value": "نگار"
      }
    ],
    "reviewer_edits": {
      "first_name": "نگار"
    },
    "approval_decision": "APPROVED",
    "reviewed_revision": 2,
    "reviewed_by": "0193a7b0-1000-7000-8000-000000000001",
    "reviewed_at": "2026-12-15T09:15:00Z"
  }
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-004`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-007`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-OCR-004`، `ERR-OCR-006`، `ERR-OCR-007`

#### `POST /api/v1/ocr/batches/{batch_id}/commit`

`API-OCR-09` · مرجع `import_batches`، `staged_contacts`، `contacts` · `BR-OCR-216/217/218/219`

- **Auth/RBAC** Bearer JWT، نقش `PLATFORM_ADMIN` یا `CRM_OCR_OPERATOR` و اختیار commit دسته.
- **Rate limit** `write`، طبق بخش ۱
- **Idempotency** الزامی با UUIDv4.

**ورودی**

| Field | Type | Required | Rules |
| --- | --- | --- | --- |
| `batch_id` | string/uuidv7 | Y | شناسهٔ path با الگوی بخش ۱ |
| `If-Match` | header | Y | ETag فعلی تصور بازبینی یا قالب |
| `review_revision` | int64 | Y | نسخهٔ فعلی صریح و مثبت |
| `merge_policy` | ocr_merge_policy | Y | SKIP_EXISTING، FILL_EMPTY_ONLY یا OVERWRITE_WITH_NEW |

```json
{
  "review_revision": 2,
  "merge_policy": "FILL_EMPTY_ONLY"
}
```

فقط READY_FOR_REVIEW و ردیف APPROVED همان نسخه، بدون INVALID یا خطای باز برای ردیف مشمول. سرور `commit_key` پایدار و وضعیت COMMITTING را اتمیک رزرو می‌کند. worker پیش از هر write کل قفل و نسخهٔ تماس‌ها را بررسی می‌کند. رقابت، همهٔ اثرها را rollback و نسخهٔ بازبینی تازه لازم می‌کند. فقط COMPLETED یعنی ثبت اتمیک موفق. وضعیت از GET و شناسهٔ batch پیگیری می‌شود.

**`202 Accepted`** `OcrBatch` همراه `ETag` جاری.

```json
{
  "batch_id": "0193a7b0-1000-7000-8000-000000000013",
  "template_id": "0193a7b0-1000-7000-8000-000000000015",
  "status": "COMMITTING",
  "source_image_count": 1,
  "staged_row_count": 1,
  "approved_row_count": 1,
  "review_revision": 2,
  "approved_revision": 2,
  "merge_policy": "FILL_EMPTY_ONLY",
  "committed_at": null,
  "created_at": "2026-12-15T09:00:00Z",
  "updated_at": "2026-12-15T09:15:00Z",
  "failure_reason_code": null,
  "duplicate_image_warnings": []
}
```

**خطاهای عملیات** `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002`، `ERR-SYS-002`، `ERR-SYS-003`، `ERR-SYS-005`، `ERR-SYS-006`، `ERR-SYS-008`، `ERR-SYS-009`، `ERR-SYS-010`، `ERR-SYS-004`، `ERR-SYS-007`، `ERR-OCR-004`، `ERR-OCR-006`، `ERR-OCR-007`

## 4. کاتالوگ مرکزی خطا

URI نوع خطا URN ثابت است. برای روش نامجاز روی مسیر موجود، پاسخ `ERR-SYS-011` همراه `Allow` است. [RFC 9457، جانشین RFC 7807](https://www.rfc-editor.org/rfc/rfc9457)

| Error Code | HTTP Status | Problem type URI | Trigger Condition | Client Recovery Action |
| --- | --- | --- | --- | --- |
| `ERR-AUTH-001` | `401` | `urn:crm:problem:auth:001` | اعتبارنامه, JWT یا کلید برنامه نامعتبر، غایب یا منقضی است. | اعتبارنامهٔ تازه بگیرید و برای Bearer از WWW-Authenticate استفاده کنید. |
| `ERR-AUTH-002` | `403` | `urn:crm:problem:auth:002` | نقش، scope، Origin یا CSRF کافی نیست. | با نقش و مبدأ مجاز اقدام کنید. |
| `ERR-AUTH-003` | `401` | `urn:crm:problem:auth:003` | کد ورود مصرف‌شده یا با هویت/PKCE نامنطبق است. | ورود تازه را آغاز کنید. |
| `ERR-AUTH-004` | `401` | `urn:crm:problem:auth:004` | کوکی refresh منقضی یا نسل آن باطل است. | نشست تازه ایجاد کنید. |
| `ERR-CRM-001` | `409` | `urn:crm:problem:crm:001` | کلید تعریف ویژگی پیش‌تر رزرو شده است. | تعریف قبلی یا کلید تازه را انتخاب کنید. |
| `ERR-CRM-002` | `404` | `urn:crm:problem:crm:002` | تعریف ویژگی پیدا نشد. | رجیستری را بازخوانی کنید. |
| `ERR-CRM-003` | `422` | `urn:crm:problem:crm:003` | نوع، گزینه، تاریخ، جغرافیا یا ویژگی با رجیستری سازگار نیست. | فیلد را مطابق دادهٔ مرجع اصلاح کنید. |
| `ERR-CRM-004` | `409` | `urn:crm:problem:crm:004` | شماره به مخاطب موجود یا حذف نرم‌شده تعلق دارد. | مخاطب موجود را طبق مجوز مدیریت کنید. |
| `ERR-CRM-005` | `404` | `urn:crm:problem:crm:005` | مخاطب فعال و مجاز پیدا نشد. | شناسه را بازخوانی کنید. |
| `ERR-CRM-006` | `422` | `urn:crm:problem:crm:006` | Filter AST، عملگر، predicate یا سقف ساختار نامعتبر است. | AST را مطابق نسخه و رجیستری اصلاح کنید. |
| `ERR-CRM-007` | `404` | `urn:crm:problem:crm:007` | بخش قابل ویرایش پیدا نشد. | بخش موجود را انتخاب کنید. |
| `ERR-CMP-001` | `422` | `urn:crm:problem:cmp:001` | الگو، خط تبلیغاتی، زمان یا مقصد/UTM قید ورودی را ندارد. | الگو، خط و مقصد معتبر انتخاب کنید. |
| `ERR-CMP-002` | `404` | `urn:crm:problem:cmp:002` | کمپین مجاز پیدا نشد. | شناسه و دسترسی را بررسی کنید. |
| `ERR-CMP-003` | `409` | `urn:crm:problem:cmp:003` | گذار در وضعیت فعلی مجاز نیست یا عملیات پیشین در جریان است. | وضعیت را بازخوانی و گذار مجاز را انتخاب کنید. |
| `ERR-CMP-004` | `409` | `urn:crm:problem:cmp:004` | نسخهٔ snapshot با نسخهٔ تصویب‌پذیر برابر نیست. | نسخه و برآورد فعلی را بازخوانی کنید. |
| `ERR-CMP-005` | `422` | `urn:crm:problem:cmp:005` | برآورد بیشتر از بودجهٔ کمپین است. | بودجه/پیکربندی را اصلاح و نسخه را آماده کنید. |
| `ERR-CMP-006` | `422` | `urn:crm:problem:cmp:006` | ماندهٔ معتبر کافی یا snapshot موجودی تازه در دسترس نیست. | اعتبار یا snapshot حساب را به‌روز کنید. |
| `ERR-CMP-007` | `409` | `urn:crm:problem:cmp:007` | ساعات سکوت یا علت توقف هنوز ادامهٔ اجرا را منع می‌کند. | تا پنجرهٔ مجاز یا رفع علت صبر کنید. |
| `ERR-SMS-001` | `422` | `urn:crm:problem:sms:001` | نمونه، جای‌نگهدار، طول پیوند یا پسوند نامعتبر است. | ورودی پیش‌نمایش را اصلاح کنید. |
| `ERR-SMS-002` | `404` | `urn:crm:problem:sms:002` | حساب ارائه‌دهندهٔ مجاز پیدا نشد. | شناسه و قلمرو حساب را بررسی کنید. |
| `ERR-SMS-003` | `409` | `urn:crm:problem:sms:003` | بازهٔ تعرفه هم‌پوشان است یا نسخهٔ تاریخی باید حفظ شود. | بازهٔ تازه و غیرهم‌پوشان انتخاب کنید. |
| `ERR-SMS-004` | `422` | `urn:crm:problem:sms:004` | بازهٔ زمانی یا ترکیب فیلتر هزینه ناسازگار است. | بازه و مالک هزینه را اصلاح کنید. |
| `ERR-SMS-005` | `401` | `urn:crm:problem:sms:005` | امضای DLR یا timestamp حساب نامعتبر است. | با secret و مهر زمان معتبر امضا کنید. |
| `ERR-SMS-006` | `403` | `urn:crm:problem:sms:006` | مبدأ یا حساب برای webhook فعال نیست. | حساب و IP را بررسی کنید یا از poller استفاده کنید. |
| `ERR-SMS-007` | `422` | `urn:crm:problem:sms:007` | وضعیت یا مرجع DLR با پروفایل آداپتور منطبق نیست. | رخداد قابل نگاشت ارسال کنید. |
| `ERR-SMS-008` | `409` | `urn:crm:problem:sms:008` | هویت DLR سابق با معنای متعارض بازپخش شده است. | شناسهٔ رخداد و پروفایل را بررسی کنید. |
| `ERR-OTP-001` | `422` | `urn:crm:problem:otp:001` | شماره به هویت همراه معتبر تبدیل نشد. | شمارهٔ همراه ایران را اصلاح کنید. |
| `ERR-OTP-002` | `422` | `urn:crm:problem:otp:002` | tokens یا purpose با پترن و برنامه سازگار نیست. | فقط پارامترها و purpose تاییدشده را بفرستید. |
| `ERR-OTP-003` | `422` | `urn:crm:problem:otp:003` | نگاشت پترن یا خط خدماتی معتبر در دسترس یا مجاز نیست. | تایید پترن/خط را بررسی کنید. |
| `ERR-OTP-004` | `429` | `urn:crm:problem:otp:004` | cooldown شماره، سقف یا نرخ برنامه عبور کرده است. | طبق Retry-After با همان کلید retry کنید. |
| `ERR-OTP-005` | `503` | `urn:crm:problem:otp:005` | رزرو، سهمیه یا ثبت dispatch قطعی نیست. | بعد از وقفه با همان کلید بررسی کنید. |
| `ERR-OTP-006` | `404` | `urn:crm:problem:otp:006` | dispatch متعلق به برنامه یا حساب مدیریتی مجاز نیست. | شناسه را از رسید یا فهرست مجاز بگیرید. |
| `ERR-OTP-007` | `409` | `urn:crm:problem:otp:007` | app_key تکراری، چرخش متعارض یا تنظیم ناسازگار با وضعیت فعال است. | نسخهٔ جاری را بخوانید و تنظیم معتبر ارائه کنید. |
| `ERR-OTP-008` | `409` | `urn:crm:problem:otp:008` | نگاشت نسخهٔ پترن برای حساب و خط قبلاً ثبت شده است. | نسخه یا نگاشت معتبر دیگری انتخاب کنید. |
| `ERR-LNK-001` | `404` | `urn:crm:problem:lnk:001` | کد معتبر و فعال پیدا نشد یا شکل مسیر نامعتبر است. | لینک اصلی را بررسی کنید. |
| `ERR-LNK-002` | `410` | `urn:crm:problem:lnk:002` | لینک شناخته‌شده منقضی است. | لینک جدید دریافت کنید. |
| `ERR-LNK-003` | `503` | `urn:crm:problem:lnk:003` | cache معتبر و دسترسی به نمای لبه وجود ندارد. | پس از وقفه پیوند را باز کنید. |
| `ERR-LNK-004` | `422` | `urn:crm:problem:lnk:004` | بُعد تعریف نشده یا برای گزارش مجاز نیست. | group_by معتبر انتخاب کنید. |
| `ERR-OCR-001` | `422` | `urn:crm:problem:ocr:001` | هندسه، نگاشت یا نسخهٔ قالب نامعتبر است. | چیدمان و نگاشت را اصلاح کنید. |
| `ERR-OCR-002` | `404` | `urn:crm:problem:ocr:002` | قالب مجاز یا نسخهٔ فعال پیدا نشد. | نسخهٔ فعال قالب را انتخاب کنید. |
| `ERR-OCR-003` | `413` | `urn:crm:problem:ocr:003` | اندازهٔ فایل یا مجموع multipart فراتر از حد است. | فایل یا دسته را کوچک‌تر کنید. |
| `ERR-OCR-004` | `404` | `urn:crm:problem:ocr:004` | ردیف، دسته یا تصویر در قلمرو مجاز پیدا نشد. | شناسه و مجوز batch را بررسی کنید. |
| `ERR-OCR-005` | `410` | `urn:crm:problem:ocr:005` | نسخهٔ تصویر طبق سیاست نگهداری پاک شده است. | از دادهٔ متنی مجاز باقی‌مانده استفاده کنید. |
| `ERR-OCR-006` | `409` | `urn:crm:problem:ocr:006` | وضعیت برای بازبینی/ثبت مناسب نیست یا revision منقضی شده است. | دسته را بازخوانی و دوباره بازبینی کنید. |
| `ERR-OCR-007` | `422` | `urn:crm:problem:ocr:007` | ردیف مشمول INVALID، خطای مسدودکننده یا سیاست/تصمیم نامعتبر است. | ردیف را اصلاح یا خارج و نسخهٔ فعلی را تایید کنید. |
| `ERR-SYS-001` | `400` | `urn:crm:problem:sys:001` | JSON، path، query، UUID یا cursor شکل معتبر ندارد یا کلید UUIDv4 لازم غایب است. | ساختار یا cursor را اصلاح کنید. |
| `ERR-SYS-002` | `409` | `urn:crm:problem:sys:002` | کلید idempotency به fingerprint دیگری تعلق دارد یا receipt رازدار منقضی شده است. | برای همان عمل ورودی اولیه و برای عمل جدید کلید تازه را به کار ببرید. |
| `ERR-SYS-003` | `409` | `urn:crm:problem:sys:003` | مالک قبلی کلید در حال ثبت است. | طبق Retry-After همان کلید را دوباره بفرستید. |
| `ERR-SYS-004` | `412` | `urn:crm:problem:sys:004` | If-Match با ETag جاری منطبق نیست. | منبع را بازخوانی و نسخهٔ فعلی را ارسال کنید. |
| `ERR-SYS-005` | `415` | `urn:crm:problem:sys:005` | Content-Type، multipart یا MIME بایت‌ها پشتیبانی نمی‌شود. | محتوای مناسب را بفرستید. |
| `ERR-SYS-006` | `422` | `urn:crm:problem:sys:006` | فیلد خواناست ولی قید DTO رعایت نشده است. | مسیر errors[].field را بررسی کنید. |
| `ERR-SYS-007` | `428` | `urn:crm:problem:sys:007` | If-Match اجباری غایب است. | ETag را از GET یا پاسخ قبلی بگیرید. |
| `ERR-SYS-008` | `429` | `urn:crm:problem:sys:008` | بودجهٔ نرخ عملیات تمام شده است. | تا Retry-After صبر کنید. |
| `ERR-SYS-009` | `500` | `urn:crm:problem:sys:009` | خطای پیش‌بینی‌نشده در سرور ثبت شده است. | trace_id را برای بررسی بدهید و برای retry mutation همان کلید را نگه دارید. |
| `ERR-SYS-010` | `503` | `urn:crm:problem:sys:010` | وابستگی موقتاً در دسترس نیست یا پذیرش را نمی‌توان قطعی کرد. | پس از وقفه با همان کلید تلاش کنید. |
| `ERR-SYS-011` | `405` | `urn:crm:problem:sys:011` | روش HTTP برای مسیر موجود مجاز نیست. | از هدر Allow روش پشتیبانی‌شده را انتخاب کنید. |
| `ERR-BIZ-001` | `404` | `urn:crm:problem:biz:001` | کسب‌وکار یافت نشد | مالک را بازخوانی کنید. |
| `ERR-BIZ-002` | `409` | `urn:crm:problem:biz:002` | نام میزبان قبلاً ثبت شده است | نام دیگری ثبت کنید. |
| `ERR-BIZ-003` | `422` | `urn:crm:problem:biz:003` | دامنه غیرفعال یا متعلق به نشان دیگر است | مالک و تأیید DNS و TLS را کنترل کنید. |
| `ERR-BIZ-004` | `422` | `urn:crm:problem:biz:004` | خط ارسال برای این نشان مجاز نیست | خط تبلیغاتی مجاز را انتخاب کنید. |


## 5. هم‌ترازی OpenAPI 3.1 و تولید کد

- قرارداد اصلی در مرحلهٔ پیاده‌سازی به OpenAPI `3.1` با `operationId` ثابت از شناسهٔ API، serverهای مجزا و security requirement هر عملیات تبدیل می‌شود. `bearerAuth` از نوع `http/bearer`، `otpApiKey` از نوع `apiKey/header` با `X-API-Key` و Edge با `security: []` است. DLR در `paths` تعریف می‌شود زیرا endpoint ورودی پایدار سرویس است. امضا و IP در ingress و schema آداپتور اعتبارسنجی می‌شوند. [OpenAPI 3.1](https://spec.openapis.org/oas/v3.1.0)
- Go با نسخهٔ pin‌شدهٔ `oapi-codegen` سازگار با `3.1`، `strict-server`، adapter nullable، enum، `int64` و request validation تولید می‌کند. validation خام و checkهای سطح دامنه مانند uniqueness، scope یا guard کمپین در middleware و handler باقی می‌مانند. TypeScript با `openapi-typescript` از همان ورودی تولید می‌شود. mapping و serializer دقیق `int64` به `bigint` با حفظ JSON integer آزموده می‌شود. از JSON Schema 2020-12 برای `null` و enum استفاده می‌شود. [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen) · [openapi-typescript](https://openapi-ts.dev/introduction)
- CI نخست schema و مثال‌ها را اعتبارسنجی، سپس تولید کد و مقایسهٔ diff را انجام می‌دهد. fixtureها باید عدم نشت credential، race تکرارپذیری، مبلغ حدی، `If-Match` بدون overwrite، checksum تصویر، بازپخش DLR و Edge بدون PII را پوشش دهند. enumهای مشترک مطابق `SPEC-02` و Problem type از کاتالوگ تثبیت می‌شوند. آزمون decode/encode و validation runtime مستقل از تولید type است.
- نمونهٔ `components.schemas.OtpReceipt`. `tokens` فقط در ورودی قرار دارد و struct پاسخ جداست.

```json
{
  "type": "object",
  "additionalProperties": false,
  "required": ["dispatch_id", "status", "masked_phone", "provider_used", "failover_triggered", "ambiguous_duplicate_risk"],
  "properties": {
    "dispatch_id": {"type": "string", "format": "uuid", "pattern": "^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$"},
    "status": {"type": "string", "enum": ["QUEUED", "DISPATCHING", "FAILOVER_ATTEMPTING", "AMBIGUOUS_PENDING_DLR", "ACCEPTED_BY_PROVIDER", "FAILED", "EXPIRED"]},
    "masked_phone": {"type": "string", "pattern": "^\\+989\\*{6}[0-9]{2}$"},
    "provider_used": {"type": ["string", "null"], "enum": ["KAVENEGAR", "MELIPAYAMAK", "FARAZSMS_IPPANEL", "SMS_IR", "GHASEDAK", "ASANAK", null]},
    "failover_triggered": {"type": "boolean"},
    "ambiguous_duplicate_risk": {"type": "boolean"}
  }
}
```

## 6. ردیابی پذیرش و پرسش‌های باز

| هدف | شاهد API پیشنهادی برای SPEC-06 |
| --- | --- |
| `BG-001` | ویژگی سفارشی و مخاطب همسان، preview با AST نوع‌دار، رد نوع غلط و جلوگیری از overwrite هم‌زمان. |
| `BG-002`، `BG-003` | زمان‌بندی، آماده‌سازی و release با snapshot ثابت و guard هزینه، بازپخش DLR با یک اثر، تعرفهٔ تاریخی و توقف ساعات سکوت. |
| `BG-004` | hit انسانی و HEAD ربات، HTTP 302 بدون اطلاعات فردی، و گزارش دست‌اول در قطع Matomo. |
| `BG-005` | رد تصویر خارج allowlist، بازبینی کنار تصویر، رد commit ردیف INVALID و rollback کامل تعارض نسخه. |
| `BG-006` | دو درخواست هم‌زمان با یک کلید و یک dispatch، 409 برای fingerprint دیگر، استقلال کنترل نرخ و رضایت و آزمون هر دو سیاست failover. |

| ID | موضوع |
| --- | --- |
| `API-OQ-01` | **Closed (Supervisor Ruling — Applied in `SPEC-04D`)**. `Referrer-Policy: no-referrer` و UTM سطح کمپین فاقد PII پیش‌فرض اجباری MVP هستند. `attach_opaque_click_token` به‌صورت اختیاری با پیش‌فرض `false` تعریف شده است. `true` فقط روی دامنهٔ داخلی First-Party در allowlist Self-Hosted Matomo مجاز است و `sms_cid` توکن غیرترتیبی و غیرقابل معکوس با نگاشت داخلی است. مقصد دیگر `422 ERR-CMP-001` می‌گیرد. PII خام وارد URL، UTM یا رویداد Matomo/GA4 نمی‌شود. ذخیرهٔ flag، allowlist و projection توکن اختیاری `VARCHAR(32)` در [SPEC-02](02-data-model-and-lifecycles.md) همگام شده‌اند. [SPEC-04D](04-module-shortlink-analytics-spec.md) |
| `API-OQ-02` | fixture هر حساب، پروفایل امضای بومی، allowlist IP و نگاشت وضعیت DLR باید روی حساب واقعی تایید شوند. fallback تطبیق، poller مصوب است. |
| `API-OQ-03` | کنترل سیاست blacklist و استثنای سقف تکرار در `API-CMP-01/04/06` تعریف شده‌اند. استثنای سقف بودجه در انتظار تأیید مالک عملیات است. launch سقف مؤثر و مانده را طبق `SPEC-04B` کنترل می‌کند. |
| `API-ASM-01` | [ASSUMPTION - Pending Supervisor Confirmation] سهمیه‌های HTTP پیشنهادی، تلورانس امضای DLR و بازنمایی امن receipt کلید یک‌بارصدور در `60 s` به آزمون بار و امنیت نیاز دارند. پیش‌فرض‌های مصوب OTP قابل تنظیم باقی می‌مانند. |
| `API-ASM-02` | [ASSUMPTION - Pending Supervisor Confirmation] الگوی سازمانی OIDC/PKCE، اتصال CSRF و طول عمر JWT/refresh پیشنهاد شده‌اند. IdP و مسیر callback نیاز به تایید دارند. |
| `API-ASM-03` | [ASSUMPTION - Pending Supervisor Confirmation] حدود AST، payload الگو، کم‌اطمینانی تصویر، MIME، شمار فایل و اندازهٔ بارگذاری اعداد آغاز آزمون‌اند. |

## 7. قرارداد مدیریت کسب‌وکار مطابق [ADR-008](../adrs/ADR-008-multi-business-domains-and-matomo.md)

انتشار این قرارداد برای پیاده‌سازی در PR #29 است. همهٔ مسیرها روی شبکهٔ خصوصی، با توکن `bearerAuth` و نقش `PLATFORM_ADMIN` اجرا می‌شوند. هر POST به `Idempotency-Key` طبق سیاست ۲۴ ساعته نیاز دارد. خطاها از `ProblemResponse` با `application/problem+json` و کاتالوگ بخش ۴ استفاده می‌کنند. درخواست بدون هویت 401 و نقش نامجاز 403 می‌گیرد.

| ID | Method & Path | Request | Response | Domain errors |
| --- | --- | --- | --- | --- |
| `API-BIZ-01` | `GET /api/v1/businesses` | `—` | `200 BusinessPage` |  |
| `API-BIZ-02` | `POST /api/v1/businesses` | `BusinessCreate` | `201 Business` |  |
| `API-BIZ-03` | `GET /api/v1/businesses/{business_id}` | `—` | `200 BusinessDetails` | ERR-BIZ-001 |
| `API-BIZ-04` | `PATCH /api/v1/businesses/{business_id}` | `BusinessPatch` | `200 Business` | ERR-BIZ-001 |
| `API-BIZ-05` | `GET /api/v1/businesses/{business_id}/domains` | `—` | `200 BusinessDomainList` | ERR-BIZ-001 |
| `API-BIZ-06` | `POST /api/v1/businesses/{business_id}/domains` | `DomainRegister` | `201 BusinessDomain` | ERR-BIZ-001, ERR-BIZ-002 |
| `API-BIZ-07` | `PATCH /api/v1/businesses/{business_id}/domains/{domain_id}` | `DomainPatch` | `200 BusinessDomain` | ERR-BIZ-001, ERR-BIZ-003 |
| `API-BIZ-08` | `DELETE /api/v1/businesses/{business_id}/domains/{domain_id}` | `—` | `204 No Content` | ERR-BIZ-001, ERR-BIZ-003 |
| `API-BIZ-09` | `POST /api/v1/businesses/{business_id}/domains/{domain_id}/verify` | `—` | `200 BusinessDomain` | ERR-BIZ-001, ERR-BIZ-003 |
| `API-BIZ-10` | `PUT /api/v1/businesses/{business_id}/sender-lines` | `BusinessLines` | `200 BusinessLines` | ERR-BIZ-001, ERR-BIZ-004 |

در فهرست نشان‌ها `cursor`، `limit` و `status` اختیاری هستند. ترتیب بر اساس زمان ایجاد و شناسه ثابت است. جزئیات شامل دامنه‌ها و خطوط مجاز است. هر نام میزبان کوچک و بدون طرح یا مسیر ثبت می‌شود. ثبت تکراری حتی برای مالک دیگر 409 می‌گیرد. بررسی DNS و TLS با پاسخ 200 وضعیت مشاهده‌شده را برمی‌گرداند. فعال‌سازی فقط پس از تأیید هر دو و به‌صورت اتمیک با تعیین دامنهٔ اصلی مجاز است. دامنهٔ دارای وابستگی تاریخی حذف نمی‌شود. جایگزینی خطوط با فهرست خالی همهٔ مجوزها را پاک می‌کند. درخواست تکراری با شناسهٔ خط یکسان یا دو پیش‌فرض رد می‌شود.

در `CreateCampaignRequest`، `UpdateCampaignRequest` و `Campaign` شناسه‌های `business_id` و `short_domain_id` اختیاری هستند. در `API-CRM-05/06` پارامتر پرس‌وجوی `business_id` مقدار مؤثر `effective_opt_out_marketing` را به پاسخ می‌افزاید. این مسیرها خواندنی هستند. بدنهٔ `API-CRM-08` با `MarketingOptOutRequest` همچنان شیء خالی می‌پذیرد. شناسهٔ اختیاری دامنهٔ لغو را به یک نشان محدود می‌کند. شناسهٔ نامعتبر `ERR-BIZ-001` می‌گیرد. برای `API-OQ-01` بررسی فعال بودن مقصد متعلق به همان نشان پیش‌شرط صدور توکن است.

نمونهٔ ثبت دامنه با دادهٔ آزمایشی

```json
{"hostname":"go.example.invalid","domain_role":"SHORT_LINK"}
```

### کنترل سازگاری و نمونهٔ درخواست

در `API-CMP-01` و `API-CMP-04` خطای `ERR-BIZ-001` به مالک و `ERR-BIZ-003` به دامنه و `ERR-BIZ-004` به خط اشاره می‌کند. در حالت قدیمی، رضایت سراسری همان معنای پیشین را دارد. در درخواست جدید اگر منع سراسری برقرار باشد، بازگشت رضایت نشان به تنهایی ارسال را مجاز نمی‌کند.

نمونهٔ درخواست لغو برای یک کسب‌وکار در `API-CRM-08`

```json
{"business_id":"01940000-0000-7000-8000-000000000001"}
```

نمونهٔ ثبت کسب‌وکار با مرجع منطقی مخزن اسرار در `API-BIZ-02`

```json
{"code":"demo","name_fa":"نمونه","matomo_site_id":7,"default_utm_source":"sms","matomo_token_ref":"vault/demo/tracker"}
```

در `API-BIZ-04` و `API-BIZ-07` مقدار null برای شناسهٔ سایت، ارث‌بری یا توقف ارسال را طبق ADR-008 اعمال می‌کند. حذف فیلد از PATCH مقدار را حفظ می‌کند. مرجع توکن فقط در ورودی پذیرفته می‌شود. پاسخ فهرست، جزئیات، خطا و رویداد حسابرسی مقدار آن را بازتاب نمی‌دهد. ثبت و تغییر تنظیمات تحلیل فقط با نقش مدیر سامانه و بررسی تعلق منبع به نشان انجام می‌شود.
