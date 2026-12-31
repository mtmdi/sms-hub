# 04B — کمپین‌های تبلیغاتی و حسابداری پیامک

## 1. فراداده و محدودهٔ ماژول

| فیلد | مقدار |
| --- | --- |
| Document ID | `SPEC-04B` |
| Version | `1.0.0` |
| Status | `Draft` |
| Module | `CMP`، `SMS` |
| اهداف | `BG-002` برای اجرا و منع ارسال، `BG-003` برای حجم و هزینه، `BG-004` برای دادهٔ انتساب ثابت، `BG-006` برای جداسازی OTP |
| مشخصات مرجع | [SPEC-00](00-system-overview-and-glossary.md)، [SPEC-01 و جریان B](01-hld-architecture-and-adrs.md#flow-b)، [SPEC-02](02-data-model-and-lifecycles.md)، [SPEC-03](03-api-contracts-and-errors.md)، [SPEC-04A](04-module-crm-segmentation-spec.md) |
| تصمیم‌ها | [ADR-003](../adrs/ADR-003-messaging-broker-and-bulkhead-isolation.md)، [ADR-004](../adrs/ADR-004-iranian-sms-provider-adapter-and-failover.md)، [ADR-007](../adrs/ADR-007-deployment-and-shortlink-edge-topology.md) |
| مبنای ظرفیت | `ASM-01` با `100,000` مخاطب، `ASM-02` با حداکثر `25,000` گیرنده در یک `Audience Snapshot`، `ASM-05` با ساعات سکوت `22:00–08:00 Asia/Tehran` |

`CMP` مالک الگو، زمان‌بندی، `Audience Snapshot` و اجرای تبلیغاتی است. `SMS` مالک آداپتور، وضعیت `Delivery Report (DLR)`، تعرفه، مانده و `Cost Ledger` مشترک است. `CRM` رضایت و پروفایل را طبق `FR-CRM-005` و `FR-CRM-008` تحویل می‌دهد. `LNK` رزرو و انتشار نگاشت `Per-Recipient Short Link` را بر عهده دارد و دادهٔ تحلیل ثابت را از گیرنده می‌خواند. رفتار درگاه و ارسال OTP در `SPEC-04C`، تغییرمسیر و کلیک در `SPEC-04D` و استخراج تصویر در `SPEC-04E` تعریف می‌شود.

نقش‌های موجود `PLATFORM_ADMIN` (`ACT-01`)، `CAMPAIGN_MANAGER` (`ACT-02`) و `ANALYST` (`ACT-04`) از `SPEC-03` پیروی می‌کنند. عنوان عملیاتی `ADMIN` در تصمیم سرپرست به `PLATFORM_ADMIN` نگاشت می‌شود. `ACT-05` گیرندهٔ پیامک است. ارائه‌دهندهٔ ایرانی رویداد مخابراتی را به نمایندگی از مسیر دریافت ارسال می‌کند.

## 2. کاتالوگ قواعد دامنه

### 2.1. CMP

| Rule ID | رفتار لازم |
| --- | --- |
| `BR-CMP-001` | الگو UTF-8 معتبر، غیرخالی و حداکثر ۴۰۹۶ بایت است. parser یک‌مرحله‌ای `{{field\|fallback}}` و `{{custom.attribute_key\|fallback}}` را با کلیدهای مجاز CRM می‌پذیرد. fallback صریح و غیرخالی برای متغیرهای پایه و سفارشی لازم است. عبارت ناشناخته، delimiter ناقص یا تودرتو، lookup دلخواه، و fallback دارای placeholder رد می‌شود. مقدار تهی، غایب یا ناسازگار با تعریف از fallback استفاده می‌کند. مقدار داده دوباره به‌عنوان الگو parse نمی‌شود. |
| `BR-CMP-002` | `{{short_link}}` حداکثر یک‌بار و همراه `landing_url` معتبر لازم است. مقصد HTTPS در allowlist سازمان، حداکثر ۲۰۴۸ بایت و بدون PII یا شناسهٔ گیرنده است. `utm_config` طبق `SPEC-03` است. رشتهٔ دقیق پیوند کوتاه از `LNK` می‌آید. رندر یک‌بار جای‌گذاری می‌شود و `opt_out_suffix` مصوب خط، شامل جداکنندهٔ تعیین‌شده مانند `\nلغو11`، دقیقاً یک‌بار در پایان افزوده می‌شود. تغییر suffix یا متن انتشار، revision و برآورد تازه می‌خواهد. |
| `BR-CMP-003` | قفل کمپین، `row_version`، `If-Match` و نشانگر تکرارپذیری `API-SYS-07` جلوی ثبت دوبارهٔ فرمان را می‌گیرند. تغییر مستقیم `status` مجاز نیست. `PATCH` معتبر در `DRAFT` یا `SCHEDULED` و بازآماده‌سازی مجاز پیش از release طبق جدول ۲.۳ است. |
| `BR-CMP-004` | `FR-CRM-008` یک نمای سازگار به همراه `snapshot_at`، `segment_id`، `segment_version`، `snapshot_revision` و سیاست blacklist ثابت می‌دهد. ابتدا مخاطب حذف‌شده یا ملغی حذف می‌شود. بعد سقف تکرار و سیاست blacklist اعمال می‌شوند. `known_blacklisted_count` مرحلهٔ CRM قبل از اعمال mode و بعد از حذف opt-out است. CMP شمار آن دسته از مخاطبان blacklist را که پس از سقف تکرار قابل انتخاب می‌مانند نیز در شمارش داخلی هشدار متمایز می‌کند. |
| `BR-CMP-005` | پیش‌فرض `WARN_AND_OPTIONAL_SKIP` با `exclude_known_blacklisted=true` است. `CAMPAIGN_MANAGER` و `PLATFORM_ADMIN` می‌توانند با تأیید صریح هشدار برای یک revision مقدار `false` را انتخاب کنند. هشدار قبل از launch مقدار `known_blacklisted_count` و هزینهٔ پیش‌بینی‌شدهٔ هدررفت به IRR را نشان می‌دهد. هدررفت پیش‌بینی‌شده جمع تعداد قطعات رندر واقعی × تعرفهٔ ثابتِ مخاطبان blacklist واجد سایر شروط در حالت include است. برای برآورد گزینهٔ include، پیوندهای همان revision در رزرو خصوصی باقی می‌مانند تا متن دقیق محاسبه و هشدار تأیید شود. رزرو صرف، نگاشت عمومی یا مجوز ارسال ایجاد نمی‌کند. تصمیم، عامل، نسخه و کد علت در ممیزی ثبت می‌شوند. تغییر مجموعه یا هزینهٔ هشدار، تأیید تازه می‌خواهد. این override منع بازاریابی یا سیاست اپراتور را برنمی‌دارد. اتصال کنترل مدیریتی override به قرارداد موجود در `CMP-OQ-01` پیگیری می‌شود. |
| `BR-CMP-006` | برای هر `contact_id` حداکثر ۲ پیام تبلیغاتی در پنجرهٔ غلتان `[now-168 h, now)` در نظر گرفته می‌شود. پذیرش و تلاش آغازشدهٔ در انتظار تعیین تکلیف، هر کدام برای یک گیرندهٔ منطقی یک سهم مصرف می‌کنند. زمان سهم، اولین I/O تلاش پذیرفته‌شده یا هنوز نامعلوم است. تلاش قطعاً نپذیرفته‌شده سهم قطعی ندارد. snapshot پیش‌سنجی می‌کند و پیش از I/O قفل همان مخاطب، شمار را دوباره می‌سنجد و سهم تلاش جدید را در همان تراکنش شروع ذخیره می‌کند. زمان مساوی در ترتیب قفل با تلاش ثبت‌شدهٔ قبلی شمرده می‌شود. استثنا فقط با `PLATFORM_ADMIN`، دلیل ممیزی‌شده و دامنهٔ صریح یک revision معتبر است. نگاشت کنترل داخلی استثنا در `CMP-OQ-01` است. |
| `BR-CMP-007` | `UNIQUE(campaign_id, contact_id)` و قفل revision، شناسه و نگاشت مخاطب مشترک را در بازسازی پیش از release حفظ می‌کنند. `LNK` برای هر زوج `(campaign_id, campaign_recipient_id)` نگاشت غیرترتیبی یکتا رزرو می‌کند. revision پس از موفقیت همهٔ رزروها، رندرها و محاسبات در یک انتشار اتمیک قابل خواندن می‌شود. گیرندهٔ کنارگذاشته‌شده از revision فعال انتخاب نمی‌شود و نگاشت قبلی او ابطال می‌شود. پس از release دادهٔ snapshot و برآورد ثابت‌اند. |
| `BR-CMP-008` | برای هر گیرنده `profile_snapshot` طبق CRM، `phone_e164`، `rendered_text_ciphertext`، HMAC متن UTF-8 در `rendered_text_hash`، `rendered_text_length`، `encoding`، `part_count`، `estimated_tariff_id` و `estimated_cost_irr` ذخیره می‌شوند. `snapshot_recipient_count`، `snapshot_part_count` و `estimated_cost_irr` کمپین از همان revision جمع می‌شوند. سرریز، عدم تعرفه یا خرابی رزرو مانع انتشار نسخهٔ ناقص است. تصویر تحلیلی از دادهٔ frozen می‌آید و سن ثابت، شماره و نام به نگاشت عمومی راه ندارند. |
| `BR-CMP-009` | تأیید به `snapshot_revision` مشخص، `If-Match` معتبر، خط و حساب فعال تبلیغاتی و `estimated_cost_irr <= budget_cap_irr` وابسته است. قبل از تأیید و دوباره پیش از release، ماندهٔ تازهٔ `sms_providers.wallet_balance_irr` با `wallet_observed_at` ثبت‌شده سنجیده می‌شود. مانده حداقل باید برآورد را پوشش دهد. عملیات تأیید و release روی یک حساب تبلیغاتی سریالی می‌شوند و هزینهٔ باقیماندهٔ تعهدهای همان حساب که پوشش آن در مشاهدهٔ مانده اثبات نشده کسر می‌شود. نمونهٔ نامعتبر یا ناکافی مانع release است. پیش‌فرض تازگی در `CMP-ASM-01` آمده است. |
| `BR-CMP-010` | تأیید `STANDARD` و outbox کار release در یک commit نوشته می‌شوند. release پس از `scheduled_at`، در پنجرهٔ مجاز و پس از تأیید نگاشت‌های `LNK` با `projection_ready_at` اجرا می‌شود. تغییر نسخهٔ تعرفهٔ قابل اعمال پس از برآورد یا تغییر حساب، متن یا مقصد قبل از release به بازآماده‌سازی و تأیید مجدد نیاز دارد. نگهبان ناموفق پس از `202` کمپین را در `READY_FOR_APPROVAL` برای بررسی یا زمان مجاز نگه می‌دارد. مجوز نامعتبر دوباره فعال نمی‌شود. |
| `BR-CMP-011` | ساعات سکوت بر ساعت محلی `Asia/Tehran` با بازهٔ شروع شامل و پایان غیرشامل سنجیده می‌شود. اگر شروع از پایان بزرگ‌تر باشد بازه از نیمه‌شب عبور می‌کند. برای `22:00–08:00`، لحظهٔ `22:00` ممنوع و `08:00` مجاز است. scheduler موعد بعدی را به UTC در `next_run_at` ذخیره می‌کند. در `RUNNING` ورود به بازه به `PAUSED` با `QUIET_HOURS` می‌انجامد. scheduler فقط این علت را خودکار برمی‌دارد و علت `MANUAL` یا `OPERATIONAL` نیازمند رفع علت است. |
| `BR-CMP-012` | bulk فقط با `sendBulk()`، `traffic_type=CAMPAIGN`، خط و حساب `PROMOTIONAL` و صف `campaign.bulk` کار می‌کند. `dlr.reconcile` فقط تطبیق غیر OTP را می‌گیرد. ترافیک `OTP` در `SERVICE_PATTERN` و صف‌های خودش می‌ماند. credential، مسیر شبکه، worker pool، prefetch، سهمیهٔ ترتیب و محدودکنندهٔ نرخ از `otp.dispatch` و `otp.dlr.reconcile` جدا هستند. هیچ مسیر بازگشتی به `SERVICE_PATTERN` یا API پترن وجود ندارد. |
| `BR-CMP-013` | relay، outbox را با publisher confirm منتشر می‌کند. payload مجاز صف شامل شناسهٔ کار، کمپین، گیرنده و revision است. worker با قفل ردیف ابتدا وضعیت کمپین، revision و گیرنده، ساعت، سهمیه، اعتبار خط، شمارهٔ جاری برابر شمارهٔ snapshot، رضایت و blacklist جاری طبق سیاست ثابت را می‌سنجد. پس از موفقیت، تلاش با `outcome=IN_FLIGHT`، برآورد یکتا، claim و زمان شروع پیش از I/O ذخیره می‌شوند. مرز اجازهٔ ارسال همان ثبت شروع است. قبل از تماس، deadline پنجره و اعتبار مجوز بررسی می‌شوند. acknowledgement صف پس از ثبت پایدار نتیجه یا ثبت انتقال مسئولیت به تطبیق است. |
| `BR-CMP-014` | نرخ ارسال از کمینهٔ سقف مصوب حساب، خط و سقف worker به واحد قطعهٔ پیامک در ثانیه به دست می‌آید. سقف درخواست/ثانیه و تعداد گیرندهٔ هر دستهٔ واقعی نیز مستقل رعایت می‌شوند. سهم هر batch جمع `part_count` آن است. نتیجهٔ رندر بالاتر از حداکثر قطعات یک پیام در حساب، یا بالاتر از ظرفیت یک نوبت bucket، پیش از آماده‌شدن revision به خطای مسیر ارسال می‌انجامد. در کمبود سهمیهٔ موقت، circuit باز یا backlog، کار پیش از تماس تا موعد مجاز بعدی defer می‌شود. prefetch bulk برابر `8`، DLR برابر `4` و `P-RETRY` برای خطای پردازش گذرا طبق HLD است. |
| `BR-CMP-015` | نتیجهٔ قطعیِ پیش از پذیرش مانند DNS/TLS پیش از ارسال یا رد قابل اثباتِ موقت، `NOT_ACCEPTED` است و retry با کوشش تازه فقط با guardهای معتبر و بودجهٔ مجموع معتبر ممکن است. `INSUFFICIENT_CREDIT` و مدار باز تا رفع علت و بازسنجی مانده ارسال را متوقف می‌کنند. `INVALID_RECIPIENT`، `FAILED_BLACKLIST` و پیکربندی نامعتبر در شمار retry خودکار نیستند. timeout پس از خروج درخواست، `5xx` مبهم و قطع پس از ثبت شروع بدون شاهد نتیجه، `AMBIGUOUS` و فقط قابل تطبیق‌اند. پذیرش قطعی `ACCEPTED` است و ارسال مجدد ندارد. |
| `BR-CMP-016` | pause و cancel با قفل وضعیت، claim تازه را می‌بندند. کار شروع‌شده می‌تواند گزارش و هزینهٔ خود را ثبت کند. cancel ردیف قابل‌ارسال و فاقد کوشش فعال را `CANCELLED` می‌کند. resume فقط `PENDING` و `RETRYABLE` واجد شرایطِ revision آزادشده را ادامه می‌دهد. رضایت جدید، تغییر شماره یا blacklist طبق سیاست موجب `SUPPRESSED` می‌شود. resume یا تحویل دوبارهٔ پیام صف، کوشش شروع‌شده یا پذیرفته‌شده را بازنشانی نمی‌کند. |
| `BR-CMP-017` | نمای داخلی funnel روی یک revision و یک نقطهٔ خواندن است. شمار snapshot، شمار هر `dispatch_status` و شمار هر `dlr_status` جداگانه محاسبه می‌شوند. نرخ تحویل برابر `DELIVERED / ACCEPTED` برای شمار یکتای گیرندگان پذیرفته‌شده است و وقتی مخرج صفر است محاسبه نمی‌شود. `COMPLETED` پایان کار قابل ارسال است و DLR/هزینه می‌توانند بعد از آن ادامه یابند. گزارش مالی از دفتر و برآورد snapshot از `campaigns` می‌آیند. |

### 2.2. SMS

| Rule ID | رفتار لازم |
| --- | --- |
| `BR-SMS-001` | یک encoder مشترک برای preview و snapshot روی متن نهایی بدون transliteration، حذف ZWNJ یا نرمال‌سازی ضمنی اجرا می‌شود. اگر همهٔ نویسه‌ها در جدول ۲.۴ باشند `GSM7` انتخاب می‌شود. جدول پایه یک سپتت و افزونه دو سپتت مصرف می‌کند. `ESC` خام نویسهٔ مجاز جدول پایه نیست. نویسهٔ خارج از هر دو جدول، از جمله فارسی، عربی، emoji یا `U+200C`، کل پیام را به `UCS2` می‌برد. |
| `BR-SMS-002` | `char_count` شمار Unicode scalar و `rendered_text_length` شمار سپتت یا واحد کد UTF-16 است. تک‌قطعه به‌ترتیب ظرفیت `160` و `70` دارد. در حالت چندقطعه‌ای پیمایش از ابتدا با ظرفیت `153` یا `67` انجام می‌شود. اگر واحد بعدی دو جایگاه لازم دارد و فقط یکی مانده، هر دو به قطعهٔ بعد می‌روند. همیشه شمار قطعات واقعی محاسبه می‌شود. زوج جانشین emoji و توالی `ESC` افزونه سالم می‌مانند. متن تهی یا surrogate منفرد رد می‌شود. |
| `BR-SMS-003` | `EncodingPreview` فقط DTO مصوب است. برای `{{short_link}}` از رشتهٔ نمونهٔ ASCII جدول پایه با همان `short_link_length` بین ۱ تا ۲۰۴۸ استفاده می‌شود. snapshot از URL دقیق استفاده می‌کند. warnings به ترتیب ثابتِ کدهای قابل‌اعمال `ZWNJ_DETECTED`، `NON_GSM_CHARACTER`، `GSM7_EXTENSION_USED` و `MULTIPART` است. پرچم `contains_hidden_ucs2_chars` برای ZWNJ و نویسهٔ قالب‌بندی نامرئی خارج از GSM طبق دامنهٔ آزمون `CMP-ASM-02` فعال می‌شود. هشدار افزونه فقط وقتی encoding نهایی `GSM7` است درج می‌شود. |
| `BR-SMS-004` | آداپتورهای `KAVENEGAR`، `MELIPAYAMAK`، `FARAZSMS_IPPANEL`، `SMS_IR` و `GHASEDAK` پشت `SmsProviderPort` قرار دارند. حساب، خط، قابلیت استعلام قطعی، سقف دسته و نرخ مجاز فقط پس از اعتبارسنجی روی همان حساب فعال می‌شوند. `credentials_ref` فقط مرجع مخزن راز است. تبدیل `+989XXXXXXXXX` به قالب بیرونی داخل آداپتور انجام می‌شود. فعال‌سازی اداری/داخلی هیچ مسیر CRUD تازه‌ای در `SPEC-03` ایجاد نمی‌کند. |
| `BR-SMS-005` | تعرفهٔ `provider_tariffs` با حساب، encoding و بازهٔ `[effective_from,effective_to)` انتخاب می‌شود. ابتدا قانون اپراتور مشخص و بعد عمومی `*` و در هر دسته طولانی‌ترین پیشوند منطبق روی شمارهٔ ASCII بدون `+` اعمال می‌شود. نسخهٔ مؤثر برای زمان برنامه‌ریزی‌شدهٔ نخستین ارسال در snapshot تثبیت می‌شود و پیش از release با زمان ارسال مؤثر بازسنجی می‌شود. همپوشانی یک قلمرو با constraint رد می‌شود. بستن نسخهٔ باز برای آینده و درج نسخهٔ تازه اتمیک‌اند. نرخ، شروع اعتبار و مراجع مالی پیشین ثابت می‌مانند. |
| `BR-SMS-006` | ledger با `BIGINT` و IRR و کنترل سرریز کار می‌کند. پیش از I/O برای هر `attempt_id` مستقل یک `ESTIMATE` ثابت با `part_count × unit_tariff_irr` و `billed_delta_irr=0` ثبت می‌شود. کوشش مجاز تازه نرخ مؤثر خودش را دارد. قبل از ارسال بعدی، باقی‌ماندهٔ بودجه با هزینهٔ قطعی و پوشش هزینه‌های حل‌نشده برای کل کمپین سنجیده می‌شود. اختلاف نرخ پس از release در snapshot بازنویسی نمی‌شود و اگر سقف باقیمانده رعایت نشود ادامه با `OPERATIONAL` متوقف می‌شود. |
| `BR-SMS-007` | فقط واقعیت مالی حساب معتبر و منتسب به کوشش، پس از claim کلید `BILLING` و قفل کوشش، `RECONCILIATION_ADJUSTMENT` یا `REFUND` می‌سازد. `billed_delta_irr = final_billed_cost_irr - prior_net_irr` با ماندهٔ قبلی همان کوشش از دفتر داغ و بایگانی محاسبه می‌شود. `REFUND` برای بازپرداخت مستند و دلتا منفی است. ترتیب یا نسخهٔ سند بررسی می‌شود تا واقعیت تجمعی قدیمی مبلغ جدید را برنگرداند. DLR به‌تنهایی سند مبلغ نیست. هیچ مسیر `UPDATE`، `DELETE` یا `TRUNCATE` کاربردی روی دفتر مجاز نیست. |
| `BR-SMS-008` | `CostReport` بر اساس `sms_cost_ledger.created_at` و فیلترهای `API-SMS-05` است. `estimated_cost_irr` و `total_parts` فقط جمع `ESTIMATE` هستند. `reconciled_billed_cost_irr` جمع تعدیل‌ها، `refunded_cost_irr` قدرمطلق دلتاهای `REFUND` و `net_billed_cost_irr` تفاضل‌اند. شمار ledger شامل تمام سطرهای مجاز بازه است. هزینهٔ هر کوشش قابل رسیدگی مستقل می‌ماند. نشانگر refund از وجود سطر `REFUND` مشتق می‌شود. |
| `BR-SMS-009` | وب‌هوک DLR با TLS، IP مبدأ معتبر و allowlist، شناسهٔ حساب، timestamp و امضای HMAC روی بایت‌های خام مطابق `API-SMS-06` بررسی می‌شود. پیش از parse، MAC در زمان ثابت مقایسه می‌شود. آداپتور، وضعیت را نگاشت و `traffic_type` را از حساب/خط به دست می‌آورد. نتیجهٔ نامنتسب معتبر `QUARANTINED` می‌ماند. حساب بدون هر دو کنترل فقط از poller استفاده می‌کند. |
| `BR-SMS-010` | poll از مرجع همان حساب با `fetchDeliveryStatus()` در سن‌های مطلق `2m, 15m, 1h, 6h, 24h` نسبت به `accepted_at` اجرا می‌شود. برای تلاش مبهمِ دارای مرجع معتبر، مبدأ زمان `attempt_started_at` است. تا `48h` از همان مبدأ نتیجهٔ نامعلوم در بازهٔ تطبیق می‌ماند و سپس طبق `BR-SMS-216` به `EXPIRED` می‌رسد. پس از وقفه یک استعلام جبرانی اجرا و موعد آینده از اولین پلهٔ مصرف‌نشده محاسبه می‌شود. retry پردازش inbox از این برنامه جداست. |
| `BR-SMS-011` | وب‌هوک و poll به رجیستری یکسان `DLR_CAMPAIGN` و `sms_dlr_events` می‌رسند. هویت از حساب و مرجع ثابت پیام/تلاش و شناسهٔ قابل‌اثبات رویداد یا امضای معنای canonical ساخته می‌شود. زمان مشاهدهٔ webhook یا poll هویت نیست. گزارش معتبر و نهایی زودرس می‌تواند پذیرش و نتیجه را در یک commit اعمال کند. رویداد دیررس نتیجهٔ نهایی را تغییر نمی‌دهد و برای سند مالی معتبر قابل استفاده است. |
| `BR-SMS-012` | `FAILED_BLACKLIST` قطعی و منتسبِ تبلیغاتی به CRM با هویت کوشش، شمارهٔ frozen و زمان معتبر گزارش می‌شود. CRM طبق `BR-CRM-018` فقط در صورت مطابقت شمارهٔ جاری و تازگی سیگنال، `telecom_blacklisted` و `telecom_blacklisted_at` را به‌روزرسانی می‌کند. انتشار اثر با تراکنش مشترک یا outbox تکرارپذیر همان رویداد پایدار می‌شود. رضایت تبلیغاتی و صلاحیت OTP در اثر DLR تغییر نمی‌کنند. |
| `BR-SMS-013` | `getAccountBalance()` ماندهٔ integer IRR و زمان معتبر مشاهده را می‌دهد. پاسخ جدیدتر، جفت `wallet_balance_irr/wallet_observed_at` را اتمیک به‌روز می‌کند. خطا یا نمونهٔ قدیمی جفت اخیر را تغییر نمی‌دهد. نخستین گذار به `wallet_balance_irr <= low_balance_threshold_irr` یک هشدار هر دورهٔ کمبود ایجاد می‌کند. پس از مشاهدهٔ معتبر بالای آستانه دوره بسته می‌شود. کلید هشدار از حساب و شناسهٔ گذار، با outbox و بدون PII، به دست می‌آید. |
| `BR-SMS-014` | پل `INBOUND_KEYWORD` در مرز `SMS` فقط رویداد حساب تبلیغاتی و خط تطبیق‌داده‌شده را می‌پذیرد. webhook فقط در ورودی خصوصی و احراز‌شده با allowlist و امضا پس از تصویب قرارداد مجاز است. مسیر قابل استقرار در شبکهٔ فعلی poller اختصاصی با TLS، credential حساب و مبدأ مجاز است. هر پیام صرفاً پس از احراز، NFC، نگاشت ارقام فارسی/عربی به ASCII، trim و حذف فاصلهٔ میان `لغو` و `11` با کل عبارت `لغو11` تطبیق داده می‌شود. `لغو11`، `لغو 11` و `لغو۱۱` پذیرفته می‌شوند. متن توضیحی یا کد دیگر عمل لغو ایجاد نمی‌کند. |
| `BR-SMS-015` | برای لغو معتبر، شماره به شکل CRM نرمال و با مخاطب فعال تطبیق داده می‌شود. هویت پایدار شامل حساب، خط و شناسهٔ رویداد معتبر ارائه‌دهنده است. `RecordConsentEvent` با `OPT_OUT`، زمان رخداد و هویت ثابت فراخوانی می‌شود. `INBOUND_KEYWORD` نوع رویداد در مرز SMS است. مطابق قرارداد فعلی، `consent_audit_logs.source=PROVIDER_SIGNAL` ذخیره می‌شود. ثبت لفظی `INBOUND_KEYWORD` در ستون `source` در `SMS-OQ-01` منتظر اصلاح قرارداد داده است. رخداد بدون انتساب به بررسی می‌رود. رضایت در OTP خوانده نمی‌شود. |

### 2.3. گذارهای اجرایی

| CampaignStatus | محرک و نگهبان | مقصد |
| --- | --- | --- |
| آغاز | ایجاد با نقش مجاز و الگوی معتبر | `DRAFT` |
| `DRAFT` | `PATCH` با `scheduled_at` معتبر، بخش فعال و ETag فعلی | `SCHEDULED` |
| `SCHEDULED` | رسیدن موعد آماده‌سازی و claim نسخه | `PREPARING_SNAPSHOT` |
| `PREPARING_SNAPSHOT` | تکمیل اتمیک اعضا، متن، پیوند، تعرفه و جمع‌ها | `READY_FOR_APPROVAL` |
| `READY_FOR_APPROVAL` | بازسازی قبل از release، ابطال مجوز قبلی | `PREPARING_SNAPSHOT` |
| `READY_FOR_APPROVAL` | مجوز revision، موعد، پنجرهٔ مجاز، موجودی، بودجه و نگاشت آماده | `RUNNING` |
| `RUNNING` | توقف دستی، `QUIET_HOURS` یا `OPERATIONAL` | `PAUSED` |
| `PAUSED` | علت رفع شده و ساعت مجاز | `RUNNING` |
| `RUNNING` | کار dispatch قابل اجرا و claim در جریان صفر | `COMPLETED` |
| `DRAFT`، `SCHEDULED`، `PREPARING_SNAPSHOT`، `READY_FOR_APPROVAL`، `RUNNING`، `PAUSED` | لغو با مجوز و قفل توقف claim | `CANCELLED` |
| `PREPARING_SNAPSHOT`، `RUNNING`، `PAUSED` | خطای نهایی و توقف claim، با ادامهٔ تطبیق تلاش‌ها | `FAILED` |

جدول تابع `BR-CMP-210` تا `BR-CMP-220` در `SPEC-02` است. وضعیت‌های `COMPLETED`، `CANCELLED` و `FAILED` خروجی نهایی‌اند. `DRAFT → RUNNING`، `PAUSED → COMPLETED` و بازسازی snapshot پس از release ممنوع‌اند.

| SmsDeliveryStatus | محرک و نگهبان | مقصد |
| --- | --- | --- |
| آغاز | enqueue کوشش یکتا با حساب و خط معتبر | `QUEUED` |
| `QUEUED` | claim معتبر و ثبت آغاز پیش از I/O | `DISPATCHING` |
| `DISPATCHING` | پذیرش قطعی و ثبت مرجع پیام | `ACCEPTED_BY_PROVIDER` |
| `DISPATCHING` | رد قطعی blacklist، شماره یا ارائه‌دهنده | `FAILED_BLACKLIST`، `FAILED_INVALID_NUMBER` یا `FAILED_PROVIDER` |
| `ACCEPTED_BY_PROVIDER` | DLR نهایی معتبر، غیرتکراری و منتسب | `DELIVERED`، `FAILED_BLACKLIST`، `FAILED_INVALID_NUMBER`، `FAILED_OPERATOR` یا `FAILED_PROVIDER` |
| `QUEUED`، `DISPATCHING`، `ACCEPTED_BY_PROVIDER` | گذشت مهلت ارسال قبل از تماس یا پایان پنجرهٔ تطبیق بدون نتیجه مطابق `SPEC-02` | `EXPIRED` |

`BR-SMS-210` تا `BR-SMS-216` بر نتیجهٔ هر کوشش حاکم‌اند. `AMBIGUOUS` مقدار `outcome` مستقل است. وضعیت‌های نهایی از جمله `EXPIRED` به `QUEUED` یا `DISPATCHING` برنمی‌گردند. کوشش تازه پس از رد موقت قطعی هویت مستقل دارد. `dispatch_status` گیرنده از `dlr_status` و `outcome` کوشش جداست.

### 2.4. جدول GSM-7 و روش قطعه‌بندی

هر ردیف جدول زیر ۱۶ موقعیت را به‌ترتیب کم‌ارزش‌ترین رقم hex نشان می‌دهد. مقدارها کدپوینت Unicode هگزادسیمال‌اند. `001B` فقط نشانگر escape در byte stream است. جدول ملی جایگزین در محاسبهٔ MVP اعمال نمی‌شود. [ETSI TS 123 038، بندهای 6.2.1 و 6.2.1.1](https://www.etsi.org/deliver/etsi_ts/123000_123099/123038/16.00.00_60/ts_123038v160000p.pdf#page=21)

```text
0x00  0040 00A3 0024 00A5 00E8 00E9 00F9 00EC 00F2 00C7 000A 00D8 00F8 000D 00C5 00E5
0x10  0394 005F 03A6 0393 039B 03A9 03A0 03A8 03A3 0398 039E 001B 00C6 00E6 00DF 00C9
0x20  0020 0021 0022 0023 00A4 0025 0026 0027 0028 0029 002A 002B 002C 002D 002E 002F
0x30  0030 0031 0032 0033 0034 0035 0036 0037 0038 0039 003A 003B 003C 003D 003E 003F
0x40  00A1 0041 0042 0043 0044 0045 0046 0047 0048 0049 004A 004B 004C 004D 004E 004F
0x50  0050 0051 0052 0053 0054 0055 0056 0057 0058 0059 005A 00C4 00D6 00D1 00DC 00A7
0x60  00BF 0061 0062 0063 0064 0065 0066 0067 0068 0069 006A 006B 006C 006D 006E 006F
0x70  0070 0071 0072 0073 0074 0075 0076 0077 0078 0079 007A 00E4 00F6 00F1 00FC 00E0
```

افزونه‌ها با `ESC` و یکی از کدهای زیر کد می‌شوند. `0x0A` افزونه form feed است و با `0x0A` پایه (LF) تفاوت دارد.

| پس از ESC | Unicode | نمایش |
| --- | --- | --- |
| `0x0A` | `U+000C` | `FORM FEED` |
| `0x14` | `U+005E` | `^` |
| `0x28` | `U+007B` | `{` |
| `0x29` | `U+007D` | `}` |
| `0x2F` | `U+005C` | `REVERSE SOLIDUS` |
| `0x3C` | `U+005B` | `[` |
| `0x3D` | `U+007E` | `~` |
| `0x3E` | `U+005D` | `]` |
| `0x40` | `U+007C` | `VERTICAL LINE` |
| `0x65` | `U+20AC` | `€` |

### 2.5. مرز HTTP مصوب

همهٔ مسیرهای Control Plane خصوصی با Bearer JWT و نگاشت نقش `SPEC-03` هستند. سقف‌های `API-SYS-06` به‌ازای principal و عملیات برای `read=120/min`، `write=30/min`، `preview=20/min` و `report=30/min` اعمال می‌شوند. `API-SMS-06` سقف `300/min` به‌ازای حساب و مبدأ معتبر دارد. هدرهای مشترک و همهٔ خطاهای زیرساختی، احراز هویت، اعتبارسنجی، ETag و تکرارپذیری از `SPEC-03` ارث می‌برند. RFC 7807 به پاسخ‌های HTTP ناموفق اعمال می‌شود. لینک هر عملیات schema کامل، مثال‌های درخواست و پاسخ، status و فهرست خطاهای همان عملیات را مرجع می‌کند.

| API ID | روش و مسیر | نقش یا احراز | ورودی و کنترل نسخه | پاسخ |
| --- | --- | --- | --- | --- |
| `API-CMP-01` | [`POST /api/v1/campaigns`](03-api-contracts-and-errors.md#post-apiv1campaigns) | `PLATFORM_ADMIN`، `CAMPAIGN_MANAGER` | بدنهٔ ساخت کمپین طبق `SPEC-03`، `Idempotency-Key` UUIDv4 | `201 Campaign` با `ETag` |
| `API-CMP-02` | [`GET /api/v1/campaigns`](03-api-contracts-and-errors.md#get-apiv1campaigns) | `PLATFORM_ADMIN`، `CAMPAIGN_MANAGER`، `ANALYST` | `cursor`، `limit`، `status`، `segment_id` | `200 Page<Campaign>` |
| `API-CMP-03` | [`GET /api/v1/campaigns/{campaign_id}`](03-api-contracts-and-errors.md#get-apiv1campaignscampaign_id) | `PLATFORM_ADMIN`، `CAMPAIGN_MANAGER`، `ANALYST` | `campaign_id` | `200 Campaign` با `ETag` |
| `API-CMP-04` | [`PATCH /api/v1/campaigns/{campaign_id}`](03-api-contracts-and-errors.md#patch-apiv1campaignscampaign_id) | `PLATFORM_ADMIN`، `CAMPAIGN_MANAGER` | فیلدهای قابل ویرایش و `If-Match` | `200 Campaign` یا `202 Campaign` با `ETag` |
| `API-CMP-05` | [`POST /api/v1/campaigns/{campaign_id}/prepare-snapshot`](03-api-contracts-and-errors.md#post-apiv1campaignscampaign_idprepare-snapshot) | `PLATFORM_ADMIN`، `CAMPAIGN_MANAGER` | `{}`، `If-Match`، `Idempotency-Key` UUIDv4 | `202 Campaign` با `ETag` |
| `API-CMP-06` | [`POST /api/v1/campaigns/{campaign_id}/approve-and-launch`](03-api-contracts-and-errors.md#post-apiv1campaignscampaign_idapprove-and-launch) | `PLATFORM_ADMIN`، `CAMPAIGN_MANAGER` | `snapshot_revision`، `If-Match`، `Idempotency-Key` UUIDv4 | `202 Campaign` با `ETag` |
| `API-CMP-07` | [`POST /api/v1/campaigns/{campaign_id}/pause`](03-api-contracts-and-errors.md#post-apiv1campaignscampaign_idpause) | `PLATFORM_ADMIN`، `CAMPAIGN_MANAGER` | `{}`، `If-Match`، `Idempotency-Key` UUIDv4 | `200 Campaign` با `ETag` |
| `API-CMP-08` | [`POST /api/v1/campaigns/{campaign_id}/resume`](03-api-contracts-and-errors.md#post-apiv1campaignscampaign_idresume) | `PLATFORM_ADMIN`، `CAMPAIGN_MANAGER` | `{}`، `If-Match`، `Idempotency-Key` UUIDv4 | `200 Campaign` با `ETag` |
| `API-CMP-09` | [`POST /api/v1/campaigns/{campaign_id}/cancel`](03-api-contracts-and-errors.md#post-apiv1campaignscampaign_idcancel) | `PLATFORM_ADMIN`، `CAMPAIGN_MANAGER` | `{}`، `If-Match`، `Idempotency-Key` UUIDv4 | `200 Campaign` با `ETag` |
| `API-SMS-01` | [`POST /api/v1/sms/preview-encoding`](03-api-contracts-and-errors.md#post-apiv1smspreview-encoding) | `PLATFORM_ADMIN`، `CAMPAIGN_MANAGER` | `message_template`، `sample_contact`، `short_link_length`، `opt_out_suffix`. بدون کلید تکرارپذیری | `200 EncodingPreview` |
| `API-SMS-02` | [`GET /api/v1/providers`](03-api-contracts-and-errors.md#get-apiv1providers) | `PLATFORM_ADMIN`، `CAMPAIGN_MANAGER`. دید خدماتی فقط `PLATFORM_ADMIN` | `cursor`، `limit`، `account_line_type`، `is_active` | `200 Page<ProviderAccount>` |
| `API-SMS-03` | [`GET /api/v1/providers/{provider_id}/balance`](03-api-contracts-and-errors.md#get-apiv1providersprovider_idbalance) | `PLATFORM_ADMIN`، `CAMPAIGN_MANAGER`. دید خدماتی فقط `PLATFORM_ADMIN` | `provider_id` | `200 ProviderBalance` |
| `API-SMS-04` | [`POST /api/v1/provider-tariffs`](03-api-contracts-and-errors.md#post-apiv1provider-tariffs) | `PLATFORM_ADMIN` | تعرفهٔ نسخه‌دار طبق قرارداد، `Idempotency-Key` UUIDv4 | `201 ProviderTariff` |
| `API-SMS-05` | [`GET /api/v1/reports/costs`](03-api-contracts-and-errors.md#get-apiv1reportscosts) | `PLATFORM_ADMIN`، `CAMPAIGN_MANAGER`، `ANALYST`. گزارش هزینهٔ OTP فقط `PLATFORM_ADMIN` یا `ANALYST` | `from`، `to`، `traffic_type`، `campaign_id`، `client_app_id`، `provider_id` | `200 CostReport` |
| `API-SMS-06` | [`POST /webhooks/v1/sms/{provider_slug}/dlr`](03-api-contracts-and-errors.md#post-webhooksv1smsprovider_slugdlr) | TLS، allowlist و HMAC حساب | `X-DLR-Account`، `X-DLR-Timestamp`، `X-DLR-Signature` و DTO نرمال. تکرارپذیری با هویت رویداد | `202 DlrReceipt` برای `PENDING` یا `QUARANTINED` و `200 DlrReceipt` برای تکرار |

## 3. الزامات کارکردی

### FR-CMP-001 — ایجاد و اصلاح پیش‌نویس و پیش‌نمایش قطعه

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، `ACT-01` و `ACT-02` |
| API و خطا | `API-CMP-01`، `API-CMP-04` و `API-SMS-01`. `422 ERR-CMP-001` ورودی کمپین، `404 ERR-CMP-002` کمپین ناموجود، `409 ERR-CMP-003` گذار نامجاز، `412 ERR-SYS-004` نسخهٔ قدیمی، `422 ERR-SMS-001` پیش‌نمایش نامعتبر. |
| ذخیره و قواعد | `campaigns`، `custom_attribute_definitions` و `audit_logs`. `BR-CMP-001` تا `BR-CMP-003`، `BR-SMS-001` تا `BR-SMS-003`. |
| لبه و خروجی | ثبت `DRAFT` با `201`. PATCH زمان‌بندی یا تغییر مجاز `200` می‌دهد و بازآماده‌سازی محتوا قبل از release با `202` آغاز می‌شود. preview هیچ اثر مالی یا snapshot ندارد. |

```gherkin
Feature: Create and preview a campaign draft

  Scenario: AC-CMP-001 - Happy Path
    Given ACT-02 can access an active segment and an approved promotional line
    When the operator creates a campaign with a valid first_name fallback and an Idempotency-Key
    Then HTTP 201 returns DRAFT and an ETag
    And an encoding preview with a ZWNJ returns UCS2 and ZWNJ_DETECTED

  Scenario: AC-CMP-002 - Validation/Auth Failure
    Given ACT-02 submits a draft with a first_name placeholder that omits its fallback
    When campaign creation validates the template
    Then HTTP 422 returns ERR-CMP-001
    And no campaign or outbox row is written

  Scenario: AC-CMP-003 - Edge/Concurrency
    Given two editors have the same current ETag for a DRAFT campaign
    When the first editor commits a template change and the second submits a different change
    Then the second request returns HTTP 412 and ERR-SYS-004
    And the first editor's revision remains current
```

### FR-CMP-002 — تثبیت مخاطب، رعایت سقف تکرار و رزرو پیوند

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، `ACT-01` و `ACT-02` و scheduler داخلی |
| API و خطا | `API-CMP-05` با `202`. `422 ERR-CMP-001` برای ورودی/مسیر نامعتبر، `409 ERR-CMP-003` برای گذار نامجاز. شکست worker پس از پذیرش در وضعیت و audit ثبت می‌شود. |
| ذخیره و قواعد | `campaigns`، `campaign_recipients`، `short_links`، `contacts`، `segments`، `provider_tariffs` و `message_outbox`. `BR-CMP-004` تا `BR-CMP-008`. |
| لبه و خروجی | snapshot اتمیک و رندر ثابت؛ نگهداشت شناسه و کد مخاطبان مشترک پیش از release؛ کنترل هزینه و هشدار blacklist پیش از تصمیم launch. |

```gherkin
Feature: Freeze a campaign audience and rendered estimates

  Scenario: AC-CMP-004 - Happy Path
    Given a due campaign has one eligible contact, one opted-out contact and one known blacklisted contact
    When ACT-02 prepares the snapshot using the default exclusion policy
    Then the request returns HTTP 202 and the completed revision contains only the eligible contact
    And the unique short URL and the approved suffix are included in the frozen part count

  Scenario: AC-CMP-005 - Validation/Auth Failure
    Given the campaign is still DRAFT
    When ACT-02 requests snapshot preparation with the current ETag
    Then HTTP 409 returns ERR-CMP-003
    And no recipient reservation or preparation job is committed

  Scenario: AC-CMP-006 - Edge/Concurrency
    Given the same snapshot job is delivered twice for one campaign revision
    When two workers attempt to reserve the same recipient
    Then at most one campaign recipient and one short link are committed for the contact
    And both workers resolve to the same part and cost estimate

  Scenario: AC-CMP-007 - Edge/Concurrency audited blacklist choice
    Given a revision has three known blacklisted contacts and its eligible blacklisted subset costs 7200 IRR
    When ACT-02 explicitly acknowledges the internal include-mode warning for the revision
    Then the warning records known_blacklisted_count 3 and projected waste 7200 IRR
    And opted-out contacts and contacts blocked by the frequency cap remain excluded
```

### FR-CMP-003 — کنترل بودجه، مانده و مجوز انتشار

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، `ACT-01`، `ACT-02` و release worker |
| API و خطا | `API-CMP-04`، `API-CMP-06` و `API-SMS-03`. `409 ERR-CMP-004` نسخهٔ قدیمی با ETag فعلی. `422 ERR-CMP-005` سقف ناکافی. `422 ERR-CMP-006` ماندهٔ ناکافی یا کهنه. |
| ذخیره و قواعد | `campaigns`، `campaign_recipients`، `sms_providers`، `provider_tariffs` و `message_outbox`. `BR-CMP-009` تا `BR-CMP-011`. |
| لبه و خروجی | `202` پذیرش مجوز است. release مستقل بعد از کنترل‌های تازه به `RUNNING` می‌رسد. کمبود پس از `202` از طریق GET وضعیت و audit پیگیری می‌شود. استثنای blacklist یا تکرار مجوز عبور از بودجه نیست. |

```gherkin
Feature: Approve and release a funded snapshot

  Scenario: AC-CMP-008 - Happy Path
    Given revision 1 is ready with an estimate of 150000 IRR and a cap of 180000 IRR
    When ACT-02 approves revision 1 with fresh sufficient funds and the current ETag
    Then HTTP 202 records approval for revision 1
    And release moves to RUNNING at the allowed time after the link projection is confirmed

  Scenario: AC-CMP-009 - Validation/Auth Failure for budget
    Given the current revision estimate is 150000 IRR and the cap is 140000 IRR
    When ACT-02 requests approval for that revision
    Then HTTP 422 returns ERR-CMP-005
    And no launch approval or release outbox work is committed

  Scenario: AC-CMP-010 - Edge/Concurrency balance drops after approval
    Given approval passed with a fresh sufficient wallet sample
    When a newer balance sample falls below the remaining estimate before release
    Then the campaign remains READY_FOR_APPROVAL with the guard failure audited
    And no recipient job for that release is published

  Scenario: AC-CMP-011 - Validation/Auth Failure for stale snapshot
    Given the current ETag corresponds to READY_FOR_APPROVAL revision 2
    When ACT-02 approves snapshot_revision 1 using that ETag
    Then HTTP 409 returns ERR-CMP-004
    And revision 2 remains the only approvable revision

  Scenario: AC-CMP-012 - Validation/Auth Failure for stale balance
    Given revision 2 matches the current ETag and its estimate fits the cap
    When the wallet observation fails the freshness rule during approval
    Then HTTP 422 returns ERR-CMP-006
    And the campaign stays READY_FOR_APPROVAL without a new approval
```

### FR-CMP-004 — ارسال کنترل‌شده و تکرارپذیر روی خط تبلیغاتی

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، worker تبلیغاتی پس از تأیید `ACT-01` یا `ACT-02` |
| API و خطا | `API-CMP-06` نقطهٔ آغاز؛ خطای پذیرش گذار `409 ERR-CMP-003`. worker از outcome و کد نرمال آداپتور استفاده می‌کند. |
| ذخیره و قواعد | `campaign_recipients`، `contacts`، `sms_dispatch_attempts`، `sms_cost_ledger` و `message_outbox`. `BR-CMP-006`، `BR-CMP-012` تا `BR-CMP-016`، `BR-SMS-006`. |
| لبه و خروجی | اشباع نرخ، توقف کوتاه provider و رد قطعی با کار deferred یا retryable کنترل می‌شوند. خرابی بعد از ثبت شروع فقط با شواهد قطعی مجدداً قابل ارسال می‌شود. |

```gherkin
Feature: Submit a throttled promotional batch

  Scenario: AC-CMP-013 - Happy Path
    Given released work is eligible and fits the provider part and request quotas
    When the campaign.bulk worker claims the recipient
    Then one attempt and one ESTIMATE are stored before sendBulk
    And a provider acceptance persists ACCEPTED and schedules DLR work

  Scenario: AC-CMP-014 - Validation/Auth Failure
    Given a bulk job resolves to a SERVICE_PATTERN line or an inactive promotional account
    When the worker checks the route before network I/O
    Then the job is rejected with a recorded internal cause
    And zero provider submissions and zero OTP queue publications occur

  Scenario: AC-CMP-015 - Edge/Concurrency
    Given provider acceptance is unknown after a read timeout
    When RabbitMQ redelivers the job to a restarted worker
    Then the original attempt is retained as AMBIGUOUS and reconciled by its local_id if supported
    And the provider is not called again for that recipient without definitive non-acceptance

  Scenario: AC-CMP-016 - Edge/Concurrency frequency reservation
    Given a contact has one counted promotional send and two running campaigns target that contact
    When both workers try to authorize a new send in the same window
    Then the contact lock lets at most one new attempt reserve the second slot
    And the other recipient is suppressed unless a valid frequency override applies
```

### FR-CMP-005 — توقف، ادامه، لغو و ساعات سکوت

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، `ACT-01`، `ACT-02` و scheduler |
| API و خطا | `API-CMP-07`، `API-CMP-08`، `API-CMP-09`. `409 ERR-CMP-003` برای وضعیت و `409 ERR-CMP-007` برای منع ادامه. `404 ERR-CMP-002` برای کمپین ناموجود. |
| ذخیره و قواعد | `campaigns`، `campaign_recipients`، `sms_dispatch_attempts` و `message_outbox`. `BR-CMP-011`، `BR-CMP-013`، `BR-CMP-016` و جدول گذار `CampaignStatus`. |
| لبه و خروجی | توقف و لغو با پاسخ `200 Campaign` و ETag فعلی گزارش می‌شوند. ردپای کوشش‌های پذیرفته یا نامعلوم و تطبیق مالی پس از توقف یا لغو حفظ می‌شود. |

```gherkin
Feature: Suspend and continue a campaign in Tehran time

  Scenario: AC-CMP-017 - Happy Path
    Given a RUNNING campaign has pending recipients at 22:00 Asia/Tehran
    When the quiet-hours guard runs
    Then the campaign becomes PAUSED with pause_reason QUIET_HOURS
    And it resumes eligible unstarted work at the allowed window beginning at 08:00

  Scenario: AC-CMP-018 - Validation/Auth Failure
    Given a campaign is PAUSED for QUIET_HOURS at 07:59 Asia/Tehran
    When ACT-02 requests resume with the current ETag
    Then HTTP 409 returns ERR-CMP-007
    And neither the campaign state nor its provider submissions change

  Scenario: AC-CMP-019 - Edge/Concurrency
    Given one recipient was accepted and another is PENDING as cancellation commits
    When a stale dispatch job and a late DLR arrive
    Then the pending recipient is cancelled and is never submitted
    And the accepted attempt can receive the DLR once while the campaign stays CANCELLED
```

### FR-CMP-006 — نمای قیف ارسال و هزینه

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، `ACT-01`، `ACT-02` و `ACT-04` |
| API و خطا | `API-CMP-02`، `API-CMP-03` و `API-SMS-05`. `403 ERR-AUTH-002` قلمرو نامجاز، `404 ERR-CMP-002` کمپین ناموجود، `422 ERR-SMS-004` ترکیب فیلتر هزینه نامعتبر. |
| ذخیره و قواعد | `campaigns`، `campaign_recipients`، `sms_dispatch_attempts`، `sms_dlr_events` و `sms_cost_ledger`. `BR-CMP-017` و `BR-SMS-008`. |
| لبه و خروجی | فهرست با cursor و ترتیب مصوب، جزئیات با ETag. breakdown گیرنده نمای داخلی تجمیعی است. `Campaign` و `CostReport` طبق schema موجود می‌مانند. مالک قرارداد HTTP breakdown تحویل در `CMP-OQ-02` ثبت شده است. |

```gherkin
Feature: Report campaign progress and costs

  Scenario: AC-CMP-020 - Happy Path
    Given a frozen campaign has 100 recipients, 90 accepted recipients and 80 delivered recipients
    When an authorized analyst reads campaign details and the internal funnel
    Then Campaign exposes the existing snapshot metrics and ETag
    And the funnel reports 90 accepted and 80 delivered without counting duplicate DLRs

  Scenario: AC-CMP-021 - Validation/Auth Failure
    Given an authenticated principal only has CRM_OCR_OPERATOR
    When the principal requests GET /api/v1/campaigns/{campaign_id}
    Then HTTP 403 returns ERR-AUTH-002
    And no campaign or recipient detail is disclosed

  Scenario: AC-CMP-022 - Edge/Concurrency
    Given a completed campaign has an accepted attempt awaiting DLR and billing evidence
    When a valid late delivery report and its separate invoice fact are applied
    Then accepted and delivered counters reflect one recipient and the cost report reflects one financial fact
    And the campaign remains COMPLETED
```

### FR-SMS-001 — محاسبهٔ قطعی encoding و قطعات

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، `ACT-01`، `ACT-02` و snapshot worker |
| API و خطا | `API-SMS-01`، `200 EncodingPreview` و `422 ERR-SMS-001`. |
| ذخیره و قواعد | `campaign_recipients.rendered_text_length`، `encoding` و `part_count`. `BR-SMS-001` تا `BR-SMS-003`، `BR-CMP-002`. |
| لبه و خروجی | UTF-16، نویسهٔ افزونه و تغییر encoding پس از suffix. اندازه‌گیری preview از متن نمونه و اندازه‌گیری snapshot از متن دقیق می‌آید. |

```gherkin
Feature: Count rendered SMS transport units

  Scenario: AC-SMS-001 - Happy Path
    Given a final rendered message contains 158 basic A characters followed by one caret
    When the encoder measures the message
    Then encoding is GSM7 with char_count 159 and rendered_text_length 160
    And part_count is 1

  Scenario: AC-SMS-002 - Validation/Auth Failure
    Given a preview template contains short_link but no short_link_length is supplied
    When ACT-02 requests encoding preview
    Then HTTP 422 returns ERR-SMS-001
    And no preview is presented as a send estimate

  Scenario: AC-SMS-003 - Edge/Concurrency hidden ZWNJ
    Given the final text contains 70 basic A characters followed by one ZWNJ
    When the encoder measures the complete text
    Then encoding is UCS2 with char_count 71 and rendered_text_length 71
    And part_count is 2 with ZWNJ_DETECTED and MULTIPART warnings

  Scenario: AC-SMS-004 - Edge/Concurrency atomic encoding units
    Given the last available position of a multipart segment is followed by a two-unit character
    When the encoder partitions a GSM7 extension pair or a UTF-16 surrogate pair
    Then both units start in the next segment
    And the part count uses the actual packed lengths
```

### FR-SMS-002 — حساب، خط و تعرفهٔ نسخه‌دار

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، `ACT-01` برای تأمین حساب، خط و تعرفه، `ACT-02` برای انتخاب تبلیغاتی |
| API و خطا | `API-SMS-02`، `API-SMS-03`، `API-SMS-04`. `404 ERR-SMS-002` حساب ناموجود، `409 ERR-SMS-003` نسخهٔ همپوشان، `403 ERR-AUTH-002` قلمرو نامجاز. |
| ذخیره و قواعد | `sms_providers`، `sms_sender_lines`، `provider_tariffs` و `audit_logs`. `BR-CMP-012`، `BR-SMS-004` و `BR-SMS-005`. |
| لبه و خروجی | فهرست حساب و تعرفه، اطلاعات credential را برنمی‌گرداند. درج نسخهٔ تازه `201` است. غیرفعال‌سازی عملیاتی مرجع مالی تاریخی را حذف نمی‌کند. |

```gherkin
Feature: Manage promotional routes and effective tariffs

  Scenario: AC-SMS-005 - Happy Path
    Given ACT-01 manages an active promotional account with an open tariff interval
    When the administrator schedules a successor tariff starting tomorrow
    Then HTTP 201 returns the new ProviderTariff with its effective_from
    And the old interval ends at that instant while its stored unit price remains unchanged

  Scenario: AC-SMS-006 - Validation/Auth Failure
    Given a tariff already covers the same provider, encoding, operator and prefix interval
    When ACT-01 submits an incompatible overlapping interval
    Then HTTP 409 returns ERR-SMS-003
    And the current tariff schedule stays unchanged

  Scenario: AC-SMS-007 - Edge/Concurrency
    Given a contact matches a specific operator tariff and a longer generic prefix tariff
    When two workers estimate the same snapshot at the same effective instant
    Then both select the specific operator tariff and its longest matching prefix
    And both preserve the same tariff_id in the snapshot
```

### FR-SMS-003 — تطبیق دوگانهٔ DLR و بازخورد blacklist

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، ارائه‌دهنده و worker تطبیق `SMS` |
| API و خطا | `API-SMS-06`. `401 ERR-SMS-005` امضا یا زمان، `403 ERR-SMS-006` مبدأ یا حساب، `422 ERR-SMS-007` نگاشت نامعتبر، `409 ERR-SMS-008` هویت همسان با محتوای متعارض. |
| ذخیره و قواعد | `sms_dlr_events`، `event_dedup_keys`، `sms_dispatch_attempts`، `campaign_recipients` و `contacts` از طریق CRM. `BR-SMS-009` تا `BR-SMS-012`. |
| لبه و خروجی | `202` برای inbox جدید یا quarantine، `200` برای تکرار. poller بدون بازگشایی وضعیت نهایی می‌تواند سند صورتحساب دیررس را به فرایند مالی تحویل دهد. |

```gherkin
Feature: Reconcile delivery reports across webhook and polling

  Scenario: AC-SMS-008 - Happy Path
    Given a signed report identifies an accepted promotional attempt for the current contact phone
    When the webhook receives a canonical FAILED_BLACKLIST report from an allowed IP
    Then HTTP 202 creates the inbox record and the worker applies FAILED_BLACKLIST
    And CRM updates telecom_blacklisted_at without altering CRM consent

  Scenario: AC-SMS-009 - Validation/Auth Failure
    Given the webhook caller uses an allowed IP and an invalid X-DLR-Signature
    When the provider report is submitted
    Then HTTP 401 returns ERR-SMS-005
    And no inbox, contact or ledger mutation occurs

  Scenario: AC-SMS-010 - Edge/Concurrency
    Given webhook and polling report the same canonical delivery for the same provider attempt
    When both race to apply the report
    Then one persistent event takes effect and a repeated webhook receives HTTP 200 with duplicate true
    And a later contradictory report cannot regress the terminal status

  Scenario: AC-SMS-011 - Edge/Concurrency no report at deadline
    Given an accepted attempt remains nonterminal through the 24-hour poll
    When 48 hours elapse without a final attributable report
    Then the attempt transitions to EXPIRED
    And later verified billing evidence can append a financial entry independently
```

### FR-SMS-004 — دفتر فقط‌افزودنی حجم و تطبیق پولی

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، worker مالی `SMS` و خوانندگان `ACT-01`، `ACT-02`، `ACT-04` |
| API و خطا | `API-SMS-05` با `200 CostReport` یا `422 ERR-SMS-004`، نقش/قلمرو نامعتبر طبق `ERR-AUTH-002`. |
| ذخیره و قواعد | `sms_cost_ledger`، `event_dedup_keys`، `sms_dispatch_attempts` و `provider_tariffs`. `BR-SMS-006` تا `BR-SMS-008`. |
| لبه و خروجی | ledger و DLR ماهانه و UTC پارتیشن می‌شوند. بایگانی و نگهداری طبق `RET-FIN`، `RET-DLR` و `DM-008` انجام می‌شود. کلید dedup پیش از پایان پنجرهٔ بازپخش و قطع مراجع حذف نمی‌شود. |

```gherkin
Feature: Reconcile SMS spend without changing ledger history

  Scenario: AC-SMS-012 - Happy Path
    Given one two-part attempt has a 3000 IRR ESTIMATE
    When a verified invoice settles it at 2800 IRR and a verified refund returns 600 IRR
    Then a RECONCILIATION_ADJUSTMENT of 2800 IRR and a REFUND of minus 600 IRR are appended
    And the report for the full period returns two parts and 2200 IRR net billed

  Scenario: AC-SMS-013 - Validation/Auth Failure
    Given an authorized analyst queries costs with campaign_id and client_app_id together
    When the cost API validates those filters
    Then HTTP 422 returns ERR-SMS-004
    And no report for an incompatible ownership scope is returned

  Scenario: AC-SMS-014 - Edge/Concurrency
    Given two workers receive the same immutable provider billing fact across month rollover
    When both try to claim its BILLING identity
    Then exactly one adjustment is appended with the original tariff_id
    And historical estimates and totals do not change on replay
```

### FR-SMS-005 — مانده، هشدار و پل معتبر لغو دریافت

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، `ACT-01`، `ACT-02`، گیرنده `ACT-05` و workerهای `SMS` |
| API و خطا | `API-SMS-03` با `200 ProviderBalance`، `404 ERR-SMS-002` حساب ناموجود و `403 ERR-AUTH-002` نقش نامجاز. پل لغو دریافت از رابط داخلی `RecordConsentEvent` استفاده می‌کند. |
| ذخیره و قواعد | `sms_providers`، `sms_sender_lines`، `message_outbox`، `audit_logs`، `contacts` و `consent_audit_logs`. `BR-SMS-013` تا `BR-SMS-015` و `FR-CRM-005`. |
| لبه و خروجی | هشدار فقط در ورود به دورهٔ کمبود و ماندهٔ کهنه موجب منع launch است. رمز، متن خام درخواست، شمارهٔ کامل و payload provider در audit کاربردی، هشدار یا پاسخ عمومی ثبت نمی‌شوند. |

```gherkin
Feature: Monitor wallet balance and ingest verified opt-outs

  Scenario: AC-SMS-015 - Happy Path
    Given the provider wallet drops from 120000 IRR to the configured threshold of 100000 IRR
    When a newer verified balance observation is committed
    Then ProviderBalance exposes the updated observed balance
    And one low-balance alert is emitted for the new low-balance episode

  Scenario: AC-SMS-016 - Validation/Auth Failure
    Given an inbound webhook claims a valid opt-out keyword and comes from a non-allowlisted IP
    When the ingress checks the source
    Then no CRM command or consent event is created
    And no public unauthenticated opt-out route is available

  Scenario: AC-SMS-017 - Edge/Concurrency inbound replay
    Given a verified promotional provider event carries the text "لغو ۱۱"
    When the same stable event is observed twice through trusted ingestion
    Then CRM appends one OPT_OUT with source PROVIDER_SIGNAL and applies marketing suppression
    And OTP eligibility remains independent of the consent event

  Scenario: AC-SMS-018 - Edge/Concurrency out-of-order balance observations
    Given a newer wallet sample already entered a low-balance episode
    When a previous high sample arrives and is followed by a replay of the current sample
    Then the wallet retains the newer observation
    And no second alert is emitted
```

## 4. نمونه‌های مرجع و نگهداری داده

محاسبهٔ قطعات با بردارهای این بخش آزموده می‌شود. در نمونه‌های سطح موتور، `rendered_message` متن ورودی نهایی است. در نمونهٔ فارسی، پیوند و `\nلغو11` به همان متن تعلق دارند. نمونهٔ درخواست و پاسخ preview مطابق `API-SMS-01` است. برای هزینه، پاسخ آمادهٔ `Campaign` از `API-CMP-06` و DTO گزارش از `API-SMS-05` استفاده می‌شوند. مدخل ledger داخل سامانه است. `SPEC-03` قرارداد HTTP برای انتشار سطر خام دفتر ندارد. `REFUND` از `entry_type` و `billed_delta_irr` استنتاج می‌شود و ستون یا فیلد wire به نام `refunded_flag` تعریف نشده است.

### بردارهای canonical موتور encoding

```json
[
  {
    "case_id": "GSM7_BASIC_LIMIT",
    "rendered_message": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
    "expected": {
      "encoding": "GSM7",
      "char_count": 160,
      "rendered_text_length": 160,
      "part_count": 1,
      "contains_hidden_ucs2_chars": false,
      "warnings": []
    },
    "segment_unit_counts": [
      160
    ]
  },
  {
    "case_id": "GSM7_EXTENSION_LIMIT",
    "rendered_message": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA^",
    "expected": {
      "encoding": "GSM7",
      "char_count": 159,
      "rendered_text_length": 160,
      "part_count": 1,
      "contains_hidden_ucs2_chars": false,
      "warnings": [
        "GSM7_EXTENSION_USED"
      ]
    },
    "segment_unit_counts": [
      160
    ]
  },
  {
    "case_id": "GSM7_EXTENSION_PACKING",
    "rendered_message": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA^AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
    "expected": {
      "encoding": "GSM7",
      "char_count": 305,
      "rendered_text_length": 306,
      "part_count": 3,
      "contains_hidden_ucs2_chars": false,
      "warnings": [
        "GSM7_EXTENSION_USED",
        "MULTIPART"
      ]
    },
    "segment_unit_counts": [
      152,
      153,
      1
    ]
  },
  {
    "case_id": "UCS2_HIDDEN_ZWNJ",
    "rendered_message": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA\u200c",
    "expected": {
      "encoding": "UCS2",
      "char_count": 71,
      "rendered_text_length": 71,
      "part_count": 2,
      "contains_hidden_ucs2_chars": true,
      "warnings": [
        "ZWNJ_DETECTED",
        "NON_GSM_CHARACTER",
        "MULTIPART"
      ]
    },
    "segment_unit_counts": [
      67,
      4
    ]
  },
  {
    "case_id": "UCS2_PERSIAN_UNIQUE_LINK",
    "rendered_message": "سلام دوست عزیز، پیشنهاد زمستانی برای شما فعال شد. برای مشاهدهٔ پیشنهاد به این نشانی بروید: https://s.example.invalid/A7kP2z\nلغو11",
    "expected": {
      "encoding": "UCS2",
      "char_count": 129,
      "rendered_text_length": 129,
      "part_count": 2,
      "contains_hidden_ucs2_chars": false,
      "warnings": [
        "NON_GSM_CHARACTER",
        "MULTIPART"
      ]
    },
    "segment_unit_counts": [
      67,
      62
    ]
  },
  {
    "case_id": "UCS2_SURROGATE_PACKING",
    "rendered_message": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA😀AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
    "expected": {
      "encoding": "UCS2",
      "char_count": 133,
      "rendered_text_length": 134,
      "part_count": 3,
      "contains_hidden_ucs2_chars": false,
      "warnings": [
        "NON_GSM_CHARACTER",
        "MULTIPART"
      ]
    },
    "segment_unit_counts": [
      66,
      67,
      1
    ]
  }
]
```

### درخواست و پاسخ preview به‌ترتیب در API-SMS-01

```json
{
  "message_template": "سلام {{first_name|دوست}} {{short_link}}",
  "sample_contact": {
    "first_name": "ن\u200cگار"
  },
  "short_link_length": 20,
  "opt_out_suffix": "\nلغو11"
}
```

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

### پاسخ Campaign برای snapshot تأییدشدهٔ منتظر release در API-CMP-06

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

### نمونهٔ داخلی رکورد تطبیق مالی و بازپرداخت براساس SPEC-02

```json
[
  {
    "dedup_namespace": "BILLING",
    "traffic_type": "CAMPAIGN",
    "campaign_id": "0193a7b0-1000-7000-8000-000000000004",
    "client_app_id": null,
    "scope_id": "0193a7b0-1000-7000-8000-000000000004",
    "reference_dispatch_id": "0193a7b0-1000-7000-8000-000000000022",
    "attempt_id": "0193a7b0-1000-7000-8000-000000000023",
    "provider_id": "0193a7b0-1000-7000-8000-000000000005",
    "line_id": "0193a7b0-1000-7000-8000-000000000006",
    "tariff_id": "0193a7b0-1000-7000-8000-000000000008",
    "encoding": "UCS2",
    "part_count": 2,
    "unit_tariff_irr": 1500,
    "estimated_cost_irr": 3000,
    "delivery_status": "DELIVERED",
    "created_at": "2026-12-15T10:00:00Z",
    "ledger_entry_id": "0193a7b0-1000-7000-8000-000000000024",
    "dedup_key": "\\xa1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1",
    "entry_type": "RECONCILIATION_ADJUSTMENT",
    "final_billed_cost_irr": 2800,
    "billed_delta_irr": 2800,
    "provider_fact_ref": "invoice-demo-01"
  },
  {
    "dedup_namespace": "BILLING",
    "traffic_type": "CAMPAIGN",
    "campaign_id": "0193a7b0-1000-7000-8000-000000000004",
    "client_app_id": null,
    "scope_id": "0193a7b0-1000-7000-8000-000000000004",
    "reference_dispatch_id": "0193a7b0-1000-7000-8000-000000000022",
    "attempt_id": "0193a7b0-1000-7000-8000-000000000023",
    "provider_id": "0193a7b0-1000-7000-8000-000000000005",
    "line_id": "0193a7b0-1000-7000-8000-000000000006",
    "tariff_id": "0193a7b0-1000-7000-8000-000000000008",
    "encoding": "UCS2",
    "part_count": 2,
    "unit_tariff_irr": 1500,
    "estimated_cost_irr": 3000,
    "delivery_status": "DELIVERED",
    "created_at": "2026-12-15T10:30:00Z",
    "ledger_entry_id": "0193a7b0-1000-7000-8000-000000000025",
    "dedup_key": "\\xb2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2",
    "entry_type": "REFUND",
    "final_billed_cost_irr": 2200,
    "billed_delta_irr": -600,
    "provider_fact_ref": "refund-demo-01"
  }
]
```

### پاسخ CostReport در API-SMS-05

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

### درخواست webhook و رسید اولیه به‌ترتیب در API-SMS-06

```json
{
  "provider_event_id": "event-demo-451",
  "provider_message_id": "provider-msg-451",
  "local_id": null,
  "provider_status_code": "DELIVERED",
  "provider_reported_at": "2026-12-15T09:15:00Z"
}
```

```json
{
  "dlr_event_id": "0193a7b0-1000-7000-8000-000000000018",
  "reported_status": "DELIVERED",
  "processing_status": "PENDING",
  "duplicate": false
}
```

`sms_cost_ledger` با `RANGE(created_at)` و `sms_dlr_events` با `RANGE(received_at)` ماهانه و UTC پارتیشن می‌شوند. رجیستری غیرپارتیشن‌دار `event_dedup_keys` تکرار بین دو ماه را مهار می‌کند. عملیات بایگانی سرد مالی پس از ۱۲ ماه طبق `RET-FIN` با کنترل checksum، شمار و جمع دلتا برای کل افق ۷ساله انجام می‌شود. تاریخچهٔ نرمال DLR طبق `RET-DLR` و PII کمپین و گیرنده طبق `RET-CAM` نگهداری می‌شوند. AEAD متن قفل‌شده، TLS تماس‌ها، رمزگذاری پایگاه و پشتیبان و دسترسی حداقلی طبق `SPEC-02` و `ADR-007` اجرا می‌شوند. شماره، دادهٔ پروفایل، متن پیام، راز و payload خام در صف و لاگ کاربردی قرار نمی‌گیرند.

وضعیت کمپین منبع تصمیم scheduler است. outbox ثبت آماده‌سازی/انتشار را به تحویل تکرارپذیر و commit پیوند می‌دهد. `BULK_DISPATCH` برای ارسال و `BULK_DLR` برای تطبیق از `BR-SYS-202` استفاده می‌کنند. فرادادهٔ فرمان، `outbox_id`، مرجع پایدار کار و زمان مجاز است. worker هویت revision را از پایگاه معتبر کنترل می‌کند. اگر تحویل broker نامعلوم باشد relay با همان کلید پایدار پس از publisher confirm و مصرف idempotent ادامه می‌دهد. retry پردازش از `P-RETRY` با حداکثر ۵ تکرار، تأخیر پایهٔ `1/2/4/8/16 s` و jitter `0–25%` پیروی می‌کند. پس از پایان تلاش یا شکست دائمی، DLQ مسیر خودش و بازپخش ممیزی‌شده با همان هویت استفاده می‌شود.

## 5. نمودارهای توالی

### 5.1. تثبیت مخاطب، پیوند و برآورد

```mermaid
sequenceDiagram
    participant act as Campaign manager
    participant core as CMP Core
    participant crm as CRM snapshot reader
    participant lnk as LNK reservation port
    participant enc as SMS encoding and tariff engine
    participant db as PostgreSQL
    act->>core: Prepare with If-Match and Idempotency-Key
    core->>db: Claim revision and persist preparation work
    core-->>act: 202 Campaign
    core->>crm: Read pinned segment and consent in a consistent transaction
    crm-->>core: Frozen recipient profiles and blacklist counts
    core->>core: Apply frequency cap and pinned blacklist policy
    opt Campaign has a landing URL
        core->>lnk: Reserve link per campaign recipient
        lnk-->>core: Exact short URLs and reservation identities
    end
    core->>enc: Render final text with URL and opt-out suffix
    enc-->>core: Encoding, actual parts and versioned cost
    alt Complete revision
        core->>db: Publish READY_FOR_APPROVAL and frozen totals atomically
        act->>core: Approve the exact snapshot revision
        core->>db: Verify budget and wallet freshness before approval
    else Invalid or incomplete revision
        core->>db: Record failure without exposing a partial revision
    end
```

### 5.2. ارسال تبلیغاتی کنترل‌شده و ساعات سکوت

```mermaid
sequenceDiagram
    participant sched as Tehran scheduler
    participant q as RabbitMQ campaign.bulk
    participant worker as Bulk worker
    participant db as PostgreSQL
    participant adapter as Promotional SmsProviderPort
    participant reconcile as Bulk DLR reconciliation
    q->>worker: Deliver released revision work
    worker->>db: Check campaign state and verified revision
    alt Quiet hours
        worker->>db: Commit PAUSED and next allowed instant
        sched->>db: Resume eligible pending work at the opening boundary
        db-->>q: Relay pending work after commit
    else Allowed window and quota available
        worker->>db: Lock contact and recipient and recheck consent and quota
        opt Eligible with no live or accepted attempt
            worker->>db: Persist attempt, estimate and start marker
            worker->>adapter: Submit exact frozen text on PROMOTIONAL line
            alt Definitive provider outcome
                adapter-->>worker: Accepted reference or definitive rejection
                worker->>db: Record outcome and schedule applicable next work
            else Unknown acceptance
                worker->>db: Retain attempt as AMBIGUOUS
                db-->>reconcile: Relay reconciliation by stable attempt
            end
        end
    else Throttled or operational hold
        worker->>db: Persist defer or OPERATIONAL pause
    end
    worker-->>q: ACK after durable result
```

### 5.3. دریافت دوگانهٔ DLR و تطبیق مستقل هزینه

```mermaid
sequenceDiagram
    participant prov as Promotional provider
    participant ingress as DLR receiver
    participant poll as DLR poller
    participant db as PostgreSQL inbox and ledger
    participant worker as Bulk DLR worker
    participant crm as CRM signal handler
    par Signed webhook
        prov->>ingress: Delivery report with account and signature
        ingress->>ingress: Verify IP, timestamp and HMAC before parsing
        ingress->>db: Claim canonical DLR identity and inbox row
        db-->>ingress: New, duplicate or quarantined receipt
    and Progressive polling
        poll->>prov: Query trusted due attempt references
        prov-->>poll: Canonical status evidence or no report
        poll->>db: Claim the same DLR namespace and evidence
    end
    db-->>worker: Relay dlr.reconcile reference
    worker->>db: Apply attributed state transition under attempt lock
    opt Attributed promotional FAILED_BLACKLIST
        worker->>crm: Apply blacklist signal for matching phone
    end
    opt Verified billing or refund evidence
        worker->>db: Claim BILLING fact, compute delta and append ledger row
    end
```

### 5.4. دریافت و اعمال دستور لغو تبلیغات

```mermaid
sequenceDiagram
    participant recipient as SMS recipient
    participant prov as Promotional provider
    participant sms as SMS verified inbound boundary
    participant crm as CRM RecordConsentEvent
    participant db as PostgreSQL consent ledger
    recipient->>prov: Send registered opt-out keyword
    alt Authenticated private webhook enabled
        prov->>sms: Deliver signed inbound event
        sms->>sms: Verify source allowlist, account, timestamp and signature
    else Authenticated polling
        sms->>prov: Fetch inbound events using dedicated account credentials
        prov-->>sms: Return source-verified promotional events
    end
    alt Verified exact keyword and matched contact
        sms->>sms: Normalize keyword and canonical phone, derive stable event identity
        sms->>crm: Record OPT_OUT for the stable provider event
        crm->>db: Append PROVIDER_SIGNAL and apply consent ordering atomically
        db-->>crm: Commit or return prior result
        crm-->>sms: Confirm effective consent and replay result
    else Invalid source, keyword or attribution
        sms->>sms: Reject or quarantine without a consent mutation
    end
```

## 6. ماتریس ردیابی

| FR | قواعد اصلی | API یا مرز داخلی | خطاهای مرتبط | AC |
| --- | --- | --- | --- | --- |
| `FR-CMP-001` | `BR-CMP-001` تا `BR-CMP-003`، `BR-SMS-001` تا `BR-SMS-003` | `API-CMP-01`، `API-CMP-04`، `API-SMS-01` | `ERR-CMP-001`، `ERR-CMP-002`، `ERR-CMP-003`، `ERR-SYS-004`، `ERR-SMS-001` | `AC-CMP-001` تا `AC-CMP-003` |
| `FR-CMP-002` | `BR-CMP-004` تا `BR-CMP-008` | `API-CMP-05`، `FR-CRM-008` و رزرو داخلی `LNK` | `ERR-CMP-001`، `ERR-CMP-003` | `AC-CMP-004` تا `AC-CMP-007` |
| `FR-CMP-003` | `BR-CMP-009` تا `BR-CMP-011` | `API-CMP-04`، `API-CMP-06`، `API-SMS-03` | `ERR-CMP-004`، `ERR-CMP-005`، `ERR-CMP-006` | `AC-CMP-008` تا `AC-CMP-012` |
| `FR-CMP-004` | `BR-CMP-006`، `BR-CMP-012` تا `BR-CMP-016`، `BR-SMS-006` | `API-CMP-06`، `campaign.bulk` و `SmsProviderPort` | `ERR-CMP-003` در ورودی launch | `AC-CMP-013` تا `AC-CMP-016` |
| `FR-CMP-005` | `BR-CMP-011`، `BR-CMP-013`، `BR-CMP-016` | `API-CMP-07`، `API-CMP-08`، `API-CMP-09` | `ERR-CMP-002`، `ERR-CMP-003`، `ERR-CMP-007` | `AC-CMP-017` تا `AC-CMP-019` |
| `FR-CMP-006` | `BR-CMP-017`، `BR-SMS-008` | `API-CMP-02`، `API-CMP-03` و `API-SMS-05` | `ERR-AUTH-002`، `ERR-CMP-002`، `ERR-SMS-004` | `AC-CMP-020` تا `AC-CMP-022` |
| `FR-SMS-001` | `BR-SMS-001` تا `BR-SMS-003`، `BR-CMP-002` | `API-SMS-01` و موتور داخلی | `ERR-SMS-001` | `AC-SMS-001` تا `AC-SMS-004` |
| `FR-SMS-002` | `BR-CMP-012`، `BR-SMS-004`، `BR-SMS-005` | `API-SMS-02`، `API-SMS-03` و `API-SMS-04` | `ERR-SMS-002`، `ERR-SMS-003`، `ERR-AUTH-002` | `AC-SMS-005` تا `AC-SMS-007` |
| `FR-SMS-003` | `BR-SMS-009` تا `BR-SMS-012` | `API-SMS-06` و `dlr.reconcile` | `ERR-SMS-005`، `ERR-SMS-006`، `ERR-SMS-007`، `ERR-SMS-008` | `AC-SMS-008` تا `AC-SMS-011` |
| `FR-SMS-004` | `BR-SMS-006` تا `BR-SMS-008` | `API-SMS-05` و تطبیق مالی داخلی | `ERR-SMS-004`، `ERR-AUTH-002` | `AC-SMS-012` تا `AC-SMS-014` |
| `FR-SMS-005` | `BR-SMS-013` تا `BR-SMS-015` | `API-SMS-03`، `RecordConsentEvent` داخلی و `FR-CRM-005` | `ERR-SMS-002`، `ERR-AUTH-002` | `AC-SMS-015` تا `AC-SMS-018` |

## 7. فرض‌ها و پرسش‌های باز

| ID | موضوع |
| --- | --- |
| `CMP-ASM-01` | [ASSUMPTION - Pending Supervisor Confirmation] سن نمونهٔ مانده در لحظهٔ تأیید و release حداکثر `5 min` و تناوب polling مانده `60 s` برای حساب فعال است. پس از دریافت لغو معتبر هدف `p95 <= 60 s` تا commit رضایت است و هر اجازهٔ ارسال که بعد از commit اخذ شود آن را اعمال می‌کند. آزمون بار در `SPEC-06` با `ASM-02` و workerهای مستقل انجام می‌شود. |
| `CMP-ASM-02` | [ASSUMPTION - Pending Supervisor Confirmation] پرچم نویسهٔ نامرئی خارج از GSM برای Unicode `Cf` و کنترل جهت از جمله `U+200C` و `U+200F` آزموده می‌شود. ظرفیت TPS و batch و مهلت تماس از قرارداد آزموده‌شدهٔ حساب می‌آیند. fixture قطعه‌بندی و emoji برای آداپتور حساب شرط فعال‌سازی است. |
| `CMP-OQ-01` | پیش‌فرض blacklist برقرار است. `SPEC-03` هیچ فیلد `exclude_known_blacklisted`، ثبت هشدار یا فرمان خاص استثنای سقف تکرار ندارد. مجوز رفتاری و قواعد تأیید در این سند تعریف شده‌اند. فعال‌سازی override در رابط مدیریتی به تصمیم دربارهٔ قرارداد داخلی نسخه‌دار و نگاشت ممیزی نیاز دارد. تا آن زمان API موجود سیاست پیش‌فرض را اجرا می‌کند. |
| `CMP-OQ-02` | `SPEC-03` نمای HTTP مجزا برای breakdown گیرنده یا ledger خام ندارد. `Campaign` و `CostReport` سطح فعلی‌اند. ارائهٔ نمای تجمیعی به کلاینت بعد از تصویب schema و RBAC ممکن است. |
| `SMS-OQ-01` | تصمیم سرپرست `INBOUND_KEYWORD` را برای منبع لغو تعیین کرده است. قرارداد فعلی `SPEC-02` و `SPEC-04A` فقط `PROVIDER_SIGNAL`، `ADMIN` و `INTERNAL_API` را در ستون `consent_audit_logs.source` می‌پذیرند. پل با نگاشت سازگار به `PROVIDER_SIGNAL` قابل اجرا است. ثبت لفظی مقدار جدید نیازمند اصلاح `SPEC-02` و `SPEC-04A` است. |
| `SMS-OQ-02` | `ADR-007` خروجی وب‌هوک عمومی فقط برای DLR دارد. poller خصوصی مسیر پایهٔ لغو است. push inbound فقط بعد از تصویب ingress خصوصی، احراز منبع و fixture حساب فعال می‌شود. schema وب‌هوک DLR بدون تغییر می‌ماند. |
| `SMS-OQ-03` | `provider_balance_snapshots` در مدل مصوب جدول مستقل نیست و مشاهده از `sms_providers.wallet_balance_irr` و `wallet_observed_at` گرفته می‌شود. گزارش مالی `REFUND` را از دفتر مشتق می‌کند. افزودن جدول تاریخچهٔ مانده یا ستون `refunded_flag` مستلزم تغییر مدل است. |

## الحاقیهٔ [ADR-008](../adrs/ADR-008-multi-business-domains-and-matomo.md)

در `API-CMP-01/04`، `business_id` و `short_domain_id` اختیاری‌اند. در ایجاد، حذف مالک از درخواست به پیش‌فرض فعال و حذف دامنه به دامنهٔ اصلی فعال همان مالک ارجاع می‌دهد. در ویرایش، حذف فیلد مقدار پیشین را حفظ می‌کند. تغییر مالک اعتبار تصویر و تصویب را باطل می‌کند. پیش از تثبیت و ارسال، وضعیت نشان، دامنهٔ `SHORT_LINK`، عضویت خط فعال `PROMOTIONAL` در `business_sender_lines` و منع محلی یا سراسری کنترل می‌شود. دامنهٔ ناسازگار `ERR-BIZ-003` و خط غیرمجاز `ERR-BIZ-004` می‌گیرد. هزینه و سقف تکرار قبلی حفظ می‌شوند.
