# 04A — CRM توسعه‌پذیر و بخش‌بندی مخاطبان

## 1. فراداده و محدودهٔ ماژول

| فیلد | مقدار |
| --- | --- |
| Document ID | `SPEC-04A` |
| Version | `1.0.0` |
| Status | `Draft` |
| Module | `CRM` |
| اهداف | `BG-001` برای پروفایل و بخش‌بندی، `BG-002` برای تثبیت مخاطب و منع تبلیغات، `BG-004` برای انتساب تاریخی، `BG-005` برای پذیرش دادهٔ تأییدشده، `BG-006` برای استقلال OTP از رضایت بازاریابی |
| منابع | [SPEC-00](00-system-overview-and-glossary.md)، [SPEC-01](01-hld-architecture-and-adrs.md)، [SPEC-02](02-data-model-and-lifecycles.md)، [SPEC-03](03-api-contracts-and-errors.md)، [ADR-002](../adrs/ADR-002-primary-database-and-custom-attributes.md) |
| مالک دادهٔ CRM | `iran_provinces`، `iran_cities`، `contacts`، `custom_attribute_definitions`، `tags`، `contact_tags`، `segments`، `consent_audit_logs` |
| قرارداد HTTP | `API-CRM-01` تا `API-CRM-12` در `SPEC-03`. `API-CMP-05` مرجع نقطهٔ ورود مصرف‌کنندهٔ snapshot است. |

`ACT-01` با نقش `PLATFORM_ADMIN` رجیستری و CRM را مدیریت می‌کند. `ACT-03` با نقش `CRM_OCR_OPERATOR` عملیات مجاز مخاطب و رضایت را اجرا می‌کند. `ACT-02` با نقش `CAMPAIGN_MANAGER` از تعاریف خواندنی، بخش‌بندی و شمارش استفاده می‌کند. `ACT-05` مبدأ تصمیم لغو دریافت است. مرزهای ماژول شامل دریافت سیگنال DLR از `SMS`، خواندن کلیک طبقه‌بندی‌شده از `LNK`، پذیرش پروفایل تأییدشده از `OCR` و تحویل snapshot به `CMP` هستند. استقلال `OTP` در سطح ورودی رضایت و سیگنال اپراتور برقرار است. طراحی مسیر dispatch، رمز، redirect یا استخراج تصویر در ماژول مالک آن قابلیت انجام می‌شود.

حفاظت داده و دسترسی SQL طبق کلاس‌های `SPEC-02` است. اتصال خصوصی و TLS، رمزگذاری WAL و backup، لاگ حداقلی بدون شمارهٔ کامل یا محتوای ویژگی و دسترسی مبتنی بر نقش در Core اجرا می‌شوند. گزارش بخش‌بندی فقط شمارها را به نقش کمپین می‌دهد. قراردادهای داخلی این سند route، status یا RFC Problem تازه به `SPEC-03` اضافه نمی‌کنند.

## 2. کاتالوگ قواعد دامنه

