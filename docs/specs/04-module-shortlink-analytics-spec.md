# 04D — تغییرمسیر پیوند کوتاه و تحلیل انتساب کلیک

## 1. فراداده و محدودهٔ ماژول

| فیلد | مقدار |
| --- | --- |
| Document ID | `SPEC-04D` |
| Version | `1.0.0` |
| Status | `Draft` |
| Module | `LNK` |
| اهداف | `BG-004` برای پیوند اختصاصی، سایت مقصد و انتساب کلیک، `BG-002` برای تثبیت پیوند و هزینهٔ متن واقعی، `BG-001` برای سیگنال بخش‌بندی |
| منابع | [SPEC-00](00-system-overview-and-glossary.md)، [SPEC-01 / Flow C](01-hld-architecture-and-adrs.md#flow-c)، [SPEC-02](02-data-model-and-lifecycles.md)، [SPEC-03](03-api-contracts-and-errors.md)، [SPEC-04A](04-module-crm-segmentation-spec.md)، [SPEC-04B](04-module-campaigns-cost-spec.md) |
| تصمیم‌ها | [ADR-003](../adrs/ADR-003-messaging-broker-and-bulkhead-isolation.md)، [ADR-005](../adrs/ADR-005-click-attribution-and-analytics-stack.md)، [ADR-007](../adrs/ADR-007-deployment-and-shortlink-edge-topology.md)، `API-OQ-01` با رأی سرپرست |
| مبنای اجرا | `ASM-02` تا `25,000` گیرنده در snapshot، `ASM-04` تا `250 RPS` برای `60 s`، و هدف `HLD-TGT-01` با `p95 <= 30 ms` |

`LNK` مالک رزرو پیوند، projection لبه، `First-Party Click Ledger` و read model انتساب است. `CMP` زمان‌بندی، بازنگری snapshot، متن نهایی و `projection_ready_at` را مالک است. `CRM` مصرف‌کنندهٔ سیگنال `clicked_campaign` است. `ACT-01` پیکربندی مقصد و دامنه را مدیریت می‌کند. `ACT-02` از پیوند در کمپین استفاده می‌کند. `ACT-04` خوانندهٔ تحلیل مجاز و `ACT-05` دریافت‌کنندهٔ پیوند است. دامنهٔ سند شامل تحلیل و قرارداد read model است. OCR و انتخاب چیدمان رابط در ماژول‌های مالک تعریف می‌شوند.

## 2. قواعد دامنه

| Rule ID | قاعده و اثر قابل مشاهده |
| --- | --- |
| `BR-LNK-001` | دامنهٔ کوتاه از پیکربندی معتبر سازمان انتخاب می‌شود. DNS، گواهی TLS، مالکیت نام و مسیر `cmd/redirector` پیش از استفاده از شبکهٔ همراه هدف آزموده می‌شوند. پذیرش host روی resolver تطبیق دقیق دامنهٔ پیکربندی‌شده است. تولید متن از `https://{short_host}/{short_code}` و URL واقعی همان گیرنده استفاده می‌کند. پیکربندی دامنه registry عملیاتی است. قرارداد فعلی جدول `short_domains` تعریف نکرده است. |
| `BR-LNK-002` | `landing_url` به‌صورت URL مطلق با parser واحد معتبر می‌شود. تنها scheme وب بررسی می‌شود و MVP طبق `SPEC-03` فقط `https` روی پورت مصوب را می‌پذیرد. `http`، scheme اجرایی مانند `javascript:` و `data:`، userinfo، fragment، IP literal، کاراکتر کنترلی و URL بیش از `2048` بایت رد می‌شوند. host به DNS ASCII lowercase کانونی می‌شود و تطبیق host و پیشوند بخش‌بندی‌شدهٔ path از allowlist دقیق سازمان است. query مقصد فقط کلید و مقدار تأییدشده می‌پذیرد. [OWASP SSRF Prevention](https://cheatsheetseries.owasp.org/cheatsheets/Server_Side_Request_Forgery_Prevention_Cheat_Sheet.html) |
| `BR-LNK-003` | پیکربندی مقصد باید DNS، رکوردهای A/AAAA و زنجیرهٔ CNAME را در انتشار کنترل کند. همهٔ پاسخ‌های غیرعمومی، loopback، private، link-local یا رزروشده و مقصدهای دارای تغییرمسیر به خارج allowlist مردودند. DNS/کنترل مالکیت یا verifier مقصد در مسیر درخواست Edge فراخوانی نمی‌شود. اگر Control Plane بررسی HTTP انجام دهد، فقط مقصد ثابت پس از اعتبارسنجی DNS با اتصال به IP بررسی‌شده، TLS نام دامنه و بدون follow redirect مجاز است. مقصد با تغییر اعتبار باید از انتشار خارج شود. |
| `BR-LNK-004` | `POST /api/v1/campaigns` و `PATCH /api/v1/campaigns/{campaign_id}`، مقصد و opt-in را در همان نسخه اعتبارسنجی می‌کنند. query درخواست عمومی تحت هیچ حالت بخشی از `Location` نیست. `attach_opaque_click_token` بولی اختیاری با پیش‌فرض `false` است. `PATCH` بدون فیلد مقدار فعلی را نگه می‌دارد. `true` با مقصد خالی، مقصد ثالث یا خارج allowlist ماتوموی First-Party با `422 ERR-CMP-001` و مسیر `/attach_opaque_click_token` رد می‌شود. تغییر مقصد یا flag پیش از release تأیید همان revision را باطل می‌کند. |
| `BR-LNK-005` | allowlist توکن، زیرمجموعهٔ مستقل از allowlist عمومی مقصد است. `ACT-01` origin دقیق HTTPS و path مجاز را تنها برای landing تحت مالکیت و عملیات سازمان با مصرف داخلی و Self-Hosted Matomo خصوصی ثبت می‌کند. صفحهٔ مقصد باید پیش از analytics/JS، مصرف و حذف token را در ingress اول‌شخص انجام دهد. برای مقصد با analytics یا redirect خارج از مرز لازم، فعال‌سازی رد می‌شود. هر تغییر allowlist یا rollout بازبینی و ممیزی می‌شود. |
| `BR-LNK-006` | پیش‌فرض کد `8` نویسه و دامنهٔ مجاز آن `^[0-9A-Za-z]{6,8}$` با مقایسهٔ حساس به بزرگی حروف و `COLLATE "C"` است. به‌ازای هر جایگاه از CSPRNG و نمونه‌گیری بدون بایاس استفاده می‌شود. در تعارض PK کد دوباره نمونه‌گیری می‌شود و بودجهٔ پیشنهادی تلاش در `LNK-ASM-01` است. `ux_short_links_recipient` رقابت همان گیرنده را به بازخوانی برنده تبدیل می‌کند. کد منقضی، ابطال‌شده یا redacted هرگز به گیرندهٔ دیگر بازواگذار نمی‌شود. |
| `BR-LNK-007` | رابط داخلی رزرو batch روی `campaign_id`، `snapshot_revision`، مقصد/UTM معتبر و مجموعهٔ زوج‌های `campaign_recipient_id/contact_id` عمل می‌کند. عطف یکسان پس از commit همان کد و URL را می‌دهد. تعارض محتوا برای همان revision نتیجهٔ نوع‌دار داخلی است. گیرندهٔ مشترک در revision پیش از release همان کد را حفظ می‌کند. قالب URL دقیقِ خروجی قبل از رندر و محاسبهٔ `GSM7/UCS2` در `FR-CMP-002` تثبیت می‌شود. حذف عضو، نگاشت همان کد را ابطال می‌کند. |
| `BR-LNK-008` | `short_links` با FK مرکب `(campaign_recipient_id,campaign_id,contact_id)` ذخیره می‌شود. دادهٔ batch ناقص برای release معتبر نیست. ناشر پس از آماده بودن mapping، CAS با `projection_revision` بزرگ‌تر، cache invalidation و نتیجهٔ ثبت‌شدهٔ publish را تکمیل می‌کند. فقط بعد از آن `CMP` می‌تواند `projection_ready_at` ثبت و ارسال را آزاد کند. نسخهٔ دیررس publisher نمی‌تواند نگاشت پیشین را بازگرداند. |
| `BR-LNK-009` | تا موعد `expires_at` (اختیاری) و در غیاب `revoked_at`، نگاشت منتشرشده فعال است. کد فعال و منقضی `410 ERR-LNK-002` دارد. کد ناشناخته، ابطال‌شده، مخفی یا نامعتبر `404 ERR-LNK-001` دارد. API فعلی landing جایگزین با `302` برای کد منقضی ندارد. `410`، فقط شناخته‌شده‌بودن یک کد منقضی را در حد قرارداد نشان می‌دهد و شناسهٔ کمپین، مالک و مقصد را افشا نمی‌کند. پاک‌سازی انتساب تابع `RET-LNK` است. |
| `BR-LNK-010` | `cmd/redirector` ابتدا `redis-edge` با `allkeys-lru` و سپس `v_edge_short_links` در پایگاه جدا را می‌خواند. نقش Edge فقط `SELECT` روی view با `WHERE short_code = $1` دارد. هیچ خواندن از `short_links`، `contacts`، `campaign_recipients` یا Redis OTP مجاز نیست. چهار فیلد projection پایه فقط `short_code/destination_url/utm_params/expires_at` هستند. |
| `BR-LNK-011` | کش مثبت `sl:{short_code}` حداکثر `60 s` از آغاز lookup و مقید به `expires_at` است. زمان انقضا هنگام هر پاسخ بررسی می‌شود. فقط miss قطعی view سالم در cache منفی جدا ذخیره می‌شود. کلید نامعتبر و timeout view در cache منفی ثبت نمی‌شوند. TTL کوتاه و بودجهٔ cache miss در `LNK-ASM-02` آمده‌اند. publisher هر دو نوع کش را باطل می‌کند و پس از نوشتن projection و گرم‌کردن دادهٔ مثبت، release را تا پایان عمر هر miss هم‌زمانِ پیش از publish که قابل ابطال نیست نگه می‌دارد. ابطال اضطراری استفاده از cache hit همان کد را طبق `BR-LNK-204` می‌بندد. |
| `BR-LNK-012` | `GET /{short_code}` و `HEAD /{short_code}` برای mapping معتبر `302 Found`، `Cache-Control: no-store, no-cache, must-revalidate`، `Referrer-Policy: no-referrer` و بدنهٔ تهی دارند. HEAD در همهٔ پاسخ‌ها بدون بدنه است. mapping قطعی ناموجود یا منقضی طبق `BR-LNK-009` پاسخ داده می‌شود. cache نامعتبر همراه با قطع view برابر `503 ERR-LNK-003` است. `OPTIONS` در resolver عمومی و سایر روش‌های نامجاز `405 ERR-SYS-011` با `Allow: GET, HEAD` می‌گیرند. [MDN Referrer-Policy](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Referrer-Policy) |
| `BR-LNK-013` | پذیرش Edge از بودجهٔ `API-SYS-06`، سقف نمونه و کلید شبکهٔ محدود، اتصال و deadline مجزای view و single-flight محدود هر کد استفاده می‌کند. در رد نرخ `429 ERR-SYS-008` و metadata مصوب برمی‌گردد. cache miss flood سهمیهٔ مسیر OTP یا پایگاه تراکنشی را مصرف نمی‌کند. بار سنجش از `ASM-04`، با hit و miss سالم و قطعی broker و Matomo، طبق `HLD-TGT-01` است. |
| `BR-LNK-014` | hit معتبر GET یا HEAD یک `event_id` UUIDv7 و `clicked_at` UTC مستقل می‌گیرد. Edge فقط کد و سیگنال‌های پاک‌شده را در کانال bounded و non-blocking تحویل relay می‌دهد. نوشتن disk، انتظار publisher confirm و ارسال به Matomo خارج از مسیر پاسخ‌اند. قطع broker یا Matomo بر `302` mapping معتبر اثر ندارد. ظرفیت بافر/spool محدود است و سرریز در شمار drop و بازهٔ ناقص گزارش می‌شود. |
| `BR-LNK-015` | هنگام ورود رویداد، worker کد را در نگاشت داخلی می‌خواند و شناسه‌های کمپین، گیرنده و مخاطب را در داخل اضافه می‌کند. `event_dedup_keys` با namespace `CLICK` و کلید SHA-256 از `event_id` و سپس `click_events` در یک commit درج می‌شوند. تکرار بین پارتیشن‌ها از همان رجیستری رد می‌شود. زمان ثبت پارتیشن از `clicked_at` می‌آید. رویداد نامنتسب یا دیرتر از نگهداری از شمار معتبر حذف و با کد علت ممیزی می‌شود. |
| `BR-LNK-016` | Edge، IP معتبر را فقط از اتصال یا proxy مورد اعتماد دریافت می‌کند و HMAC گردان `client_ip_hash` و طبقهٔ شبکه را از دادهٔ محلی می‌سازد. IP خام، header کامل، query و Referer ذخیره نمی‌شوند. UA پاک‌شده و محدود به `256` نویسه است. در UA نامعتبر فقط تهی یا ردهٔ غیرحساس باقی می‌ماند. lookup ASN/Geo-IP در حافظه از فایل نسخه‌دار محلی است. |
| `BR-LNK-017` | ترتیب طبقه‌بندی جدول ۲.۱ قطعی است. `HEAD` و هر `OPTIONS` معتبرِ تحویل‌شده به طبقه‌بند، سپس UA معتبر ربات و سپس ترکیب `0 <= delta_from_dispatch_sec < 2` با طبقهٔ شبکهٔ مجاز خودکار بررسی می‌شوند. `delta_from_dispatch_sec` از `clicked_at - campaign_recipients.dispatched_at` در worker محاسبه می‌شود. زمان نامعلوم یا منفی برای heuristic سریع کافی نیست. `bot_reason` فقط با `is_suspected_bot=true` و از کد علت ثابت پر می‌شود. |
| `BR-LNK-018` | شمار خام کل سطرهای معتبر ثبت‌شده است. شمار انسانی مجموع `NOT is_suspected_bot` است. unique شمار `contact_id` متمایز در کلیک انسانی همان کمپین است. replay broker شمار تازه ایجاد نمی‌کند و دو hit مجزا می‌توانند دو raw و دو verified ولی یک unique باشند. افت capture با `click_capture_partial` نمایش داده می‌شود و خطای forward Matomo به‌تنهایی آن را فعال نمی‌کند. |
| `BR-LNK-019` | UTM فقط `utm_source=sms`، `utm_medium=campaign` و `utm_campaign/utm_content` اختیاری از رجیستری slug کمپین با `^[A-Za-z0-9._-]{1,80}$` است. فیلد پیش‌ساختهٔ رزروشده از مقصد جایگزین یا طبق اعتبارسنجی رد می‌شود. Build از URL تأییدشده با URL encoder، بدون افزودن دادهٔ پروفایل، شماره، نام، ایمیل، `contact_id`، کد پیوند یا query ورودی انجام می‌شود. |
| `BR-LNK-020` | در rollout مجاز، تنها flag `true` و allowlist فعال First-Party می‌توانند `sms_cid` بسازند. مقدار Base64url بدون padding با طول دقیق `32` نویسه (حاصل `24` بایت / `192` بیت CSPRNG و منطبق با `^[A-Za-z0-9_-]{32}$`) در `short_links.opaque_click_token` است. یکتایی با `ux_short_links_token` اعمال می‌شود. token مستقل از کد و هویت است. ارتباط token، کلیک و پروفایل فقط در پیمایش دفتر دست‌اول/نگاشت داخلی به دست می‌آید. token به‌تنهایی مجوز خواندن پروفایل یا احراز هویت نیست. |
| `BR-LNK-021` | پیش‌فرض، قطع allowlist، نبود قابلیت معتبر و نبود token معتبر همگی مسیر بدون `sms_cid` دارند. بعد از opt-in و sync، Edge صرفاً نمای مجاز هدف را از projection می‌گیرد. landing token را سمت سرور مصرف و با URL پاک ادامه می‌دهد. token و URL آلوده وارد log/proxy/CDN cache، payload یا referrer downstream، Matomo یا GA4 نمی‌شوند. `Referrer-Policy: no-referrer` حتی پس از opt-in باقی می‌ماند. |
| `BR-LNK-022` | فقط کلیک انسانیِ ثبت‌شده به outbox مجاز `CLICK_FORWARD` و `AnalyticsTrackerPort` می‌رسد. ارسال server-side به Matomo HTTP Tracking API روی شبکهٔ خصوصی از فهرست مجاز نوع رخداد، زمان، UTM، مقصد پالایش‌شده و ردهٔ جغرافیایی درشت استفاده می‌کند. ip خام، ID داخلی و sms_cid حذف می‌شوند. PII از نام attribute یا query نیز پذیرفته نمی‌شود. Matomo «ورود از لینک» و رفتار مقصد را با نوع رویداد جدا می‌بیند. [Matomo Tracking HTTP API](https://developer.matomo.org/api-reference/tracking-api) |
| `BR-LNK-023` | relay RabbitMQ با publisher confirm و هویت ثابت، ingest با ACK پس از commit و `P-RETRY` فقط برای خطای گذرای معلوم کار می‌کنند. خطای دائمی یا پایان retry ingest به `analytics.click.dlq` می‌رود. Matomo روی outbox جدا retry محدود دارد. تنها پاسخ قطعی موفق `matomo_forwarded_at` را ثبت می‌کند. نتیجهٔ مبهم downstream کورکورانه بازپخش نمی‌شود. DLQ/وضعیت نهایی forward تحت ممیزی `ADR-005` است. |
| `BR-LNK-024` | `AnalyticsSummary` با `as_of` یکسان، scope کمپین و revision منتشرشده خوانده می‌شود. `delivered_count` گیرندگان متمایز `DELIVERED` و `dlr_reconciliation_pending_count` گیرندگان پذیرفته بدون نتیجهٔ نهایی است. `human_ctr_pct = 100 × unique_human_clickers / delivered_count` با دو رقم اعشار و null برای مخرج صفر. نسبت در تأخیر DLR می‌تواند از ۱۰۰ بگذرد. `cost_per_human_click_irr` از هزینهٔ خالص قطعی تقسیم بر `verified_human_clicks` با گردکردن half-up و در نبود هزینه یا مخرج معتبر null است. |
| `BR-LNK-025` | `AnalyticsBreakdown` بر اساس `profile_snapshot` همان گیرنده برای `city/province/gender/age_bucket/custom.<attribute_key>` و سیگنال ثبت‌شده برای `device_family/os_family` است. ویژگی سفارشی فقط با تعریف فعال، قابل فیلتر و مجاز/غیرحساس برای گزارش انتخاب می‌شود. مقدار غایب، خراب یا پالایش‌شده `unknown` است. برای device/OS کلیک‌ها با ردهٔ هر رخداد و unique با ردهٔ نخستین کلیک انسانی و tie-break `(clicked_at,event_id)` محاسبه می‌شوند. شهر/استان بر اساس ID ثابت snapshot و برچسب مرجع مجاز است. |
| `BR-LNK-026` | histogram ثابت همهٔ صفحات از نخستین کلیک انسانی با اختلاف غیرمنفی هر مخاطب و بازه‌های نیمه‌باز `[0,60)`، `[60,300)`، `[300,3600)`، `[3600,86400)` و `[86400,∞)` ساخته می‌شود. اگر هیچ اختلاف معتبر برای کلیک‌کننده نباشد در `histogram_missing_count` شمرده می‌شود. مدل داخلی برای تحلیل repeat سهم مخاطبان با حداقل دو کلیک انسانی و برای مقایسهٔ گروه شمار تحویل همان مبنا را نگه می‌دارد. نسبت گروهی یا repeat فیلد تازه به `AnalyticsBreakdown` فعلی اضافه نمی‌کند. |
| `BR-LNK-027` | join داخلی از `click_events` به `campaign_recipients` و سپس `contacts` تحت scope است. تغییر پروفایل فعلی گروه تاریخی را تغییر نمی‌دهد. CRM در اجرای `clicked_campaign` از وجود رخداد انسانی معتبر برای `contact_id`، پیش از زمان مرجع و در نگهداری موجود استفاده می‌کند. برای non-clicker، مکمل همین مشاهده فقط در جمعیت هدفِ تعریف‌شده معنا دارد. فقدان رخداد یا وقوع افت capture اثبات عدم کلیک نیست. ارسال بعدی از مجوز و منع جاری CRM/CMP پیروی می‌کند. |
| `BR-LNK-028` | عملیات Edge TLS، سقف endpoint و scope مستقل دارد. شمار drop دقیقه‌ای بر اساس instance و علت، بدون کد یا هویت مخاطب، منتشر می‌شود. بازهٔ شمار loss یا بازهٔ بدون امکان احراز پوشش با بازهٔ فعال کمپین تلاقی داده می‌شود. در بازهٔ ناقص، شاخص‌ها بر دادهٔ مشاهده‌شده محاسبه می‌شوند و downstream جایگزین دفتر نمی‌شود. وضعیت تماس معتبر در خرابی broker به شکل دیگری تغییر نمی‌کند. |

### 2.1. ماتریس طبقه‌بندی ربات

| اولویت | سیگنال معتبر | `is_suspected_bot` | `bot_reason` |
| --- | --- | --- | --- |
| ۱ | `HEAD` یا `OPTIONS` در ورودی معتبر worker. در resolver عمومی، `OPTIONS` همچنان `405` و بدون hit تغییرمسیر است. | `true` | `PREVIEW_METHOD` |
| ۲ | UA پس از پاک‌سازی با الگوی case-insensitive شناخته‌شده مانند `Applebot`، `facebookexternalhit`، `WhatsApp`، `TelegramBot`، `Google-PageRenderer`، `Slackbot`، `curl`، `python-requests`، `LinkPreview`. الگوها بر مرز token یا محصول تطبیق داده می‌شوند. UA کامل موبایل با واژهٔ مبهم به‌تنهایی match نمی‌شود. | `true` | `KNOWN_BOT_UA` |
| ۳ | اختلاف معتبر `0 <= delta < 2 s` و تطبیق با محدودهٔ preview/datacenter آزموده‌شده روی Google/AWS/Apple یا شبکهٔ رصدشده. کل ASN یا Private Relay عمومی بدون تایید در allowlist ربات قرار نمی‌گیرد. | `true` | `EARLY_DATACENTER` |
| ۴ | `GET` دستگاه عادی، شبکهٔ نامعلوم، زمان منفی/ناموجود یا `delta >= 2 s` بدون سیگنال بالاتر. | `false` | `null` |

فهرست UA، نسخهٔ دادهٔ شبکه و fixture آزمون به استقرار bind می‌شوند. `bot_reason` دلیل اول است. «انسانی» معنای خروجی classifier دارد. بازکردن لینک بازفرستاده‌شده همچنان انتساب به همان گیرندهٔ snapshot است.

### 2.2. قرارداد عملیات موجود

| API ID | روش و مسیر | Auth و rate | ورودی | پاسخ |
| --- | --- | --- | --- | --- |
| `API-LNK-01` | [`GET /{short_code}`](03-api-contracts-and-errors.md#get-short_code) | عمومی، `edge` | Base62، بدون کلید تکرارپذیری | `302 Redirect`، یا `404/410/429/503` طبق قرارداد |
| `API-LNK-02` | [`HEAD /{short_code}`](03-api-contracts-and-errors.md#head-short_code) | عمومی، `edge` | همان Base62، ثبت پیش‌نمایش بدون کلید | `302 RedirectHead` و همان status و headerهای GET، همیشه بدون بدنه |
| `API-LNK-03` | [`GET /api/v1/campaigns/{campaign_id}/analytics/summary`](03-api-contracts-and-errors.md#get-apiv1campaignscampaign_idanalyticssummary) | JWT، `PLATFORM_ADMIN` یا `CAMPAIGN_MANAGER` یا `ANALYST`، `report` | `campaign_id` UUIDv7، خواندنی | `200 AnalyticsSummary` |
| `API-LNK-04` | [`GET /api/v1/campaigns/{campaign_id}/analytics/breakdown`](03-api-contracts-and-errors.md#get-apiv1campaignscampaign_idanalyticsbreakdown) | همان نقش‌ها و `report` | `campaign_id`، `group_by`، `cursor`، `limit` با پیش‌فرض `20` و سقف `100` | `200 AnalyticsBreakdown` |
| `API-CMP-01` | [`POST /api/v1/campaigns`](03-api-contracts-and-errors.md#post-apiv1campaigns) | JWT، `PLATFORM_ADMIN` یا `CAMPAIGN_MANAGER`، `write` | بدنهٔ مصوب و `Idempotency-Key` UUIDv4 | `201 Campaign` با `ETag` |
| `API-CMP-04` | [`PATCH /api/v1/campaigns/{campaign_id}`](03-api-contracts-and-errors.md#patch-apiv1campaignscampaign_id) | همان نقش‌ها و `write` | بدنهٔ مصوب و `If-Match` | `200/202 Campaign` با `ETag` |
| `API-CMP-05` | [`POST /api/v1/campaigns/{campaign_id}/prepare-snapshot`](03-api-contracts-and-errors.md#post-apiv1campaignscampaign_idprepare-snapshot) | همان نقش‌ها و `write` | `{}`، `If-Match` و `Idempotency-Key` UUIDv4 | `202 Campaign` با `ETag` |
| `API-CRM-09` | [`POST /api/v1/segments/preview`](03-api-contracts-and-errors.md#post-apiv1segmentspreview) | JWT، `PLATFORM_ADMIN` یا `CAMPAIGN_MANAGER` یا `CRM_OCR_OPERATOR`، `preview` | `filter_ast` و `ast_schema_version`، عملیاتی خواندنی | `200 SegmentPreview` |

DTO و خطاهای هر عملیات از لینک همان سطر می‌آیند. `report` با `30/min`، `write` با `30/min` و `preview` با `20/min` به‌ازای principal و عملیات است. `edge` در `API-SYS-06` حد `1000/s` برای نمونه و `120/min` برای کلید شبکهٔ محدود دارد. خطاهای دارای بدنه از RFC 7807 پیروی می‌کنند.

## 3. الزامات کارکردی

### FR-LNK-001 — پیکربندی دامنهٔ برند و اعتبارسنجی مقصد

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، `ACT-01` برای رجیستری داخلی، `ACT-02` برای انتخاب مقصد |
| API و خطا | `API-CMP-01` و `API-CMP-04`. `422 ERR-CMP-001` برای مقصد، UTM یا opt-in ناسازگار و `403 ERR-AUTH-002` برای نقش نامجاز. |
| داده و قواعد | `campaigns` و `short_links`، تنظیمات داخلی دامنه و allowlist، `BR-LNK-001` تا `BR-LNK-005`. |
| لبه و خروجی | host و path هر revision پیش از انتشار اعتبارسنجی می‌شوند. حذف مقصد یا خروج از allowlist با opt-in فعال باید همان‌جا flag را false کند یا درخواست رد می‌شود. |

```gherkin
Feature: Validate campaign destination and first-party domains

  Scenario: AC-LNK-001 - Happy Path
    Given ACT-01 has configured a short branded domain and an eligible first-party landing
    When ACT-02 creates a campaign pointing to that landing without the opt-in flag
    Then HTTP 201 returns the campaign with effective attach_opaque_click_token false
    And its destination passes the approved HTTPS host and path rules

  Scenario: AC-LNK-002 - Validation/Auth Failure
    Given a destination is approved for ordinary redirects but is a third-party site
    When ACT-02 sets attach_opaque_click_token to true on the campaign
    Then HTTP 422 returns ERR-CMP-001 with field /attach_opaque_click_token
    And the change is not published

  Scenario: AC-LNK-003 - Edge/Concurrency
    Given a previously approved domain no longer resolves only to eligible public addresses
    When ACT-02 attempts to update the campaign revision with that destination
    Then HTTP 422 returns ERR-CMP-001 before the revision can be published
    And the redirector never resolves an arbitrary query supplied target
```

### FR-LNK-002 — رزرو batch تکرارپذیر و کد اختصاصی

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، worker `CMP` پس از فرمان مجاز `ACT-01` یا `ACT-02` |
| API و خطا | `API-CMP-05`؛ `409 ERR-CMP-003` گذار نامجاز و `422 ERR-CMP-001` ورودی مقصد نامعتبر. نتیجهٔ worker پس از `202` در فرایند snapshot ثبت می‌شود. |
| داده و قواعد | `campaign_recipients`، `short_links`، `edge_short_links` و `campaigns`. `BR-LNK-006` تا `BR-LNK-009`. |
| لبه و خروجی | تعارض کلید برای گیرندهٔ دیگر retry تولید کد و رقابت همان گیرنده بازخوانی است. رندر طول دقیق URL از `FR-CMP-002` استفاده می‌کند. |

```gherkin
Feature: Reserve one branded random short link per recipient

  Scenario: AC-LNK-004 - Happy Path
    Given CMP freezes an eligible recipient in a linked campaign revision
    When LNK reserves links for that revision
    Then one case-sensitive Base62 link maps to the exact recipient and contact pair
    And CMP uses the exact returned URL to count rendered SMS parts

  Scenario: AC-LNK-005 - Validation/Auth Failure
    Given the campaign is still DRAFT and cannot prepare a snapshot
    When ACT-02 calls the snapshot preparation endpoint
    Then HTTP 409 returns ERR-CMP-003
    And no short code is allocated

  Scenario: AC-LNK-006 - Edge/Concurrency
    Given two workers replay the same revision while one candidate code collides with another recipient
    When both workers reserve the same logical recipient
    Then at most one recipient mapping commits and the losing worker observes the winner
    And a retired code is never reused on a later revision
```

### FR-LNK-003 — تغییرمسیر عمومی و کش لبه

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، `ACT-05` و broker relay لبه |
| API و خطا | `API-LNK-01` و `API-LNK-02`. `404 ERR-LNK-001`، `410 ERR-LNK-002`، `503 ERR-LNK-003`، `429 ERR-SYS-008` و `405 ERR-SYS-011`. |
| داده و قواعد | `v_edge_short_links` و `redis-edge`، `BR-LNK-009` تا `BR-LNK-014`. |
| لبه و خروجی | هدرهای `302` و cache مستقل از موفقیت capture هستند. cache منفی فقط miss قطعی، و failure view روی cache miss پاسخ 503 دارد. |

```gherkin
Feature: Resolve branded links on the isolated edge

  Scenario: AC-LNK-007 - Happy Path
    Given the edge cache contains a valid active short URL mapping
    When ACT-05 requests GET for the registered code
    Then HTTP 302 returns the approved Location and Cache-Control no-store, no-cache, must-revalidate
    And Referrer-Policy is no-referrer and the request query is ignored

  Scenario: AC-LNK-008 - Validation/Auth Failure
    Given a request code does not match the supported Base62 shape
    When the caller requests GET for that code
    Then HTTP 404 returns ERR-LNK-001 without a cover page or destination disclosure
    And the edge does not allocate a negative cache key for the malformed code

  Scenario: AC-LNK-009 - Edge/Concurrency
    Given RabbitMQ and Matomo are unavailable and a positive cache entry is valid
    When a post-blast burst arrives on the short domain
    Then each admitted hit with that valid mapping returns HTTP 302 independently of capture delivery
    And the bounded buffer counts dropped captures after it fills

  Scenario: AC-LNK-010 - Edge/Concurrency expiry and dependency loss
    Given one active projection has expired and an unrelated code is uncached
    When the first lookup confirms expiry and the second lookup encounters a view outage
    Then the known expired code yields HTTP 410 and ERR-LNK-002
    And the unavailable lookup yields HTTP 503 and ERR-LNK-003 without a negative cache entry
```

### FR-LNK-004 — ورود ناهم‌زمان و پالایش ربات

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، worker `analytics.click` و `ACT-05` |
| API و خطا | `API-LNK-01`، `API-LNK-02`، `ERR-LNK-001` و `ERR-SYS-011` در Edge. پیام نامعتبر broker شکست داخلی است. |
| داده و قواعد | `click_events`، `event_dedup_keys`، `short_links` و `campaign_recipients`. `BR-LNK-014` تا `BR-LNK-018` و `BR-LNK-023`. |
| لبه و خروجی | پارتیشن UTC ماهانه، هویت ثابت کلیک، دلیل bot قطعی و ACK پس از commit. رویداد بدون انتساب معتبر کلیک موفق نیست. |

```gherkin
Feature: Ingest and classify first-party click events

  Scenario: AC-LNK-011 - Happy Path
    Given one verified mobile GET and one iOS HEAD use a valid branded code
    When both captures reach the first-party worker
    Then the ledger records two raw events and one verified human click
    And the HEAD has is_suspected_bot true with bot_reason PREVIEW_METHOD

  Scenario: AC-LNK-012 - Validation/Auth Failure
    Given an arbitrary caller submits OPTIONS to the public resolver
    When the edge evaluates the request method
    Then HTTP 405 returns ERR-SYS-011 with Allow GET and HEAD
    And no public redirect or new capture is emitted for that request

  Scenario: AC-LNK-013 - Edge/Concurrency
    Given a verified datacenter signal arrives 1.4 seconds after dispatch and the event is redelivered after month rollover
    When the ingest worker applies the same event_id twice
    Then one event is recorded with EARLY_DATACENTER and zero human contribution
    And its original clicked_at determines the partition

  Scenario: AC-LNK-014 - Edge/Concurrency ambiguous fast request
    Given a mobile GET has an unknown network and a valid delta of 1.4 seconds
    When no known bot user-agent rule matches
    Then the event is stored with is_suspected_bot false
    And its short latency alone does not change verified human classification
```

### FR-LNK-005 — UTM، opt-in توکن و Matomo

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0` برای UTM و Matomo، قابلیت توکن اختیاری با `ACT-01`، `ACT-02` و ورکر `AnalyticsTrackerPort` |
| API و خطا | `API-CMP-01`، `API-CMP-04`، `API-LNK-01` و `API-LNK-02`. `422 ERR-CMP-001` opt-in خارج از قلمرو. |
| داده و قواعد | `campaigns`، `short_links.opaque_click_token`، `click_events.matomo_forwarded_at` و `message_outbox`. `BR-LNK-004`، `BR-LNK-005` و `BR-LNK-019` تا `BR-LNK-023`. |
| لبه و خروجی | UTM کمپین در حالت پایه. مثال opt-in برای بعد از تکمیل sync است. در Matomo فقط payload پاک‌سازی‌شده به مقصد خصوصی ارسال می‌شود. |

```gherkin
Feature: Attach campaign tags and govern first-party click tokens

  Scenario: AC-LNK-015 - Happy Path
    Given an approved linked campaign uses its default flag
    When the edge constructs Location and the analytics worker forwards an eligible event
    Then Location carries only the approved destination and campaign UTM fields
    And the Matomo event omits phone numbers, names, email, contact_id and sms_cid

  Scenario: AC-LNK-016 - Validation/Auth Failure
    Given an existing campaign enables the optional first-party token
    When ACT-02 patches its destination to an external site and leaves the flag enabled
    Then HTTP 422 returns ERR-CMP-001
    And the accepted revision and its destination remain in effect

  Scenario: AC-LNK-017 - Edge/Concurrency
    Given an enabled deployment has an opted-in campaign on a verified first-party Matomo landing
    When a valid redirect is resolved and the allowlist is subsequently revoked
    Then the valid earlier response carries only an opaque sms_cid in addition to the permitted campaign tags
    And later responses omit sms_cid after the revocation gate closes

  Scenario: AC-LNK-018 - Edge/Concurrency ambiguous Matomo outcome
    Given the click ledger has committed a verified event and the Matomo Tracking API response is lost
    When the forwarding worker processes the ambiguous result
    Then matomo_forwarded_at remains null and the worker records a forwarding outcome without blind replay
    And the first-party counts remain available
```

### FR-LNK-006 — قیف کلیک، نسبت تحویل و تفکیک زمان و دستگاه

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، `ACT-01`، `ACT-02` و `ACT-04` |
| API و خطا | `API-LNK-03` و `API-LNK-04`. `403 ERR-AUTH-002`، `404 ERR-CMP-002` و `422 ERR-LNK-004`. |
| داده و قواعد | `click_events`، `campaign_recipients` و `sms_cost_ledger`. `BR-LNK-018`، `BR-LNK-024` تا `BR-LNK-026` و `BR-LNK-028`. |
| لبه و خروجی | شمارهای خام، انسانی و unique جدا. نسبت و هزینه با denominator شفاف. گزارش مشکوک به افت capture نشان‌گذاری می‌شود. |

```gherkin
Feature: Report the first-party campaign click funnel

  Scenario: AC-LNK-019 - Happy Path
    Given a campaign has 90 delivered recipients, 30 raw clicks, 20 verified human clicks and 18 unique human clickers
    When an authorized analyst requests the summary
    Then HTTP 200 returns all four counts with human_ctr_pct 20
    And the summary discloses pending delivery reconciliation and click capture coverage

  Scenario: AC-LNK-020 - Validation/Auth Failure
    Given the principal has only CRM_OCR_OPERATOR
    When the principal requests the campaign summary
    Then HTTP 403 returns ERR-AUTH-002
    And no campaign metrics are disclosed

  Scenario: AC-LNK-021 - Edge/Concurrency
    Given one contact clicks on Android and later clicks on iOS within the same campaign
    When the device family breakdown is evaluated
    Then both verified events count once in their own groups
    And the unique clicker is attributed only to the group of the first verified event
```

### FR-LNK-007 — انتساب جمعیت‌شناختی و ویژگی سفارشی

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، `ACT-04` و نقش‌های مجاز کمپین |
| API و خطا | `API-LNK-04`، `422 ERR-LNK-004` بُعد نامعتبر و `404 ERR-CMP-002` کمپین خارج قلمرو یا ناموجود. |
| داده و قواعد | `campaign_recipients.profile_snapshot`، `click_events` و `contacts` برای join داخلی مجاز. `BR-LNK-024` تا `BR-LNK-027`. |
| لبه و خروجی | فیلدهای خروجی تجمیعی و گروه unknown ثابت‌اند. دادهٔ فعلی برای هویت/رفتار مجاز است. گروه تاریخی بر اساس snapshot باقی می‌ماند. |

```gherkin
Feature: Attribute clicks to frozen snapshot dimensions

  Scenario: AC-LNK-022 - Happy Path
    Given the frozen snapshot has city 801, one approved custom tier and an unknown age bucket
    When an authorized analyst requests the city breakdown
    Then HTTP 200 returns city group 801 with raw, verified and unique counts
    And neither live contact details nor raw contact_id appears in the result

  Scenario: AC-LNK-023 - Validation/Auth Failure
    Given an attribute is disabled or not approved for reporting
    When a caller requests group_by for that custom attribute
    Then HTTP 422 returns ERR-LNK-004
    And no custom attribute values are disclosed

  Scenario: AC-LNK-024 - Edge/Concurrency
    Given a contact moves to another city after snapshot freeze and before clicking
    When the click is joined to the campaign recipient
    Then the historical city bucket is assigned from the frozen profile
    And a subsequent contact edit does not change the historical bucket or campaign denominator
```

### FR-LNK-008 — بازخورد بخش‌بندی و رفتار در افت داده

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، `ACT-02`، `ACT-04`، `CRM` و عملیات Edge |
| API و خطا | `API-CRM-09`، `API-LNK-03` و `API-LNK-01`. `422 ERR-CRM-006` برای predicate نامعتبر در CRM و `503 ERR-LNK-003` در فقدان resolver. |
| داده و قواعد | `click_events`، `campaign_recipients` و `contacts`، `BR-LNK-014`، `BR-LNK-018`، `BR-LNK-027` و `BR-LNK-028`. |
| لبه و خروجی | predicate از دفتر دست‌اول و زمان مرجع CRM می‌خواند. عدم مشاهده فقط در cohort تعریف‌شده و با توجه به پوشش تفسیر می‌شود. |

```gherkin
Feature: Feed reliable click observations into CRM segmentation

  Scenario: AC-LNK-025 - Happy Path
    Given a permitted source campaign has a verified human click and a separate bot-only contact
    When ACT-02 previews a valid clicked_campaign predicate
    Then HTTP 200 returns a preview whose observed click matches include only the verified contact
    And the bot-only contact does not become an observed human clicker

  Scenario: AC-LNK-026 - Validation/Auth Failure
    Given a segment preview references a campaign outside the caller's allowed scope
    When CRM validates the clicked_campaign predicate
    Then HTTP 422 returns ERR-CRM-006
    And no click membership information is disclosed

  Scenario: AC-LNK-027 - Edge/Concurrency
    Given the capture buffer drops events during a temporary broker outage
    When the analyst reads the summary and a CRM cohort is prepared for follow-up
    Then active link resolution continues and the summary sets click_capture_partial true
    And absence of a stored click is not treated as confirmed non-click behavior
```

## 4. نمونه‌های مرجع و قراردادهای اجرایی

مثال header هر پاسخ نشان‌دهندهٔ خروجی روی wire است. fixtureهای click ورودی broker و انتظار worker را کنار هم نشان می‌دهند. خواص `expected_ledger` دادهٔ تست‌اند. Edge هیچ‌یک از کلیدهای پیوند پروفایل یا نتیجهٔ نهایی طبقه‌بندی را در envelope ورودی حمل نمی‌کند.

### 4.1. پاسخ عمومی

در مقصد عادی، `sms_cid` غایب است. در مثال دوم، فرض این است که capability پس از `CHORE-SPEC-SYNC` فعال، flag کمپین true و مقصد تحت کنترل First-Party با Matomo داخلی است.

```http
HTTP/1.1 302 Found
Location: https://shop.example.invalid/winter?utm_source=sms&utm_medium=campaign&utm_campaign=winter&utm_content=offer
Cache-Control: no-store, no-cache, must-revalidate
Referrer-Policy: no-referrer
Content-Length: 0
```

```http
HTTP/1.1 302 Found
Location: https://offers.example.invalid/winter?utm_source=sms&utm_medium=campaign&utm_campaign=winter&utm_content=offer&sms_cid=BF2AyWkZrn3Sjw0v6aRmPS9pV6OhCQ5G
Cache-Control: no-store, no-cache, must-revalidate
Referrer-Policy: no-referrer
Content-Length: 0
```

### 4.2. نمونهٔ رویداد ورودی و انتظار طبقه‌بندی

```json
[
  {
    "message": {
      "event_id": "0193a7b0-1000-7000-8000-000000000050",
      "clicked_at": "2026-12-15T09:15:37Z",
      "short_code": "aB3x9K",
      "http_method": "GET",
      "client_ip_hash": null,
      "user_agent": "Mozilla/5.0 (Linux; Android 14) Mobile",
      "network_class": "ACCESS_NETWORK"
    },
    "expected_ledger": {
      "device_family": "MOBILE",
      "os_family": "ANDROID",
      "delta_from_dispatch_sec": 37,
      "is_suspected_bot": false,
      "bot_reason": null
    }
  },
  {
    "message": {
      "event_id": "0193a7b0-1000-7000-8000-000000000051",
      "clicked_at": "2026-12-15T09:15:01Z",
      "short_code": "aB3x9K",
      "http_method": "HEAD",
      "client_ip_hash": null,
      "user_agent": "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X)",
      "network_class": "UNKNOWN"
    },
    "expected_ledger": {
      "device_family": "MOBILE",
      "os_family": "IOS",
      "delta_from_dispatch_sec": 1,
      "is_suspected_bot": true,
      "bot_reason": "PREVIEW_METHOD"
    }
  },
  {
    "message": {
      "event_id": "0193a7b0-1000-7000-8000-000000000052",
      "clicked_at": "2026-12-15T09:15:01.400Z",
      "short_code": "aB3x9K",
      "http_method": "GET",
      "client_ip_hash": null,
      "user_agent": "Mozilla/5.0",
      "network_class": "KNOWN_PREVIEW_DATACENTER"
    },
    "expected_ledger": {
      "device_family": null,
      "os_family": null,
      "delta_from_dispatch_sec": 1.4,
      "is_suspected_bot": true,
      "bot_reason": "EARLY_DATACENTER"
    }
  }
]
```

### 4.3. نمونه‌های پاسخ قرارداد HTTP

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

```json
{
  "type": "urn:crm:problem:cmp:001",
  "title": "Invalid Campaign Destination",
  "status": 422,
  "detail": "دامنهٔ مقصد برای توکن اول‌شخص مجاز نیست.",
  "instance": "urn:request:7c38cddc-dbab-4f66-8bf5-f2211c6f0050",
  "error_code": "ERR-CMP-001",
  "trace_id": "7c38cddc-dbab-4f66-8bf5-f2211c6f0050",
  "errors": [
    {
      "field": "/attach_opaque_click_token",
      "reason": "دامنهٔ مقصد در فهرست اول‌شخص تأیید نشده است.",
      "code": "INVALID_DESTINATION"
    }
  ]
}
```

### 4.4. مرز نگهداری و پیاده‌سازی

`click_events` با `RANGE(clicked_at)` و سال/ماه UTC پارتیشن می‌شود. پارتیشن مقصد باید پیش از پذیرش کار آماده باشد. خطای موقت درج با همان `event_id` به retry می‌رود. `RET-LNK` شامل raw تا `12 months`، بایگانی تجمیعی و حاشیهٔ `30 d` برای تشخیص انقضا است. پاک‌سازی `short_links` پس از قطع مراجع نگه‌داشته‌شده انجام می‌شود و کد رزروشده باقی می‌ماند. `contacts` و `campaign_recipients` با قواعد retention همان ماژول در داخل می‌مانند. TLS داخلی، رمزگذاری اقلام دارای PII و نقش write جدا طبق `SPEC-02` و ADRها اعمال می‌شوند.

`analytics.click` با exchange `analytics.click.x`، prefetch `32`، `analytics.click.dlx`، `analytics.click.dlq` و `P-RETRY` طبق HLD کار می‌کند. `P-RETRY` تا ۵ تکرار با تأخیر پایه `1/2/4/8/16 s` و jitter `0–25%` است. در خطای پردازش گذرا هویت پیام ثابت می‌ماند. DLQ برای خرابی پردازش رزرو شده است. افت قبل از broker با شمار drop و پوشش ناقص مشخص می‌شود. spool اختیاری تنها دادهٔ پاک‌سازی‌شدهٔ همان envelope را در worker پس‌زمینه، با رمزگذاری، TTL و سقف پیشنهادی نگه می‌دارد. شمار `matomo_forwarded_at` موفق مستقل از شمار کلیک است.

Geo-IP داخل شبکه با پایگاه محلی نسخه‌دار برای کشور/ناحیهٔ مجاز و نمونه از شبکهٔ همراه ایران ارزیابی می‌شود. مکان نامعلوم به‌صورت نامعلوم باقی می‌ماند. دو دادهٔ «محل مشاهدهٔ وب» و «شهر پروفایل snapshot» در هم ادغام نمی‌شوند. انتقال Matomo از backend دارای مسیر خصوصی صورت می‌گیرد. GA4 مقصد صرفاً می‌تواند UTM غیرشخصی را در URL پاک استفاده کند.

## 5. نمودارهای توالی

### 5.1. تثبیت گیرنده، رزرو و انتشار نگاشت

```mermaid
sequenceDiagram
    participant cmp as CMP snapshot worker
    participant lnk as LNK batch reservation
    participant db as Transactional PostgreSQL
    participant pub as Edge projection publisher
    participant view as Separate edge PostgreSQL
    participant redis as redis-edge
    cmp->>lnk: Reserve links for frozen campaign revision
    lnk->>db: Insert candidate codes with unique recipient and code guards
    alt Same recipient already reserved
        db-->>lnk: Return existing stable mapping
    else Code collision with another recipient
        lnk->>db: Retry with fresh random candidate
    end
    lnk-->>cmp: Return exact branded URLs for rendered part counts
    cmp->>db: Commit frozen revision and approved mapping request
    pub->>view: Publish monotonic projection revision
    pub->>redis: Invalidate stale keys and warm positive mappings
    pub-->>cmp: Confirm active projection before dispatch release
```

### 5.2. تغییرمسیر در بار جهشی و جداسازی capture

```mermaid
sequenceDiagram
    participant client as SMS recipient
    participant edge as Go redirector
    participant redis as redis-edge
    participant view as Private read-only edge view
    participant relay as Bounded asynchronous relay
    participant rmq as RabbitMQ analytics.click
    client->>edge: GET short code
    edge->>redis: Resolve positive or authoritative negative cache
    opt No usable cache entry
        edge->>view: SELECT by code with bounded deadline
        view-->>edge: Valid mapping, expiry, absence or unavailable
    end
    alt Active valid mapping
        edge->>relay: Nonblocking offer of sanitized capture
        edge-->>client: 302 no-store and no-referrer
        alt RabbitMQ available
            relay->>rmq: Publish stable event_id asynchronously
        else RabbitMQ unavailable
            relay->>relay: Buffer within limit or record coverage loss
        end
    else Unknown, expired or resolver unavailable
        edge-->>client: 404, 410 or 503 by mapping evidence
    end
```

### 5.3. طبقه‌بندی و ثبت دفتر دست‌اول

```mermaid
sequenceDiagram
    participant q as RabbitMQ analytics.click
    participant worker as First-party click worker
    participant ledger as PostgreSQL click ledger
    participant tracker as AnalyticsTrackerPort
    participant matomo as Self-Hosted Matomo
    q->>worker: Deliver stable event_id and sanitized signals
    worker->>ledger: Resolve internal mapping and dispatch time
    worker->>worker: Apply method then UA then latency and network
    worker->>ledger: Commit dedup key and classified monthly event
    alt Accepted new or already committed event
        worker-->>q: ACK after durable result
    else Persistent invalid event or retry exhausted
        worker-->>q: Dead-letter through analytics.click.dlx
    end
    opt New verified event
        ledger-->>tracker: Read sanitized CLICK_FORWARD reference
        tracker->>matomo: Post allowlisted tracking parameters
        alt Definitive acknowledgment
            tracker->>ledger: Set matomo_forwarded_at
        else Known transient failure or ambiguous result
            tracker->>ledger: Record bounded retry or terminal uncertainty
        end
    end
```

### 5.4. انتساب تاریخی و بازخورد CRM

```mermaid
sequenceDiagram
    participant manager as Permitted analyst or campaign manager
    participant lnk as LNK analytics read model
    participant store as Click ledger and frozen recipients
    participant crm as CRM segment preview
    manager->>lnk: Query campaign summary and breakdown
    lnk->>store: Read delivered counts and classified events at as_of
    store-->>lnk: Frozen dimensions, click metrics and click delay bins
    lnk-->>manager: Counts, denominators and capture coverage
    manager->>crm: Preview clicked_campaign for an authorized campaign
    crm->>crm: Validate campaign scope and reference instant
    crm->>store: Test EXISTS verified event for internal contact_id
    store-->>crm: Return observed behavioral membership
    crm-->>manager: Return reachable segment preview
```

## 6. ماتریس ردیابی

| FR | قواعد اصلی | API یا مرز داخلی | خطاهای مرتبط | AC |
| --- | --- | --- | --- | --- |
| `FR-LNK-001` | `BR-LNK-001` تا `BR-LNK-005` | `API-CMP-01` و `API-CMP-04` | `ERR-CMP-001`، `ERR-AUTH-002` | `AC-LNK-001` تا `AC-LNK-003` |
| `FR-LNK-002` | `BR-LNK-006` تا `BR-LNK-009` | `API-CMP-05` و `FR-CMP-002` | `ERR-CMP-003`، `ERR-CMP-001` | `AC-LNK-004` تا `AC-LNK-006` |
| `FR-LNK-003` | `BR-LNK-009` تا `BR-LNK-014` | `API-LNK-01` و `API-LNK-02` | `ERR-LNK-001`، `ERR-LNK-002`، `ERR-LNK-003`، `ERR-SYS-008`، `ERR-SYS-011` | `AC-LNK-007` تا `AC-LNK-010` |
| `FR-LNK-004` | `BR-LNK-014` تا `BR-LNK-018` و `BR-LNK-023` | `API-LNK-01`، `API-LNK-02` و `analytics.click` | `ERR-LNK-001`، `ERR-SYS-011` | `AC-LNK-011` تا `AC-LNK-014` |
| `FR-LNK-005` | `BR-LNK-004`، `BR-LNK-005` و `BR-LNK-019` تا `BR-LNK-023` | `API-CMP-01`، `API-CMP-04`، `API-LNK-01`، `API-LNK-02` و `AnalyticsTrackerPort` | `ERR-CMP-001` | `AC-LNK-015` تا `AC-LNK-018` |
| `FR-LNK-006` | `BR-LNK-018`، `BR-LNK-024` تا `BR-LNK-026` و `BR-LNK-028` | `API-LNK-03` و `API-LNK-04` | `ERR-AUTH-002`، `ERR-CMP-002`، `ERR-LNK-004` | `AC-LNK-019` تا `AC-LNK-021` |
| `FR-LNK-007` | `BR-LNK-024` تا `BR-LNK-027` | `API-LNK-04` | `ERR-LNK-004`، `ERR-CMP-002` | `AC-LNK-022` تا `AC-LNK-024` |
| `FR-LNK-008` | `BR-LNK-014`، `BR-LNK-018`، `BR-LNK-027` و `BR-LNK-028` | `API-CRM-09`، `API-LNK-03` و `API-LNK-01` | `ERR-CRM-006`، `ERR-LNK-003` | `AC-LNK-025` تا `AC-LNK-027` |

## 7. فرض‌ها و Deferred Contract Sync

| ID | موضوع |
| --- | --- |
| `LNK-ASM-01` | [ASSUMPTION - Pending Supervisor Confirmation] سقف تولید پیشنهادی `16` نمونهٔ مستقل برای تعارض کد است. مبنای بار `250 RPS / 60 s` و شدت `10x–50x` به معنی بار عادی هدف `5–25 RPS` است. آزمون hit و miss سالم، قطع Redis با view سالم، و قطع broker/Matomo مستقل اجرا می‌شود. `p95 <= 30 ms` از پذیرش درخواست تا آغاز پاسخ، برای resolve موفق در `SPEC-06` سنجیده می‌شود. |
| `LNK-ASM-02` | [ASSUMPTION - Pending Supervisor Confirmation] cache منفی `sl:miss:{short_code}` با TTL `5 s`، حداکثر `12 ms` deadline خواندن view، `8192` رویداد در بافر حافظه هر نمونه و spool اختیاری تا `64 MiB` یا `15 min` پیشنهاد می‌شوند. پیشوند cache منفی قرارداد داخلی برای `CHORE-SPEC-SYNC` است. counter و پوشش براساس دقیقه UTC و کد خطای ثابت ثبت می‌شوند. |
| `LNK-SYNC-01` | رأی `API-OQ-01` قرارداد اختیاری را بسته است. `SPEC-02` هنوز ستون مستقل `attach_opaque_click_token` و رجیستری پایدار `first_party_matomo_allowlist` ندارد. `CHORE-SPEC-SYNC` باید نحوهٔ ذخیرهٔ وابسته به revision، سوابق ممیزی و قابلیت rollout را تعیین کند. پیش‌فرض عملیاتی false است. مدیریت دامنهٔ برند از پیکربندی استفاده می‌کند. افزودن `short_domains` در صورت نیاز به ذخیره و CRUD جدا تصمیم مستقل می‌خواهد. |
| `LNK-SYNC-02` | `SPEC-02` صریحاً token را از `v_edge_short_links` و cache پایه خارج می‌کند. `CHORE-SPEC-SYNC` باید projection حداقلی، سازوکار بررسی allowlist فعال در Edge و حذف هماهنگ Cache/Projection هنگام ابطال، و همسان‌سازی `SPEC-01` و `ADR-005` را تصویب کند. تا آن زمان فعال‌سازی true برای مقصد مجاز نیز با `422 ERR-CMP-001` و اشاره به آماده‌نبودن قابلیت رد می‌شود. از قراردادن token در `destination_url` یا `utm_params` به‌عنوان راه دورزدن projection جلوگیری می‌شود. |
| `LNK-SYNC-03` | `OPTIONS` طبق `SPEC-03` پاسخ `405` دارد. طبقه‌بند هر مشاهدهٔ معتبرِ OPTIONS را برای سازگاری داده به‌صورت preview تشخیص می‌دهد. نسبت‌های گروهی بر مبنای تحویل، repeat clicker، landing سفارشی انقضا و API مدیریت دامنه در تصمیم‌های آتی قرارداد می‌مانند. |

## الحاقیهٔ [ADR-008](../adrs/ADR-008-multi-business-domains-and-matomo.md)

در `API-OQ-01` مقصد توکن باید `FIRST_PARTY_DESTINATION` فعال همان کسب‌وکار باشد. لبه با `v_edge_active_domains` نقش میزبان را می‌سنجد و سپس با `sl:{host}:{code}` و `v_edge_short_links.short_domain_host` تطبیق می‌دهد. پاسخ معتبر `302` با `no-store` و `no-referrer` است. `click_events.business_id` از رابطهٔ داخلی کمپین تعیین می‌شود. شناسهٔ مؤثر سایت با تقدم دامنه بر نشان در `CLICK_FORWARD` ثابت است. مدارشکن هر سایت جداست. فقط دو مسیر ردیابی مصوب از proxy قابل انتشارند.
