# 04C — درگاه سازمانی OTP

## 1. فراداده و محدودهٔ ماژول

| فیلد | مقدار |
| --- | --- |
| Document ID | `SPEC-04C` |
| Version | `1.0.0` |
| Status | `Draft` |
| Module | `OTP` |
| اهداف | `BG-006` برای تحویل مستقل، پذیرش تکرارپذیر و کنترل سوءاستفاده. `BG-003` برای حجم و هزینهٔ هر کوشش. |
| منابع | [SPEC-00](00-system-overview-and-glossary.md)، [SPEC-01 و جریان A](01-hld-architecture-and-adrs.md#flow-a)، [SPEC-02](02-data-model-and-lifecycles.md)، [SPEC-03](03-api-contracts-and-errors.md)، [SPEC-04B](04-module-campaigns-cost-spec.md) |
| ADR | [ADR-003](../adrs/ADR-003-messaging-broker-and-bulkhead-isolation.md)، [ADR-004](../adrs/ADR-004-iranian-sms-provider-adapter-and-failover.md)، [ADR-007](../adrs/ADR-007-deployment-and-shortlink-edge-topology.md) |
| مبنای ظرفیت | `ASM-03` برابر `20 RPS` به‌مدت `60 s` هم‌زمان با `ASM-02`، دستهٔ تبلیغاتی `25,000` گیرنده. برآورد عملیاتی `DM-ASM-01` برابر `10,000 OTP/day` و `40` برنامه است. |

`Organizational OTP Gateway` تحویل پیامک تراکنشی را برای `ACT-06` انجام می‌دهد. تولید کد، اعتبارسنجی کد، نشست و تصمیم احراز هویت بر عهدهٔ برنامهٔ داخلی درخواست‌کننده‌اند. `ACT-01` با `PLATFORM_ADMIN` ثبت برنامه، پترن و چرخش اعتبارنامه را در Control Plane انجام می‌دهد. `ACT-04` فقط گزارش مالی مجاز را می‌بیند. `SMS` مالک `SmsProviderPort` و قواعد مشترک `Delivery Report (DLR)` و `Cost Ledger` در `SPEC-04B` است. OTP مسیر اختصاصی ارسال و تطبیق خود را دارد.

## 2. کاتالوگ قواعد دامنه

| Rule ID | رفتار لازم |
| --- | --- |
| `BR-OTP-001` | مسیر خصوصی OTP فقط `POST /api/v1/otp/send` و `GET /api/v1/otp/dispatches/{dispatch_id}` را با `X-API-Key` برنامه می‌پذیرد. `otp:send` scope مصوب هر دو عملیات است. GET علاوه بر آن مالکیت `client_app_id` را کنترل می‌کند. مسیرهای مدیریت از VPN یا شبکهٔ داخلی با JWT و `PLATFORM_ADMIN` اجرا می‌شوند. |
| `BR-OTP-002` | کلید API از حداقل `32` بایت تصادفی رمزنگارانه ساخته و به‌شکل opaque در قالب ASCII چاپ‌پذیر بدون فاصله و طول `32..256` تحویل می‌شود. `api_key_hash` فقط HMAC-SHA-256 به طول ۳۲ بایت با pepper خارج DB است. `api_key_hash_key_id` نسخهٔ pepper را مشخص می‌کند. lookup فقط نسخه‌های مجاز را می‌آزماید و مقایسهٔ digest با `hmac.Equal` انجام می‌شود. کلید خام، digest و pepper به telemetry، مسیر GET یا ممیزی راه ندارند. [Go crypto/hmac](https://pkg.go.dev/crypto/hmac#Equal) |
| `BR-OTP-003` | `app_key` یکتا، ثابت و مطابق `^[a-z][a-z0-9_-]{0,63}$` است. `rps_limit` مثبت و در بودجهٔ اختصاص‌یافته است. overrideهای nullable مثبت و سقف روزانه حداقل سقف ساعتی مؤثر همان برنامه است. فعال‌سازی نیاز به اعتبارنامه و مسیر خدماتی معتبر دارد. `ambiguous_timeout_policy` و مسیر در پذیرش dispatch ثابت می‌شوند. تغییر سیاست به dispatch تازه اعمال می‌شود. |
| `BR-OTP-004` | ایجاد و PATCH اپ دارای `Idempotency-Key` هستند. PATCH به `If-Match` نیاز دارد. چرخش در commit واحد digest جدید را فعال و کلید قدیمی را باطل می‌کند. پنجرهٔ هم‌زمانی اعتبار دو کلید `0 s` است. `is_active=false` دسترسی credential را در commit سلب می‌کند. احراز درخواست بعدی از وضعیت معتبر پایدار انجام می‌شود. فقط رسید رمز‌شدهٔ صدور/چرخش برای همان principal و کلید تا `60 s` قابل بازنمایی است و `Cache-Control: no-store` دارد. پس از آن بازپخش عملیات رازدار کلید مجدد صادر نمی‌کند. |
| `BR-OTP-005` | خانوادهٔ پترن با `template_key` و نسخهٔ معنایی با `template_version` شناخته می‌شود. `template_code` عنوان مفهومی است و فیلد جدا به مدل اضافه نمی‌کند. `provider_pattern_id` مرجع واقعی هر حساب و خط است. `parameter_schema` شیء بسته با ۱ تا ۱۶ کلید رشته‌ای، required و regex/length مجاز است. متن تا ۴۰۹۶ بایت فقط literal ثابت و placeholderهای همان schema دارد. تطبیق پارامترها در لایهٔ دامنه است و شماره یا token نمونهٔ مشتری در رجیستری ثبت نمی‌شود. |
| `BR-OTP-006` | `approved_at` از شاهد یکپارچه‌سازی معتبرِ همان حساب و خط می‌آید. ثبت اداری فقط نگاشت می‌سازد. مسیر با حساب و خط فعال `SERVICE_PATTERN`، `approved_at` معتبر و `retired_at` تهی واجد شرایط است. ترتیب Primary → Secondary از پیکربندی داخلیِ مجاز برای برنامه و purpose می‌آید. Secondary باید `provider_code` متفاوت و خانواده، نسخه و معنای یکسان داشته باشد. تغییر نسخه برای dispatch موجود مجوز جایگزینی متن یا کد نیست. |
| `BR-OTP-007` | نگاشت vendor برای ترتیب `token`، `token2` و `token3` در آداپتور حساب و پترن آزموده می‌شود. ترتیب propertyهای JSON مبنای ترتیب نیست. در آداپتور positional، جایگاه از نگاشت صریح و تأییدشدهٔ نام به موقعیت استخراج می‌شود. فعال‌سازی به fixture متن نهایی، عرض توکن، حفظ صفر آغازین و شکل بومی vendor وابسته است. OTP و توکن نمونهٔ واقعی در fixture ذخیره نمی‌شوند. |
| `BR-OTP-008` | `recipient_phone` حداکثر ۶۴ نویسه ورودی دارد. ارقام فارسی/عربی به ASCII تبدیل و جداکننده‌ها و `ZWNJ/LRM/RLM/BOM` مجاز حذف می‌شوند. شکل‌های `09…`، `989…`، `00989…`، `+989…` و شکل ۱۰رقمی `9…` به `^\+989[0-9]{9}$` می‌رسند. ورودی تلفن ثابت، طول نامعتبر و پیشوند غیرمجاز پیش از ساخت کلیدهای نرخ یا تماس آداپتور با `ERR-OTP-001` رد می‌شوند. تبدیل به قالب ارائه‌دهنده صرفاً در `SmsProviderPort` انجام می‌شود. |
| `BR-OTP-009` | OTP هیچ query یا guard مربوط به `contacts.opt_out_marketing`، `telecom_blacklisted` ذخیرهٔ CRM یا ساعات سکوت تبلیغاتی `22:00–08:00 Asia/Tehran` ندارد. رد قطعی خود ارائه‌دهنده در همان مسیر خدماتی طبق جدول failover ارزیابی می‌شود. منابع `otp.dispatch` و `otp.dlr.reconcile`، حساب‌ها، worker pool، سهمیه و `redis-otp` از `campaign.bulk`، `dlr.reconcile` و `redis-edge` مستقل‌اند. |
| `BR-OTP-010` | token در حافظهٔ فرایند از دریافت تا مهروموم یا تماس آداپتور کوتاه‌عمر است. هیچ OTP خوانا یا token حساس در PostgreSQL، Redis، outbox، broker، log، trace، metric، dump درخواست یا پاسخ HTTP باقی نمی‌ماند. label لاگ و trace فقط شناسه‌های مجاز، نوع خطا، template/version، شکل غیرحساس و شمار پارامتر، وضعیت و latency است. `provider_message_id` و علت خطا فقط از فیلدهای شناخته‌شدهٔ آداپتور، پس از کنترل شکل و منع پژواک دادهٔ ورودی برداشته می‌شوند. payload ارائه‌دهنده و مقدار validation به پاسخ منعکس نمی‌شوند. شمارهٔ wire فقط ماسک `^\+989\*{6}[0-9]{2}$` دارد. |
| `BR-OTP-011` | پوشش `otp:sealed:{dispatch_id}` فقط AEAD با `version/key_id/nonce/ciphertext` و دادهٔ همراه `dispatch_id`، هویت برنامه و نسخهٔ پترن است. کلید خارج Redis است. پوشش TTL محدود به `expires_at` دارد و پس از تصمیم قطعی یا پایان امکان ارسال ثانویه حذف می‌شود. `redis-otp` با TLS و ACL جدا، `noeviction` و بدون AOF/RDB/backup است. قطع پوشش، تلاش تازه را از روی fingerprint یا DB بازسازی نمی‌کند. |
| `BR-OTP-012` | `Idempotency-Key` یک UUIDv4 مطابق `API-SYS-03` و scope آن برنامه و عملیات ارسال است. پس از احراز، اعتبارسنجی و نرمال‌سازی محتوای پایدار درخواست، HMAC جداشده برای هویت کلید و fingerprint به‌دست می‌آید. fingerprint از شمارهٔ canonical، `template_key`، `purpose` و ترتیب کلید ثابت `tokens` با مقادیر معتبر همان درخواست محاسبه می‌شود. digest یا hash بدون کلید از OTP ذخیره نمی‌شود. نسخهٔ pepper برای پوشش چرخش در پنجرهٔ TTL طبق `BR-OTP-201` حفظ می‌شود. |
| `BR-OTP-013` | پس از احراز جاری و اعتبارسنجی شکل درخواست، lookup پایدار قبل از رزرو و قبل از نگهبان فعال بودن پترن برای ارسال تازه انجام می‌شود. بازنشستگی پترن نتیجهٔ replayِ قبلاً commit‌شده را تغییر نمی‌دهد. همان fingerprint پس از commit برابر `200` با `dispatch_id` اصلی و وضعیت جاری است. fingerprint متفاوت برابر `409 ERR-SYS-002` است. در صورت رزرو فعال و commit نامشهود، درخواست همسان `409 ERR-SYS-003` و `Retry-After` می‌گیرد. درخواست با همان کلید و fingerprint متفاوت همان guard تعارض `ERR-SYS-002` را دارد. TTL تکرارپذیری `24 h` و سقف رزرو `30 s` است. در انقضا، رجیستری تحت قفل digest قبلی را پاک و رقابت مالک جدید را سریالی می‌کند. |
| `BR-OTP-014` | Lua در اجرای واحد و هم‌مکان Redis، رزرو idempotency، cooldown، capها و bucket را با ساعت سرور بررسی می‌کند. بعد از گرفتن رزرو، مسیر DB تحت قفل منطقی مشترک در چرخش pepper، وضعیت ثبت قبلی و اعتبار `owner_token` را دوباره می‌سنجد. `expires_at` از زمان پذیرش نهایی و کمینهٔ مهلت معتبر برنامه، مسیر، و پنجرهٔ تکرارپذیری ساخته می‌شود. پوشش معتبر و رجیستری، dispatch `QUEUED` و outbox ارجاعی شرط پاسخ `202` هستند. `ux_otp_dispatch_keys_active` یکتایی بین پارتیشن‌ها را حفظ می‌کند. همان dispatch با replay یا failover سهم تازه مصرف نمی‌کند. [Redis Lua scripting](https://redis.io/docs/latest/develop/programmability/eval-intro/) |
| `BR-OTP-015` | guard اتمیک برای `client_app_id + purpose + phone` با cooldown، سقف عمومی شماره در پنجرهٔ غلتان `3600 s` و `86400 s`، overrideهای همان برنامه و شماره در صورت تعریف، و token bucket برنامه اجرا می‌شود. override حد عمومی شماره را برنمی‌دارد. پنجره‌ها اعضای با score کوچک‌تر یا مساوی `now-window` را حذف می‌کنند. ظرفیت و نرخ refill bucket هر دو `rps_limit` و TTL آن `2 s` است. زمان و سقف فقط از تنظیمات معتبر سرور می‌آیند. |
| `BR-OTP-016` | برای رد سهمیه، زمان مجاز هر قید مسدودکننده محاسبه می‌شود و بیشترین زمان مبنای `Retry-After` است. در تساوی، ترتیب گزارش ابتدا cap عمومی روزانه، عمومی ساعتی، برنامه روزانه، برنامه ساعتی، cooldown، سپس RPS است. `429 ERR-OTP-004` بدون درج dispatch یا enqueue و با `X-RateLimit-Limit`، `X-RateLimit-Remaining` و `X-RateLimit-Reset` طبق `API-SYS-05` صادر می‌شود. اطلاعات برنامهٔ دیگر در خروجی نمایش داده نمی‌شود. |
| `BR-OTP-017` | Redis نامطمئن، NOEVICTION در فشار حافظه، عدم قطعیت نتیجهٔ script یا commit نامشخص، پذیرش تازه را با `503 ERR-OTP-005` متوقف می‌کنند. script نوع کلیدها و ورودی را پیش از اولین نوشتن اعتبارسنجی می‌کند. در خطای میانهٔ script، بازگشت اثر نوشتن‌های قبلی فرض نمی‌شود. فقط پس از اثبات عدم commit و با تطبیق مالک، cooldown و اعضای ZSET همان dispatch جبران می‌شوند. در عدم قطعیت، سهمیه محافظت می‌شود تا بازسازی یا پایان رزرو. بازپخشِ اثبات‌شده در PostgreSQL ارسال یا مصرف جدید ایجاد نمی‌کند. پس از از دست رفتن state، پذیرش تا احراز بازسازی از سوابق پایدار یا پایان پنجرهٔ محافظه‌کارانه بسته می‌ماند. |
| `BR-OTP-018` | پذیرش synchronous است و `202` رسید ثبت پایدار محسوب می‌شود. مسیر اجرای مستقل `otp.dispatch` با prefetch `1` و publisher confirm کار می‌کند. worker تحت قفل dispatch و با پوشش معتبر، کوشش `IN_FLIGHT` و برآورد یکتا را پیش از I/O ثبت می‌کند. `attempt_started_at` پیش از تماس ثبت و بازتحویل پس از آن فقط به تشخیص نتیجه می‌رود. `202` به انتظار تحویل گوشی یا پاسخ provider وابسته نیست. هدف `HLD-TGT-02` زمان ورودی معتبر تا نخستین پذیرش provider سالم و شامل زمان صف است. |
| `BR-OTP-019` | حداکثر یک کوشش Primary و یک کوشش Secondary با `local_id` پایدار به‌ازای همان حساب ایجاد می‌شود. گارد تراکنشی از `ux_sms_attempt_otp_no` و `ux_sms_attempt_otp_route` استفاده می‌کند. تماس vendor پس از commit و با مهلت `min(3 s, remaining_send_budget)` انجام می‌شود. نتیجهٔ قطعی عدم پذیرش مجاز، پیش از انقضا و با پوشش و نگاشت معتبر، کوشش دوم همان code برنامه را claim می‌کند. مسیر سوم یا بازپخش تماس همان کوشش مجاز نیست. |
| `BR-OTP-020` | read timeout در مرز `3 s` یا HTTP `5xx` مبهم، `outcome=AMBIGUOUS` و `ambiguous_duplicate_risk=true` را روی همان کوشش ثبت می‌کند. پرچم dispatch OR یکنواختِ ریسک کوشش‌هاست. یک استعلام `local_id` روی همان حساب در صورت اثبات قابلیت و بودجهٔ معتبر با `min(remaining_budget, provider_cap_ms)` اجرا می‌شود. پیش‌فرض `250 ms` و دامنهٔ پیکربندی `250–500 ms` است. فقط شاهد قطعی، نتیجه را از ابهام خارج می‌کند. |
| `BR-OTP-021` | استعلام قطعی مثبت Primary را تثبیت می‌کند. نتیجهٔ قطعی عدم پذیرش، شامل `not-found` فقط وقتی قرارداد قطعیت آن را تضمین کرده، با گاردهای معمول مسیر دوم را مجاز می‌کند. ابهام حل‌نشده از سیاست snapshot شده استفاده می‌کند. `FAILOVER_ON_AMBIGUOUS_TIMEOUT` پیش‌فرض است و حداکثر یک Secondary دارد. `HOLD_ON_AMBIGUOUS_TIMEOUT` در `AMBIGUOUS_PENDING_DLR` می‌ماند و فقط پس از اثبات عدم پذیرش طبق `BR-OTP-221` می‌تواند پیش از انقضا به Secondary برود. `FAIL_CLOSED_NO_DUPLICATE` شرح رفتاری این شاخه است. |
| `BR-OTP-022` | مدارشکن مستقل `otp:cb:{provider_id}` بر حساب خدماتی اعمال می‌شود. پیش‌فرض پیشنهادی در `OTP-ASM-02` مقدار عددی دارد. شکست دسترسی یا throttle قطعی vendor و ابهام availability در شمارنده ثبت می‌شوند. `AUTH_ERROR` یا اعتبار پترن و شماره به‌عنوان خطای tenant/route alert می‌شوند و شکست دسترسی شمرده نمی‌شوند. پس از `open_until_ms` یک مالک probe `HALF_OPEN` می‌شود. نتیجهٔ موفق شمارنده را پاک می‌کند و شکست دسترسی پنجرهٔ OPEN تازه می‌سازد. عدم دسترسی به state مدار به تماس کنترل‌نشده منجر نمی‌شود. |
| `BR-OTP-023` | `OtpDispatch` از `otp_dispatch_keys` با مالک و کلید پارتیشن `dispatch_created_at` پیدا می‌شود. `provider_used` از اولین پذیرش قطعی ثبت‌شده و `final_provider_id` مشتق می‌شود. `failover_triggered` از claim کوشش دوم به بعد true است. نمای مصرف‌کننده فقط `OtpReceipt` و فیلدهای زمان، latency و purpose در `OtpDispatch` دارد. فهرست داخلی کوشش‌ها فقط در مرز عملیاتی مجاز قابل خواندن است. |
| `BR-OTP-024` | DLR از webhook امضاشده و IP مجاز، و poller خصوصی، با هویت نرمال مشترک `DLR_OTP` وارد `sms_dlr_events` می‌شود. `API-SMS-06` پیش از parse با `X-DLR-Account`، `X-DLR-Timestamp`، `X-DLR-Signature` و HMAC روی بایت‌های خام احراز می‌شود. DLR از حساب، خط و `attempt_id/local_id/provider_message_id` معتبر تعیین می‌شود. ناشناختهٔ معتبر با `QUARANTINED` می‌ماند. poll پذیرفته‌ها در سن‌های مطلق `2m, 15m, 1h, 6h, 24h` نسبت به `accepted_at` و ابهام با مرجع معتبر از `attempt_started_at` اجرا می‌شود. پنجرهٔ عملیاتی تطبیق `48h` است. رکورد نهایی گزارش دیررس را برای تاریخچه/مالی می‌پذیرد بدون بازگشایی وضعیت. |
| `BR-OTP-025` | `traffic_type=OTP` و `client_app_id` و کوشش واقعی در `sms_cost_ledger` ثبت می‌شوند. برای هر کوشش قبل از I/O یک `ESTIMATE` بر اساس متن پترن رندرشده در حافظه و تعرفهٔ نسخه‌دار ثبت می‌شود. `BILLING` هر واقعیت مالی را یک‌بار claim می‌کند. `RECONCILIATION_ADJUSTMENT` یا `REFUND` با `billed_delta_irr = final_billed_cost_irr - prior_net_irr` همان کوشش به دفتر افزوده می‌شود. پذیرش و صورت‌حساب احتمالی هر دو provider مستقل‌اند و نتیجهٔ منطقی dispatch دوبار نمی‌شود. DLR به‌تنهایی شاهد مبلغ نیست. |
| `BR-OTP-026` | سلامت پذیرش از دسترسی مرجع DB، state آماده و قابل‌اعتماد Redis و ظرفیت outbox جدا از سلامت مسیر ارسال گزارش می‌شود. برای dispatch، عمر کار، `p95` از ورود تا پذیرش قطعی و latency هر provider سنجیده می‌شوند. شاخص‌های شمار، failover، lookup و ریسک از فرادادهٔ غیرحساس و برچسب‌های allowlist برنامه، provider و دستهٔ نتیجه ساخته می‌شوند. تماس فعال مصنوعی با شمارهٔ مشتری برای health مجاز نیست. |
| `BR-OTP-027` | مصرف به‌ازای `client_app_id` دو نمای منطقی دارد. شمار dispatch و نرخ failover از `otp_dispatches` به‌ازای dispatch یکتا، و حجم و مبلغ از `sms_cost_ledger` به‌ازای کوشش و محدودهٔ زمانی `created_at`. `API-SMS-05` با `traffic_type=OTP` و `client_app_id` گزارش هزینهٔ مصوب برای `PLATFORM_ADMIN` یا `ANALYST` است. شاخص health و فهرست کوشش‌ها نمای خصوصی عملیاتی‌اند. |

### 2.1. جدول تصمیم آداپتور و شکست

کدهای این جدول مقدار نرمال آداپتور و علت عملیاتی در `failure_code` هستند. هر تصمیم مسیر، علاوه بر نوع خطا، به اثبات پذیرش، مهلت، قفل dispatch و نگاشت معتبر وابسته است. ثبت تصمیم `IMMEDIATE_FAILOVER` به معنی صف‌کردن فروشندهٔ دوم بدون استعلام روی Primary است، پس از کنترل گاردها.

| Normalized error | شواهد قطعی یا وضعیت تماس | Route decision | اثر |
| --- | --- | --- | --- |
| `AUTH_ERROR` | آداپتور خطای اعتبارنامه یا مجوز قطعی گزارش کرده است. | `NO_FAILOVER_TERMINAL` | ثبت خطای حساب و اخطار عملیات. |
| `INSUFFICIENT_CREDIT` | provider رد قبل از enqueue را تأیید کرده است. | `IMMEDIATE_FAILOVER` | تثبیت `NOT_ACCEPTED` و بررسی مسیر ثانویهٔ خدماتی. |
| `INVALID_RECIPIENT` | رد قطعی شماره در مرز provider. | `NO_FAILOVER_TERMINAL` | ثبت رد و منع مسیر دوم. |
| `TELECOM_BLACKLISTED` | provider همان کوشش خدماتی را قطعاً رد کرده است. | `NO_FAILOVER_TERMINAL` | ثبت نتیجهٔ همان کوشش طبق چرخهٔ تحویل. سیاست تبلیغاتی CRM دخیل نمی‌شود. |
| `RATE_LIMITED` | throttling فروشنده با شاهد قطعی عدم enqueue. | `IMMEDIATE_FAILOVER` | دروازهٔ عدم دسترسی قطعی مسیر طبق `BR-OTP-215` اعمال می‌شود و کد واقعی `RATE_LIMITED` حفظ می‌ماند. `429` ضدسوءاستفادهٔ Gateway از این قاعده پیروی نمی‌کند. |
| `TEMPLATE_NOT_APPROVED` | عدم تأیید یا بازنشستگی قطعی پترن همان مسیر. | `NO_FAILOVER_TERMINAL` | ثبت علت و منع تعویض مسیر. |
| `PROVIDER_UNAVAILABLE` | خرابی اتصال، TLS، DNS، circuit باز پیش از I/O یا رد قطعی provider. | `IMMEDIATE_FAILOVER` | مانع تلاش Primary روی مدار باز و فعال‌سازی Secondary واجد شرایط. |
| `TIMEOUT` | قطع قطعی پیش از رسیدن درخواست به provider، یا read timeout/نتیجهٔ نامعلوم بعد از امکان عبور درخواست. | `IMMEDIATE_FAILOVER` فقط در قطع قطعی پیش از ارسال. `LOCAL_ID_LOOKUP_THEN_POLICY` برای حالت مبهم. | در ابهام ثبت ریسک و اجرای استعلام و سیاست app. |

هر `HTTP 5xx` یا نتیجهٔ خطاداری که دریافت و عدم enqueue آن قطعی نیست به `LOCAL_ID_LOOKUP_THEN_POLICY` می‌رود، حتی اگر آداپتور نامی مانند `PROVIDER_UNAVAILABLE` برگرداند. در نبود مدرک قطعی، lookup منفی ضعیف و خطای شبکهٔ استعلام معادل پاسخ نامعلوم‌اند. رد نهایی منع failover حتی از مسیر lookup یا poller رعایت می‌شود. در مدار باز، اگر هیچ I/O نشده باشد برای همان مسیریابی `attempt_started_at` ساختگی ثبت نمی‌شود. هر برآورد قبلی صرفاً برآورد می‌ماند و سند مالی بدون شاهد افزوده نمی‌شود. وضعیت منطقی پس از نخستین پذیرش قطعی طبق مدل تغییر نمی‌کند.

### 2.2. حالت‌های dispatch و کوشش

| OtpDispatchStatus | رخداد و guard | مقصد |
| --- | --- | --- |
| آغاز | پذیرش معتبر، رزرو، پوشش و commit | `QUEUED` |
| `QUEUED` | lease معتبر و claim کوشش نخست پیش از I/O | `DISPATCHING` |
| `QUEUED` | گم‌شدن پوشش پیش از ارسال یا پایان مهلت | `FAILED` برای گم‌شدن پوشش، `EXPIRED` برای پایان مهلت |
| `DISPATCHING` | پذیرش قطعی یکی، یا اجازهٔ ثانویه بر اساس جدول تصمیم | `ACCEPTED_BY_PROVIDER` یا `FAILOVER_ATTEMPTING` |
| `DISPATCHING` | رد قطعی نهایی یا ابهام بدون امکان تلاش دوم | `FAILED` یا `AMBIGUOUS_PENDING_DLR` |
| `FAILOVER_ATTEMPTING` | پذیرش قطعی، رد قطعی هر دو یا وجود نتیجهٔ نامعلوم | `ACCEPTED_BY_PROVIDER`، `FAILED` یا `AMBIGUOUS_PENDING_DLR` |
| `DISPATCHING`، `FAILOVER_ATTEMPTING` | انقضا بدون تماس نامعلوم. وجود تماس نامعلوم به قاعدهٔ انتظار تطبیق می‌رود. | `EXPIRED` |
| `AMBIGUOUS_PENDING_DLR` | پذیرش بعدی در مهلت تطبیق | `ACCEPTED_BY_PROVIDER` |
| `AMBIGUOUS_PENDING_DLR` | رد قطعیِ منع‌نشدهٔ کوشش نخست، نبود کوشش دوم، پوشش و مهلت معتبر | `FAILOVER_ATTEMPTING` |
| `AMBIGUOUS_PENDING_DLR` | همهٔ تلاش‌ها قطعاً رد شده و مسیر دیگر مجاز نیست، یا پایان پنجرهٔ تطبیق | `FAILED` یا `EXPIRED` |

`ACCEPTED_BY_PROVIDER`، `FAILED` و `EXPIRED` وضعیت‌های نهایی منطقی‌اند. `SmsDeliveryStatus` برای هر کوشش از `QUEUED` به `DISPATCHING` و پس از شاهد معتبر به `ACCEPTED_BY_PROVIDER` می‌رود. رد قطعی در `DISPATCHING` یکی از `FAILED_BLACKLIST`، `FAILED_INVALID_NUMBER` یا `FAILED_PROVIDER` است. نتیجهٔ نهایی پس از پذیرش یکی از `DELIVERED`، `FAILED_BLACKLIST`، `FAILED_INVALID_NUMBER`، `FAILED_OPERATOR`، `FAILED_PROVIDER` یا `EXPIRED` است. انقضا از `QUEUED` یا `DISPATCHING` فقط با guard `BR-SMS-216` مجاز است. `AMBIGUOUS` یک `outcome` مستقل است. عود وضعیت نهایی به صف، تغییر provider قطعی dispatch و تکرار کوشش پس از DLR دیررس ممنوع‌اند. `BR-OTP-210` تا `BR-OTP-224` و `BR-SMS-210` تا `BR-SMS-216` مراجع رفتار گذار هستند.

### 2.3. اجرای محدودیت نرخ و تکرارپذیری

| کلید مصوب `SPEC-02` | داده | نگهداشت و معیار آزادشدن |
| --- | --- | --- |
| `otp:idem:{app}:{key_hmac}` | `dispatch_id/created_at/fingerprint_hmac/state/owner_token` | رزرو ≤ `30 s`، نتیجه ≤ `24 h`. DB مرجع قطعی در miss یا commit نامعلوم است. |
| `otp:sealed:{dispatch_id}` | پوشش باینری AEAD | تا `expires_at` یا پایان تصمیم ارسال. |
| `otp:cd:{app}:{purpose}:{phone_hmac}` | `dispatch_id` مالک | `phone_cooldown_seconds` مؤثر. آزادشدن در انتهای TTL. |
| `otp:hour:{phone_hmac}`، `otp:day:{phone_hmac}` | ZSET از `dispatch_id` و epoch ms پذیرش | `3600/86400 s` از آخرین درج. تا وقتی cardinality به زیر حد برسد، شرط آزادشدن score عضو در رتبهٔ صفرمبنای `N-cap` به‌علاوهٔ طول پنجره است. |
| `otp:hour:app:{app}:{phone_hmac}`، `otp:day:app:{app}:{phone_hmac}` | همان ساختار برای override برنامه | فقط برای override فعال، همان محاسبه و TTL. |
| `otp:rps:{app}` | `tokens_milli/refill_at_ms` | سقف `1000 × rps_limit`، یک پذیرش `1000` واحد. در مقیاس میلی‌توکن به ازای هر ms به تعداد `rps_limit` refill می‌شود. زمان انتظار برای کمبود از تقسیم گرد‌شده به بالا به دست می‌آید. |
| `otp:cb:{provider_id}` | `state/failure_count/open_until_ms/probe_token` | TTL کنترل و probe طبق `OTP-ASM-02` و وضعیت مدار. |

همهٔ نام‌های کلید script در `KEYS` و مقدارها در `ARGV` ارسال می‌شوند. شناسهٔ شماره HMAC با کلید مستقل خارج Redis است. Redis در یک قلمرو اتمیک نگه داشته می‌شود تا سقف بین برنامه‌ها و رزرو واحد قابل اجرا بمانند. script بعد از بررسی نوع، expiry، owner و تمام محدودیت‌ها، فقط برای درخواست پذیرفته‌شده quota را می‌گیرد. پاک‌سازی عناصر گذشته از پنجره، مصرف سهمیه محسوب نمی‌شود. خطای Redis میانهٔ write به معنی نامعلوم بودن اثر است و بررسی guardهای `BR-OTP-017` پیش از پذیرش بعدی لازم است. [Redis EVAL](https://redis.io/docs/latest/commands/eval/)

در `429`، `X-RateLimit-Limit` حد قید مؤثر، `X-RateLimit-Remaining=0` و `X-RateLimit-Reset=ceil(open_at_ms/1000)` است. `Retry-After=max(1, ceil((open_at_ms-now_ms)/1000))`. در یک پذیرش موفقِ دارای state معتبر، ظرفیت باقی‌مانده و حد گیت مؤثر بعد از debit اعلام می‌شوند. در replay سهمیه تازه کم نمی‌شود. در `503` هدر `Retry-After` فقط هنگام داشتن مهلت قابل محاسبه می‌آید. نرخ خواندن مستقل از سهمیهٔ ارسال است. مقایسهٔ ظرفیت عملیاتی با `ASM-03` و فشار `ASM-02` در `SPEC-06` آزموده می‌شود.

### 2.4. قراردادهای HTTP موجود

| API ID | روش و مسیر | احراز و نرخ | کنترل نسخه و تکرارپذیری | پاسخ |
| --- | --- | --- | --- | --- |
| `API-OTP-01` | [`POST /api/v1/otp/send`](03-api-contracts-and-errors.md#post-apiv1otpsend) | `X-API-Key`، `otp:send`، `otp-send` | `Idempotency-Key` UUIDv4. بدنه `recipient_phone`، `template_key`، `tokens` و `purpose` | `202 OtpReceipt` با `Location` پس از ثبت تازه، `200 OtpReceipt` در replay |
| `API-OTP-02` | [`GET /api/v1/otp/dispatches/{dispatch_id}`](03-api-contracts-and-errors.md#get-apiv1otpdispatchesdispatch_id) | `X-API-Key`، `otp:send`، مالک dispatch، `otp-read` با مبنای `60/min` برای برنامه | بدون بدنه، `dispatch_id` از نوع UUIDv7، خواندنی | `200 OtpDispatch` |
| `API-OTP-03` | [`POST /api/v1/otp/client-apps`](03-api-contracts-and-errors.md#post-apiv1otpclient-apps) | JWT، `PLATFORM_ADMIN`، `write` | `Idempotency-Key` UUIDv4 | `201 OTPAppWithKey` با `ETag` و `Cache-Control: no-store` |
| `API-OTP-04` | [`GET /api/v1/otp/client-apps`](03-api-contracts-and-errors.md#get-apiv1otpclient-apps) | JWT، `PLATFORM_ADMIN`، `read` | `cursor/limit/is_active`، خواندنی | `200 Page<OTPApp>` |
| `API-OTP-05` | [`PATCH /api/v1/otp/client-apps/{client_app_id}`](03-api-contracts-and-errors.md#patch-apiv1otpclient-appsclient_app_id) | JWT، `PLATFORM_ADMIN`، `write` | `If-Match` و `Idempotency-Key` UUIDv4 حتی بدون چرخش | `200 OTPApp` یا هنگام چرخش `200 OTPAppWithKey` با `ETag` و `Cache-Control: no-store` |
| `API-OTP-06` | [`POST /api/v1/otp/templates`](03-api-contracts-and-errors.md#post-apiv1otptemplates) | JWT، `PLATFORM_ADMIN`، `write` | `Idempotency-Key` UUIDv4 | `201 OtpTemplate` |
| `API-OTP-07` | [`GET /api/v1/otp/templates`](03-api-contracts-and-errors.md#get-apiv1otptemplates) | JWT، `PLATFORM_ADMIN`، `read` | `cursor/limit/template_key/provider_id/approved_only`، خواندنی | `200 Page<OtpTemplate>` |
| `API-SMS-05` | [`GET /api/v1/reports/costs`](03-api-contracts-and-errors.md#get-apiv1reportscosts) | JWT، `PLATFORM_ADMIN` یا `ANALYST` برای OTP، `report` | `from/to/traffic_type/client_app_id/provider_id` در قلمرو OTP، خواندنی | `200 CostReport` |
| `API-SMS-06` | [`POST /webhooks/v1/sms/{provider_slug}/dlr`](03-api-contracts-and-errors.md#post-webhooksv1smsprovider_slugdlr) | TLS، allowlist و HMAC حساب، `webhook` | هویت رویداد پایدار مطابق قرارداد DLR، بدون UUIDv4 client | `202 DlrReceipt` یا `200 DlrReceipt` برای تکرار |

اعتبارسنجی فیلدها، DTO کامل و خطاهای هر عملیات از لینک همان سطر می‌آیند. هدرهای `X-Request-Id`، `X-RateLimit-Limit`، `X-RateLimit-Remaining`، `X-RateLimit-Reset` و `Retry-After` طبق `API-SYS-05` اعمال می‌شوند. نرخ‌های `write=30/min`، `read=120/min` و `report=30/min` به‌ازای principal و عملیات، و `webhook=300/min` به‌ازای حساب و مبدأ معتبرند. پاسخ خطا از `application/problem+json` با متن ثابت و `trace_id` غیرحساس استفاده می‌کند.

## 3. الزامات کارکردی

### FR-OTP-001 — ثبت برنامه، صدور و ابطال اعتبارنامه

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، `ACT-01` |
| API و خطا | `API-OTP-03`، `API-OTP-04`، `API-OTP-05`. `409 ERR-OTP-007` برای تعارض app یا چرخش، `404 ERR-OTP-006` در PATCH ناموجود، `412 ERR-SYS-004` برای ETag قدیمی و `409 ERR-SYS-002` برای تعارض تکرارپذیری. |
| ذخیره و قواعد | `otp_client_apps`، `audit_logs`. `BR-OTP-001` تا `BR-OTP-004`. |
| لبه و خروجی | صدور `201` و چرخش `200` با `OTPAppWithKey` بدون cache. GET فقط `OTPApp` صفحه‌بندی‌شده است. غیرفعال‌سازی یا چرخش دسترسی کلید قدیمی را از commit قطع می‌کند و بازنمایی کوتاه‌مدت فقط برای همان متقاضی مدیریت باقی می‌ماند. |

```gherkin
Feature: Manage scoped OTP client credentials

  Scenario: AC-OTP-001 - Happy Path
    Given ACT-01 has PLATFORM_ADMIN and an eligible service-pattern route is configured
    When the administrator registers a client app with otp:send and a valid Idempotency-Key
    Then HTTP 201 returns OTPAppWithKey with ETag and Cache-Control no-store
    And the database stores a 32-byte keyed digest and not the raw API key

  Scenario: AC-OTP-002 - Validation/Auth Failure
    Given the app_key customer-login is already assigned
    When ACT-01 attempts a second registration with a new Idempotency-Key
    Then HTTP 409 returns ERR-OTP-007
    And no second app or credential is created

  Scenario: AC-OTP-003 - Edge/Concurrency
    Given two rotation requests have different Idempotency-Key values and the same valid ETag
    When the first rotation commits before the second checks its precondition
    Then the second request returns HTTP 412 and ERR-SYS-004
    And only the first newly issued key authenticates after the commit

  Scenario: AC-OTP-004 - Edge/Concurrency secret receipt replay
    Given a rotation committed and the administrator did not receive its response
    When the same authorized principal replays the exact request within the 60-second receipt window
    Then the original rotation receipt returns without another key change
    And an otherwise valid replay after that window returns HTTP 409 and ERR-SYS-002
```

### FR-OTP-002 — رجیستری Pattern/Lookup و تأیید چندمسیره

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، `ACT-01` و سرویس یکپارچه‌سازی provider |
| API و خطا | `API-OTP-06` و `API-OTP-07`. `ERR-OTP-003` خط یا نگاشت نامعتبر را با `422` و `ERR-OTP-008` نگاشت تکراری را با `409` برمی‌گرداند. |
| ذخیره و قواعد | `otp_templates`، `sms_sender_lines`، `sms_providers`. `BR-OTP-005` تا `BR-OTP-007`. |
| لبه و خروجی | `201 OtpTemplate` ثبت نسخه است. `approved_at` از یکپارچه‌سازی می‌آید. `approved_only=true` فقط نگاشت تأییدشدهٔ بازنشسته‌نشده را برمی‌گرداند. مسیر دوم نسخه و معنای همان کد را حفظ می‌کند. |

```gherkin
Feature: Register and approve service-pattern mappings

  Scenario: AC-OTP-005 - Happy Path
    Given ACT-01 has an eligible SERVICE_PATTERN line with an independently verified provider pattern
    When the administrator registers a versioned mapping and the integration later confirms approval
    Then registration returns HTTP 201 with approved_at null
    And approved_only includes the mapping only after verified approval is stored

  Scenario: AC-OTP-006 - Validation/Auth Failure
    Given a template request references a PROMOTIONAL line
    When ACT-01 submits the template mapping
    Then HTTP 422 returns ERR-OTP-003
    And no OTP template is registered on that line

  Scenario: AC-OTP-007 - Edge/Concurrency
    Given two administrators register the same template key, version, provider and line with distinct keys
    When both writes contend on the unique mapping
    Then one registration succeeds with HTTP 201
    And the other returns HTTP 409 and ERR-OTP-008

  Scenario: AC-OTP-008 - Edge/Concurrency vendor token order
    Given two verified provider mappings use distinct positional orders for the same token schema
    When the worker builds the provider request from a token object with shuffled properties
    Then each adapter uses its verified position map while preserving the original values
    And no raw token is written to a template record or telemetry
```

### FR-OTP-003 — پذیرش OTP، شمارهٔ canonical و تکرارپذیری

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، `ACT-06` |
| API و خطا | `API-OTP-01`. `422 ERR-OTP-001` شماره، `422 ERR-OTP-002` tokens/purpose، `422 ERR-OTP-003` مسیر پترن، `409 ERR-SYS-002` اختلاف fingerprint و `409 ERR-SYS-003` عملیات در حال ثبت. |
| ذخیره و قواعد | `otp_dispatch_keys`، `otp_dispatches`، `otp_templates` و `message_outbox`. `BR-OTP-008` تا `BR-OTP-014`، `BR-OTP-018`. |
| لبه و خروجی | `202` و `Location` پس از ثبت پایدار. `200` در replay معتبر با همان شناسه. پیکربندی و رضایت تبلیغاتی خارج از گارد OTP هستند. |

```gherkin
Feature: Admit a scoped OTP request without plaintext persistence

  Scenario: AC-OTP-009 - Happy Path
    Given ACT-06 has otp:send and provides a valid mobile number with Persian digits
    When the app sends a valid request during promotional quiet hours for a marketing-suppressed recipient
    Then HTTP 202 returns QUEUED, Location and a masked phone
    And only a short-lived sealed payload and durable reference are kept for sending

  Scenario: AC-OTP-010 - Validation/Auth Failure
    Given ACT-06 has a valid credential and submits a landline
    When the OTP Gateway normalizes recipient_phone
    Then HTTP 422 returns ERR-OTP-001 before rate-limit reservation
    And no provider or outbox work is triggered

  Scenario: AC-OTP-011 - Edge/Concurrency
    Given an identical request already owns a live reservation and has not committed
    When a second request sends the same normalized payload and Idempotency-Key
    Then HTTP 409 returns ERR-SYS-003 and Retry-After
    And a retry after the first commit returns HTTP 200 with the first dispatch_id and no second debit

  Scenario: AC-OTP-012 - Validation/Auth Failure for changed payload
    Given a valid Idempotency-Key is bound to an existing dispatch
    When ACT-06 reuses it with a different token value
    Then HTTP 409 returns ERR-SYS-002
    And no token value is reflected or written to telemetry

  Scenario: AC-OTP-013 - Validation/Auth Failure for pattern tokens
    Given a verified template requires exactly one approved token
    When ACT-06 provides an extra token field
    Then HTTP 422 returns ERR-OTP-002
    And the request creates no dispatch or provider attempt
```

### FR-OTP-004 — محدودیت چندلایهٔ نرخ و رفتار اختلال

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، `ACT-06` و worker پذیرش OTP |
| API و خطا | `API-OTP-01`. `429 ERR-OTP-004` برای گیت نرخ و `503 ERR-OTP-005` برای نبود قطعیت ظرفیت یا commit. |
| ذخیره و قواعد | قرارداد Redis `SPEC-02`، `otp_dispatch_keys` و `otp_dispatches`. `BR-OTP-013` تا `BR-OTP-017`. |
| لبه و خروجی | cooldown با app، purpose و شماره. cap عمومی بین برنامه‌ها حفظ می‌شود. در رقابت، یک تصمیم اتمیک برای هر شناسه. در نبود state معتبر هیچ تماس کنترل‌نشده‌ای ایجاد نمی‌شود. |

```gherkin
Feature: Enforce layered OTP quotas in dedicated Redis

  Scenario: AC-OTP-014 - Happy Path
    Given the app bucket, cooldown and global and app phone windows all allow a new request
    When ACT-06 submits a fresh valid OTP request
    Then one atomic reservation consumes one app token and one slot in each applicable window
    And HTTP 202 returns only after durable admission

  Scenario: AC-OTP-015 - Validation/Auth Failure
    Given the phone cooldown opens in 12 seconds and the global hourly cap opens in 90 seconds
    When the client submits a different valid Idempotency-Key for that phone
    Then HTTP 429 returns ERR-OTP-004 with Retry-After 90
    And the response reports the limiting window without enqueueing an OTP

  Scenario: AC-OTP-016 - Edge/Concurrency global phone limit
    Given one global phone slot remains and two different apps both have available app quota
    When the two apps submit valid requests for that canonical phone concurrently
    Then one request is admitted and the other returns HTTP 429 and ERR-OTP-004
    And the global window contains only one new dispatch

  Scenario: AC-OTP-017 - Edge/Concurrency Redis command uncertainty
    Given a Redis reservation result is unknown after a connection loss
    When a client retries a new admission before Redis state can be verified
    Then HTTP 503 returns ERR-OTP-005 without a new provider attempt
    And a previously committed identical request can still replay its verified receipt
```

### FR-OTP-005 — failover، مدارشکن و استعلام پذیرش نامعلوم

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، worker `otp.dispatch` و `ACT-06` از مسیر رسید |
| API و خطا | `API-OTP-01` و `API-OTP-02`. `ERR-OTP-003` قبل از پذیرش برای نبود مسیر مجاز. شکست آداپتور پس از `202` در outcome و `OtpDispatchStatus` ثبت می‌شود. |
| ذخیره و قواعد | `otp_dispatches`، `sms_dispatch_attempts`، `otp_templates`، `sms_providers` و `otp:cb:{provider_id}`. `BR-OTP-018` تا `BR-OTP-022`. |
| لبه و خروجی | شماره، eligibility، نسخهٔ پترن و همان مقادیر برنامه حفظ می‌شوند. lookup زودگذر مثبت، مسیر دوم را حذف می‌کند. ابهام و دوپذیرش بالقوه با همان رسید و مخاطرهٔ ممیزی‌شده ثبت می‌شوند. |

```gherkin
Feature: Route OTP through an ordered service-pattern pair

  Scenario: AC-OTP-018 - Happy Path
    Given the primary provider authoritatively refuses to enqueue an OTP because of insufficient credit
    When the OTP worker evaluates the ordered service-pattern route
    Then it claims one secondary attempt using the same application-supplied code
    And an acceptance by secondary fixes the logical provider result

  Scenario: AC-OTP-019 - Validation/Auth Failure
    Given the primary provider returns AUTH_ERROR with confirmed non-acceptance
    When the routing decision is evaluated
    Then the dispatch becomes FAILED with that audited cause
    And no secondary call or promotional queue publication occurs

  Scenario: AC-OTP-020 - Edge/Concurrency ambiguous timeout with failover
    Given a primary read times out at the three-second deadline and lookup support is available
    When the bounded 250-millisecond local_id check remains inconclusive under FAILOVER_ON_AMBIGUOUS_TIMEOUT
    Then one secondary attempt is claimed and the logical ambiguous_duplicate_risk stays true
    And redelivery cannot issue a third or repeated provider call

  Scenario: AC-OTP-021 - Edge/Concurrency accepted primary during lookup
    Given a primary HTTP 5xx is ambiguous and a local_id lookup can prove acceptance
    When the lookup returns a valid positive result before its deadline
    Then the dispatch becomes ACCEPTED_BY_PROVIDER through primary
    And no secondary is attempted while the historical ambiguity flag remains true

  Scenario: AC-OTP-022 - Edge/Concurrency hold policy
    Given a client uses HOLD_ON_AMBIGUOUS_TIMEOUT and primary acceptance cannot be resolved
    When the lookup deadline elapses without definitive evidence
    Then the dispatch becomes AMBIGUOUS_PENDING_DLR and no secondary request is sent on ambiguity
    And a later reply of uncertain not-found does not trigger failover

  Scenario: AC-OTP-023 - Edge/Concurrency rate-limited provider
    Given the primary provider proves a throttle response was issued before enqueue and the secondary is eligible
    When the worker records RATE_LIMITED
    Then it claims at most one secondary attempt without repeating app rate-limit admission
    And a Gateway 429 is not presented for the previously committed dispatch
```

### FR-OTP-006 — وضعیت مالک، ممیزی کوشش و تطبیق مالی

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، `ACT-06` مالک رسید و سرویس تطبیق `OTP`/`SMS` |
| API و خطا | `API-OTP-02`، `API-SMS-06` و `API-SMS-05`. `404 ERR-OTP-006` برای dispatch ناموجود یا نامتعلق، `401 ERR-SMS-005` امضای نامعتبر و `409 ERR-SMS-008` بازپخش متعارض. |
| ذخیره و قواعد | `otp_dispatch_keys`، `otp_dispatches`، `sms_dispatch_attempts`، `sms_dlr_events`، `event_dedup_keys` و `sms_cost_ledger`. `BR-OTP-023` تا `BR-OTP-025`. |
| لبه و خروجی | API وضعیت فقط رسید منطقی را گسترش می‌دهد. مدل داخلی کوشش شامل مالک، provider، `local_id`، outcome و DLR است. مستقل از پذیرش منطقی، تمام هزینه‌های مستند هر کوشش ثبت می‌شوند. |

```gherkin
Feature: Reconcile OTP delivery and financial attempts

  Scenario: AC-OTP-024 - Happy Path
    Given the caller owns a dispatch accepted through its secondary provider
    When the caller requests the dispatch detail
    Then HTTP 200 returns OtpDispatch with the first confirmed provider and masked phone
    And the response contains neither a token nor a raw attempt payload

  Scenario: AC-OTP-025 - Validation/Auth Failure
    Given a valid app credential belongs to a different app from the requested dispatch
    When the app requests that dispatch_id
    Then HTTP 404 returns ERR-OTP-006
    And no owner, phone or provider information is disclosed

  Scenario: AC-OTP-026 - Edge/Concurrency dual billing
    Given the primary attempt was ambiguous and the secondary attempt was accepted
    When signed DLR and polling overlap and two separate verified provider invoices charge the attempts
    Then exactly one adjustment per billing fact is appended with traffic_type OTP and the same client_app_id
    And the first accepted provider remains fixed on the single logical dispatch

  Scenario: AC-OTP-027 - Edge/Concurrency late DLR
    Given reconciliation already expired an unresolved attempt
    When a late attributable report and a verified financial fact arrive
    Then the report is retained as evidence without reopening the logical dispatch
    And the financial fact is appended once under its original attempt identity
```

### FR-OTP-007 — سلامت، کارایی و گزارش مصرف به‌ازای برنامه

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، عملیات `OTP`، `ACT-01` و `ACT-04` در گزارش مجاز |
| API و خطا | `API-SMS-05` با `ERR-SMS-004` برای فیلتر ناسازگار و `ERR-AUTH-002` برای قلمرو OTP نامجاز. readiness و شاخص‌های داخلی route جدید ندارند. |
| ذخیره و قواعد | `otp_dispatches`، `sms_dispatch_attempts` و `sms_cost_ledger`. `BR-OTP-018` و `BR-OTP-025` تا `BR-OTP-027`. |
| لبه و خروجی | `p95 <= 2 s` در مسیر سالم و بار هم‌زمان معیار آزمون است و نه SLA پاسخ handset. `CostReport` مطابق schema موجود و قابل فیلتر به برنامه است. |

```gherkin
Feature: Observe OTP health and attributable operating cost

  Scenario: AC-OTP-028 - Happy Path
    Given normal primary provider operation under ASM-03 with a concurrent ASM-02 campaign
    When operations measure arrival-to-first-provider-acceptance latency
    Then p95 is at most 2 seconds in the healthy OTP path test
    And the measurement excludes operator delivery and promotional queue processing

  Scenario: AC-OTP-029 - Validation/Auth Failure
    Given a caller has only CAMPAIGN_MANAGER
    When the caller queries the cost report with traffic_type OTP and a client_app_id
    Then HTTP 403 returns ERR-AUTH-002
    And the OTP application cost figures are not disclosed

  Scenario: AC-OTP-030 - Edge/Concurrency telemetry with failover and replay
    Given one OTP dispatch has two attempts and a client replays the same request twice
    When operations read the app usage and reconciled cost views
    Then usage counts one logical dispatch and one failover while charges total the valid facts for both attempts
    And no phone, code, token or API key is exported as a metric label
```

## 4. نمونه‌های مرجع و نگهداری

نمونه‌های زیر با شماره و کد ساختگی در مستندات نوشته شده‌اند. تنها نمونهٔ ورودی send شامل مقدار ساختگی token است. همهٔ نمونه‌های خروجی dispatch بدون token و شمارهٔ کامل‌اند. فهرست داخلی کوشش‌ها از سطرهای موجود `sms_dispatch_attempts` استخراج می‌شود و به schema پاسخ GET اضافه نمی‌شود.

### نمونهٔ درخواست API-OTP-01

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

### رسید پذیرش 202 و بازپخش 200 به‌ترتیب در API-OTP-01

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

`202` نمونه دارای `Location: /api/v1/otp/dispatches/0193a7b0-1000-7000-8000-000000000011` است. بازپخش با همان `Idempotency-Key` و fingerprint، وضعیت جاری همان شناسه را برمی‌گرداند.

### تعارض کلید 409 مطابق SPEC-03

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

### رد سهمیه 429 مطابق schema و کاتالوگ SPEC-03

```json
{
  "type": "urn:crm:problem:otp:004",
  "title": "Too Many Requests",
  "status": 429,
  "detail": "مهلت محدودیت نرخ ارسال هنوز پایان نیافته است.",
  "instance": "urn:request:7c38cddc-dbab-4f66-8bf5-f2211c6f0039",
  "error_code": "ERR-OTP-004",
  "trace_id": "7c38cddc-dbab-4f66-8bf5-f2211c6f0039"
}
```

در نمونهٔ این پاسخ، `Retry-After: 90`، `X-RateLimit-Limit: 5` و `X-RateLimit-Remaining: 0` هستند. اگر زمان مشاهده `1765789200000` میلی‌ثانیهٔ epoch باشد، `X-RateLimit-Reset: 1765789290` است. `SPEC-03` متن ثابت `detail` برای 429 را الزام نمی‌کند و این نمونه از قرارداد کاتالوگ پیروی می‌کند.

### وضعیت 200 پس از پذیرش Secondary در API-OTP-02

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

### نمای داخلی کوشش‌ها پس از timeout و lookup نامشخص Primary

```json
[
  {
    "otp_dispatch_id": "0193a7b0-1000-7000-8000-000000000011",
    "attempt_id": "0193a7b0-1000-7000-8000-000000000033",
    "attempt_no": 1,
    "provider_id": "0193a7b0-1000-7000-8000-000000000007",
    "line_type": "SERVICE_PATTERN",
    "local_id": "fixture-otp-primary",
    "provider_message_id": null,
    "outcome": "AMBIGUOUS",
    "failure_code": "TIMEOUT",
    "delivery_status": "DISPATCHING",
    "ambiguous_duplicate_risk": true
  },
  {
    "otp_dispatch_id": "0193a7b0-1000-7000-8000-000000000011",
    "attempt_id": "0193a7b0-1000-7000-8000-000000000034",
    "attempt_no": 2,
    "provider_id": "0193a7b0-1000-7000-8000-000000000037",
    "line_type": "SERVICE_PATTERN",
    "local_id": "fixture-otp-secondary",
    "provider_message_id": "fixture-secondary-accepted",
    "outcome": "ACCEPTED",
    "failure_code": null,
    "delivery_status": "ACCEPTED_BY_PROVIDER",
    "ambiguous_duplicate_risk": false
  }
]
```

کوشش نخست در مهلت خواندن به ابهام رسیده است. استعلام با `fixture-otp-primary` در بودجهٔ `250 ms` نتیجهٔ قطعی نداشته است. کوشش دوم در ارائه‌دهندهٔ `SMS_IR` پذیرفته شده و نتیجهٔ هزینهٔ کوشش نخست همچنان باز است.

`otp_dispatches` ماهانه با `RANGE(created_at)` پارتیشن می‌شود. `otp_dispatch_keys` رجیستری غیرپارتیشن‌دار و مرجع scope و زمان پارتیشن است. `sms_dispatch_attempts` جدول مشترک کوشش با مالک OTP و `otp_dispatch_id` است. برای `otp_dispatch_attempts` جدول جدا تعریف نشده است. جدول‌های `sms_dlr_events` و `sms_cost_ledger` به‌ترتیب با `received_at` و `created_at` ماهانه در UTC بخش‌بندی می‌شوند. کلید dedup پیش از پایان پنجرهٔ بازپخش و قطع مراجع حذف نمی‌شود. دوره‌های `RET-OTP`، `RET-DLR` و `RET-FIN` طبق `SPEC-02` به تفکیک جزییات دارای PII، گزارش نرمال و مراجع مالی رعایت می‌شوند. پس از `24 h` ورودی HMAC بازپخش طبق قاعدهٔ نگهداری تهی می‌شود و مسیر استعلام با شناسهٔ dispatch طبق مهلت نگهداری معتبر است.

outbox با `OTP_DISPATCH` و `OTP_DLR` طبق `BR-SYS-202` فقط مرجع کار را به `otp.dispatch` و `otp.dlr.reconcile` می‌رساند. DLR prefetch برابر `4` و `P-RETRY` برای خطای پردازش گذرا طبق HLD است. بازپخش broker پس از تماس مبهم، وضعیت را بازیابی می‌کند و تماس قبلی را تکرار نمی‌کند. ACK پس از نتیجهٔ پایدار یا ثبت مسئولیت تطبیق است. پردازش DLR و مالی با هویت کوشش و namespace جدا، و با مجوز read محدود و نوشتن فقط‌افزودنی اجرا می‌شود.

## 5. نمودارهای توالی

### 5.1. پذیرش synchronous و تحویل خدماتی

```mermaid
sequenceDiagram
    participant app as Internal client app
    participant api as Private OTP Gateway
    participant redis as Dedicated redis-otp
    participant db as OTP state and cost ledger
    participant queue as RabbitMQ otp.dispatch
    participant worker as OTP send worker
    participant primary as Primary service-pattern adapter
    app->>api: POST OTP send with X-API-Key and Idempotency-Key
    api->>api: Check otp:send, normalize phone and validate tokens
    api->>db: Check app-scoped durable identity and fingerprint
    api->>redis: Reserve identity and layered quotas atomically
    api->>redis: Write short-lived AEAD envelope
    api->>db: Commit dispatch registry and reference-only outbox
    api-->>app: 202 OtpReceipt and Location
    db-->>queue: Relay reference with publisher confirm
    queue->>worker: Receive dispatch reference
    worker->>redis: Read sealed parameters before expiry
    worker->>db: Claim dispatch and record attempt and ESTIMATE before I/O
    worker->>primary: Submit pattern with local_id and in-memory parameters
    primary-->>worker: Confirm provider acceptance
    worker->>db: Store acceptance and schedule OTP DLR
    worker->>redis: Delete sealed parameters
    worker-->>queue: ACK after durable outcome
```

### 5.2. رقابت کلید، تعارض و بازپخش

```mermaid
sequenceDiagram
    participant a as Original OTP request
    participant b as Concurrent OTP request
    participant gate as OTP admission
    participant redis as redis-otp reservation
    participant db as Durable OTP registry
    a->>gate: Send request with app-scoped key and payload
    gate->>redis: Claim ownership and consume quota once
    b->>gate: Retry same app-scoped key
    gate->>db: Verify whether an immutable binding exists
    gate->>redis: Read live reservation without another debit
    alt Different fingerprint
        gate-->>b: 409 ERR-SYS-002
    else Matching fingerprint with active uncommitted reservation
        gate-->>b: 409 ERR-SYS-003 and Retry-After
    end
    gate->>db: Commit one dispatch and one reference-only outbox
    gate-->>a: 202 original dispatch receipt
    b->>gate: Retry with the original normalized payload
    gate->>db: Read current receipt for the same dispatch
    gate-->>b: 200 replay without another quota charge
```

### 5.3. timeout مبهم، استعلام و سیاست مسیر دوم

```mermaid
sequenceDiagram
    participant worker as OTP dispatch worker
    participant db as OTP dispatch and attempt store
    participant primary as Primary provider
    participant secondary as Secondary service-pattern provider
    worker->>primary: Send with local_id and provider deadline 3 s
    primary-->>worker: Ambiguous read timeout or HTTP 5xx
    worker->>db: Record AMBIGUOUS and ambiguous_duplicate_risk
    opt Verified lookup support and remaining budget
        worker->>primary: Query local_id within default 250 ms budget
        primary-->>worker: Confirm acceptance, rejection or unknown
    end
    alt Definitive acceptance
        worker->>db: Store Primary acceptance without failover
    else Definitive terminal rejection
        worker->>db: Store terminal outcome without failover
    else Definitive retryable non-acceptance or unresolved with FAILOVER_ON_AMBIGUOUS_TIMEOUT
        worker->>db: Claim the only eligible secondary attempt
        worker->>secondary: Send the same app-supplied code from the sealed envelope
        secondary-->>worker: Return result for the same logical OTP
        worker->>db: Store secondary outcome and schedule applicable reconciliation
    else Unresolved with HOLD_ON_AMBIGUOUS_TIMEOUT or no safe route
        worker->>db: Persist AMBIGUOUS_PENDING_DLR and schedule lookup
    end
```

### 5.4. تطبیق DLR و هزینهٔ دو کوشش

```mermaid
sequenceDiagram
    participant primary as Primary provider
    participant secondary as Secondary provider
    participant receiver as Signed DLR receiver
    participant poll as Private OTP poller
    participant db as DLR inbox and Cost Ledger
    participant worker as OTP DLR reconciliation worker
    par Verified webhook evidence
        primary->>receiver: Send signed delivery report for primary attempt
        receiver->>db: Claim DLR_OTP identity and store canonical report
        db-->>receiver: New, duplicate or quarantined receipt
    and Progressive polling
        poll->>secondary: Poll due secondary attempt
        secondary-->>poll: Return delivery evidence or pending state
        poll->>db: Deduplicate and store canonical report
    end
    db-->>worker: Relay otp.dlr.reconcile reference
    worker->>db: Apply each valid attempt state under lock
    worker->>db: Retain the first confirmed logical provider
    opt Verified independent billing facts for both attempts
        worker->>db: Claim BILLING identity and append primary delta
        worker->>db: Claim second BILLING identity and append secondary delta
        db-->>worker: Both charges attributed to one client_app_id
    end
```

## 6. ماتریس ردیابی

| FR | قواعد اصلی | API یا مرز داخلی | خطاهای مرتبط | AC |
| --- | --- | --- | --- | --- |
| `FR-OTP-001` | `BR-OTP-001` تا `BR-OTP-004` | `API-OTP-03`، `API-OTP-04`، `API-OTP-05` | `ERR-OTP-006`، `ERR-OTP-007`، `ERR-SYS-002`، `ERR-SYS-004` | `AC-OTP-001` تا `AC-OTP-004` |
| `FR-OTP-002` | `BR-OTP-005` تا `BR-OTP-007` | `API-OTP-06` و `API-OTP-07` | `ERR-OTP-003`، `ERR-OTP-008` | `AC-OTP-005` تا `AC-OTP-008` |
| `FR-OTP-003` | `BR-OTP-008` تا `BR-OTP-014`، `BR-OTP-018` | `API-OTP-01` | `ERR-OTP-001`، `ERR-OTP-002`، `ERR-OTP-003`، `ERR-SYS-002`، `ERR-SYS-003` | `AC-OTP-009` تا `AC-OTP-013` |
| `FR-OTP-004` | `BR-OTP-013` تا `BR-OTP-017` | `API-OTP-01` و `redis-otp` | `ERR-OTP-004`، `ERR-OTP-005` | `AC-OTP-014` تا `AC-OTP-017` |
| `FR-OTP-005` | `BR-OTP-018` تا `BR-OTP-022` | `API-OTP-01`، `API-OTP-02`، `otp.dispatch` و `SmsProviderPort` | `ERR-OTP-003` پیش از پذیرش | `AC-OTP-018` تا `AC-OTP-023` |
| `FR-OTP-006` | `BR-OTP-023` تا `BR-OTP-025` | `API-OTP-02`، `API-SMS-06`، `API-SMS-05` و `otp.dlr.reconcile` | `ERR-OTP-006`، `ERR-SMS-005`، `ERR-SMS-008` | `AC-OTP-024` تا `AC-OTP-027` |
| `FR-OTP-007` | `BR-OTP-018`، `BR-OTP-025` تا `BR-OTP-027` | `API-SMS-05` و health/telemetry عملیاتی داخلی | `ERR-SMS-004`، `ERR-AUTH-002` | `AC-OTP-028` تا `AC-OTP-030` |

## 7. فرض‌ها و توسعه‌های قراردادی معوق

| ID | موضوع |
| --- | --- |
| `OTP-ASM-01` | [ASSUMPTION - Pending Supervisor Confirmation] cooldown پایه `60 s`، سقف عمومی شماره `5/hour` و `10/day` برای آزمون MVP پیشنهاد می‌شوند. RPS و محدودیت هر برنامه از `otp_client_apps` گرفته می‌شوند. بازیابی Redis در آزمون از dispatchهای پایدار در پنجرهٔ `24 h` و cooldown مؤثر بازسازی می‌شود. اگر بازسازی قابل اثبات نباشد زمان منع محافظه‌کارانه حداقل بیشترین پنجرهٔ مؤثر است. |
| `OTP-ASM-02` | [ASSUMPTION - Pending Supervisor Confirmation] مدار روی `5` شکست availability متوالی در حداکثر `60 s` از نخستین شکست باز می‌شود. موفقیت شمار را صفر می‌کند. مهلت OPEN برابر `30 s` و lease probe برابر `5 s` است. نتیجهٔ دیررس probe بدون مالک معتبر نمی‌تواند state تازه را عوض کند. TTL باید مهلت OPEN و lease در جریان را پوشش دهد. فعال‌سازی روی هر حساب نیاز به fixture timeout، rate-limit، lookup و اپراتور دارد. |
| `OTP-OQ-01` | scope مصوب `otp:send` هم ارسال و هم خواندن وضعیتِ مالک را کنترل می‌کند. درخواست تفکیک `OTP_SEND` و `OTP_READ` به توافق تغییر schema و مجوز نیاز دارد. نام `FAIL_CLOSED_NO_DUPLICATE` شرح شاخهٔ `HOLD_ON_AMBIGUOUS_TIMEOUT` است و مقدار wire یا DB تازه محسوب نمی‌شود. چرخش طبق `SPEC-03` بلافاصله کلید قبلی را باطل می‌کند. `60 s` فقط پنجرهٔ بازنمایی رسید مدیریت است. |
| `OTP-OQ-02` | `SPEC-03` برای ارسال تازه `202` پس از ثبت پایدار و `200` فقط برای replay تعریف کرده است. اجرای provider در مسیر مستقل worker است. پاسخ synchronous حاوی نتیجهٔ فوری provider در قرارداد فعلی تعریف نشده است. `OtpDispatch` فهرست کوشش ندارد. جدول اصلی کوشش `sms_dispatch_attempts` است و نمای داخلی همین جدول، دو کوشش را برای ممیزی پیوند می‌دهد. |
| `OTP-OQ-03` | `RATE_LIMITED` فقط با شواهد قطعی رد vendor، طبق رأی سرپرست در دستهٔ عدم دسترسی قطعی مسیر قرار دارد. نقش این کد به‌عنوان نام مستقل در فهرست `BR-OTP-215` و `ADR-004` برای همگام‌سازی متن مراجع ثبت می‌شود. `AUTH_ERROR` و `TELECOM_BLACKLISTED` قطعی طبق جدول این سند شاخهٔ terminal دارند. |
| `OTP-OQ-04` | health، شاخص‌ها و ممیزی کوشش‌ها رابط داخلی‌اند. انتشار API جدید یا افزودن فیلدهای کوشش به `OtpDispatch` نیازمند قرارداد مستقل است. `API-OTP-04` نیز نگاشت جاری ETag تک‌برنامه را به‌عنوان فیلد فهرست منتشر نمی‌کند، درحالی‌که `API-OTP-05` آن را الزامی می‌داند. بازیابی ETag برای مدیر فاقد رسید قبلی نیاز به تعیین قرارداد دارد. `HLD-TGT-02` و قابلیت‌های پترن/مسیر، DLR و هزینهٔ واقعی باید در محیط هدف احراز شوند. |