| Rule ID | رفتار لازم و مشاهده‌پذیر |
| --- | --- |
| `BR-CRM-001` | در همهٔ ورودی‌های مجاز، ارقام `۰۱۲۳۴۵۶۷۸۹` و `٠١٢٣٤٥٦٧٨٩` به ASCII نگاشت می‌شوند. کاراکترهای فاصلهٔ Unicode، `-`، پرانتز و نقطه و علامت‌های نامرئی `U+200C`، `U+200E`، `U+200F`، `U+202A..U+202E`، `U+2066..U+2069` و `U+FEFF` حذف می‌شوند. علامت `+` فقط یک بار و در ابتدا مجاز است. باقی‌مانده با طول کامل در یکی از قالب‌های `00989XXXXXXXXX`، `989XXXXXXXXX`، `09XXXXXXXXX`، `9XXXXXXXXX` یا `+989XXXXXXXXX` تطبیق می‌یابد. نتیجه باید با `^\+989[0-9]{9}$` منطبق باشد. تلفن ثابت، حرف، علامت اضافه و طول نادرست رد می‌شوند. |
| `BR-CRM-002` | یکتایی `phone_e164` روی همهٔ مخاطبان از جمله حذف نرم اعمال می‌شود. Core در رقابت درج یا تغییر شماره، نقض قید یکتا را به `ERR-CRM-004` نگاشت می‌کند. بازگرداندن همان رکورد فقط از عملیات مجاز داخلی و با حفظ وضعیت رضایت قبلی انجام می‌شود. تغییر شماره روی همان مخاطب طبق PATCH ثبت و ممیزی می‌شود. snapshot منتشرشده با این تغییر بازنویسی نمی‌شود. |
| `BR-CRM-003` | نام مخاطب، عنوان برچسب و مقادیر جست‌وجوی جغرافیا با NFC، نگاشت `ي→ی` و `ك→ک`، trim و تبدیل هر دنبالهٔ فاصلهٔ Unicode به یک فاصلهٔ عادی نرمال می‌شوند. علامت قالب‌بندی جهت از ورودی نام/جغرافیا حذف می‌شود و ZWNJ در کلمهٔ فارسی حفظ می‌شود. محدودیت طول بر مقدار نرمال اعمال می‌شود. `null` برای نام مجاز است و رشتهٔ تهی یا صرفاً فاصله به‌عنوان نام غیرتهی معتبر نیست. این قاعده رشتهٔ سفارشی، enum option و متن پیامک را به‌صورت ضمنی تبدیل نمی‌کند. |
| `BR-CRM-004` | REST فقط `province_id` و `city_id` می‌گیرد. جفت پر باید فعال و وابسته به همان استان باشد. در ورودی داخلی بر اساس نام، ابتدا استان یا کد مرجع تعیین و سپس نام نرمال با `name_fa` یا `aliases_fa` همان قلمرو تطبیق داده می‌شود. صفر یا بیش از یک نتیجه به انتخاب صریح ارجاع می‌شود. کلید غیرفعال تاریخی برای خواندن باقی می‌ماند. انتساب یا تغییر به مرجع غیرفعال رد می‌شود. |
| `BR-CRM-005` | REST مخاطب فقط `birth_date` میلادی، `birth_year` میلادی و در تخمین مبتنی بر سن، `age_recorded_at` را می‌پذیرد. فیلد `age` با `ERR-SYS-006` رد می‌شود. در دریافت داخلی CSV یا ردیف OCR تأییدشده، تاریخ صریح جلالی با parser سخت‌گیرانه بررسی و به روز میلادی معادل در `birth_date` و سال آن در `birth_year` تبدیل می‌شود. ورودی جلالی بدون تقویم مشخص یا سال مبهم به بررسی ارجاع می‌شود. |
| `BR-CRM-006` | در ورودی داخلی سن، سن صحیح نامنفی و زمان معتبر مشاهده لازم‌اند. تاریخ محلی مشاهده در `Asia/Tehran` به تقویم اعلام‌شدهٔ مبدأ برده می‌شود. از سال آن سن کسر، روز آخر ماه در صورت لزوم به روز معتبر محدود و تاریخ تخمینی به میلادی بازگردانده می‌شود. فقط سال میلادی معادل در `birth_year` و زمان مشاهدهٔ UTC در `age_recorded_at` ثبت می‌شوند. تاریخ دقیق در صورت وجود اولویت دارد و در حالت دقیق زمان تخمین تهی است. |
| `BR-CRM-007` | سن در تاریخ محلی تهران از یک زمان مرجع واحد محاسبه می‌شود. در تاریخ کامل، اختلاف سال‌ها منهای یک اگر روز و ماه تولد هنوز نرسیده باشد. برای ۲۹ فوریه، در سال غیرکبیسه عبور در ۱ مارس رخ می‌دهد. با سال تنها، اختلاف سال‌ها برآورد است. تاریخ آینده، سال آینده یا نبود هر دو مقدار به سن نامعلوم می‌رسد. ستون سن ثابت وجود ندارد. |
| `BR-CRM-008` | `attribute_key` با `^[a-z][a-z0-9_]{0,63}$` اعتبارسنجی، یکتا و پس از ایجاد ثابت است. رجیستری شش نوع `STRING`، `NUMBER`، `BOOLEAN`، `DATE`، `ENUM` و `STRING_ARRAY` را بررسی می‌کند. `definition_version` با تغییر واقعی افزایش می‌یابد. تغییر نوع فقط وقتی مجاز است که در تراکنش، نبود هرگونه مصرف پیشینِ قابل اثبات احراز شود. سابقهٔ ناکامل مجوز تغییر نوع محسوب نمی‌شود. تغییر ناسازگار با `ERR-CRM-003` رد می‌شود. |
| `BR-CRM-009` | `STRING` رشتهٔ JSON، `NUMBER` عدد JSON قابل ذخیره در PostgreSQL بدون تبدیل float برای مقایسه، `BOOLEAN` مقدار true/false، `DATE` تاریخ میلادی واقعی `YYYY-MM-DD`، `ENUM` رشتهٔ عضو فهرست غیرخالی یکتا و `STRING_ARRAY` آرایهٔ رشتهٔ بدون null است. هیچ coercion ضمنی انجام نمی‌شود. `enum_options` فقط برای ENUM، و پس از مصرف افزودن گزینه سازگار مجاز است. `JSON null` مقدار معتبر ویژگی نیست. |
| `BR-CRM-010` | غیرفعال‌کردن تعریف، JSONB قدیمی و AST ذخیره‌شده را حفظ می‌کند. انتشار فیلتر تازه یا اجرای مجدد روی تعریف غیرفعال یا غیرفیلترپذیر با `ERR-CRM-006` در مسیرهای فیلتر اعتبارسنجی‌شونده رد می‌شود. GET بخش AST تاریخی را به همان شکل برمی‌گرداند. بازفعال‌سازی سازگار، اجرای تازه را دوباره ممکن می‌کند. حذف فیزیکی یا استفادهٔ مجدد کلید در این ماژول مجاز نیست. |
| `BR-CRM-011` | PATCH مخاطب با `If-Match` فعلی و مقایسهٔ اتمیک `row_version` انجام می‌شود. بدون فیلد `custom_attributes`، شیء قبلی باقی می‌ماند. با ارسال آن، جایگزینی کامل پس از اعتبارسنجی تمام کلیدهای ارسال‌شده انجام می‌شود. تعریف‌ها به ترتیب کلید برای نوشتن پروفایل خوانده و در تراکنش محافظت می‌شوند تا تغییر هم‌زمان رجیستری و ثبت مقدار ناسازگار هم‌زمان commit نشوند. |
| `BR-CRM-012` | GET مخاطبان ردیف حذف نرم‌شده را حذف و نتایج را با `(created_at DESC, contact_id DESC)` صفحه‌بندی می‌کند. فیلترهای wire فقط مطابق SPEC-03 هستند و cursor با scope، principal و فیلترها پیوند دارد. شمار پیش‌فرض ۲۰ و سقف ۱۰۰ است. کاربر فاقد نقش، هیچ سطر یا شمار مخاطب دریافت نمی‌کند. |
| `BR-CRM-013` | نمایش عادی در پنل شماره را ماسک می‌کند و نمایش کامل تنها در عملیات مجاز با دسترسی فعلی نقش ممکن است. DTO مجاز `Contact` در شبکهٔ خصوصی `phone_e164` canonical دارد. ماسک به ستون یا فیلد پاسخ CRM تبدیل نمی‌شود. فیلتر tag و جست‌وجوی توسعه‌یافته روی سرویس خواندن داخلی `CRM` عمل می‌کنند و query تازه‌ای به GET مخاطبان نمی‌دهند. |
| `BR-CRM-014` | `tags.slug` ثابت با `^[a-z0-9][a-z0-9_-]{0,63}$` است. عنوان `label_fa` طبق `BR-CRM-003` نرمال و تا ۱۲۰ نویسه است. FK و قید مرکب `(contact_id, tag_id)` تکرار عضویت را منع می‌کنند. attach موجود یا detach ناموجود اثر صفر دارد. در bulk، پس از حذف تکرار شناسه‌های ورودی، اعتبار همهٔ موارد پیش از تغییر بررسی و کل عملیات در یک تراکنش انجام می‌شود. برچسب حذف نرم‌شده برای انتساب تازه فعال نیست. |
| `BR-CRM-015` | پس از قفل ردیف مخاطب، رخداد جدید OPT_OUT به `consent_audit_logs` افزوده می‌شود. اگر بنا بر `BR-CRM-016` همین رخداد وضعیت جاری را تعیین کند، همان commit مقدار `opt_out_marketing=true` و `opt_out_at=occurred_at` را ثبت می‌کند. کلید رویداد HMAC از هویت پایدار کانال و منبع محاسبه می‌شود. بازپخش همان هویت، رخداد و تغییر نسخهٔ تازه ندارد. نقش کاربردی حق UPDATE/DELETE/TRUNCATE روی دفتر ندارد. اثر منع برای تصمیم تبلیغاتی خوانده‌شده پس از commit معتبر است. |
| `BR-CRM-016` | re-opt-in فقط با شواهد رضایت صریح برای همان شماره و منبع مجاز در رابط داخلی پذیرفته می‌شود. `OPT_IN` مؤثر پرچم را false و `opt_out_at` را null می‌کند. ترتیب انتخاب وضعیت مؤثر از `occurred_at DESC`، اولویت `OPT_OUT` در زمان برابر و سپس `consent_event_id DESC` پیروی می‌کند. نتیجهٔ دیررس در دفتر ثبت می‌شود و تصمیم تازه‌تر را برنمی‌گرداند. تغییر consent هیچ lookup یا رد در مسیر OTP ایجاد نمی‌کند. |
| `BR-CRM-017` | مرز ورودی `لغو11` فقط رویداد تأییدشدهٔ دریافت تبلیغاتی از منبع مورد اعتماد را می‌پذیرد. پس از نرمال‌سازی ارقام و فاصله و اعمال الگوی دقیق کانال، رویداد به `OPT_OUT` با `source=PROVIDER_SIGNAL` تبدیل می‌شود. تطبیق شماره و هویت منبع پیش از append لازم است. مورد انتساب‌ناپذیر به صف بررسی ورودی می‌رود و مخاطب تازه یا رخداد رضایت نامنتسب نمی‌سازد. سیگنال ورودی هیچ مسیر عمومی تازه‌ای در این سند ندارد. |
| `BR-CRM-018` | فقط DLR معتبر تبلیغاتی `FAILED_BLACKLIST` که به کوشش و شمارهٔ ارسال‌شده تطبیق دارد می‌تواند `telecom_blacklisted` و `telecom_blacklisted_at` را فعال کند. شمارهٔ فعلی مخاطب باید با شمارهٔ تثبیت‌شدهٔ تلاش منطبق باشد. گزارش قدیمی‌تر، تکراری یا نامرتبط مقدار جدیدتر را تغییر نمی‌دهد. هیچ گذار رضایت از این سیگنال استخراج نمی‌شود. پاک‌کردن خودکار با DLR نامرتبط یا تحویل OTP مجاز نیست. سیاست پاک‌سازی عمدی و اثر نهایی آن در CMP به `CRM-OQ-03` وابسته است. |
| `BR-CRM-019` | AST wire نسخهٔ ۱، گروه‌های ۱ تا ۲۰ فرزند برای AND/OR، یک فرزند برای NOT، عمق حداکثر ۸ با ریشهٔ سطح ۱ و مجموع حداکثر ۱۰۰ گره دارد. تعداد predicate حداکثر ۱۰۰ و درون همان بودجهٔ گره است. توسعهٔ میانبر پیش از این کنترل انجام می‌شود. کلیدهای تکراری JSON پیش از تبدیل به struct یا JSONB رد می‌شوند. |
| `BR-CRM-020` | پیش‌نمایش در نمای سازگار با snapshot تراکنشی فقط فعال‌ها را یک‌بار می‌شمارد. `opted_out_excluded` زیرمجموعهٔ `matched_total` و `known_blacklisted_count` زیرمجموعهٔ باقی‌مانده پس از آن است. `reachable_estimate = matched_total - opted_out_excluded - known_blacklisted_count`. blacklist در پاسخ پیش‌نمایش advisory است و کسر محافظه‌کارانهٔ آن تضمین سیاست نهایی ارسال نیست. پیش‌نمایش مستقیم هیچ فیلدی در `segments` تغییر نمی‌دهد. |
| `BR-CRM-021` | ذخیرهٔ بخش با اعتبارسنجی رجیستری و نسخهٔ ۱، `segment_version=1` و preview تهی ایجاد می‌شود. هر تغییر واقعی و ساختاری AST در PATCH با ETag صحیح، نسخه را یک‌بار افزایش می‌دهد و `last_preview_stats` و `last_preview_at` را تهی می‌کند. تغییر عنوان به تنهایی نسخهٔ AST را افزایش نمی‌دهد و ETag تازه دارد. نسخهٔ snapshot منتشرشده مستقل است. |
| `BR-CRM-022` | زمان مرجع UTC، نسخهٔ بخش، کلیدهای مورد استفاده و سیاست blacklist در درخواست داخلی snapshot معلوم و در ارزیابی ثابت‌اند. مخاطب حذف نرم یا opt-out حذف می‌شود. گیرندهٔ blacklist به‌حسب سیاست صریح مصرف‌کننده علامت‌گذاری یا حذف می‌شود، و در فقدان سیاست مصوب آماده‌سازی به مرحلهٔ commit نمی‌رسد. پروفایل ثابت همراه شمارهٔ canonical و شمار خلاصه از یک نمای سازگار به CMP تحویل داده می‌شوند. |
| `BR-CRM-023` | lookup رفتاری `clicked_campaign` بر رویداد انسانی دفتر دست‌اول و `not_sent_sms_in_last_days` بر تلاش تبلیغاتی پذیرفته‌شده محاسبه می‌شود. وقایع بعد از زمان مرجع، ربات‌ها و ترافیک OTP در گزینش وارد نمی‌شوند. مجوز دسترسی به کمپین مرجع پیش از query بررسی می‌شود. |
| `BR-CRM-024` | compiler تنها fragmentهای ثابت از allowlist انواع، فیلد و عملگر تولید می‌کند. literal، کلید JSONB، شناسه و پارامتر زمان bind می‌شوند. cast به‌صورت guarded اجرا می‌شود و شرط پایهٔ `deleted_at IS NULL` در preview و index-aware query حفظ می‌شود. تعریف غیرفعال، خطا یا مهلت اجرای ناموفق هیچ نتیجهٔ جزئی یا snapshot قابل ارسال ایجاد نمی‌کند. |

قواعد `BR-CRM-201` تا `BR-CRM-204` در `SPEC-02` مرجع حذف نرم، رجیستری، نسخهٔ AST و رضایت هستند. قیود لایهٔ HTTP از `SPEC-03` می‌آیند.


## 3. الزامات کارکردی

### FR-CRM-001 — مدیریت تعاریف ویژگی سفارشی

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، `ACT-01` برای ایجاد و PATCH. خواندن برای `ACT-01`، `ACT-02` و `ACT-03` |
| API | `POST /api/v1/custom-attributes`، `GET /api/v1/custom-attributes`، `PATCH /api/v1/custom-attributes/{attribute_key}` |
| جدول‌ها و قواعد | `custom_attribute_definitions`، `contacts`، `segments`. `BR-CRM-008` تا `BR-CRM-011` |
| خطاهای دامنه | POST تکراری `409 ERR-CRM-001`. PATCH کلید ناموجود `404 ERR-CRM-002` یا تغییر ناسازگار `422 ERR-CRM-003`. ETag قدیمی `412 ERR-SYS-004` طبق SPEC-03 |
| خروجی و edge | POST ‏`201 CustomAttribute`. GET ‏`200 Page<CustomAttribute>` با فیلتر `is_active` و ترتیب `attribute_key ASC`. PATCH ‏`200 CustomAttribute` با ETag. هر تغییر flags نیازمند ETag است. |

برای اثبات نخستین مصرف، عملیات ورود مقدار، ذخیرهٔ AST و materialization تعریف را در تراکنش همان عملیات تثبیت و شواهد استفاده را در audit مجاز ثبت می‌کنند. تغییر نوع با قفل ردیف رجیستری، وجود مقدار، ارجاع بخش یا نسخهٔ جاری/تاریخی و شواهد در دسترس را بررسی می‌کند. اگر شواهد یک تعریف قدیمی کامل نباشد، درخواست تغییر نوع fail-closed است. غیرفعال‌سازی با حفظ کنترل خواندنی بودن تاریخچه انجام می‌شود.

```gherkin
Feature: Manage custom attribute definitions

  Scenario: AC-CRM-001 - Happy Path
    Given ACT-01 has PLATFORM_ADMIN and loyalty_tier is unused
    When POST /api/v1/custom-attributes creates loyalty_tier as ENUM with GOLD and SILVER
    Then HTTP 201 returns definition_version 1
    And GET /api/v1/custom-attributes can list the definition by attribute_key

  Scenario: AC-CRM-002 - Validation/Auth Failure
    Given a contact already stores custom_attributes.loyalty_tier equal to GOLD
    When ACT-01 uses the current ETag to change data_type to NUMBER
    Then HTTP 422 returns ERR-CRM-003
    And the ENUM definition and stored contact value remain intact

  Scenario: AC-CRM-003 - Edge/Concurrency
    Given two PATCH requests use the same ETag for loyalty_tier
    When both attempt to change its flags
    Then one succeeds with HTTP 200 and one fails with HTTP 412 and ERR-SYS-004
    And definition_version increases once
```

### FR-CRM-002 — ایجاد و ویرایش پروفایل مخاطب

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، `ACT-01` و `ACT-03` |
| API | `POST /api/v1/contacts`، `PATCH /api/v1/contacts/{contact_id}` |
| جدول‌ها و قواعد | `contacts`، `iran_provinces`، `iran_cities`، `custom_attribute_definitions`. `BR-CRM-001` تا `BR-CRM-007` و `BR-CRM-009` تا `BR-CRM-011` |
| خطاها | `422 ERR-CRM-003` برای شماره، فیلد یا جغرافیای نامعتبر در اعتبارسنجی دامنه. `422 ERR-SYS-006` برای `age` یا فیلد ناشناخته. `409 ERR-CRM-004` برای شمارهٔ رزرو. در POST، تفاوت fingerprint با کلید قبلی `409 ERR-SYS-002` و در حال ثبت بودن مالک کلید `409 ERR-SYS-003` همراه `Retry-After` است. PATCH ناموجود `404 ERR-CRM-005` و ETag قدیمی `412 ERR-SYS-004` |
| خروجی و edge | POST با `Idempotency-Key` و پاسخ `201 Contact`. PATCH با `If-Match` و پاسخ `200 Contact`. طبق `API-SYS-07`، بازپخش مجاز با همان کلید و fingerprint در پنجرهٔ `24 h` همان شناسهٔ نتیجه را می‌دهد. تغییر شماره قید یکتایی را روی مقدار جدید اعمال می‌کند و snapshot قبلی را بازنویسی نمی‌کند. |

Core بعد از اعتبارسنجی DTO و قبل از lookup یا درج، شماره و نام را نرمال می‌کند. `gender` از enum ‏`contact_gender` با مقادیر `MALE`، `FEMALE`، `OTHER` و `UNKNOWN` پیروی می‌کند. در POST، حذف این فیلد مقدار پیش‌فرض `UNKNOWN` را اعمال می‌کند. سپس Core جغرافیا و رجیستری را با نمای سازگار بررسی و تغییر را همراه ممیزی ثبت می‌کند. `opt_out_marketing` و `telecom_blacklisted` از DTO قابل نوشتن نیستند. ورودی‌های داخلی واردات پس از تایید upstream همین validator دامنه را فراخوانی می‌کنند و منشأ مطابق `contact_source` حفظ می‌شود. مقایسهٔ نسخه، توالی تغییر شماره و قید یکتا را در برابر تماس هم‌زمان محافظت می‌کند.

```gherkin
Feature: Create and update contact profiles

  Scenario: AC-CRM-004 - Happy Path
    Given ACT-03 has CRM_OCR_OPERATOR and phone +989120001234 is unused
    When POST /api/v1/contacts receives phone_e164 "۰۰۹۸۹۱۲۰۰۰۱۲۳۴" and first_name "علي"
    Then HTTP 201 returns phone_e164 "+989120001234" and first_name "علی"
    And the response has an ETag and the audit excludes the unmasked phone

  Scenario: AC-CRM-005 - Validation/Auth Failure for landline
    Given ACT-03 has a valid ContactCreate request otherwise
    When phone_e164 is "۰۲۱۲۲۳۴۵۶۷۸"
    Then HTTP 422 returns ERR-CRM-003
    And no contact is inserted

  Scenario: AC-CRM-006 - Edge/Concurrency
    Given two create requests have different Idempotency-Key values and the same canonical phone
    When one uses "٠٩١٢٠٠٠١٢٣٤" and the other uses "+989120001234"
    Then only one Contact is committed with HTTP 201
    And the competing request returns HTTP 409 and ERR-CRM-004

  Scenario: AC-CRM-007 - Validation/Auth Failure for a static age
    Given a valid CRM operator submits phone_e164 and the additional JSON field age
    When the POST /api/v1/contacts DTO is validated
    Then HTTP 422 returns ERR-SYS-006
    And no mutation or age persistence occurs

  Scenario: AC-CRM-008 - Edge/Concurrency Iranian calendar import
    Given an approved internal import has a Jalali birth date "1403/01/01"
    When the CRM normalizer validates the date using the declared Jalali calendar
    Then the contact stores birth_date "2024-03-20" and birth_year 2024
    And no static age is stored

  Scenario: AC-CRM-030 - Edge/Concurrency same-key replay
    Given ACT-03 created a contact with an Idempotency-Key within the replay window
    When the caller retries with the same key and the same normalized payload
    Then HTTP 201 returns the original contact_id without inserting another contact
    And retrying with the same key and a different normalized payload returns HTTP 409 and ERR-SYS-002
```

### FR-CRM-003 — جست‌وجو، فیلتر و صفحه‌بندی مخاطبان

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، `ACT-01` و `ACT-03` |
| API | `GET /api/v1/contacts` و `GET /api/v1/contacts/{contact_id}` |
| جدول‌ها و قواعد | `contacts`، `iran_provinces`، `iran_cities` و برای فهرست داخلی `tags/contact_tags`. `BR-CRM-012` تا `BR-CRM-014` |
| خطاها | `401 ERR-AUTH-001`، `403 ERR-AUTH-002`، `400 ERR-SYS-001` برای cursor نامعتبر، `422 ERR-CRM-003` برای فیلتر جغرافیایی ناسازگار، `404 ERR-CRM-005` در جزئیات ناموجود |
| خروجی و edge | فهرست `200 Page<Contact>` و جزئیات `200 Contact` همراه `ETag` جاری برای `If-Match` در PATCH. query فهرست `cursor`، `limit`، `province_id`، `city_id`، `gender` و `opt_out_marketing` است. |

در فهرست داخلی مجاز، جست‌وجوی شماره با برابری canonical و جست‌وجوی نام با پیشوند نرمال‌شدهٔ اولین یا آخرین نام انجام می‌شود. escape wildcard و bind مقدار ضروری است. فیلتر داخلی tag با `EXISTS` روی عضویت و برچسب فعال ترکیب AND با فیلترها دارد. این رفتار برای مصرف‌کنندهٔ داخلی و آزمون دامنه است. wire کنونی از query خارج از allowlist پشتیبانی نمی‌کند. صفحهٔ بعد فقط tuple کوچک‌تر از cursor، در ترتیب کل `(created_at DESC, contact_id DESC)` را برمی‌گرداند. خواندن فهرست با role change دوباره احراز می‌شود. insert با tuple جدیدتر به صفحهٔ قبلی تعلق می‌گیرد. حذف و تغییر فیلترپذیری در فاصلهٔ درخواست‌ها می‌تواند تعداد صفحه را تغییر دهد.

```gherkin
Feature: Search and paginate contacts

  Scenario: AC-CRM-009 - Happy Path
    Given province 8 contains city 801 and 21 active contacts match the selected filters
    When ACT-03 requests GET /api/v1/contacts with province_id=8 and limit=20
    Then HTTP 200 returns the first 20 contacts in descending created_at and contact_id order
    And meta.has_more is true and meta.next_cursor is populated

  Scenario: AC-CRM-010 - Validation/Auth Failure
    Given ACT-02 only has CAMPAIGN_MANAGER
    When GET /api/v1/contacts is requested
    Then HTTP 403 returns ERR-AUTH-002
    And no contact or aggregate count is disclosed

  Scenario: AC-CRM-011 - Edge/Concurrency
    Given a caller receives page one and another contact is inserted with a newer cursor tuple
    When the caller requests the saved next_cursor with the original filters
    Then HTTP 200 returns only tuples strictly below the original boundary
    And reusing the cursor with a changed province_id returns HTTP 400 and ERR-SYS-001

  Scenario: AC-CRM-012 - Edge/Concurrency tag filtering
    Given an active contact has the tag vip-1405 and another contact is soft deleted
    When an authorized internal CRM list request applies the vip-1405 filter
    Then only active matching contacts can be returned
    And no GET /api/v1/contacts wire parameter is introduced for the tag filter

  Scenario: AC-CRM-031 - Happy Path contact detail version
    Given ACT-03 has read access to an active contact
    When GET /api/v1/contacts/{contact_id} retrieves that contact
    Then HTTP 200 returns Contact and the current ETag
    And the ETag satisfies If-Match for a valid PATCH if the contact version remains current
```

### FR-CRM-004 — مدیریت برچسب‌های مخاطب

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P1`، `ACT-01` و `ACT-03` برای عملیات داخلی مجاز |
| API و جدول‌ها | رابط داخلی CRM در جدول زیر. `tags`، `contact_tags`، `contacts` و ثبت ممیزی مجاز |
| قواعد و خطاها | `BR-CRM-003`، `BR-CRM-014`. نتیجهٔ داخلی دامنه شامل اعتبارسنجی/عدم مجوز یا شمار اثر است. برای mutation برچسب هیچ کد HTTP/ERR تخصیص نیافته است. |
| edge | slug حذف نرم‌شده رزرو می‌ماند. جداسازی دوباره یا افزودن عضویت موجود نتیجهٔ صفر دارد. scope هویت عامل از زمینهٔ داخلی گرفته می‌شود. |

| عملیات داخلی | ورودی و نتیجه |
| --- | --- |
| `CreateTag` | `slug` و `label_fa`. ایجاد شناسهٔ UUIDv7 با slug canonical. درخواست retry هم‌محتوا نتیجهٔ همان tag را می‌دهد. slug یکسان با عنوان دیگر تعارض دامنه است. |
| `AttachTags` | یک یا چند جفت از `contact_id` و `tag_id`. کلیدهای تکراری همان ورودی ادغام می‌شوند. سطرهای فعال بررسی و به ترتیب پایدار `tag_id/contact_id` قفل می‌شوند. `INSERT ... ON CONFLICT (contact_id, tag_id) DO NOTHING` تعداد درج واقعی را می‌دهد. |
| `DetachTags` | همان جفت‌ها و اعتبارسنجی مرجع. `DELETE` فقط سطرهای موجود این جفت‌ها را حذف می‌کند و تعداد تغییر را می‌دهد. ممیزی با اثرهای واقعی در همان commit همراه است. |

برای رقابت حذف نرم tag و attach، هر دو مسیر ردیف tag را با ترتیب ثابت قفل می‌کنند. عضو ثبت‌شده در لحظهٔ حذف نرم دیگر در `has_tag` فعال نبوده و سابقهٔ کاربرد باقی می‌ماند. شمار بیشینهٔ bulk پیش‌فرض پیشنهادی ۵۰۰ جفت و قابل پیکربندی است. endpoint بیرونی برای این سه عملیات در `CRM-OQ-02` باقی می‌ماند.

```gherkin
Feature: Manage contact tags internally

  Scenario: AC-CRM-013 - Happy Path
    Given an authorized ACT-03 and two active contacts
    When CreateTag creates slug "vip-1405" and AttachTags attaches it to both contacts
    Then one tag and two contact_tags memberships are committed
    And each receives a reference to the same tag_id

  Scenario: AC-CRM-014 - Validation/Auth Failure
    Given a bulk attach refers to one active contact and one missing contact
    When the internal AttachTags operation validates all pairs
    Then the operation rejects the batch
    And no contact_tags membership is inserted

  Scenario: AC-CRM-015 - Edge/Concurrency
    Given two concurrent calls attach the same contact_id and tag_id
    When both transactions finish and the pair is then detached twice
    Then exactly one attachment and one detachment have a persisted effect
    And replay leaves no membership for that pair
```

### FR-CRM-005 — لغو و اعادهٔ رضایت بازاریابی

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، `ACT-01` یا `ACT-03` در Core و `ACT-05` از مرز دریافت تأییدشده |
| API و رابط داخلی | `POST /api/v1/contacts/{contact_id}/opt-out` در `SPEC-03`. فرمان داخلی `RecordConsentEvent` برای لغو دریافتی و اعادهٔ رضایت |
| جدول‌ها و قواعد | `contacts`، `consent_audit_logs`. `BR-CRM-015` تا `BR-CRM-018` |
| خطاها | wire در تماس ناموجود `404 ERR-CRM-005`، fingerprint متفاوت `409 ERR-SYS-002` و نقش نامجاز `403 ERR-AUTH-002`. اعادهٔ رضایت بدون شاهد در رابط داخلی رد می‌شود. |
| خروجی و edge | `200 ConsentReceipt` با `contact_id`، `consent_event_id`، `opt_out_marketing` و `opt_out_at`. idempotency اجباری. پرچم مستقل blacklist بدون دستکاری می‌ماند. |

`RecordConsentEvent` از زمینهٔ مورد اعتماد `contact_id`، `event_type`، `source`، هویت ثابت رخداد مبدأ، `occurred_at` و در منبع ADMIN عامل `actor_user_id` را دریافت می‌کند. شاهد رضایت صریح از منبع مورد اعتماد قبل از ثبت `OPT_IN` بررسی می‌شود. شاهد در سامانهٔ مبدأ با شناسهٔ رسید می‌ماند. Core فقط ستون‌های مصوب دفتر را می‌نویسد. خطای زمانِ آینده یا هویت منبع با دادهٔ نادرست در رابط داخلی برای بررسی‌پذیری رد می‌شود. رخداد دیررس هم‌زمان با قفل ردیف ارزیابی می‌شود. اثر جاری بر اساس ترتیب زمانی دفتر محقق شده و شرط تبلیغات بعدی از تماس جاری دوباره خوانده می‌شود. مرز OTP پرچم‌ها را نمی‌خواند. انتخاب ingress دریافت و ارائهٔ endpoint re-opt-in نیازمند قرارداد مستقل است.

```gherkin
Feature: Process marketing consent

  Scenario: AC-CRM-016 - Happy Path
    Given an active contact whose opt_out_marketing is false
    When ACT-03 sends POST /api/v1/contacts/{contact_id}/opt-out with an Idempotency-Key
    Then HTTP 200 returns opt_out_marketing true and a consent_event_id
    And one OPT_OUT is appended while OTP eligibility stays unaffected

  Scenario: AC-CRM-017 - Validation/Auth Failure
    Given ACT-02 has only CAMPAIGN_MANAGER
    When the opt-out endpoint is invoked
    Then HTTP 403 returns ERR-AUTH-002
    And no consent event or contact change is committed

  Scenario: AC-CRM-018 - Edge/Concurrency
    Given a trusted inbound message "لغو۱۱" maps to an active contact
    When the provider event is delivered twice and an older OPT_IN arrives later
    Then exactly one OPT_OUT is appended for that provider identity
    And the older event is audited without clearing opt_out_marketing

  Scenario: AC-CRM-019 - Happy Path explicit re-opt-in
    Given a previously opted-out contact whose telecom_blacklisted is true
    When the internal command records verified explicit consent at a later occurred_at
    Then one OPT_IN is appended and opt_out_marketing becomes false with opt_out_at null
    And telecom_blacklisted remains true and the OTP policy stays independent

  Scenario: AC-CRM-032 - Edge/Concurrency late opt-out after re-opt-in
    Given a verified OPT_IN is the effective consent event
    When a distinct trusted OPT_OUT arrives with an earlier occurred_at
    Then the earlier OPT_OUT is appended once for audit
    And opt_out_marketing remains false and opt_out_at remains null

  Scenario: AC-CRM-033 - Edge/Concurrency consent timestamp tie
    Given a trusted OPT_OUT is effective for an active contact
    When a verified OPT_IN with the same occurred_at arrives
    Then the OPT_IN is appended for audit while OPT_OUT remains effective
    And opt_out_marketing stays true and opt_out_at equals the shared occurred_at
```

### FR-CRM-006 — پیش‌نمایش زندهٔ بخش مخاطبان

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، `ACT-01`، `ACT-02` و `ACT-03` |
| API | `POST /api/v1/segments/preview`. POST فقط خواندنی با rate limit پیش‌نمایش طبق SPEC-03 |
| جدول‌ها و قواعد | `contacts`، `custom_attribute_definitions`، مراجع رفتاری مالک ماژول و در ارزیابی داخلی `contact_tags`. `BR-CRM-007`، `BR-CRM-010`، `BR-CRM-019`، `BR-CRM-020`، `BR-CRM-023` و `BR-CRM-024` |
| خطاها | `422 ERR-CRM-006` برای AST یا تعریف نامعتبر، `403 ERR-AUTH-002`، و وابستگی/پایان مهلت `503 ERR-SYS-010` |
| خروجی و edge | `200 SegmentPreview` با دقیقاً `matched_total`، `opted_out_excluded`، `known_blacklisted_count` و `reachable_estimate`. برای مجموعهٔ خالی همهٔ مقادیر صفرند. AST حداکثر عمق ۸ و ۱۰۰ گره دارد. |

`NFR-PERF-CRM-01` [ASSUMPTION - Pending Supervisor Confirmation] هدف `p95 <= 500 ms` از ورود HTTP معتبر تا شروع پاسخ، برای `ASM-01` شامل ۱۰۰٬۰۰۰ مخاطب و مجموعهٔ بازتولیدپذیر queryهای پایه، typed JSONB و رفتاری در `SPEC-06` است. سه اجرای متوالی با cache گرم و نرخ پیشنهادی `20/min` هر principal اندازه‌گیری می‌شوند. برای مقایسهٔ backend، زمان SQL و cache سرد جدا گزارش می‌شوند. مهلت پیشنهادی hard timeout دو ثانیه است. cancel context باید query را پایان دهد و خروجی شمار ناقص ممنوع است. سه نقض پیاپی معیار `ADR-002-R1` را برای بازبینی مطرح می‌کنند.

```gherkin
Feature: Preview a dynamic audience

  Scenario: AC-CRM-020 - Happy Path
    Given the valid AST matches 120 contacts including 10 opted out and 4 blacklisted among the remainder
    When ACT-02 posts the AST to /api/v1/segments/preview
    Then HTTP 200 returns matched_total 120 and opted_out_excluded 10
    And known_blacklisted_count is 4 and reachable_estimate is 106

  Scenario: AC-CRM-021 - Validation/Auth Failure
    Given an AST whose root-to-leaf depth is 9
    When ACT-02 submits the AST to the preview endpoint
    Then HTTP 422 returns ERR-CRM-006
    And no audience query runs

  Scenario: AC-CRM-022 - Edge/Concurrency
    Given one contact is both opted out and blacklisted in the preview transaction snapshot
    When a consent update runs while the preview counts the audience
    Then the contact contributes at most once to the exclusion buckets
    And the four counts are consistent with one transaction snapshot and segments remains unchanged
```

### FR-CRM-007 — ذخیره و نسخه‌گذاری بخش پویا

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، `ACT-01`، `ACT-02` و `ACT-03` |
| API | `POST /api/v1/segments`، `GET /api/v1/segments`، `PATCH /api/v1/segments/{segment_id}` |
| جدول‌ها و قواعد | `segments` و `custom_attribute_definitions`. `BR-CRM-010`، `BR-CRM-019`، `BR-CRM-021` و `BR-CRM-024` |
| خطاها | `422 ERR-CRM-006`، `404 ERR-CRM-007` در PATCH ناموجود، `412 ERR-SYS-004` در ETag قدیمی |
| خروجی و edge | POST `201 Segment` با کلید idempotency. GET `200 Page<Segment>` به ترتیب `(updated_at DESC, segment_id DESC)`. PATCH `200 Segment` با ETag. |

تغییر عنوان روی بخش تاریخی با حفظ AST مجاز است. ETag بخش از شناسه، نسخهٔ AST و `updated_at` مشتق می‌شود. قفل ردیف و timestamp افزایشی، دو ویرایش عنوان با ETag یکسان را نیز سریالی می‌کنند. تغییر AST یا تلاش اجرا، رجیستری فعلی و scope را بررسی می‌کند. در صورت غیرفعال شدن ویژگی، GET همان AST خواندنی تاریخی را می‌دهد و اجرای جدید تا اصلاح یا بازفعال‌سازی سازگار نامعتبر است. واجدشرایط‌بودن در زمان اجرا از نسخهٔ جدید تعریف نتیجه می‌شود. خود POST پیش‌نمایش به رکورد ذخیره‌شده متصل نیست. هر نویسندهٔ داخلی آمار، فقط آمار همان `segment_version` را با update شرطی می‌تواند منتشر کند.

```gherkin
Feature: Save and version a dynamic segment

  Scenario: AC-CRM-023 - Happy Path
    Given a valid Filter AST using active and filterable custom.loyalty_tier
    When ACT-02 creates a segment with an Idempotency-Key and edits its AST with the current ETag
    Then creation returns HTTP 201 with segment_version 1
    And the accepted PATCH returns HTTP 200 with segment_version 2 and null preview statistics

  Scenario: AC-CRM-024 - Validation/Auth Failure
    Given loyalty_tier is no longer active
    When a segment PATCH supplies a new AST referring to custom.loyalty_tier
    Then HTTP 422 returns ERR-CRM-006
    And GET /api/v1/segments continues to return the prior historical AST

  Scenario: AC-CRM-025 - Edge/Concurrency
    Given two AST editors share the ETag for segment_version 1
    When both send a different valid PATCH
    Then one returns HTTP 200 and the other HTTP 412 with ERR-SYS-004
    And no snapshot from segment_version 1 is rewritten
```

### FR-CRM-008 — رابط داخلی ساخت Audience Snapshot برای CMP

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، مصرف‌کنندهٔ داخلی `CMP` به نمایندگی `ACT-01` یا `ACT-02` طبق `API-CMP-05` |
| API و مالکیت | `POST /api/v1/campaigns/{campaign_id}/prepare-snapshot` مسیر موجود CMP است. CRM فرایند داخلی خواندن و تثبیت داده را در اختیار تراکنش CMP می‌گذارد. |
| جدول‌ها و قواعد | `segments`، `contacts`، `custom_attribute_definitions` و مراجع رفتاری. `campaigns/campaign_recipients` توسط CMP نوشته می‌شوند. `BR-CRM-007`، `BR-CRM-022` تا `BR-CRM-024` و `BR-CMP-201`. |
| خطاها | رابط داخلی failure نوع‌دار برمی‌گرداند و CRM از این مسیر RFC Problem تولید نمی‌کند. وضعیت نامجاز پذیرش فرمان در API خود CMP وفق `SPEC-03` با `409 ERR-CMP-003` پردازش می‌شود. خطای اجرای job بعد از پذیرش در وضعیت کمپین و ممیزی همان ماژول قابل مشاهده است. |
| خروجی و edge | دادهٔ نتیجهٔ قطعی و مرتب‌شدهٔ یک revision. نتیجهٔ ناتمام یا failure وارد audience آماده نمی‌شود. |

**درخواست داخلی.** هویت کمپین، نسخهٔ `snapshot_revision` مثبت، `segment_id` و `segment_version` قطعی، `snapshot_at` UTC منجمد، policy صریح blacklist مقتضی، و مجموعهٔ کلیدهای سفارشی مجاز برای تحلیل از manifest داخلی CMP دریافت می‌شوند. خواندن revision منطبق دارای AST معتبر و تعریف فعال شرط آغاز است. دو mode داخلی صریح، هشدار و حفظ مخاطب blacklist در گزینش یا حذف آن از گزینش هستند. CRM تصمیم سرپرست دربارهٔ انتخاب mode را از `CMP` دریافت می‌کند.

**نتیجه.** ترتیب `contact_id ASC` تحت نمای ثابت PostgreSQL است. هر رکورد `contact_id`، `phone_e164`، `telecom_blacklisted` و `profile_snapshot` تثبیت‌شده دارد. در mode هشدار، `telecom_blacklisted=true` مخاطب مشمول هشدار را برای CMP مشخص می‌کند. در mode حذف، چنین مخاطبی به مجموعهٔ گیرندگان وارد نمی‌شود. مقدار `known_blacklisted_count` در خلاصهٔ داخلی، پیش از اعمال mode و پس از حذف opt-out محاسبه می‌شود. `snapshot_recipient_count` شمار گیرندگان تحویلی پس از اعمال mode است. برای رندر همان تماس، دادهٔ مجاز نام‌ها و ویژگی‌های درج‌شونده در الگو نیز از همان نما با دسترسی محدود به CMP داده می‌شود و بخشی از profile snapshot تحلیلی نیست. صف و ثبت مالی در این رابط ایجاد نمی‌شوند. تصویر شامل `schema_version`، `province_id`، `city_id`، `gender`، `age_bucket` و `custom_attributes` است. ویژگی‌ها فقط از اشتراک کلیدهای مجاز درخواست با رجیستری فعال و قابل فیلتر انتخاب و با نوع واقعی JSON ذخیره می‌شوند. مقدار غایب omit می‌شود. جغرافیا و گروه سن نامعلوم `null` هستند. گروه‌های پیشنهادی برای `age_bucket` عبارت‌اند از `0-17`، `18-24`، `25-34`، `35-44`، `45-54`، `55-64` و `65+`. این طرح گروه‌بندی در `CRM-ASM-02` نیازمند تایید است.

```json
{
  "contact_id": "0193a7b0-1000-7000-8000-000000000002",
  "phone_e164": "+989120001234",
  "telecom_blacklisted": false,
  "profile_snapshot": {
    "schema_version": 1,
    "province_id": 8,
    "city_id": 801,
    "gender": "FEMALE",
    "age_bucket": "25-34",
    "custom_attributes": {
      "loyalty_tier": "GOLD"
    }
  }
}
```

**مرز تراکنش.** CMP قفل revision و تراکنش سازگار را نگه می‌دارد. CRM نتیجهٔ read را با همان تراکنش و زمان مرجع عودت می‌دهد. مجوز انتخاب و دادهٔ کامل recipient، از جمله قید یکتای `(campaign_id, contact_id)` در سمت مالک CMP اعمال می‌شوند. retry موفق همان revision نتیجهٔ ماندگار را بازمی‌گرداند و دوباره segment زنده را اجرا نمی‌کند. retry یک تراکنش rollback‌شده می‌تواند ارزیابی را دوباره آغاز کند، اما هیچ snapshot جزئی منتشر نمی‌شود. بعد از freeze، تغییر پروفایل یا ورود کلیک دیررس مجموعهٔ منجمد را تغییر نمی‌دهد. بررسی رضایت جاری پیش از استفادهٔ تبلیغاتی همچنان وظیفهٔ CMP است.

```gherkin
Feature: Freeze an audience for a campaign revision

  Scenario: AC-CRM-026 - Happy Path
    Given CMP has locked a valid campaign revision and an active matching contact
    When CRM materializes the requested segment version at the pinned snapshot_at
    Then the recipient contains contact_id, canonical phone_e164 and frozen profile_snapshot
    And a later edit of the contact does not change the persisted snapshot

  Scenario: AC-CRM-027 - Validation/Auth Failure
    Given a saved segment references a definition deactivated before snapshot evaluation
    When the internal materialization contract validates the current registry
    Then the job reports an invalid filter to CMP
    And no ready-for-approval revision or partial recipient set is committed

  Scenario: AC-CRM-028 - Edge/Concurrency
    Given campaign revision 4 already has a committed recipient set
    When two retries request materialization for that same revision after the segment is edited
    Then CMP reuses the committed result and returns the original recipients
    And no duplicate campaign_id and contact_id pair is persisted

  Scenario: AC-CRM-029 - Edge/Concurrency consent after freeze
    Given a contact is eligible at snapshot_at and later opts out before campaign usage
    When CMP checks current marketing suppression before using the frozen recipient
    Then the frozen audit representation remains readable and the contact is suppressed for marketing
    And OTP remains unaffected

  Scenario: AC-CRM-034 - Edge/Concurrency pinned blacklist policy
    Given a matching contact is blacklisted and has not opted out at snapshot_at
    When CMP materializes a revision with the warn-and-include policy
    Then the contact is included with telecom_blacklisted true and is counted in known_blacklisted_count
    And a separate revision evaluated on the same data with the exclusion policy omits the contact while retaining the same known_blacklisted_count
```


## 4. دستور زبان Filter AST و مرجع کامپایل PostgreSQL

### 4.1. نسخهٔ wire و شماتیک JSON

گره‌ها بسته و بدون اختلاط کلیدهای گروه، برگ یا predicate هستند. JSON Schema شکل گره را تضمین می‌کند. validator معنایی تطابق نوع فیلد، عملگر و literal، مجوز کمپین، شمار گره، عمق، یکتایی اعضای `IN` و فعال بودن کلید سفارشی را بررسی می‌کند. `ast_schema_version` روی envelope عمومی اختیاری با پیش‌فرض و تنها مقدار `1` است. در API ذخیره و پیش‌نمایش، ریشه دقیقاً `wireNode` است. `internalNode` صرفاً برای عملیات داخلی CRM و دسترسی مرتبط با tag تعریف شده و از parserِ wire قابل پذیرش نیست.

**AST-SCHEMA-V1**

```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$id": "urn:crm:filter-ast:v1",
  "$ref": "#/$defs/wireNode",
  "$defs": {
    "wireNode": {
      "oneOf": [
        {
          "$ref": "#/$defs/wireGroup"
        },
        {
          "$ref": "#/$defs/wireNot"
        },
        {
          "$ref": "#/$defs/scalar"
        },
        {
          "$ref": "#/$defs/membership"
        },
        {
          "$ref": "#/$defs/contains"
        },
        {
          "$ref": "#/$defs/exists"
        },
        {
          "$ref": "#/$defs/clickedCampaign"
        },
        {
          "$ref": "#/$defs/notSent"
        }
      ]
    },
    "wireGroup": {
      "type": "object",
      "additionalProperties": false,
      "required": [
        "op",
        "children"
      ],
      "properties": {
        "op": {
          "enum": [
            "AND",
            "OR"
          ]
        },
        "children": {
          "type": "array",
          "minItems": 1,
          "maxItems": 20,
          "items": {
            "$ref": "#/$defs/wireNode"
          }
        }
      }
    },
    "wireNot": {
      "type": "object",
      "additionalProperties": false,
      "required": [
        "op",
        "children"
      ],
      "properties": {
        "op": {
          "const": "NOT"
        },
        "children": {
          "type": "array",
          "minItems": 1,
          "maxItems": 1,
          "items": {
            "$ref": "#/$defs/wireNode"
          }
        }
      }
    },
    "scalar": {
      "type": "object",
      "additionalProperties": false,
      "required": [
        "field",
        "operator",
        "value"
      ],
      "properties": {
        "field": {
          "type": "string",
          "pattern": "^(gender|birth_date|birth_year|province_id|city_id|computed_age|custom\\.[a-z][a-z0-9_]{0,63})$"
        },
        "operator": {
          "enum": [
            "EQ",
            "NE",
            "GT",
            "GTE",
            "LT",
            "LTE"
          ]
        },
        "value": {
          "type": [
            "string",
            "number"
          ]
        }
      }
    },
    "membership": {
      "type": "object",
      "additionalProperties": false,
      "required": [
        "field",
        "operator",
        "value"
      ],
      "properties": {
        "field": {
          "type": "string",
          "pattern": "^(gender|birth_date|birth_year|province_id|city_id|computed_age|custom\\.[a-z][a-z0-9_]{0,63})$"
        },
        "operator": {
          "const": "IN"
        },
        "value": {
          "type": "array",
          "minItems": 1,
          "maxItems": 100,
          "items": {
            "type": [
              "string",
              "integer"
            ]
          }
        }
      }
    },
    "contains": {
      "type": "object",
      "additionalProperties": false,
      "required": [
        "field",
        "operator",
        "value"
      ],
      "properties": {
        "field": {
          "type": "string",
          "pattern": "^(gender|birth_date|birth_year|province_id|city_id|computed_age|custom\\.[a-z][a-z0-9_]{0,63})$"
        },
        "operator": {
          "const": "CONTAINS"
        },
        "value": {
          "type": "string"
        }
      }
    },
    "exists": {
      "type": "object",
      "additionalProperties": false,
      "required": [
        "field",
        "operator",
        "value"
      ],
      "properties": {
        "field": {
          "type": "string",
          "pattern": "^(gender|birth_date|birth_year|province_id|city_id|computed_age|custom\\.[a-z][a-z0-9_]{0,63})$"
        },
        "operator": {
          "const": "EXISTS"
        },
        "value": {
          "type": "boolean"
        }
      }
    },
    "clickedCampaign": {
      "type": "object",
      "additionalProperties": false,
      "required": [
        "predicate",
        "campaign_id"
      ],
      "properties": {
        "predicate": {
          "const": "clicked_campaign"
        },
        "campaign_id": {
          "type": "string",
          "pattern": "^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$"
        }
      }
    },
    "notSent": {
      "type": "object",
      "additionalProperties": false,
      "required": [
        "predicate",
        "days"
      ],
      "properties": {
        "predicate": {
          "const": "not_sent_sms_in_last_days"
        },
        "days": {
          "type": "integer",
          "minimum": 1,
          "maximum": 365
        }
      }
    },
    "internalNode": {
      "oneOf": [
        {
          "$ref": "#/$defs/internalGroup"
        },
        {
          "$ref": "#/$defs/internalNot"
        },
        {
          "$ref": "#/$defs/scalar"
        },
        {
          "$ref": "#/$defs/membership"
        },
        {
          "$ref": "#/$defs/contains"
        },
        {
          "$ref": "#/$defs/exists"
        },
        {
          "$ref": "#/$defs/clickedCampaign"
        },
        {
          "$ref": "#/$defs/notSent"
        },
        {
          "$ref": "#/$defs/hasTag"
        }
      ]
    },
    "internalGroup": {
      "type": "object",
      "additionalProperties": false,
      "required": [
        "op",
        "children"
      ],
      "properties": {
        "op": {
          "enum": [
            "AND",
            "OR"
          ]
        },
        "children": {
          "type": "array",
          "minItems": 1,
          "maxItems": 20,
          "items": {
            "$ref": "#/$defs/internalNode"
          }
        }
      }
    },
    "internalNot": {
      "type": "object",
      "additionalProperties": false,
      "required": [
        "op",
        "children"
      ],
      "properties": {
        "op": {
          "const": "NOT"
        },
        "children": {
          "type": "array",
          "minItems": 1,
          "maxItems": 1,
          "items": {
            "$ref": "#/$defs/internalNode"
          }
        }
      }
    },
    "hasTag": {
      "type": "object",
      "additionalProperties": false,
      "required": [
        "predicate",
        "slug"
      ],
      "properties": {
        "predicate": {
          "const": "has_tag"
        },
        "slug": {
          "type": "string",
          "pattern": "^[a-z0-9][a-z0-9_-]{0,63}$"
        }
      }
    }
  }
}
```

| نام عملیاتی در فرم یا دامنه | JSON معتبر v1 و دامنهٔ مقادیر |
| --- | --- |
| `eq`، `neq`، `in` | `EQ`، `NE` و `IN`. برای ref پایه `province_id/city_id` عدد صحیح معتبر، `gender` enum مصوب و کلید STRING/ENUM رجیستری رشته. `IN` حداکثر ۱۰۰ مقدار هم‌نوع در مجموعهٔ غیرخالی دارد. |
| `not_in` | میانبرِ پیش از serialization به `AND(EXISTS=true, NOT(IN))` روی همان فیلد. ارسال literal با نام `not_in` یا افزودن enum جدید به wire مجاز نیست. |
| `between` | میانبر محدودهٔ بسته به `AND(GTE, LTE)` با کران هم‌نوع و کران پایین ≤ بالا. |
| `gt`، `gte`، `lt`، `lte` | `GT/GTE/LT/LTE`. برای `birth_date`، `birth_year`، `computed_age` و سفارشی `NUMBER/DATE`. تاریخ میلادی واقعی با رشتهٔ کامل ISO و عدد دقیق JSON. |
| `contains` | `CONTAINS` برای عضویت دقیق یک رشته در `STRING_ARRAY`. حساسیت رشته مطابق مقایسهٔ واقعی ذخیره‌شده و بدون تبدیل wildcard است. |
| `exists` | `EXISTS` با `value` بولی برای presence. مقدار قوی و معتبر در برابر فقدان یا نامعتبر بودن موروثی بررسی می‌شود. `BOOLEAN` در v1 با این عملگر قابل آزمون حضور است. |
| `has_tag` | گره داخلی `{"predicate":"has_tag","slug":"vip-1405"}`. slug باید به tag فعال برسد. پذیرش آن در wire یا query GET مخاطبان نیاز به تصمیم `CRM-OQ-01` دارد. |
| `clicked_campaign` | `{"predicate":"clicked_campaign","campaign_id":"<UUIDv7>"}`. دست‌کم یک کلیک انسانی قابل انتساب به مخاطب از همان کمپین، با `clicked_at <= snapshot_at` در دادهٔ در دسترس. |
| `not_sent_sms_in_last_days` | `{"predicate":"not_sent_sms_in_last_days","days":7}`. `days` عدد صحیح `1..365`. نبود تلاش تبلیغاتی پذیرفته‌شده در فاصلهٔ غلتان `[snapshot_at - days × 24h, snapshot_at]`. |

استفادهٔ مستقیم از URI ثبت‌شدهٔ schema یا compiler داخلی باعث تغییر wire نمی‌شود. میانبرها قبل از اعمال سقف درخت و ارسال به HTTP گسترش می‌یابند. شکل‌های مختلط یا operator کوچک‌حرف برای درخواست wire، مثل `has_tag`، از مسیر validation با `ERR-CRM-006` رد می‌شوند. عبارات SQL در مقدار رشته فقط دادهٔ bindشده هستند و نحو فیلتر را تغییر نمی‌دهند.

**AST-WIRE-EXAMPLE**

```json
{
  "op": "AND",
  "children": [
    {
      "op": "OR",
      "children": [
        {
          "field": "gender",
          "operator": "EQ",
          "value": "FEMALE"
        },
        {
          "field": "custom.loyalty_tier",
          "operator": "NE",
          "value": "SILVER"
        },
        {
          "field": "province_id",
          "operator": "IN",
          "value": [
            8,
            9
          ]
        }
      ]
    },
    {
      "op": "NOT",
      "children": [
        {
          "field": "birth_date",
          "operator": "GT",
          "value": "2010-01-01"
        }
      ]
    },
    {
      "field": "computed_age",
      "operator": "GTE",
      "value": 25
    },
    {
      "field": "computed_age",
      "operator": "LT",
      "value": 65
    },
    {
      "field": "birth_year",
      "operator": "LTE",
      "value": 1999
    },
    {
      "field": "custom.interests",
      "operator": "CONTAINS",
      "value": "books"
    },
    {
      "field": "custom.sms_interest",
      "operator": "EXISTS",
      "value": true
    },
    {
      "predicate": "clicked_campaign",
      "campaign_id": "0193a7b0-1000-7000-8000-000000000004"
    },
    {
      "predicate": "not_sent_sms_in_last_days",
      "days": 7
    }
  ]
}
```

**AST-WIRE-EXPANSIONS** — عضو اول `not_in` و عضو دوم `between`. هر عضو یک AST مستقل است.

```json
[
  {
    "op": "AND",
    "children": [
      {
        "field": "city_id",
        "operator": "EXISTS",
        "value": true
      },
      {
        "op": "NOT",
        "children": [
          {
            "field": "city_id",
            "operator": "IN",
            "value": [
              801,
              802
            ]
          }
        ]
      }
    ]
  },
  {
    "op": "AND",
    "children": [
      {
        "field": "computed_age",
        "operator": "GTE",
        "value": 25
      },
      {
        "field": "computed_age",
        "operator": "LTE",
        "value": 40
      }
    ]
  }
]
```

**AST-INTERNAL-TAG-EXAMPLE**

```json
{
  "op": "AND",
  "children": [
    {
      "predicate": "has_tag",
      "slug": "vip-1405"
    },
    {
      "field": "gender",
      "operator": "EQ",
      "value": "FEMALE"
    }
  ]
}
```

### 4.2. معنای فقدان داده و جدول صحت

SQL سه‌ارزشی در لایهٔ مقایسه وجود دارد و هر برگ قبل از AND/OR/NOT به بولی تبدیل می‌شود. `SQL NULL`، کلید غایب، `JSON null` و مقدار قدیمی که با نوع ثبت‌شده سازگار نیست، مقدار قابل مقایسه ندارند. برگ مقایسه، از جمله `NE`، در فقدان داده false است. `NOT` بر نتیجهٔ بولی همین برگ اعمال می‌شود، پس `NOT(EQ)` در فقدان true است. `not_in` با نگهبان `EXISTS` این تفاوت را آگاهانه حفظ می‌کند.

| مقدار فیلد نسبت به X | EQ X | NE X | IN [X] | NOT(IN [X]) | not_in [X] | EXISTS true | EXISTS false |
| --- | --- | --- | --- | --- | --- | --- | --- |
| موجود و برابر | true | false | true | false | false | true | false |
| موجود و متفاوت | false | true | false | true | true | true | false |
| غایب، SQL NULL، JSON null یا ناسازگار | false | false | false | true | false | false | true |

AND و OR فرزندان بولی را ترکیب می‌کنند. هیچ UNKNOWN در نتیجهٔ ریشه باقی نمی‌ماند. در گزینش رفتاری، شمار رخدادها فقط بر دادهٔ معتبر موجود در پنجرهٔ نگهداری محاسبه می‌شود. استعلام خارج از دادهٔ قابل مشاهده، اثبات رخداد قدیمی یا اثبات عدم ارسال در دورهٔ خارج از نگهداری نیست. بازهٔ `days` که به پوشش تاییدشده نمی‌رسد برای preview نامعتبر است و در snapshot داخلی failure می‌دهد. `clicked_campaign` فقط دادهٔ قابل انتساب و موجود دفتر را می‌بیند و eligibility کمپین قدیمی پس از انقضای انتساب دوباره ارزیابی نمی‌شود.

### 4.3. ترجمهٔ نوع‌دار و امن

| برگ یا گره | ترجمهٔ مجاز |
| --- | --- |
| فیلد پایه | انتخاب ثابت از Map فیلد به SQL expression. مقادیر enum، ref، تاریخ و عدد با cast نوع ثابت placeholder مثل `$1::contact_gender` یا `$2::date`. `IN` با bind آرایه و `= ANY($n::type[])`. مقایسهٔ nullable با `COALESCE(test, false)`. |
| EQ و IN روی سفارشی | `custom_attributes @> $n::jsonb` با object تک‌کلیدی تولیدشده در Go. برای IN اجتماع شرط‌های کپسوله شده با OR و کنترل نوع. هویت مستقل رجیستری با کلید `$k::text` بررسی می‌شود. |
| NE و EXISTS | برای NE شرط اعتبار/حضور نوع‌دار را با نفی برابری ترکیب کنید. برای EXISTS true حضور معتبر و برای false مکمل همان شرط لازم است. `?` تنها presence ساختاری را با GIN می‌سنجد و باید null/type روی رکورد کنترل شود. |
| CONTAINS | object تک‌کلیدی با آرایهٔ تک‌رشته bind و containment `@>`. فقط تعریف STRING_ARRAY؛ دادهٔ موروثی با عضو غیررشته‌ای از شرط معتبر خارج می‌شود. |
| Range روی سفارشی | numeric با CASE و `jsonb_typeof`. date با اعتبارسنجی شکل ISO و تقویم میلادی در CASE، سپس مقایسهٔ lexicographic در `COLLATE "C"`. مرجع cast محافظ زیر برای PostgreSQL 16 است. |
| NOT/AND/OR | تنها fragmentهای ثابت با پرانتز صریح. leaf هر بار بولی کامل برمی‌گرداند. |
| computed_age | تاریخ محلی مرجع یک‌بار با `Asia/Tehran` به دست می‌آید و به‌صورت date bind می‌شود. CASE برای تاریخ کامل، اختلاف سال و کم کردن مقایسهٔ tuple ماه/روز، و در حالت سال تنها اختلاف سال را پیاده می‌کند. آینده یا دادهٔ غایب NULL تولید می‌کند که در برگ به false نگاشت می‌شود. |

GIN موجود `ix_contacts_attrs_active` روی `jsonb_ops` به شرط فعال و شرط‌های مثبت `@>` و `?` کمک می‌کند. بررسی نوع و شاخهٔ منفی به‌نفسه دسترسی indexable ایجاد نمی‌کنند. برای rangeهای پرتکرار، شاخص expression فقط طبق `ADR-002` و پس از تایید طرح واقعی افزوده می‌شود. شرط partial باید با SQL compiler منطبق باشد. دسترسی مستقیم یا کلید پویا با concatenation SQL مجاز نیست. نام ستون، operator و cast از enum داخلی کد تولید و تمام مقدارها با `pgx/v5` جداگانه bind می‌شوند. log فقط query shape و کد تشخیص را دارد. [مستند JSONB و GIN در PostgreSQL 16](https://www.postgresql.org/docs/16/datatype-json.html)

```sql
-- Bind: $1 = 'FEMALE', $2 = '{"loyalty_tier":"GOLD"}', $3 = 'loyalty_tier'
SELECT c.contact_id
FROM contacts AS c
WHERE c.deleted_at IS NULL
  AND c.gender = $1::contact_gender
  AND c.custom_attributes @> $2::jsonb
  AND COALESCE(jsonb_typeof(c.custom_attributes -> $3::text) = 'string', false);
```

```sql
-- Bind: $1 = registry key, $2 = exact numeric threshold.
SELECT c.contact_id
FROM contacts AS c
WHERE c.deleted_at IS NULL
  AND COALESCE(
    CASE WHEN jsonb_typeof(c.custom_attributes -> $1::text) = 'number'
         THEN (c.custom_attributes ->> $1::text)::numeric
    END >= $2::numeric,
    false
  );
```

برای DATE، ابتدا نوع `string` در JSONB و سپس شکل `^[0-9]{4}-(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])$` و سال غیرصفر بررسی می‌شود. در شاخهٔ بعدی CASE، `pg_input_is_valid(raw, 'date')` معتبر بودن روز تقویمی را کنترل می‌کند. مقدار خراب به `NULL` و نتیجهٔ مقایسهٔ آن به `false` نگاشت می‌شود. پشتیبانی soft error برای نوع `date` باید در آزمون PostgreSQL 16 با `2025-02-30` کنترل شود. در صورت نبود این قابلیت، guard از مقایسهٔ روز با حداکثر روز ماه و محاسبهٔ leap Gregorian در CASE استفاده می‌کند. متن معتبر ISO با `COLLATE "C"` مقایسه می‌شود. [بررسی اعتبار نوع داده در PostgreSQL 16](https://www.postgresql.org/docs/16/functions-info.html#FUNCTIONS-INFO-VALIDITY)

```sql
-- Internal tag selector, $1 = canonical slug
EXISTS (
  SELECT 1
  FROM contact_tags AS ct
  JOIN tags AS t ON t.tag_id = ct.tag_id
  WHERE ct.contact_id = c.contact_id AND t.slug = $1::varchar
    AND t.deleted_at IS NULL
)

-- clicked_campaign, $1 = authorized campaign_id, $2 = snapshot_at
EXISTS (
  SELECT 1
  FROM click_events AS ce
  WHERE ce.contact_id = c.contact_id AND ce.campaign_id = $1::uuid
    AND NOT ce.is_suspected_bot AND ce.clicked_at <= $2::timestamptz
)

-- not_sent_sms_in_last_days, $1 = first inclusive instant, $2 = snapshot_at
NOT EXISTS (
  SELECT 1
  FROM campaign_recipients AS cr
  JOIN sms_dispatch_attempts AS a
    ON a.campaign_recipient_id = cr.campaign_recipient_id
  WHERE cr.contact_id = c.contact_id AND a.traffic_type = 'CAMPAIGN'
    AND a.outcome = 'ACCEPTED' AND a.accepted_at BETWEEN $1::timestamptz AND $2::timestamptz
)
```

### 4.4. نمای شمارش

پیش‌نمایش، خواندن رجیستری، تعیین `snapshot_at` و query شمارش را با یک نمای سازگار و deadline یکسان انجام می‌دهد. برای مقایسه و شمارش، یک ردیف به‌ازای `contact_id` حفظ می‌شود. tag و رفتار با `EXISTS` فیلتر می‌شوند. `eligible` سیاست نهایی CMP است و برابر شمرده شدن در پیش‌نمایش به‌تنهایی مجوز ارسال نیست.

```sql
-- Replace the constant FALSE below with only the validated compiler boolean fragment.
WITH matched AS (
  SELECT c.contact_id, c.opt_out_marketing, c.telecom_blacklisted
  FROM contacts AS c
  WHERE c.deleted_at IS NULL AND (FALSE)
)
SELECT count(*) AS matched_total,
       count(*) FILTER (WHERE opt_out_marketing) AS opted_out_excluded,
       count(*) FILTER (WHERE NOT opt_out_marketing AND telecom_blacklisted) AS known_blacklisted_count,
       count(*) FILTER (WHERE NOT opt_out_marketing AND NOT telecom_blacklisted) AS reachable_estimate
FROM matched;
```


## 5. نمودارهای توالی

### 5.1. ایجاد و ویرایش مخاطب

```mermaid
sequenceDiagram
    participant operator as CRM operator
    participant api as Go Core API
    participant service as CRM contact service
    participant db as PostgreSQL
    operator->>api: Contact create or patch
    api->>api: Authenticate role and validate DTO
    api->>service: Normalize phone and Persian text
    service->>service: Validate canonical shape and birth fields
    service->>db: Begin transaction and resolve registry and geography
    alt Create with Idempotency-Key
        service->>db: Claim key and verify canonical fingerprint
        alt Prior matching operation
            db-->>service: Existing contact reference
        else New operation
            service->>db: Insert contact and audit atomically
        end
    else Patch with If-Match
        service->>db: Compare row_version and update contact and audit
    end
    alt Commit or verified replay
        db-->>api: Contact and current version
        api-->>operator: 201 or 200 with ETag
    else Conflict or validation failure
        db-->>api: Rollback or known version conflict
        api-->>operator: RFC problem response
    end
```

### 5.2. پیش‌نمایش بخش

```mermaid
sequenceDiagram
    participant operator as Campaign or CRM operator
    participant api as Go Core API
    participant compiler as Filter AST compiler
    participant db as PostgreSQL
    operator->>api: POST /api/v1/segments/preview
    api->>api: Check role and validate wire shape and limits
    api->>db: Open consistent read snapshot
    api->>compiler: Build typed AST using one reference instant
    compiler->>db: Read active definitions and approved references
    alt Invalid AST or unusable definition
        compiler-->>api: Validation failure
        api-->>operator: 422 ERR-CRM-006
    else Typed filter and allowed scope
        compiler->>db: Execute bound count query with deadline
        alt Query complete
            db-->>api: Four mutually consistent counts
            api-->>operator: 200 SegmentPreview
        else Dependency failure or timeout
            db-->>api: Cancel query
            api-->>operator: 503 ERR-SYS-010
        end
    end
```

### 5.3. لغو دریافت تبلیغات

```mermaid
sequenceDiagram
    participant operator as Authorized operator
    participant adapter as Verified opt-out ingress
    participant core as CRM consent service
    participant db as PostgreSQL
    participant cmp as Campaign caller
    participant otp as OTP gateway
    alt Admin request
        operator->>core: POST contact opt-out with Idempotency-Key
    else Trusted provider signal
        adapter->>core: Verified opt-out event and stable identity
    end
    core->>db: Lock contact and check event identity
    alt New event
        core->>db: Append event in the same transaction
        opt New event wins consent ordering
            core->>db: Update marketing suppression before commit
        end
    else Replayed event
        db-->>core: Return existing event reference
    end
    db-->>core: Committed consent result
    opt Admin request
        core-->>operator: 200 ConsentReceipt
    end
    par Marketing eligibility
        cmp->>db: Read current marketing suppression before usage
        db-->>cmp: Suppression state only for campaign
    and Independent OTP eligibility
        otp->>otp: Validate app and OTP policy without CRM lookup
    end
```

## 6. ماتریس ردیابی

| FR | BR اصلی | مرجع SPEC-03 یا سطح داخلی | خطای مرتبط | AC |
| --- | --- | --- | --- | --- |
| `FR-CRM-001` | `BR-CRM-008` تا `BR-CRM-011` | `API-CRM-01`، `API-CRM-02`، `API-CRM-03` | `ERR-CRM-001`، `ERR-CRM-002`، `ERR-CRM-003`، `ERR-SYS-004` | `AC-CRM-001` تا `AC-CRM-003` |
| `FR-CRM-002` | `BR-CRM-001` تا `BR-CRM-007`، `BR-CRM-009` تا `BR-CRM-011` | `API-CRM-04`، `API-CRM-07` | `ERR-CRM-003`، `ERR-CRM-004`، `ERR-CRM-005`، `ERR-SYS-002` تا `ERR-SYS-004`، `ERR-SYS-006` | `AC-CRM-004` تا `AC-CRM-008`، `AC-CRM-030` |
| `FR-CRM-003` | `BR-CRM-012` تا `BR-CRM-014` | `API-CRM-05`، `API-CRM-06` و فیلتر داخلی tag | `ERR-CRM-003`، `ERR-CRM-005`، `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002` | `AC-CRM-009` تا `AC-CRM-012`، `AC-CRM-031` |
| `FR-CRM-004` | `BR-CRM-003`، `BR-CRM-014` | `CreateTag`، `AttachTags`، `DetachTags`، سطح داخلی | نتیجهٔ دامنه در سرویس داخلی | `AC-CRM-013` تا `AC-CRM-015` |
| `FR-CRM-005` | `BR-CRM-015` تا `BR-CRM-018` | `API-CRM-08` و `RecordConsentEvent` داخلی | `ERR-CRM-005`، `ERR-AUTH-002`، `ERR-SYS-002` در مسیر HTTP مصوب | `AC-CRM-016` تا `AC-CRM-019`، `AC-CRM-032`، `AC-CRM-033` |
| `FR-CRM-006` | `BR-CRM-007`، `BR-CRM-010`، `BR-CRM-019`، `BR-CRM-020`، `BR-CRM-023`، `BR-CRM-024` | `API-CRM-09` | `ERR-CRM-006`، `ERR-SYS-010`، `ERR-AUTH-002` | `AC-CRM-020` تا `AC-CRM-022` |
| `FR-CRM-007` | `BR-CRM-010`، `BR-CRM-019`، `BR-CRM-021`، `BR-CRM-024` | `API-CRM-10`، `API-CRM-11`، `API-CRM-12` | `ERR-CRM-006`، `ERR-CRM-007`، `ERR-SYS-004` | `AC-CRM-023` تا `AC-CRM-025` |
| `FR-CRM-008` | `BR-CRM-007`، `BR-CRM-022` تا `BR-CRM-024` | `API-CMP-05` برای پذیرش و سرویس داخلی برای اجرای snapshot | `ERR-CMP-003` در مرز CMP، `ERR-CRM-006` فقط در پیش‌اعتبارسنجی HTTP خود CRM | `AC-CRM-026` تا `AC-CRM-029`، `AC-CRM-034` |

## 7. فرض‌ها و پرسش‌های باز

| ID | موضوع |
| --- | --- |
| `CRM-ASM-01` | [ASSUMPTION - Pending Supervisor Confirmation] هدف ۵۰۰ میلی‌ثانیه، hard timeout پیشنهادی دو ثانیه و محیط آزمون در `NFR-PERF-CRM-01` مبنای سنجش‌اند. |
| `CRM-ASM-02` | [ASSUMPTION - Pending Supervisor Confirmation] مرزهای `age_bucket` و سقف پیشنهادی ۵۰۰ جفت در bulk tag و تنظیمات parser ورودی داخلی قبل از پیاده‌سازی عملیاتی تایید شوند. |
| `CRM-OQ-01` | `SPEC-03` عملگرهای wire بزرگ‌حرف دارد و predicate `has_tag` را در wire v1 تعریف نکرده است. `neq` با `NE` و `between/not_in` با گسترش AST ارائه می‌شوند. tag داخلی پوشش دارد. توسعهٔ HTTP، فیلتر tag در GET مخاطبان و مقدارهای مقایسه‌ای BOOLEAN به قرارداد مصوب بعدی نیاز دارند. `age` در REST رد می‌شود و تبدیل سن فقط در ورودی داخلی با زمان مرجع انجام می‌شود. |
| `CRM-OQ-02` | endpointهای مدیریت tag، re-opt-in و مسیر شبکهٔ دریافت معتبر `لغو11` در `SPEC-03` تعریف نشده‌اند. قواعد رفتاری و رابط داخلی در این سند کامل‌اند. احراز منبع اپراتور و شواهد رضایت پیش از فعال‌سازی ورودی بیرونی باید تایید شوند. |
| `CRM-OQ-03` | تشخیص blacklist در preview محافظه‌کارانه است. mode نهایی snapshot، پاک‌کردن سیگنال اپراتور و تصمیم ریسک ارسال بر عهدهٔ مالک سیاست CMP/SMS باقی می‌مانند. اثبات دسترس‌پذیری تقویم جلالی، رفتار cast PostgreSQL و پوشش تاریخچهٔ سیگنال در محیط آزمون `SPEC-06` انجام می‌شود. |

## الحاقیهٔ [ADR-008](../adrs/ADR-008-multi-business-domains-and-matomo.md)

شناسهٔ یکتای موبایل در `contacts` حفظ می‌شود. در `API-CRM-08` نبود `business_id` لغو سراسری است. در حضور شناسه، فقط `contact_business_consents` همان نشان و `consent_audit_logs` در یک تراکنش ثبت می‌شوند. رسید دامنهٔ تغییر را برمی‌گرداند. در پیش‌نمایش، نبود رکورد محلی معادل false است. منع سراسری یا محلی تبلیغ را متوقف می‌کند. `telecom_blacklisted` سراسری و مستقل است. برای `INV-001`، OTP به رضایت بازاریابی وابسته نیست.
