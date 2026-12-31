# 02 — مدل داده، ذخیره‌سازی و چرخهٔ وضعیت

## 1. فراداده و قرارداد ذخیره‌سازی

| فیلد | مقدار |
| --- | --- |
| Document ID | `SPEC-02` |
| Version | `1.0.0` |
| Status | `Draft` |
| شمار اشیای مدل | `36` جدول منطقی، `2` نمای خواندنی، `109` دستور شاخص الزامی. پارتیشن نمونه، شاخص ضمنی قیدها و شاخص expression نمونه در این شمار نیستند. |
| دامنه | `CRM`، `CMP`، `SMS`، `OTP`، `LNK`، `OCR` و `SYS` |
| مبنا | [SPEC-00](00-system-overview-and-glossary.md)، [SPEC-01](01-hld-architecture-and-adrs.md)، [ADR-002](../adrs/ADR-002-primary-database-and-custom-attributes.md)، [ADR-004](../adrs/ADR-004-iranian-sms-provider-adapter-and-failover.md)، [ADR-005](../adrs/ADR-005-click-attribution-and-analytics-stack.md)، [ADR-006](../adrs/ADR-006-onprem-ocr-printed-table-pipeline.md)، [ADR-007](../adrs/ADR-007-deployment-and-shortlink-edge-topology.md) |

- `DM-001` پایگاه داده `PostgreSQL 16+` بر روی میزبان اشتراکی تک‌نمونه‌ای `postgress` (`192.168.1.27`) مستقر است و هر دو پایگاه منطقی `smshub_dev` و `smshub_prod` را در همان نمونهٔ موجود (در کنار سایر برنامه‌های سازمانی، بدون کلاستر یا پورت ثانویهٔ `5433` و بدون کانتینر محلی در `SMS-hub` یا macOS) میزبانی می‌کند. دسترسی Go از میزبان برنامهٔ `SMS-hub` (`192.168.1.28`) با `pgx/v5` و `sqlc` است. شناسه‌های زمان‌مند در برنامه با UUIDv7 تولید و به نوع `UUID` bind می‌شوند. شمارهٔ نسخهٔ UUID در لایهٔ ورودی کنترل می‌شود. مقدار `—` در ستون Default یعنی بدون default در DB. نوع سفارشی `phone_e164_t` از `TEXT COLLATE "C"` با `CHECK (VALUE ~ '^\+989[0-9]{9}$')` ساخته می‌شود. ارقام فارسی/عربی، جداکننده و نویسه‌های نامرئی شماره پیش از بررسی تبدیل یا حذف می‌شوند. تبدیل قالب ارائه‌دهنده فقط در آداپتور است. [توابع UUID در PostgreSQL 16](https://www.postgresql.org/docs/16/functions-uuid.html)
- `DM-002` همهٔ لحظه‌ها `TIMESTAMPTZ` و نشست‌ها `UTC` هستند. فیلدهای `TIME` بدون offset فقط ساعت محلی سیاست تبلیغاتی‌اند. زمان‌بندی و نمایش با `Asia/Tehran` است. ساعت سکوت از شروع به‌صورت شامل تا پایان غیرشامل اعمال می‌شود و از نیمه‌شب می‌گذرد. شروع برابر پایان نامعتبر است. تاریخ تولد `DATE` میلادی و `birth_year` سال میلادی یا برآورد تبدیل‌شده است. سن در تاریخ مرجع محاسبه می‌شود.
- `DM-003` مبلغ با `BIGINT` به `IRR` نگهداری می‌شود. جمع یا ضرب در محاسبه با کنترل سرریز انجام می‌شود. شمار قطعه از متن نهایی محاسبه می‌شود. حدود `GSM7` برابر `160/153` سپتت با دو سپتت برای نویسهٔ افزونه و حدود `UCS2` برابر `70/67` واحد کد UTF-16 هستند. قطعه‌بندی توالی افزونه و زوج جانشین را سالم نگه می‌دارد. وجود نویسهٔ خارج از GSM-7 مانند فارسی یا `ZWNJ` در متن، `UCS2` را انتخاب می‌کند.
- `DM-004` `PK` و `FK` در جدول‌ها اجباری‌اند. `FK` بدون فهرست ستون به کلید اصلی اشاره می‌کند و حذف یا تغییر مرجع به‌طور پیش‌فرض `NO ACTION` است. `PK` و `UNIQUE` شاخص خود را می‌سازند. نمونهٔ SQL هر جدول شاخص‌ها و قیود مرکب افزوده را مشخص می‌کند. نوع‌های enum با `CREATE TYPE ... AS ENUM` و فهرست مقادیر جدول این بخش تعریف می‌شوند. قیود چندجدولی که کلید خارجی پوشش نمی‌دهد، در تراکنش نویسندهٔ مجاز همراه بررسی نسخه و قفل ردیف اعمال می‌شوند. اثر update شرطیِ بدون ردیف، شکست رقابت یا بازپخش بدون اثر است.
- `DM-005` نوسازی وضعیت با SQL پارامتری و صف با outbox تراکنشی انجام می‌شود. ستون‌های دارای `DEFAULT now()` زمان ایجاد یا آخرین تغییر اولیه دارند. نویسنده در update، `updated_at` و شمارهٔ نسخه را در همان تراکنش تغییر می‌دهد. جداسازی درون نمونهٔ واحد `postgress` منحصراً از طریق پایگاه‌های منطقی و نقش‌های کم‌دسترسی مجزای هر محیط (`smshub_dev_app`، `smshub_dev_migrator`، `smshub_dev_edge_ro` برای `smshub_dev` و `smshub_prod_app`، `smshub_prod_migrator`، `smshub_prod_edge_ro` برای `smshub_prod`)، اعمال `REVOKE CONNECT ON DATABASE smshub_prod FROM PUBLIC` و `REVOKE ALL ON SCHEMA public FROM PUBLIC` فقط روی پایگاه‌های `sms-hub`، و تعیین `CONNECTION LIMIT` و `statement_timeout` در سطح هر نقش اعمال می‌شود تا `smshub_dev` یا گزارش‌های تحلیلی نتوانند اتصالات `smshub_prod` و برنامه‌های هم‌میزبان را مصرف کنند. هیچ تغییر در `postgresql.conf`، `pg_hba.conf`، فایروال میزبان یا تنظیمات سراسری کلاستر مجاز نیست. حساب‌های کاربردی برای CRM، OTP، Bulk، DLR، OCR و Edge به ستون یا query لازم محدودند. نقش برنامه در `consent_audit_logs`، `audit_logs` و `sms_cost_ledger` فقط `INSERT` و خواندن مجاز دارد. `UPDATE/DELETE/TRUNCATE` برای این نقش‌ها لغو و با آزمون نقش کنترل می‌شوند. دسترسی purge یا detach فقط به نقش نگهداری/مهاجرت مستقل (`smshub_*_migrator`) داده می‌شود.
- `DM-006` دادهٔ PostgreSQL، شاخص، WAL، snapshot، backup منطقی (`smshub_prod`) و MinIO روی رسانهٔ رمزگذاری‌شده با کلید سازمانی قرار می‌گیرند. انتقال داخلی از `SMS-hub` به `postgress` با پارامتر `SSL/TLS` سمت کلاینت سازگار با تنظیمات موجود `postgress` انجام می‌شود. کپی‌کردن PII واقعی از `smshub_prod` به `smshub_dev` اکیداً ممنوع است و عامل‌های اجرایی صرفاً مجاز به اتصال به `smshub_dev` هستند. برای حفظ regex دقیق، یکتایی و GIN، بعضی فیلدهای PII به‌صورت قابل پردازش در حافظه و SQL نقش مجاز هستند. دسترسی به مقدار و export آن‌ها ثبت می‌شود. مقادیر raw در log، trace، DLQ، پیام outbox یا analytics مجاز نیستند. برای شماره فقط ماسک مانند `+989******12` یا شناسهٔ رخداد به‌کار می‌رود. شماره، متن، نام و شناسه‌های پروفایل از payload پایین‌دست حذف می‌شوند.

| PII Class | رفتار |
| --- | --- |
| `E0` | دادهٔ مسیریابی مجاز در نمای لبه. `short_code` تصادفی و فاقد معنی پروفایل است و با وجود عمومی‌بودن مسیر، در لاگ عمومی ماسک می‌شود. |
| `I0` | دادهٔ داخلی غیرشخصی. لاگ فقط کدهای مجاز و سنجه‌های عملیاتی. |
| `P1` | شناسه یا اثر انگشت پیوندپذیر داخلی. عدم خروج از مرز مربوط و لاگ فقط شناسهٔ گردش مستقل. |
| `P2` | PII مستقیم یا محتوای حاوی آن. رمزگذاری در محل، TLS، دسترسی مجاز و عدم نمایش خام در لاگ. |
| `S1` | راز یا مشتق آن. PostgreSQL فقط مرجع راز یا digest کلیددار دارد. پارامتر خوانای OTP فقط هنگام ارسال در حافظهٔ فرایند قرار دارد و پوشش رمز‌شدهٔ کوتاه‌عمر فقط در Redis OTP غیرپایدار نگهداری می‌شود. |

### نوع‌های نام‌دار

| PostgreSQL type | Enum values |
| --- | --- |
| `contact_gender` | `MALE`، `FEMALE`، `OTHER`، `UNKNOWN` |
| `contact_source` | `MANUAL`، `CSV_IMPORT`، `IMAGE_OCR`، `API` |
| `attribute_type` | `STRING`، `NUMBER`، `BOOLEAN`، `DATE`، `ENUM`، `STRING_ARRAY` |
| `campaign_status` | `DRAFT`، `SCHEDULED`، `PREPARING_SNAPSHOT`، `READY_FOR_APPROVAL`، `RUNNING`، `PAUSED`، `COMPLETED`، `CANCELLED`، `FAILED` |
| `sms_delivery_status` | `QUEUED`، `DISPATCHING`، `ACCEPTED_BY_PROVIDER`، `DELIVERED`، `FAILED_BLACKLIST`، `FAILED_INVALID_NUMBER`، `FAILED_OPERATOR`، `FAILED_PROVIDER`، `EXPIRED` |
| `otp_dispatch_status` | `QUEUED`، `DISPATCHING`، `FAILOVER_ATTEMPTING`، `AMBIGUOUS_PENDING_DLR`، `ACCEPTED_BY_PROVIDER`، `FAILED`، `EXPIRED` |
| `sms_line_type` | `PROMOTIONAL`، `SERVICE_PATTERN` |
| `traffic_type` | `CAMPAIGN`، `OTP` |
| `sms_encoding` | `GSM7`، `UCS2` |
| `otp_timeout_policy` | `FAILOVER_ON_AMBIGUOUS_TIMEOUT`، `HOLD_ON_AMBIGUOUS_TIMEOUT` |
| `sms_attempt_outcome` | `IN_FLIGHT`، `NOT_ACCEPTED`، `AMBIGUOUS`، `ACCEPTED` |
| `cost_entry_type` | `ESTIMATE`، `RECONCILIATION_ADJUSTMENT`، `REFUND` |
| `ocr_batch_status` | `UPLOADED`، `PREPROCESSING`، `EXTRACTING`، `READY_FOR_REVIEW`، `COMMITTING`، `COMPLETED`، `FAILED`، `CANCELLED` |
| `ocr_merge_policy` | `SKIP_EXISTING`، `FILL_EMPTY_ONLY`، `OVERWRITE_WITH_NEW` |
| `ocr_row_classification` | `NEW`، `IN_BATCH_DUPLICATE`، `EXACT_DUPLICATE`، `CONFLICT_UPDATE`، `INVALID` |

### مبنای برآورد حجم

`DM-ASM-01` [ASSUMPTION - Pending Supervisor Confirmation] برآورد سال اول از `100,000` مخاطب اولیهٔ `ASM-01` به `150,000` مخاطب می‌رسد. `120` کمپین با میانگین `10,000` گیرنده، `1.2M` گیرنده و حداکثر همین تعداد پیوند می‌سازند. ظرفیت اوج یک تصویر ثابت همان `25,000` گیرندهٔ `ASM-02` است. برآورد `600,000` کلیک خام، `3.65M` dispatch از میانگین `10,000 OTP/day`، حدود `1%` تلاش ثانویه و تا `13M` رویداد DLR برای برنامه‌ریزی فضا استفاده می‌شوند. `ASM-03` و `ASM-04` بار لحظه‌ای آزمون هستند. برآورد OCR بر `1,200` دسته، `12,000` تصویر و `40` ردیف به‌ازای تصویر استوار است. MB هر جدول حاصل ضرب شمار سطر سالانه در بایت متوسط قراردادی و تقسیم بر `1,000,000` است. شاخص، WAL، نسخهٔ پشتیبان، تصویر و افزایش ناشی از MVCC خارج از برآورد heap هستند. حجم واقعی با `pg_total_relation_size` در آزمون اندازه‌گیری می‌شود.

## 2. نمودارهای رابطهٔ موجودیت

### CRM، کمپین و انتساب کلیک

```mermaid
erDiagram
    iran_provinces ||--o{ iran_cities : contains
    iran_provinces o|--o{ contacts : identifies_province
    iran_cities o|--o{ contacts : identifies_city
    contacts ||--o{ contact_tags : assigned
    tags ||--o{ contact_tags : labels
    custom_attribute_definitions }o..o{ contacts : validates_json
    custom_attribute_definitions }o..o{ segments : validates_filter
    contacts ||--o{ consent_audit_logs : records
    admin_users o|--o{ consent_audit_logs : acts
    admin_users ||--o{ segments : creates
    segments ||--o{ campaigns : targets
    sms_sender_lines o|--o{ campaigns : selects
    admin_users ||--o{ campaigns : creates
    admin_users o|--o{ campaigns : approves
    campaigns ||--o{ campaign_recipients : freezes
    contacts ||--o{ campaign_recipients : receives
    provider_tariffs ||--o{ campaign_recipients : estimates
    campaign_recipients ||--o| short_links : reserves
    short_links ||--o{ click_events : attributes
    first_party_tracking_domains o|..o{ short_links : authorizes_token
    short_links ||..o| edge_short_links : projects
    edge_short_links ||..o| v_edge_short_links : exposes
    event_dedup_keys ||--o| click_events : deduplicates
```

### ارسال، دفتر هزینه، OCR و حسابرسی

```mermaid
erDiagram
    sms_providers ||--o{ sms_sender_lines : supplies
    sms_providers ||--o{ provider_tariffs : prices
    sms_sender_lines ||--o{ otp_templates : authorizes
    otp_client_apps ||--o{ otp_dispatch_keys : admits
    otp_dispatch_keys ||--o| otp_dispatches : stores_details
    otp_templates ||--o{ otp_dispatches : selects_primary
    otp_dispatch_keys o|--o{ sms_dispatch_attempts : tracks_otp
    campaign_recipients o|--o{ sms_dispatch_attempts : tracks_campaign
    sms_sender_lines ||--o{ sms_dispatch_attempts : routes
    otp_templates o|--o{ sms_dispatch_attempts : selects_pattern
    provider_tariffs ||--o{ sms_dispatch_attempts : quotes
    sms_dispatch_attempts o|--o{ sms_dlr_events : reconciles
    sms_dispatch_attempts ||--o{ sms_cost_ledger : charges
    event_dedup_keys ||--o| sms_dlr_events : deduplicates_dlr
    event_dedup_keys ||--o| sms_cost_ledger : deduplicates_cost
    otp_dispatch_keys ||..o{ message_outbox : publishes
    campaign_recipients ||..o{ message_outbox : publishes
    click_events ||..o{ message_outbox : forwards
    import_source_images ||..o{ message_outbox : queues
    ocr_table_templates ||--o{ import_batches : fixes_layout
    admin_users ||--o{ import_batches : uploads
    admin_users o|--o{ import_batches : commits
    import_batches ||--o{ import_source_images : owns
    import_source_images ||--o{ staged_contacts : yields
    admin_users o|--o{ staged_contacts : reviews
    contacts o|--o{ staged_contacts : matches
    import_batches o|..o{ contacts : records_source
    admin_users o|--o{ audit_logs : acts
```

خط چین، رابطهٔ اعتبارسنجی‌شده، ارجاع outbox یا انتشار از هسته به نمای خواندنی لبه را نشان می‌دهد. FKهای پارتیشن‌دار به کلیدهای مستقل از چرخهٔ حذف داده اشاره می‌کنند. جداول میانجی برای جلوگیری از ثبت دوباره، حفظ دو تلاش صورتحساب‌پذیر OTP و پاک‌کردن PII با حفظ سند مالی تعریف شده‌اند.

## 3. شِمای جدول‌ها و شاخص‌ها

کلیدهای ترکیبی از چپ به راست به همان ترتیب نوشته‌شده ارجاع می‌گیرند. نوع enum در ستون Type به نام جدول نوع‌های نام‌دار اشاره دارد. `N` یعنی `NOT NULL` و `Y` یعنی nullable. مقدار JSON یا شرط‌های ورودی پیچیده در کنار جدول با نگهبان تراکنشی مشخص شده است.

### 3.1. CRM و بخش‌بندی

#### `iran_provinces`

ذخیره‌سازی مرجع جغرافیا در پایگاه تراکنشی. حجم ۱۲ماهه `31` سطر، حدود `0.006 MB` heap. نگهداری مرجع نسخه‌دار، غیرفعال‌سازی و نگهداری کلید تاریخی.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `province_id` | `SMALLINT` | `N` | — | PK, > 0 | `I0` | شناسهٔ پایدار کاتالوگ |
| `province_code` | `VARCHAR(16)` | `N` | — | UNIQUE، ASCII | `I0` | کد مرجع |
| `name_fa` | `VARCHAR(120)` | `N` | — | نام نرمال و غیرخالی | `I0` | برچسب فارسی |
| `is_active` | `BOOLEAN` | `N` | `true` | — | `I0` | واجد انتخاب در ورودی |
| `reference_version` | `TEXT` | `N` | — | غیرخالی | `I0` | نسخهٔ مجموعهٔ مرکزی |

```sql
CREATE UNIQUE INDEX ux_iran_provinces_code ON iran_provinces (province_code);
```

#### `iran_cities`

ذخیره‌سازی مرجع شهر متصل به استان. حجم ۱۲ماهه `1,500` سطر، حدود `0.336 MB` heap. نگهداری مانند استان و با حفظ جفت تاریخی.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `city_id` | `INTEGER` | `N` | — | PK, > 0 | `I0` | شناسهٔ شهر |
| `province_id` | `SMALLINT` | `N` | — | FK iran_provinces | `I0` | استان مالک |
| `city_code` | `VARCHAR(16)` | `N` | — | UNIQUE، ASCII | `I0` | کد مرجع |
| `name_fa` | `VARCHAR(120)` | `N` | — | غیرخالی و نرمال | `I0` | نام شهر |
| `aliases_fa` | `TEXT[]` | `N` | `'{}'` | بدون NULL و تکرار | `I0` | صورت‌های معتبر مرجع |
| `is_active` | `BOOLEAN` | `N` | `true` | — | `I0` | واجد انتخاب در ورودی |
| `reference_version` | `TEXT` | `N` | — | غیرخالی | `I0` | نسخهٔ مجموعهٔ مرکزی |

```sql
CREATE UNIQUE INDEX ux_iran_cities_code ON iran_cities (city_code);
CREATE UNIQUE INDEX ux_iran_cities_province_city ON iran_cities (province_id, city_id);
CREATE INDEX ix_iran_cities_province_name ON iran_cities (province_id, name_fa) WHERE is_active;
```

#### `contacts`

ذخیره‌سازی مرجع یکتای `Contact`. حجم ۱۲ماهه `150,000` سطر، حدود `134.4 MB` heap. نگهداری `RET-CRM`، حذف نرم و پوشاندن داده طبق ماتریس.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `contact_id` | `UUID` | `N` | — | PK، UUIDv7 | `P1` | شناسهٔ داخلی |
| `phone_e164` | `phone_e164_t` | `N` | — | UNIQUE، ^\+989[0-9]{9}$ | `P2` | هویت داخلی و یکتایی شامل حذف نرم |
| `first_name` | `VARCHAR(100)` | `Y` | — | trim و غیرخالی در صورت وجود | `P2` | نام |
| `last_name` | `VARCHAR(100)` | `Y` | — | trim و غیرخالی در صورت وجود | `P2` | نام خانوادگی |
| `gender` | `contact_gender` | `N` | `UNKNOWN` | enum | `P2` | ویژگی جمعیت‌شناختی |
| `birth_date` | `DATE` | `Y` | — | تاریخ معتبر و بدون زمان در آینده | `P2` | تاریخ میلادی |
| `birth_year` | `SMALLINT` | `Y` | — | 1..9999، همسان با سال birth_date در صورت وجود هر دو | `P2` | سال ثبت‌شده یا تخمینی |
| `age_recorded_at` | `TIMESTAMPTZ` | `Y` | — | مستلزم birth_year و birth_date تهی | `P2` | زمان مشاهده برای برآورد سال |
| `province_id` | `SMALLINT` | `Y` | — | FK iran_provinces | `P2` | استان |
| `city_id` | `INTEGER` | `Y` | — | اگر پر است province_id پر و FK مرکب معتبر | `P2` | شهر |
| `opt_out_marketing` | `BOOLEAN` | `N` | `false` | سازگار با opt_out_at | `P2` | وضعیت جاری منع ارسال |
| `opt_out_at` | `TIMESTAMPTZ` | `Y` | — | فقط در وضعیت opt_out_marketing=true | `P2` | آخرین آغاز لغو دریافت جاری |
| `telecom_blacklisted` | `BOOLEAN` | `N` | `false` | سازگار با telecom_blacklisted_at | `P2` | سیگنال مستقل اپراتور |
| `telecom_blacklisted_at` | `TIMESTAMPTZ` | `Y` | — | فقط در وضعیت telecom_blacklisted=true | `P2` | زمان سیگنال معتبر |
| `source_type` | `contact_source` | `N` | — | IMAGE_OCR مستلزم منشأ دستهٔ معتبر | `I0` | نوع ورود |
| `source_batch_id` | `UUID` | `Y` | — | در IMAGE_OCR شناسهٔ دستهٔ تکمیل‌شده | `P1` | نوع مرجع با source_type تعیین می‌شود |
| `custom_attributes` | `JSONB` | `N` | `'{}'::jsonb` | شیء، رجیستری نوع‌دار | `P2` | ویژگی‌های جاری |
| `row_version` | `BIGINT` | `N` | `1` | > 0 | `I0` | کنترل هم‌زمانی |
| `created_at` | `TIMESTAMPTZ` | `N` | `now()` | تغییرناپذیر | `I0` | ایجاد |
| `updated_at` | `TIMESTAMPTZ` | `N` | `now()` | >= created_at | `I0` | آخرین ویرایش |
| `deleted_at` | `TIMESTAMPTZ` | `Y` | — | >= created_at | `P1` | حذف نرم |

```sql
CREATE UNIQUE INDEX ux_contacts_phone_e164 ON contacts (phone_e164);
ALTER TABLE contacts ADD CONSTRAINT fk_contacts_city FOREIGN KEY (province_id, city_id) REFERENCES iran_cities (province_id, city_id);
ALTER TABLE contacts ADD CONSTRAINT ck_contacts_city_scope CHECK (city_id IS NULL OR province_id IS NOT NULL);
ALTER TABLE contacts ADD CONSTRAINT ck_contacts_flags CHECK (opt_out_marketing = (opt_out_at IS NOT NULL) AND telecom_blacklisted = (telecom_blacklisted_at IS NOT NULL));
CREATE INDEX ix_contacts_name_active ON contacts (last_name, first_name) WHERE deleted_at IS NULL;
CREATE INDEX ix_contacts_city_gender_active ON contacts (city_id, gender, contact_id) WHERE deleted_at IS NULL;
CREATE INDEX ix_contacts_province_active ON contacts (province_id, contact_id) WHERE deleted_at IS NULL;
CREATE INDEX ix_contacts_gender_active ON contacts (gender, contact_id) WHERE deleted_at IS NULL;
CREATE INDEX ix_contacts_birth_date_active ON contacts (birth_date) WHERE deleted_at IS NULL;
CREATE INDEX ix_contacts_birth_year_active ON contacts (birth_year) WHERE deleted_at IS NULL;
CREATE INDEX ix_contacts_suppression_active ON contacts (contact_id) WHERE deleted_at IS NULL AND (opt_out_marketing OR telecom_blacklisted);
CREATE INDEX ix_contacts_attrs_active ON contacts USING GIN (custom_attributes jsonb_ops) WHERE deleted_at IS NULL;
CREATE INDEX ix_contacts_source_batch ON contacts (source_batch_id) WHERE source_batch_id IS NOT NULL;
```

`BR-CRM-201` حذف نرم هویت شماره را رزرو می‌کند. ارسال به مخاطب حذف‌شده متوقف می‌شود. بازگردانی با مجوز همان رکورد را فعال می‌کند و رضایت قبلی باقی می‌ماند. مرجع `source_batch_id` برای `IMAGE_OCR` در مسیر commit و برای `CSV_IMPORT` در سرویس ورود بررسی می‌شود. تاریخ کامل اولویت دارد. سال تخمینی از سن ثبت‌شده در تاریخ مرجع و تقویم منبع به دست می‌آید و قطعیت آن به دقت سال محدود است.

#### `custom_attribute_definitions`

ذخیره‌سازی رجیستری نسخه‌دار در پایگاه تراکنشی. حجم ۱۲ماهه `100` سطر، حدود `0.043 MB` heap. نگهداری غیرفعال‌سازی کلید برای قابلیت خواندن تاریخچه.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `attribute_key` | `VARCHAR(64)` | `N` | — | PK، ^[a-z][a-z0-9_]{0,63}$، ثابت | `I0` | کلید schema |
| `display_label_fa` | `VARCHAR(120)` | `N` | — | غیرخالی | `I0` | برچسب |
| `data_type` | `attribute_type` | `N` | — | پس از اولین داده ثابت | `I0` | نوع اعتبارسنجی |
| `enum_options` | `JSONB` | `Y` | — | فقط ENUM و برای آن آرایهٔ غیرخالی از رشتهٔ یکتا | `I0` | مقادیر مجاز |
| `is_filterable` | `BOOLEAN` | `N` | `false` | نگهبان Filter AST | `I0` | قابلیت فیلتر |
| `is_active` | `BOOLEAN` | `N` | `true` | — | `I0` | واجد نوشتن جدید |
| `definition_version` | `INTEGER` | `N` | `1` | > 0 | `I0` | نسخهٔ قرارداد |
| `created_at` | `TIMESTAMPTZ` | `N` | `now()` | — | `I0` | ایجاد |
| `updated_at` | `TIMESTAMPTZ` | `N` | `now()` | >= created_at | `I0` | ویرایش |

```sql
CREATE INDEX ix_custom_attribute_filterable ON custom_attribute_definitions (attribute_key) WHERE is_active AND is_filterable;
```

`BR-CRM-202` JSON مقادیر با رجیستری به‌ازای کلید کنترل می‌شود. `DATE` رشتهٔ `YYYY-MM-DD` با parse سخت‌گیرانه است. `NUMBER` عدد JSON است. `STRING_ARRAY` فقط رشتهٔ بدون NULL، `ENUM` عضو `enum_options` و SQL NULL یا نبود کلید معادل فقدان مقدار است. JSON null در مقدار ذخیره نمی‌شود. کلید غیرفعال فقط به شکل موجود تاریخی قابل خواندن است. فهرست enum پس از کاربرد، فقط به‌شکل سازگار توسعه می‌یابد.

#### `tags`

ذخیره‌سازی واژگان برچسب CRM. حجم ۱۲ماهه `500` سطر، حدود `0.112 MB` heap. نگهداری حذف نرم برای برچسب مصرف‌شده در فیلتر تاریخی.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `tag_id` | `UUID` | `N` | — | PK، UUIDv7 | `P1` | شناسه |
| `slug` | `VARCHAR(64)` | `N` | — | UNIQUE، ^[a-z0-9][a-z0-9_-]{0,63}$ | `I0` | کلید پایدار |
| `label_fa` | `VARCHAR(120)` | `N` | — | غیرخالی | `I0` | نام نمایشی |
| `created_at` | `TIMESTAMPTZ` | `N` | `now()` | — | `I0` | ایجاد |
| `deleted_at` | `TIMESTAMPTZ` | `Y` | — | >= created_at | `I0` | حذف نرم |

```sql
CREATE UNIQUE INDEX ux_tags_slug ON tags (slug);
```

#### `contact_tags`

ذخیره‌سازی جدول واسط مخاطب و برچسب. حجم ۱۲ماهه `450,000` سطر، حدود `43.2 MB` heap. نگهداری عضویت جاری، حذف فیزیکی رابطه با audit و نگهداری خود مخاطب.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `contact_id` | `UUID` | `N` | — | جزء PK، FK contacts | `P1` | مخاطب |
| `tag_id` | `UUID` | `N` | — | جزء PK، FK tags | `P1` | برچسب فعال در زمان انتساب |
| `added_by` | `UUID` | `Y` | — | FK admin_users | `P1` | NULL برای کار سیستم |
| `created_at` | `TIMESTAMPTZ` | `N` | `now()` | — | `I0` | زمان انتساب |

```sql
ALTER TABLE contact_tags ADD PRIMARY KEY (contact_id, tag_id);
CREATE INDEX ix_contact_tags_tag_contact ON contact_tags (tag_id, contact_id);
```

#### `segments`

ذخیره‌سازی `Dynamic Segment` و نتیجهٔ پیش‌نمایش همان نسخه. حجم ۱۲ماهه `400` سطر، حدود `0.819 MB` heap. نگهداری حذف نرم، نسخهٔ مصرف‌شده در کمپین حفظ می‌شود.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `segment_id` | `UUID` | `N` | — | PK، UUIDv7 | `P1` | شناسه |
| `name` | `VARCHAR(120)` | `N` | — | غیرخالی | `I0` | عنوان |
| `filter_ast` | `JSONB` | `N` | — | شیء با قرارداد Filter AST | `P2` | قواعد و literal قابل فیلتر |
| `ast_schema_version` | `SMALLINT` | `N` | `1` | نسخهٔ پشتیبانی‌شده | `I0` | نسخهٔ شکل |
| `segment_version` | `BIGINT` | `N` | `1` | > 0، با تغییر فیلتر افزایشی | `I0` | نسخهٔ داده |
| `last_preview_stats` | `JSONB` | `Y` | — | شیء typed با شمارش غیرمنفی و نسخهٔ منطبق | `I0` | آمار پیش‌نمایش |
| `last_preview_at` | `TIMESTAMPTZ` | `Y` | — | هم‌تهی با last_preview_stats | `I0` | زمان پیش‌نمایش |
| `created_by` | `UUID` | `N` | — | FK admin_users | `P1` | ایجادکننده |
| `created_at` | `TIMESTAMPTZ` | `N` | `now()` | — | `I0` | ایجاد |
| `updated_at` | `TIMESTAMPTZ` | `N` | `now()` | >= created_at | `I0` | ویرایش |
| `deleted_at` | `TIMESTAMPTZ` | `Y` | — | >= created_at | `I0` | حذف نرم |

```sql
CREATE INDEX ix_segments_active ON segments (updated_at DESC, segment_id) WHERE deleted_at IS NULL;
```

`BR-CRM-203` در نسخهٔ ۱، گروه `{"op":"AND","children":[...]}` یا `OR` فهرست غیرخالی دارد و `NOT` دقیقاً یک فرزند دارد. برگ `{"field":"custom.loyalty_tier","operator":"EQ","value":"GOLD"}` یا predicate رفتاری نسخه‌دار با شناسهٔ کمپین و آرگومان نوع‌دار است. عملگرها بر اساس نوع و دامنه مجازند و عمق، شمار گره و رفتار فقدان مقدار در `SPEC-04-CRM` قرارداد می‌شوند. دادهٔ پیش‌نمایش شامل `segment_version`، `matched_count`، `opted_out_count`، `known_blacklisted_count` و `reachable_count` است. تغییر نسخه، پیش‌نمایش را تهی می‌کند. SQL با ستون/عملگر allowlist و bind متغیر تولید می‌شود. برای range روی JSONB، بر اساس طرح واقعی شاخص expression نوع‌دار تعریف می‌شود. نمونه:
```sql
CREATE INDEX ix_contacts_loyalty_points_active
ON contacts (((custom_attributes ->> 'loyalty_points')::numeric))
WHERE deleted_at IS NULL AND jsonb_typeof(custom_attributes -> 'loyalty_points') = 'number';
```
این نمونه فقط بعد از وجود تعریف `NUMBER` و تطبیق query compiler با predicate فعال می‌شود.

#### `consent_audit_logs`

ذخیره‌سازی دفتر رضایت فقط‌افزودنی. حجم ۱۲ماهه `100,000` سطر، حدود `25.6 MB` heap. نگهداری `RET-CONSENT`، بایگانی حداقلی و کنترل حذف نقش نگهداری.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `consent_event_id` | `UUID` | `N` | — | PK، UUIDv7 | `P1` | شناسهٔ ثبت |
| `contact_id` | `UUID` | `N` | — | FK contacts | `P1` | مخاطب |
| `event_type` | `TEXT` | `N` | — | OPT_OUT یا OPT_IN | `P2` | عمل ثبت‌شده |
| `source` | `TEXT` | `N` | — | PROVIDER_SIGNAL، ADMIN یا INTERNAL_API | `I0` | منبع ثبت |
| `inbound_channel` | `TEXT` | `Y` | — | فقط INBOUND_KEYWORD برای لغو ورودی | `I0` | کانال دریافت در SMS |
| `keyword_normalized` | `TEXT` | `Y` | — | فقط لغو11 برای INBOUND_KEYWORD | `I0` | کلیدواژهٔ نرمال |
| `provider_id` | `UUID` | `Y` | — | FK sms_providers، برای INBOUND_KEYWORD لازم | `I0` | ارائه‌دهندهٔ رخداد |
| `raw_inbound_id` | `VARCHAR(256)` | `Y` | — | شناسهٔ معتبر و غیرخالی ارائه‌دهنده، برای INBOUND_KEYWORD لازم | `P1` | شناسهٔ ورودی، بدون متن یا شماره |
| `source_event_key` | `BYTEA` | `N` | — | UNIQUE، 32 بایت HMAC هویت رخداد | `P1` | تکرارپذیری |
| `actor_user_id` | `UUID` | `Y` | — | FK admin_users | `P1` | برای عمل ADMIN لازم |
| `occurred_at` | `TIMESTAMPTZ` | `N` | — | زمان مؤثر رویداد معتبر | `P1` | ترتیب رضایت |
| `recorded_at` | `TIMESTAMPTZ` | `N` | `now()` | >= occurred_at | `I0` | زمان ثبت |
| `business_id` | `UUID` | `Y` | — | `REFERENCES public.businesses(business_id)` | `I0` | شناسهٔ کسب‌وکار |

```sql
ALTER TABLE consent_audit_logs ADD CONSTRAINT fk_consent_inbound_provider
  FOREIGN KEY (provider_id) REFERENCES sms_providers (provider_id);
ALTER TABLE consent_audit_logs ADD CONSTRAINT ck_consent_inbound_keyword CHECK (
  (inbound_channel IS NULL AND keyword_normalized IS NULL AND provider_id IS NULL AND raw_inbound_id IS NULL)
  OR (inbound_channel IS NOT DISTINCT FROM 'INBOUND_KEYWORD'
      AND source = 'PROVIDER_SIGNAL' AND event_type = 'OPT_OUT'
      AND keyword_normalized IS NOT DISTINCT FROM 'لغو11'
      AND provider_id IS NOT NULL AND raw_inbound_id IS NOT NULL
      AND btrim(raw_inbound_id) <> '')
);
CREATE UNIQUE INDEX ux_consent_audit_event_key ON consent_audit_logs (source_event_key);
CREATE INDEX ix_consent_audit_contact_time ON consent_audit_logs (contact_id, occurred_at DESC, consent_event_id DESC);
```

`BR-CRM-204` درج رخداد رضایت و به‌روزرسانی وضعیت جاری در یک تراکنش با قفل `contacts` انجام می‌شوند. ترتیب رخداد بر `occurred_at` است. در زمان برابر لغو دریافت بر فعال‌سازی اولویت دارد. رخداد دیررس برای حسابرسی ثبت می‌شود و رضایت جدیدتر را برنمی‌گرداند. وضعیت تبلیغاتی در OTP خوانده نمی‌شود.

در پل Poller-First، لغو معتبر `لغو11` و گونه‌های نرمال‌شدنی آن، با `source = PROVIDER_SIGNAL`، `inbound_channel = INBOUND_KEYWORD`، `keyword_normalized = 'لغو11'`، `provider_id` و `raw_inbound_id` ثبت می‌شود. poller و ورودی احرازشدهٔ همان ارائه‌دهنده برای یک شناسهٔ ورودی از `source_event_key` مشترک مشتق از هویت حساب، خط و رویداد استفاده می‌کنند. متن خام، شماره و payload ارائه‌دهنده در این فراداده ذخیره نمی‌شوند. [SPEC-04B](04-module-campaigns-cost-spec.md)


### 3.2. کمپین و گیرندگان

#### `campaigns`

ذخیره‌سازی مجموعهٔ نسخه‌دار الگو، انتخاب و مجوز شروع. حجم ۱۲ماهه `120` سطر، حدود `0.492 MB` heap. نگهداری `RET-CAM`، حذف نرم پیش‌نویس یا نتیجهٔ نهایی با حفظ تاریخچه.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `campaign_id` | `UUID` | `N` | — | PK، UUIDv7 | `P1` | شناسه |
| `segment_id` | `UUID` | `N` | — | FK segments | `P1` | هدف پویا |
| `segment_version` | `BIGINT` | `Y` | — | > 0، در snapshot لازم | `I0` | نسخهٔ فریز |
| `filter_ast_snapshot` | `JSONB` | `Y` | — | هم‌تهی با segment_version، شیء نسخه‌دار | `P2` | قاعدهٔ منجمد |
| `name` | `VARCHAR(120)` | `N` | — | غیرخالی | `I0` | عنوان داخلی |
| `message_template` | `TEXT` | `N` | — | غیرخالی، placeholderهای ثبت‌شده و fallback | `P2` | الگوی بازبینی‌شده |
| `opt_out_suffix` | `TEXT` | `N` | — | غیرخالی طبق خط | `I0` | دستور لغو ثبت‌شده |
| `landing_url` | `TEXT` | `Y` | — | HTTPS مجاز و ≤ 2048 بایت، بدون دادهٔ پروفایل | `E0` | مقصد از پیش اعتبارسنجی |
| `utm_config` | `JSONB` | `N` | `'{}'::jsonb` | ثبت‌شده در قرارداد UTM | `E0` | برچسب سطح کمپین |
| `provider_id` | `UUID` | `Y` | — | FK sms_providers، هم‌تهی با line_id | `I0` | انتخاب ارسال |
| `line_id` | `UUID` | `Y` | — | FK مرکب خط تبلیغاتی | `I0` | خط |
| `line_type` | `sms_line_type` | `N` | `PROMOTIONAL` | فقط PROMOTIONAL | `I0` | ضامن جداسازی |
| `quiet_start_local` | `TIME` | `N` | `22:00:00` | ≠ quiet_end_local | `I0` | پیش‌فرض ASM-05 |
| `quiet_end_local` | `TIME` | `N` | `08:00:00` | ≠ quiet_start_local | `I0` | پیش‌فرض ASM-05 |
| `timezone` | `TEXT` | `N` | `Asia/Tehran` | فقط Asia/Tehran | `I0` | زمان محلی سیاست |
| `scheduled_at` | `TIMESTAMPTZ` | `Y` | — | از SCHEDULED به بعد لازم، به‌جز DRAFT لغوشده | `I0` | زمان انتشار |
| `budget_cap_irr` | `BIGINT` | `N` | — | >= 0 | `I0` | سقف بودجه |
| `exclude_known_blacklisted` | `BOOLEAN` | `N` | `TRUE` | false با تأیید هشدار همان revision | `I0` | پیش‌فرض WARN_AND_OPTIONAL_SKIP |
| `override_frequency_cap` | `BOOLEAN` | `N` | `FALSE` | true فقط با مجوز PLATFORM_ADMIN | `I0` | استثنای سقف تکرار |
| `override_reason` | `TEXT` | `Y` | — | در حالت override، حداقل 10 نویسه پس از trim | `P2` | علت ممیزی، دسترسی کنترل‌شده |
| `attach_opaque_click_token` | `BOOLEAN` | `N` | `FALSE` | true فقط با مقصد First-Party مجاز | `I0` | opt-in سطح کمپین |
| `snapshot_revision` | `INTEGER` | `N` | `0` | >= 0، بعد از انتشار ثابت | `I0` | نسخهٔ تصویر و متن تأییدشدنی |
| `snapshot_at` | `TIMESTAMPTZ` | `Y` | — | نسخهٔ آماده نیازمند زمان تثبیت است | `I0` | زمان مرجع برای تحلیل |
| `snapshot_recipient_count` | `INTEGER` | `Y` | — | >= 0 و هم‌تهی با snapshot_at | `I0` | تعداد ثابت |
| `snapshot_part_count` | `BIGINT` | `Y` | — | >= 0 و هم‌تهی با snapshot_at | `I0` | جمع قطعات |
| `estimated_cost_irr` | `BIGINT` | `Y` | — | >= 0 و هم‌تهی با snapshot_at | `I0` | جمع برآورد |
| `approval_revision` | `INTEGER` | `Y` | — | در تأیید برابر snapshot_revision | `I0` | نسخهٔ مجوز |
| `approval_mode` | `TEXT` | `Y` | — | `STANDARD` یا `WITH_OVERRIDE`، هم‌تهی با approved_at | `I0` | نوع مجوز آغاز |
| `approved_by` | `UUID` | `Y` | — | FK admin_users، هم‌تهی با approved_at | `P1` | تأییدکننده |
| `approved_at` | `TIMESTAMPTZ` | `Y` | — | >= snapshot_at | `I0` | زمان مجوز |
| `balance_at_approval_irr` | `BIGINT` | `Y` | — | هم‌تهی با balance_observed_at | `I0` | نمونهٔ مانده برای تصمیم |
| `balance_observed_at` | `TIMESTAMPTZ` | `Y` | — | <= approved_at برای نمونهٔ تأیید | `I0` | زمان مشاهدهٔ مانده |
| `budget_override_reason_code` | `VARCHAR(64)` | `Y` | — | فقط مجوز WITH_OVERRIDE و audit | `I0` | علت کدگذاری‌شده |
| `projection_ready_at` | `TIMESTAMPTZ` | `Y` | — | برای کمپین پیونددار پیش از release لازم | `I0` | تأیید نمای لبه |
| `status` | `campaign_status` | `N` | `DRAFT` | چرخهٔ بخش ۵ | `I0` | وضعیت |
| `pause_reason` | `TEXT` | `Y` | — | QUIET_HOURS، MANUAL یا OPERATIONAL، فقط PAUSED | `I0` | دلیل |
| `next_run_at` | `TIMESTAMPTZ` | `Y` | — | در زمان‌بندی یا توقف زمان‌دار | `I0` | موعد scheduler |
| `row_version` | `BIGINT` | `N` | `1` | > 0 | `I0` | رقابت تغییر وضعیت |
| `created_by` | `UUID` | `N` | — | FK admin_users | `P1` | مالک ایجاد |
| `created_at` | `TIMESTAMPTZ` | `N` | `now()` | — | `I0` | ایجاد |
| `updated_at` | `TIMESTAMPTZ` | `N` | `now()` | >= created_at | `I0` | آخرین تغییر |
| `deleted_at` | `TIMESTAMPTZ` | `Y` | — | فقط DRAFT یا نهایی | `I0` | حذف نرم |

```sql
ALTER TABLE campaigns ADD CONSTRAINT ck_campaign_promo CHECK (line_type = 'PROMOTIONAL' AND ((line_id IS NULL) = (provider_id IS NULL)));
ALTER TABLE campaigns ADD CONSTRAINT fk_campaign_line FOREIGN KEY (provider_id, line_id, line_type) REFERENCES sms_sender_lines (provider_id, line_id, line_type);
ALTER TABLE campaigns ADD CONSTRAINT ck_campaign_frequency_override_reason CHECK (
  NOT override_frequency_cap OR (override_reason IS NOT NULL AND char_length(btrim(override_reason)) >= 10)
);
CREATE INDEX ix_campaigns_due ON campaigns (next_run_at, campaign_id) WHERE deleted_at IS NULL AND status IN ('SCHEDULED', 'PAUSED') AND next_run_at IS NOT NULL;
CREATE INDEX ix_campaigns_segment ON campaigns (segment_id, created_at DESC);
CREATE INDEX ix_campaigns_active_status ON campaigns (status, updated_at DESC) WHERE deleted_at IS NULL;
```

تغییر این کنترل‌ها پیش از release به revision جدید و بی‌اعتبارکردن تأیید قبلی نیاز دارد. `CAMPAIGN_MANAGER` یا `PLATFORM_ADMIN` برای `exclude_known_blacklisted=false` باید پیش از launch هشدار شامل `known_blacklisted_count` و هدررفت برآوردی `IRR` را برای همان revision صریحاً تأیید کنند. فرایند فریز شمار و هدررفت را در payload مجاز `audit_logs` با کلید کمپین و `snapshot_revision` ثبت می‌کند. launch تأیید صریح هشدار را همراه همان نسخه و عامل ممیزی می‌کند. تغییر هشدار قبل از release به revision و تأیید تازه نیاز دارد. فقط `PLATFORM_ADMIN` استثنای سقف تکرار را فعال می‌کند. این کنترل‌ها رضایت بازاریابی، ساعات سکوت، بودجه یا موجودی را دور نمی‌زنند. مقصد و اجازهٔ توکن هنگام تغییر کمپین و هنگام ایجاد/انتشار نگاشت دوباره کنترل می‌شوند. [SPEC-04B](04-module-campaigns-cost-spec.md)، [SPEC-04D](04-module-shortlink-analytics-spec.md)

#### `campaign_recipients`

ذخیره‌سازی `Audience Snapshot` و وضعیت مستقل هر مخاطب. حجم ۱۲ماهه `1,200,000` سطر، حدود `1,440 MB` heap. نگهداری `RET-CAM`، متن رمز‌شدهٔ ارسال پس از مهلت ارسال پاک و تصویر تحلیلی محدود می‌شود.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `campaign_recipient_id` | `UUID` | `N` | — | PK، UUIDv7 | `P1` | شناسه |
| `campaign_id` | `UUID` | `N` | — | FK campaigns، UNIQUE همراه contact_id | `P1` | کمپین |
| `contact_id` | `UUID` | `N` | — | FK contacts | `P1` | مخاطب تاریخی |
| `snapshot_revision` | `INTEGER` | `N` | — | > 0، متناسب با تأیید کمپین | `I0` | نسخهٔ فرایند |
| `profile_snapshot` | `JSONB` | `N` | — | شیء نسخه‌دار با فیلدهای مجاز، پس از purge فقط marker | `P2` | شناسه‌های جغرافیا، جنسیت، گروه سن، ویژگی‌های مجاز |
| `phone_e164` | `phone_e164_t` | `Y` | — | برای ردیف قابل ارسال الزامی، فقط با پاک‌سازی مجاز تهی | `P2` | مقصد تثبیت‌شده |
| `rendered_text_ciphertext` | `BYTEA` | `Y` | — | AEAD، برای گیرندهٔ قابل dispatch لازم | `P2` | متن کامل قفل‌شده برای dispatch |
| `rendered_text_hash` | `BYTEA` | `N` | — | 32 بایت HMAC-SHA-256 متن UTF-8 نهایی | `P1` | تطبیق متن بازشده |
| `rendered_text_length` | `INTEGER` | `N` | — | > 0، تعداد واحد قطعه‌بندی | `I0` | سپتت یا واحد UTF-16 بسته به encoding |
| `encoding` | `sms_encoding` | `N` | — | مطابق متن نهایی | `I0` | رمزگذاری |
| `part_count` | `INTEGER` | `N` | — | > 0 | `I0` | شمار قطعه |
| `estimated_cost_irr` | `BIGINT` | `N` | — | >= 0، تعداد قطعه × تعرفه | `I0` | برآورد |
| `estimated_tariff_id` | `UUID` | `N` | — | FK provider_tariffs | `I0` | تعرفهٔ برآورد |
| `dispatch_status` | `TEXT` | `N` | `PENDING` | PENDING، CLAIMED، RETRYABLE، ACCEPTED، SUPPRESSED، CANCELLED، FAILED | `I0` | آمادگی پردازش |
| `provider_message_id` | `VARCHAR(160)` | `Y` | — | نرمال از تلاش پذیرفته‌شده | `P1` | مرجع نمایشی آخرین پذیرش |
| `dlr_status` | `sms_delivery_status` | `N` | `QUEUED` | چرخهٔ بخش ۵ | `I0` | نمای وضعیت آخرین تلاش معتبر |
| `dispatched_at` | `TIMESTAMPTZ` | `Y` | — | لحظهٔ اولین تماس | `I0` | مبدأ سنجهٔ کلیک |
| `next_attempt_at` | `TIMESTAMPTZ` | `Y` | — | فقط PENDING یا RETRYABLE | `I0` | زمان صف |
| `row_version` | `BIGINT` | `N` | `1` | > 0 | `I0` | کنترل رقابت |
| `created_at` | `TIMESTAMPTZ` | `N` | `now()` | — | `I0` | زمان ثبت |
| `updated_at` | `TIMESTAMPTZ` | `N` | `now()` | >= created_at | `I0` | تغییر فرایند |

```sql
CREATE UNIQUE INDEX ux_campaign_recipients_contact ON campaign_recipients (campaign_id, contact_id);
CREATE UNIQUE INDEX ux_campaign_recipients_scope ON campaign_recipients (campaign_recipient_id, campaign_id, contact_id);
CREATE UNIQUE INDEX ux_campaign_recipients_campaign_scope ON campaign_recipients (campaign_recipient_id, campaign_id);
CREATE INDEX ix_campaign_recipients_pending ON campaign_recipients (campaign_id, next_attempt_at, campaign_recipient_id) WHERE dispatch_status IN ('PENDING','RETRYABLE');
CREATE INDEX ix_campaign_recipients_recent ON campaign_recipients (contact_id, dispatched_at DESC) WHERE dispatched_at IS NOT NULL;
```

`BR-CMP-201` آماده‌سازی تماس‌ها، کد پیوند و متن را برای revision واحد از نمای سازگار می‌سازد و تا انتشار، آن revision برای worker قابل claim نیست. تغییر متن یا مقصد قبل از release برآورد و تأیید قبلی را بی‌اعتبار می‌کند. بازسازی اتمیک مجموعه فقط پیش از release مجاز است. برای مخاطبان مشترک شناسه و کد ثابت می‌مانند. ردیف کنارگذاشته‌شده از revision تازه انتخاب نمی‌شود و نگاشت احتمالی آن ابطال می‌شود. پس از release، اعضا، دادهٔ تحلیل، متن و برآورد ثابت‌اند. پاک‌سازی محدود PII تحت `RET-CAM` ثبت و از مسیر انتشار جداست و snapshot بی‌نام در این مرحله به `{"redacted":true}` تبدیل می‌شود. ماندهٔ مشاهده‌شده برای تأیید ثبت و پیش از release دوباره کنترل می‌شود. پیش از claim ارسال، وقفهٔ کمپین، رضایت جاری، شمارهٔ تغییرکرده و سقف تکرار دوباره بررسی می‌شوند. خطای مبهم bulk به تطبیق می‌رود و تنها عدم پذیرش قطعی می‌تواند ردیف را دوباره قابل تلاش کند.


### 3.3. پیوند کوتاه و کلیک

#### `first_party_tracking_domains`

رجیستری داخلی مقصدهای تحت مالکیت سازمان برای Self-Hosted Matomo، جدا از فهرست مقصدهای عمومی مجاز. حجم ۱۲ماهه تابع دامنه‌های مصوب است و با شمار گیرندگان رشد نمی‌کند. بدون partition، با حفظ رکورد غیرفعال و ممیزی تغییرات در `audit_logs`.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `host` | `VARCHAR(253) COLLATE "C"` | `N` | — | PK، DNS ASCII lowercase، بدون wildcard، پورت یا نقطهٔ پایانی | `I0` | تطبیق دقیق نام دامنه |
| `is_active` | `BOOLEAN` | `N` | `FALSE` | true پس از تأیید مالکیت و مسیر landing | `I0` | اجازهٔ opt-in |
| `updated_at` | `TIMESTAMPTZ` | `N` | `now()` | ثبت تغییر فعال‌بودن | `I0` | زمان آخرین تغییر |

`PRIMARY KEY (host)` شاخص یکتای این جدول است. Core نام را پس از parse و تبدیل IDNA به DNS ASCII کوچک و بدون نقطهٔ انتهایی اعتبارسنجی می‌کند و IP literal را رد می‌کند. host باید در مقصد مجاز HTTPS و با مسیر تأییدشده طبق `SPEC-04D` تطبیق داشته باشد. فقط `PLATFORM_ADMIN` مجاز به تغییر ممیزی‌شدهٔ رجیستری است. Edge به رجیستری تراکنشی دسترسی ندارد.

#### `short_links`

ذخیره‌سازی نگاشت داخلی `LNK`، یک کد برای هر گیرندهٔ کمپین پیونددار. حجم ۱۲ماهه `1,200,000` سطر، حدود `614.4 MB` heap. نگهداری `RET-LNK`، کد هیچ‌وقت واگذار مجدد نمی‌شود.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `short_code` | `VARCHAR(8) COLLATE "C"` | `N` | — | PK، Base62 با الگوی ^[0-9A-Za-z]{6,8}$ | `E0` | تولید با CSPRNG، پیش‌فرض 8 |
| `campaign_id` | `UUID` | `Y` | — | FK مرکب گیرنده، NULL فقط پس از پاک‌سازی انتساب | `P1` | کمپین |
| `campaign_recipient_id` | `UUID` | `Y` | — | FK مرکب و UNIQUE، NULL فقط پس از پاک‌سازی انتساب | `P1` | گیرنده |
| `contact_id` | `UUID` | `Y` | — | FK مرکب گیرنده، NULL فقط پس از پاک‌سازی انتساب | `P1` | مخاطب داخلی |
| `destination_url` | `TEXT` | `Y` | — | HTTPS allowlist، ≤ 2048 بایت، بدون PII و NULL پس از پاک‌سازی | `E0` | مقصد تأییدشده |
| `utm_params` | `JSONB` | `N` | `'{}'::jsonb` | شیء allowlist سطح کمپین | `E0` | برچسب مقصد |
| `opaque_click_token` | `VARCHAR(32) COLLATE "C"` | `Y` | — | الگوی ^[A-Za-z0-9_-]{32}$، یکتا در حالت پر | `P1` | توکن انتساب اختیاری و مستقل از هویت |
| `projection_revision` | `BIGINT` | `N` | `1` | > 0 | `I0` | نسخهٔ یکنواخت انتشار |
| `created_at` | `TIMESTAMPTZ` | `N` | `now()` | ثابت | `I0` | رزرو |
| `activated_at` | `TIMESTAMPTZ` | `Y` | — | >= created_at | `I0` | فعال‌سازی |
| `expires_at` | `TIMESTAMPTZ` | `Y` | — | > created_at | `E0` | مهلت اعتبار اختیاری |
| `revoked_at` | `TIMESTAMPTZ` | `Y` | — | >= created_at | `I0` | ابطال |
| `redacted_at` | `TIMESTAMPTZ` | `Y` | — | فقط پس از خروج از کش و پایان نگهداری انتساب | `I0` | حفظ کد بدون نگاشت پروفایل |
| `short_domain_host` | `TEXT` | `N` | `''` | `NOT NULL DEFAULT ''` | `I0` | نام میزبان ثابت هنگام انتشار |

```sql
ALTER TABLE short_links ADD CONSTRAINT fk_short_links_recipient FOREIGN KEY (campaign_recipient_id, campaign_id, contact_id) REFERENCES campaign_recipients (campaign_recipient_id, campaign_id, contact_id);
ALTER TABLE short_links ADD CONSTRAINT ck_short_links_redaction CHECK (
  (redacted_at IS NULL AND campaign_id IS NOT NULL AND campaign_recipient_id IS NOT NULL AND contact_id IS NOT NULL AND destination_url IS NOT NULL)
  OR (redacted_at IS NOT NULL AND campaign_id IS NULL AND campaign_recipient_id IS NULL AND contact_id IS NULL
      AND destination_url IS NULL AND opaque_click_token IS NULL AND utm_params = '{}'::jsonb)
);
CREATE UNIQUE INDEX ux_short_links_recipient ON short_links (campaign_recipient_id);
CREATE UNIQUE INDEX ux_short_links_attribution ON short_links (short_code, campaign_id, campaign_recipient_id, contact_id);
ALTER TABLE short_links ADD CONSTRAINT ck_short_links_opaque_click_token
  CHECK (opaque_click_token IS NULL OR opaque_click_token ~ '^[A-Za-z0-9_-]{32}$');
CREATE UNIQUE INDEX ux_short_links_token ON short_links (opaque_click_token) WHERE opaque_click_token IS NOT NULL;
CREATE INDEX ix_short_links_expiry ON short_links (expires_at, short_code) WHERE revoked_at IS NULL AND expires_at IS NOT NULL;
```

`BR-LNK-201` در برخورد یکتایی کد، درج مجدد با نمونهٔ مستقل تصادفی انجام می‌شود. رقابت برای همان گیرنده با خواندن کد ثابت حل می‌شود. `utm_source=sms`، `utm_medium=campaign` و برچسب‌های `utm_campaign`/`utm_content` حداکثر 80 نویسهٔ ASCII از رجیستری کمپین دارند. مقصد پس از parse شامل host و مسیر تأییدشده و query مجاز است. شناسهٔ گیرنده، شماره، نام، ایمیل و کد اختصاصی در `Location` یا رویداد پایین‌دست قرار نمی‌گیرند. `opaque_click_token` پیش‌فرض NULL دارد و فقط با `campaigns.attach_opaque_click_token = TRUE`، مقصد مجاز HTTPS و host فعال در `first_party_tracking_domains` تولید می‌شود. این نسخه `24` بایت CSPRNG را به Base64url بدون padding و دقیقاً `32` نویسه تبدیل می‌کند. مقدار غیرترتیبی، غیرقابل معکوس و مستقل از کد/هویت است. نگاشت هویت فقط داخل دفتر دست‌اول و دادهٔ انتساب داخلی نگهداری می‌شود. توکن فقط از مسیر `sms_cid` در `Location` به landing مجاز می‌رسد و وارد `destination_url`، UTM، لاگ یا Matomo/GA4 نمی‌شود. تعداد بایت نمونهٔ پیشین `BR-LNK-020` در `SPEC-04D` برای همسان‌سازی با این عرض ثبت می‌شود. پس از انقضا یا ابطال و قطع همهٔ کلیک‌های نگه‌داری‌شده، نگاشت داخلی پاک می‌شود و کد در سطر فاقد پروفایل رزرو می‌ماند. فعال‌سازی دوبارهٔ سطر پاک‌شده ممنوع است.

#### `click_events`

ذخیره‌سازی دفتر دست‌اول با `RANGE (clicked_at)` ماهانه. حجم ۱۲ماهه `600,000` سطر، حدود `384 MB` heap. نگهداری `RET-LNK`، بایگانی آماری غیرقابل بازشناسایی و حذف رخداد خام.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `clicked_at` | `TIMESTAMPTZ` | `N` | — | جزء PK و کلید RANGE، ثابت | `P1` | لحظهٔ ثبت در Edge |
| `event_id` | `UUID` | `N` | — | جزء PK، UUIDv7 ایجادشده در Edge | `P1` | هویت ثابت رویداد |
| `dedup_namespace` | `TEXT` | `N` | `CLICK` | فقط CLICK، FK مرکب registry | `I0` | دامنهٔ تکرارپذیری |
| `dedup_key` | `BYTEA` | `N` | — | 32 بایت، FK مرکب registry | `P1` | SHA-256 از event_id |
| `short_code` | `VARCHAR(8) COLLATE "C"` | `N` | — | FK مرکب short_links | `E0` | کد resolve‌شده |
| `campaign_id` | `UUID` | `N` | — | FK مرکب short_links | `P1` | کمپین |
| `campaign_recipient_id` | `UUID` | `N` | — | FK مرکب short_links | `P1` | گیرنده |
| `contact_id` | `UUID` | `N` | — | FK مرکب short_links | `P1` | مخاطب |
| `client_ip_hash` | `BYTEA` | `Y` | — | 32 بایت HMAC هنگام وجود IP معتبر | `P1` | کلید گردان و بدون IP خام |
| `user_agent` | `VARCHAR(256)` | `Y` | — | فقط UA پس از پاک‌سازی و کوتاه‌سازی | `P2` | برای طبقه‌بندی داخلی |
| `http_method` | `VARCHAR(16)` | `N` | — | uppercase ASCII token | `I0` | روش HTTP |
| `device_family` | `VARCHAR(32)` | `Y` | — | ردهٔ allowlist | `I0` | ردهٔ دستگاه |
| `os_family` | `VARCHAR(32)` | `Y` | — | ردهٔ allowlist | `I0` | ردهٔ سیستم‌عامل |
| `is_suspected_bot` | `BOOLEAN` | `N` | — | برای HEAD و OPTIONS همیشه true | `I0` | خروجی پالایش |
| `bot_reason` | `VARCHAR(64)` | `Y` | — | کد علت، فقط اگر is_suspected_bot | `I0` | دلیل اصلی |
| `delta_from_dispatch_sec` | `NUMERIC(14,3)` | `Y` | — | NULL اگر زمان dispatch موجود نیست | `P1` | اختلاف علامت‌دار |
| `matomo_forwarded_at` | `TIMESTAMPTZ` | `Y` | — | >= clicked_at، فقط پس از تأیید ارسال | `I0` | علامت ناهم‌زمان |
| `ingested_at` | `TIMESTAMPTZ` | `N` | `now()` | ثبت پایدار | `I0` | زمان ورود به دفتر |
| `business_id` | `UUID` | `Y` | — | `REFERENCES public.businesses(business_id)` | `I0` | شناسهٔ کسب‌وکار |

```sql
ALTER TABLE click_events ADD PRIMARY KEY (clicked_at, event_id);
ALTER TABLE click_events ADD CONSTRAINT fk_click_events_link FOREIGN KEY (short_code, campaign_id, campaign_recipient_id, contact_id) REFERENCES short_links (short_code, campaign_id, campaign_recipient_id, contact_id);
ALTER TABLE click_events ADD CONSTRAINT fk_click_events_dedup FOREIGN KEY (dedup_namespace, dedup_key, clicked_at) REFERENCES event_dedup_keys (namespace, dedup_key, event_at);
CREATE UNIQUE INDEX ux_click_events_ingest ON click_events (clicked_at, dedup_namespace, dedup_key);
CREATE INDEX ix_click_events_campaign_time ON click_events (campaign_id, clicked_at DESC);
CREATE INDEX ix_click_events_human_recipient ON click_events (campaign_id, contact_id, clicked_at) WHERE NOT is_suspected_bot;
CREATE INDEX ix_click_events_contact_time ON click_events (contact_id, clicked_at DESC);
```

`BR-LNK-202` worker رویداد خام معتبر را با نتیجهٔ طبقه‌بندی در یک commit می‌نویسد. `HEAD`، `OPTIONS`، UA مشخص و ترکیب زمان/شبکه در پالایش به‌کار می‌روند. `raw_clicks` همهٔ سطرهای ثبت‌شده، `verified_human_clicks` سطرهای `NOT is_suspected_bot` و `unique_human_clickers` شمار شناسهٔ مخاطب متمایز در همان سطرهاست. `matomo_forwarded_at` تنها ستون قابل update برای worker مجاز است و گزارش به وجود آن وابسته نیست. `302 Found` با `Cache-Control: no-store` و `Referrer-Policy: no-referrer` از Edge بدون نوشتن هم‌زمان در این دفتر صادر می‌شود.

#### `edge_short_links`

ذخیره‌سازی جدول نگاشت لبه داخل همان پایگاه منطقی `sms-hub` روی `postgress` با نقش writer جدا و انزوای کامل از دسترسی عمومی. حجم ۱۲ماهه `1,200,000` سطر، حدود `537.6 MB` heap. نگهداری `RET-LNK`، پس از مهلت تشخیص انقضا یا بازنشستگی از جدول لبه حذف.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `short_code` | `VARCHAR(8) COLLATE "C"` | `N` | — | PK، ^[0-9A-Za-z]{6,8}$ | `E0` | کلید تصادفی resolve |
| `destination_url` | `TEXT` | `N` | — | HTTPS مجاز با سقف 2048 بایت | `E0` | مقصد پالایش‌شده |
| `utm_params` | `JSONB` | `N` | `'{}'::jsonb` | فقط برچسب کمپین | `E0` | فیلدهای allowlist |
| `opaque_click_token` | `VARCHAR(32) COLLATE "C"` | `Y` | — | الگوی ^[A-Za-z0-9_-]{32}$، فقط انتشار opt-in معتبر | `P1` | توکن غیرقابل معکوس بدون شناسه یا پروفایل |
| `expires_at` | `TIMESTAMPTZ` | `Y` | — | شرط اعتبار cache | `E0` | انقضا |
| `is_active` | `BOOLEAN` | `N` | `false` | true فقط پس از تأیید و انتشار | `I0` | ابطال با false |
| `projection_revision` | `BIGINT` | `N` | — | > 0، افزایش یکنواخت | `I0` | نسخه برای CAS |
| `short_domain_host` | `TEXT` | `N` | `''` | `NOT NULL DEFAULT ''` | `I0` | نام میزبان ثابت هنگام انتشار |

```sql
ALTER TABLE edge_short_links ADD CONSTRAINT ck_edge_short_links_opaque_click_token
  CHECK (opaque_click_token IS NULL OR opaque_click_token ~ '^[A-Za-z0-9_-]{32}$');
CREATE INDEX ix_edge_short_links_expiry ON edge_short_links (expires_at) WHERE expires_at IS NOT NULL;
```

`BR-LNK-203` ناشر فقط فیلدهای این جدول را از رکورد تأییدشده می‌سازد. upsert تنها با revision جدیدتر مجاز است. مسیر Edge به DB تراکنشی دسترسی ندارد. publisher آماده بودن mapping در Edge را پیش از release ثبت می‌کند. انقضای لینک بدون استعلام CRM قابل تشخیص است.

ناشر، opt-in و allowlist را با ترتیب revision منتشر می‌کند. هنگام غیرفعال‌کردن flag یا host، توکن‌های projection با revision جدید تهی می‌شوند و cache مربوط invalidate می‌شود. عملیات ابطال فقط پس از رسید اعمال در لبه تکمیل می‌شود و پیام انتشار قدیمی اجازهٔ بازگرداندن توکن را ندارد. Edge برای افزودن `sms_cid` همیشه مقدار جاری view را با lookup کران‌دار از PostgreSQL لبه احراز می‌کند. اگر بررسی جاری در دسترس نباشد، نگاشت معتبر cache با UTM سطح کمپین و بدون `sms_cid` کار می‌کند. landing پیش از مصرف، فعال‌بودن مقصد را مستقل کنترل می‌کند.

#### `v_edge_short_links`

ذخیره‌سازی نمای خواندنی لبه در همان پایگاه منطقی `sms-hub` (`smshub_dev` / `smshub_prod`) روی `postgress`، SQL زیر تمام قرارداد خواندن است. حجم ۱۲ماهه `1,200,000` سطر، حدود `0 MB` heap. نگهداری همان چرخهٔ جدول پایه، بدون ذخیرهٔ مستقل یا شاخص اضافی.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `short_code` | `VARCHAR(8) COLLATE "C"` | `N` | — | از PK پایه، غیرترتیبی | `E0` | کلید resolve |
| `destination_url` | `TEXT` | `N` | — | allowlist مقصد | `E0` | نشانی پایه |
| `utm_params` | `JSONB` | `N` | — | فقط UTM مجاز | `E0` | متادیتای کمپین |
| `opaque_click_token` | `VARCHAR(32) COLLATE "C"` | `Y` | — | فقط از projection مجاز و فعال | `P1` | توکن اختیاری بدون شناسهٔ مخاطب |
| `expires_at` | `TIMESTAMPTZ` | `Y` | — | در lookup با زمان فعلی مقایسه می‌شود | `E0` | انقضا |
| `short_domain_host` | `TEXT` | `N` | `''` | تطبیق دقیق | `E0` | ستون ششم |

```sql
CREATE VIEW v_edge_short_links WITH (security_barrier = true) AS
SELECT short_code, destination_url, utm_params, opaque_click_token, expires_at, short_domain_host
FROM edge_short_links
WHERE is_active;
REVOKE ALL ON edge_short_links FROM PUBLIC, edge_redirector;
REVOKE ALL ON v_edge_short_links FROM PUBLIC, edge_redirector;
GRANT SELECT ON v_edge_short_links TO edge_redirector;
```

مالک view نقش اختصاصیِ غیرقابل ورود با `SELECT` روی جدول پایه است. نقش لبه (`edge_redirector` در الگوی SQL که در محیط‌های استقرار به `smshub_dev_edge_ro` و `smshub_prod_edge_ro` نگاشت می‌شود) تنها حق `SELECT` روی view دارد و عضویت ارثی در نقش مالک، writer یا نقش‌های برنامه (`smshub_*_app`) ندارد. query با `WHERE short_code = $1` روی PK پایه اجرا می‌شود. رکورد معتبر `302`، رکورد یافت‌نشده `404`، رکورد فعالِ منقضی `410` و عدم دسترسی به مخزن و cache معتبر `503` می‌دهد. شکل view و cache هیچ ستون پروفایل، شناسهٔ مخاطب یا گیرنده، شماره، نام، ایمیل یا IP ندارد. توکن مستعار فقط در view و خارج از UTM عرضه می‌شود و در cache ذخیره نمی‌شود.


### 3.4. ارائه‌دهنده و مسیر ارسال

#### `sms_providers`

ذخیره‌سازی یک ردیف به‌ازای حساب عملیاتی یک آداپتور. حجم ۱۲ماهه `20` سطر، حدود `0.013 MB` heap. نگهداری غیرفعال‌سازی با حفظ مرجع مالی، چرخش credential در مخزن راز.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `provider_id` | `UUID` | `N` | — | PK، UUIDv7 | `I0` | شناسهٔ حساب ارائه‌دهنده |
| `provider_code` | `VARCHAR(32)` | `N` | — | KAVENEGAR، MELIPAYAMAK، FARAZSMS_IPPANEL، SMS_IR، GHASEDAK یا ASANAK | `I0` | آداپتور |
| `account_key` | `VARCHAR(64)` | `N` | — | کلید ASCII، UNIQUE همراه provider_code | `I0` | شناسهٔ داخلی حساب |
| `account_line_type` | `sms_line_type` | `N` | — | از زمان فعال‌سازی ثابت | `I0` | جداسازی حساب و خط |
| `credentials_ref` | `TEXT` | `N` | — | ارجاع رمزگذاری‌شده در secret store و ACL همان مسیر | `S1` | credential واقعی در PostgreSQL نیست |
| `supports_deterministic_local_id_lookup` | `BOOLEAN` | `N` | `false` | تنها پس از آزمون قرارداد حساب | `I0` | قابلیت استعلام پذیرش |
| `supports_signed_webhook` | `BOOLEAN` | `N` | `false` | پس از آزمون آداپتور | `I0` | قابلیت DLR |
| `is_active` | `BOOLEAN` | `N` | `false` | کنترل پیش از انتخاب | `I0` | وضعیت |
| `wallet_balance_irr` | `BIGINT` | `Y` | — | هم‌تهی با wallet_observed_at | `I0` | آخرین ماندهٔ حساب |
| `wallet_observed_at` | `TIMESTAMPTZ` | `Y` | — | فقط دادهٔ جدیدتر مانده را تغییر دهد | `I0` | زمان snapshot |
| `low_balance_threshold_irr` | `BIGINT` | `N` | — | >= 0 | `I0` | آستانهٔ هشدار |
| `created_at` | `TIMESTAMPTZ` | `N` | `now()` | — | `I0` | ایجاد |
| `updated_at` | `TIMESTAMPTZ` | `N` | `now()` | >= created_at | `I0` | تغییر |

```sql
CREATE UNIQUE INDEX ux_sms_providers_account ON sms_providers (provider_code, account_key);
CREATE UNIQUE INDEX ux_sms_providers_line_type ON sms_providers (provider_id, account_line_type);
CREATE INDEX ix_sms_providers_low_balance ON sms_providers (account_line_type, wallet_observed_at) WHERE is_active AND wallet_balance_irr <= low_balance_threshold_irr;
```

#### `sms_sender_lines`

ذخیره‌سازی خط یا مسیر پترن تخصیص‌یافته به یک حساب و نوع ترافیک. حجم ۱۲ماهه `100` سطر، حدود `0.042 MB` heap. نگهداری غیرفعال‌سازی، نگهداری مرجع در دفتر هزینه.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `line_id` | `UUID` | `N` | — | PK، UUIDv7 | `I0` | شناسهٔ خط |
| `provider_id` | `UUID` | `N` | — | FK مرکب sms_providers | `I0` | حساب |
| `line_number` | `VARCHAR(40)` | `N` | — | شناسهٔ مجاز خط یا شناسهٔ مسیر پترن میزبان | `I0` | مقدار ارائه‌دهنده |
| `line_type` | `sms_line_type` | `N` | — | برابر account_line_type و ثابت | `I0` | PROMOTIONAL یا SERVICE_PATTERN |
| `credentials_ref` | `TEXT` | `Y` | — | ارجاع اختیاری راز مستقل همان حساب | `S1` | NULL یعنی مرجع حساب |
| `sender_label` | `VARCHAR(80)` | `Y` | — | برچسب داخلی بدون PII | `I0` | نمایش |
| `is_active` | `BOOLEAN` | `N` | `false` | اعتبارسنجی ارائه‌دهنده قبل از فعال‌سازی | `I0` | قابل استفاده |
| `created_at` | `TIMESTAMPTZ` | `N` | `now()` | — | `I0` | ایجاد |
| `retired_at` | `TIMESTAMPTZ` | `Y` | — | >= created_at و is_active=false | `I0` | بازنشستگی |

```sql
ALTER TABLE sms_sender_lines ADD CONSTRAINT fk_sms_lines_account FOREIGN KEY (provider_id, line_type) REFERENCES sms_providers (provider_id, account_line_type);
CREATE UNIQUE INDEX ux_sms_sender_lines_scope ON sms_sender_lines (provider_id, line_id, line_type);
CREATE UNIQUE INDEX ux_sms_sender_lines_number ON sms_sender_lines (provider_id, line_number);
CREATE INDEX ix_sms_sender_lines_active ON sms_sender_lines (line_type, provider_id) WHERE is_active;
```

`BR-SMS-201` شناسه و شمارهٔ یک مسیر فیزیکی فعال در دو نوع ترافیک دوباره به‌کار نمی‌رود. اگر شمارهٔ یکسان در قراردادهای متفاوت نشانهٔ همان خط باشد، سرویس تنظیمات آن را در تراکنش رد می‌کند. مانده و آستانه در ردیف حساب `sms_providers` منبع مشترک خطوط همان حساب هستند. credential اختصاصی خط جایگزین مجوز نوع حساب نمی‌شود.

#### `provider_tariffs`

ذخیره‌سازی نسخهٔ تعرفهٔ مؤثر برای یک حساب و رمزگذاری. حجم ۱۲ماهه `2,000` سطر، حدود `0.736 MB` heap. نگهداری `RET-FIN`، نرخ تاریخی ثابت و ردیف معتبر در طول گزارش مالی.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `tariff_id` | `UUID` | `N` | — | PK، UUIDv7 | `I0` | شناسهٔ نسخه |
| `provider_id` | `UUID` | `N` | — | FK sms_providers | `I0` | حساب قیمت‌گذاری |
| `encoding` | `sms_encoding` | `N` | — | GSM7 یا UCS2 | `I0` | رمزگذاری |
| `operator_code` | `VARCHAR(32)` | `N` | `*` | کد مرجع یا * برای همه | `I0` | قلمرو اپراتور |
| `phone_prefix` | `VARCHAR(12)` | `N` | `''` | تهی یا پیشوند ASCII شمارهٔ بدون + | `I0` | قلمرو پیشوند |
| `effective_from` | `TIMESTAMPTZ` | `N` | — | کران شامل | `I0` | شروع اجرا |
| `effective_to` | `TIMESTAMPTZ` | `Y` | — | > effective_from، NULL یعنی بی‌کران | `I0` | پایان غیرشامل |
| `unit_tariff_irr` | `BIGINT` | `N` | — | >= 0 | `I0` | نرخ هر قطعه |
| `created_at` | `TIMESTAMPTZ` | `N` | `now()` | — | `I0` | ثبت نسخه |

```sql
CREATE EXTENSION IF NOT EXISTS btree_gist;
ALTER TABLE provider_tariffs ADD CONSTRAINT ex_provider_tariffs_scope_period
EXCLUDE USING gist (provider_id WITH =, encoding WITH =, operator_code WITH =, phone_prefix WITH =, tstzrange(effective_from, effective_to, '[)') WITH &&);
CREATE UNIQUE INDEX ux_provider_tariffs_provider_id ON provider_tariffs (tariff_id, provider_id);
CREATE UNIQUE INDEX ux_provider_tariffs_amount ON provider_tariffs (tariff_id, provider_id, encoding, unit_tariff_irr);
CREATE INDEX ix_provider_tariffs_lookup ON provider_tariffs (provider_id, encoding, operator_code, phone_prefix, effective_from DESC);
```

`BR-SMS-202` ابتدا قانون اپراتور مشخص سپس قانون عمومی، و در هر دسته طولانی‌ترین پیشوند منطبق انتخاب می‌شود. اشتراک بازه برای قلمرو یکسان در DB ممنوع است. بستن کران بالای نسخهٔ باز برای آینده و افزودن نسخهٔ تازه در یک تراکنش انجام می‌شود. نرخ، شروع اثر و ارجاع مالی گذشته تغییر نمی‌کنند.


### 3.5. قرارداد دادهٔ OTP

#### `otp_client_apps`

ذخیره‌سازی برنامهٔ مصرف‌کننده در قلمرو خصوصی OTP. حجم ۱۲ماهه `40` سطر، حدود `0.023 MB` heap. نگهداری غیرفعال‌سازی، حذف مرجع credential پس از ابطال و حفظ شناسهٔ مالی.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `client_app_id` | `UUID` | `N` | — | PK، UUIDv7 | `P1` | شناسهٔ داخلی ACT-06 |
| `app_key` | `VARCHAR(64)` | `N` | — | UNIQUE، slug سازمانی ASCII | `I0` | نام ماشینی |
| `api_key_hash` | `BYTEA` | `Y` | — | 32 بایت HMAC-SHA-256، در حالت فعال لازم | `S1` | از کلید تصادفی برنامه، با pepper خارج DB |
| `api_key_hash_key_id` | `VARCHAR(64)` | `Y` | — | هم‌تهی با api_key_hash | `S1` | ارجاع نسخهٔ pepper |
| `scopes` | `TEXT[]` | `N` | `'{otp:send}'` | بدون NULL، فقط scope مصوب OTP | `I0` | مجوزهای برنامه |
| `rps_limit` | `INTEGER` | `N` | — | > 0 | `I0` | حد نرخ لازم |
| `phone_cooldown_seconds` | `INTEGER` | `Y` | — | > 0، NULL به معنی تنظیمات پایه | `I0` | override برنامه و purpose |
| `phone_hourly_cap` | `INTEGER` | `Y` | — | > 0، NULL به معنی تنظیمات پایه | `I0` | override سقف ساعتی |
| `phone_daily_cap` | `INTEGER` | `Y` | — | > 0، NULL به معنی تنظیمات پایه | `I0` | override سقف روزانه |
| `ambiguous_timeout_policy` | `otp_timeout_policy` | `N` | `FAILOVER_ON_AMBIGUOUS_TIMEOUT` | enum | `I0` | سیاست برنامه |
| `is_active` | `BOOLEAN` | `N` | `false` | نیاز به credential معتبر | `I0` | پذیرش ورودی |
| `created_at` | `TIMESTAMPTZ` | `N` | `now()` | — | `I0` | ایجاد |
| `updated_at` | `TIMESTAMPTZ` | `N` | `now()` | >= created_at | `I0` | تغییر |
| `business_id` | `UUID` | `Y` | — | `REFERENCES public.businesses(business_id)` | `I0` | شناسهٔ کسب‌وکار |

```sql
CREATE UNIQUE INDEX ux_otp_client_apps_app_key ON otp_client_apps (app_key);
CREATE UNIQUE INDEX ux_otp_client_apps_key_hash ON otp_client_apps (api_key_hash_key_id, api_key_hash) WHERE api_key_hash IS NOT NULL;
```

#### `otp_templates`

ذخیره‌سازی نسخهٔ پترن تأییدشده به‌ازای خط یک ارائه‌دهنده. حجم ۱۲ماهه `500` سطر، حدود `0.32 MB` heap. نگهداری بازنشستگی نسخه، نگهداری برای بازسازی هزینه و رفتار تلاش.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `template_id` | `UUID` | `N` | — | PK، UUIDv7 | `I0` | شناسهٔ نگاشت |
| `template_key` | `VARCHAR(64)` | `N` | — | slug ASCII | `I0` | خانوادهٔ متن و کاربرد |
| `template_version` | `INTEGER` | `N` | — | > 0 | `I0` | نسخهٔ معنایی مشترک مسیرها |
| `provider_id` | `UUID` | `N` | — | FK مرکب sms_sender_lines | `I0` | حساب |
| `line_id` | `UUID` | `N` | — | FK مرکب sms_sender_lines | `I0` | خط پترن |
| `line_type` | `sms_line_type` | `N` | `SERVICE_PATTERN` | فقط SERVICE_PATTERN | `I0` | نوع ثابت |
| `provider_pattern_id` | `VARCHAR(160)` | `N` | — | غیرخالی | `I0` | پترن تأییدشدهٔ ارائه‌دهنده |
| `template_body` | `TEXT` | `N` | — | متن ثابت و placeholder، بدون مقدار OTP | `I0` | مبنای برآورد متن نهایی |
| `parameter_schema` | `JSONB` | `N` | — | شیء schema با نام و نوع پارامتر | `I0` | قرارداد ساخت پارامتر |
| `approved_at` | `TIMESTAMPTZ` | `Y` | — | برای فعال شدن اجباری | `I0` | زمان تأیید ارائه‌دهنده |
| `retired_at` | `TIMESTAMPTZ` | `Y` | — | >= approved_at، رد برای dispatch تازه | `I0` | بازنشستگی |
| `created_at` | `TIMESTAMPTZ` | `N` | `now()` | — | `I0` | ثبت نسخه |

```sql
ALTER TABLE otp_templates ADD CONSTRAINT ck_otp_templates_line CHECK (line_type = 'SERVICE_PATTERN');
ALTER TABLE otp_templates ADD CONSTRAINT fk_otp_templates_line FOREIGN KEY (provider_id, line_id, line_type) REFERENCES sms_sender_lines (provider_id, line_id, line_type);
CREATE UNIQUE INDEX ux_otp_templates_mapping ON otp_templates (template_key, template_version, provider_id, line_id);
CREATE UNIQUE INDEX ux_otp_templates_route ON otp_templates (template_id, provider_id, line_id);
CREATE UNIQUE INDEX ux_otp_templates_provider ON otp_templates (template_id, provider_id);
CREATE INDEX ix_otp_templates_active ON otp_templates (template_key, template_version, provider_id) WHERE approved_at IS NOT NULL AND retired_at IS NULL;
```

#### `otp_dispatch_keys`

ذخیره‌سازی رجیستری غیرپارتیشن‌دار شناسه، scope و تکرارپذیری. حجم ۱۲ماهه `3,650,000` سطر، حدود `817.6 MB` heap. نگهداری `RET-OTP`، digest کلید پس از TTL پاک و شناسهٔ حداقلی تا پایان اقلام وابسته حفظ می‌شود.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `dispatch_id` | `UUID` | `N` | — | PK، UUIDv7 | `P1` | هویت پایدار درخواست و مرجع صورتحساب |
| `dispatch_created_at` | `TIMESTAMPTZ` | `N` | — | ثابت، زمان قطعی پذیرش | `I0` | کلید پارتیشن اصلی |
| `client_app_id` | `UUID` | `N` | — | FK otp_client_apps | `P1` | مالک تکرارپذیری |
| `idempotency_key` | `BYTEA` | `Y` | — | 32 بایت HMAC سربرگ و scope، unique در مدت اعتبار | `S1` | پس از انقضا تهی می‌شود |
| `request_fingerprint` | `BYTEA` | `Y` | — | 32 بایت HMAC، هم‌تهی با idempotency_key | `S1` | تعهد کلیددار درخواست نرمال و همان payload |
| `hash_key_id` | `VARCHAR(64)` | `Y` | — | هم‌تهی با idempotency_key | `S1` | نسخهٔ کلید HMAC |
| `idempotency_expires_at` | `TIMESTAMPTZ` | `N` | — | > dispatch_created_at | `I0` | مهلت بازپخش |

```sql
CREATE UNIQUE INDEX ux_otp_dispatch_keys_scope ON otp_dispatch_keys (dispatch_id, dispatch_created_at, client_app_id);
CREATE UNIQUE INDEX ux_otp_dispatch_keys_active ON otp_dispatch_keys (client_app_id, idempotency_key) WHERE idempotency_key IS NOT NULL;
CREATE INDEX ix_otp_dispatch_keys_expiry ON otp_dispatch_keys (idempotency_expires_at) WHERE idempotency_key IS NOT NULL;
```

`BR-OTP-201` ابتدا رزرو Redis، سپس قفل و درج رجیستری، سطر dispatch و outbox در یک commit انجام می‌شود. بازپخش یکسان با کلید معتبر، receipt همان dispatch را می‌دهد. اختلاف digest درخواست conflict است. در رقابت کلیدِ منقضی، ابتدا ردیف قبلی با شرط موعد قفل و digest آن پاک می‌شود، سپس کلید تازه درج می‌شود. در چرخش pepper، خواندن با نسخه‌های فعال در پنجرهٔ TTL و قفل منطقی مشترک انجام می‌شود. هیچ hash بدون کلید از OTP کم‌آنتروپی ذخیره نمی‌شود.

#### `otp_dispatches`

ذخیره‌سازی `RANGE (created_at)` ماهانه، جزئیات عملیاتی و PII. حجم ۱۲ماهه `3,650,000` سطر، حدود `1,752 MB` heap. نگهداری `RET-OTP`، جداسازی detail از کلید مالی و حذف پارتیشن‌های مشمول.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `created_at` | `TIMESTAMPTZ` | `N` | — | جزء PK و کلید RANGE، دقیقاً زمان رجیستری | `I0` | پذیرش |
| `dispatch_id` | `UUID` | `N` | — | جزء PK، FK مرکب otp_dispatch_keys | `P1` | شناسهٔ منطقی |
| `idempotency_key` | `BYTEA` | `Y` | — | 32 بایت HMAC رجیستری، پس از TTL پاک | `S1` | بازپخش به رجیستری متکی است |
| `client_app_id` | `UUID` | `N` | — | FK مرکب otp_dispatch_keys | `P1` | برنامهٔ مصرف‌کننده |
| `phone_e164` | `phone_e164_t` | `N` | — | فرمت canonical | `P2` | گیرندهٔ OTP، بدون FK CRM |
| `template_id` | `UUID` | `N` | — | FK مرکب otp_templates به همراه primary_provider_id | `I0` | پترن مسیر اصلی |
| `purpose` | `VARCHAR(64)` | `N` | — | slug مجاز در پیکربندی برنامه | `I0` | کاربرد |
| `primary_provider_id` | `UUID` | `N` | — | FK sms_providers | `I0` | مسیر اصلی |
| `secondary_provider_id` | `UUID` | `Y` | — | FK sms_providers و متفاوت از مسیر اصلی | `I0` | مسیر جایگزین در لحظهٔ پذیرش |
| `final_provider_id` | `UUID` | `Y` | — | FK sms_providers، یکی از مسیرها | `I0` | اولین پذیرش معتبر تثبیت‌شده |
| `provider_message_id` | `VARCHAR(160)` | `Y` | — | از کوشش معتبر همان final_provider_id | `P1` | مرجع نمایشی، مرجع تطبیق روی تلاش است |
| `ambiguous_timeout_policy` | `otp_timeout_policy` | `N` | — | تصویر ثابت سیاست برنامه در زمان پذیرش | `I0` | سیاست بازپخش پایدار |
| `failover_triggered` | `BOOLEAN` | `N` | `false` | پس از claim تلاش دوم true و یکنواخت | `I0` | نشان تلاش ثانویه |
| `ambiguous_duplicate_risk` | `BOOLEAN` | `N` | `false` | OR پایدار نشان تلاش‌ها | `I0` | ریسک تجمیعی |
| `status` | `otp_dispatch_status` | `N` | `QUEUED` | چرخهٔ بخش ۵ | `I0` | وضعیت دریافت و ارسال منطقی |
| `latency_ms` | `INTEGER` | `Y` | — | >= 0 | `I0` | زمان پایان مسیر منطقی یا اولین پذیرش |
| `expires_at` | `TIMESTAMPTZ` | `N` | — | > created_at | `I0` | پایان اعتبار درخواست |
| `row_version` | `BIGINT` | `N` | `1` | > 0 | `I0` | کنترل هم‌زمانی |
| `updated_at` | `TIMESTAMPTZ` | `N` | `now()` | >= created_at | `I0` | آخرین تغییر |

```sql
ALTER TABLE otp_dispatches ADD PRIMARY KEY (created_at, dispatch_id);
ALTER TABLE otp_dispatches ADD CONSTRAINT fk_otp_dispatch_identity FOREIGN KEY (dispatch_id, created_at, client_app_id) REFERENCES otp_dispatch_keys (dispatch_id, dispatch_created_at, client_app_id);
ALTER TABLE otp_dispatches ADD CONSTRAINT fk_otp_dispatch_pattern FOREIGN KEY (template_id, primary_provider_id) REFERENCES otp_templates (template_id, provider_id);
ALTER TABLE otp_dispatches ADD CONSTRAINT ck_otp_dispatch_route CHECK (
    (secondary_provider_id IS NULL OR secondary_provider_id <> primary_provider_id)
    AND (final_provider_id IS NULL OR final_provider_id = primary_provider_id OR
         (secondary_provider_id IS NOT NULL AND final_provider_id = secondary_provider_id))
);
CREATE INDEX ix_otp_dispatches_app_time ON otp_dispatches (client_app_id, created_at DESC, dispatch_id);
CREATE INDEX ix_otp_dispatches_live ON otp_dispatches (expires_at, dispatch_id) WHERE status IN ('QUEUED','DISPATCHING','FAILOVER_ATTEMPTING','AMBIGUOUS_PENDING_DLR');
```

`BR-OTP-202` هیچ ستون OTP خوانا، پارامتر خام پترن یا محتوای قابل بازسازی بدون کلید مستقل در رجیستری، جدول عملیاتی و outbox وجود ندارد. برای dispatch دو مسیر، کد آداپتور `provider_code` در مسیر ثانویه متفاوت است و mapping ثانویه باید همان خانواده، نسخه و معنای کد را داشته باشد. گم‌شدن پوشش یا انقضا مانع ساخت ارسال تازه است و تطبیق تلاش قبلی ادامه دارد. وضعیت منطقیِ پذیرفته‌شده فقط یک receipt دارد. DLR و مبلغ هر تلاش مستقل‌اند.


### 3.6. تلاش ارسال، DLR، هزینه و outbox

#### `sms_dispatch_attempts`

ذخیره‌سازی ردیف مستقل هر تماس ارائه‌دهنده، بدون متن پیام یا OTP. حجم ۱۲ماهه `4,900,000` سطر، حدود `2,430.4 MB` heap. نگهداری `RET-FIN` برای شواهد مالی، پاک‌سازی شناسه‌های بیرونی غیرلازم پس از تطبیق.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `attempt_id` | `UUID` | `N` | — | PK، UUIDv7 | `P1` | شناسهٔ کوشش |
| `traffic_type` | `traffic_type` | `N` | — | XOR مالک کار و نوع خط | `I0` | OTP یا CAMPAIGN |
| `campaign_recipient_id` | `UUID` | `Y` | — | FK مرکب campaign_recipients همراه campaign_id | `P1` | ارسال انبوه |
| `campaign_id` | `UUID` | `Y` | — | فقط CAMPAIGN | `P1` | مرجع مالی |
| `otp_dispatch_id` | `UUID` | `Y` | — | FK مرکب otp_dispatch_keys | `P1` | درخواست OTP |
| `otp_dispatch_created_at` | `TIMESTAMPTZ` | `Y` | — | دقیقاً زمان رجیستری در OTP | `I0` | مبدأ اصلی |
| `client_app_id` | `UUID` | `Y` | — | فقط OTP، جزء FK رجیستری | `P1` | سهم مالی برنامه |
| `reference_dispatch_id` | `UUID` | `N` | `GENERATED ALWAYS` | COALESCE(otp_dispatch_id,campaign_recipient_id) STORED | `P1` | هویت منطقی منبع |
| `scope_id` | `UUID` | `N` | `GENERATED ALWAYS` | COALESCE(client_app_id,campaign_id) STORED | `P1` | مالک مالی |
| `attempt_no` | `SMALLINT` | `N` | — | > 0، OTP حداکثر 2 | `I0` | ترتیب تلاش |
| `provider_id` | `UUID` | `N` | — | FK مرکب sms_sender_lines | `I0` | حساب هدف |
| `line_id` | `UUID` | `N` | — | FK مرکب sms_sender_lines | `I0` | خط ارسال |
| `line_type` | `sms_line_type` | `N` | — | SERVICE_PATTERN برای OTP و PROMOTIONAL برای CAMPAIGN | `I0` | جداسازی |
| `otp_template_id` | `UUID` | `Y` | — | فقط OTP، FK مرکب otp_templates | `I0` | پترن واقعی این کوشش |
| `tariff_id` | `UUID` | `N` | — | FK مرکب provider_tariffs | `I0` | نسخهٔ تعرفهٔ کوشش |
| `local_id` | `VARCHAR(100)` | `N` | — | UNIQUE همراه provider_id و پایدار طی retry | `P1` | شناسهٔ ارسال‌شده در صورت پشتیبانی |
| `provider_message_id` | `VARCHAR(160)` | `Y` | — | یکتا در حساب در صورت وجود شناسهٔ معتبر | `P1` | کلید DLR ارائه‌دهنده |
| `outcome` | `sms_attempt_outcome` | `N` | `IN_FLIGHT` | AMBIGUOUS پس از خطای مشکوک | `I0` | پذیرش یا رد واقعی تماس |
| `ambiguous_duplicate_risk` | `BOOLEAN` | `N` | `false` | true یکنواخت در read timeout بیش از 3s/HTTP 5xx OTP | `I0` | ریسک مستقل همین کوشش |
| `failure_code` | `VARCHAR(64)` | `Y` | — | کد نرمال آداپتور، بدون بدنهٔ پاسخ | `I0` | علت شکست یا ابهام |
| `delivery_status` | `sms_delivery_status` | `N` | `QUEUED` | ماشین بخش ۵ | `I0` | تحویل این کوشش |
| `accepted_at` | `TIMESTAMPTZ` | `Y` | — | برای outcome=ACCEPTED لازم | `I0` | پذیرش قطعی |
| `next_dlr_poll_at` | `TIMESTAMPTZ` | `Y` | — | فقط برای ACCEPTED یا AMBIGUOUS در انتظار تطبیق | `I0` | موعد poller |
| `dlr_poll_step` | `SMALLINT` | `N` | `0` | >= 0 | `I0` | مرحلهٔ تطبیق |
| `attempt_started_at` | `TIMESTAMPTZ` | `Y` | — | پس از claim و پیش از I/O | `I0` | مرجع زمان تصمیم‌گیری |
| `created_at` | `TIMESTAMPTZ` | `N` | `now()` | ثابت | `I0` | ایجاد تلاش |
| `updated_at` | `TIMESTAMPTZ` | `N` | `now()` | >= created_at | `I0` | تغییر |

```sql
ALTER TABLE sms_dispatch_attempts ADD CONSTRAINT ck_sms_attempt_owner CHECK (
  (traffic_type = 'OTP' AND otp_dispatch_id IS NOT NULL AND otp_dispatch_created_at IS NOT NULL AND client_app_id IS NOT NULL
   AND campaign_recipient_id IS NULL AND campaign_id IS NULL AND otp_template_id IS NOT NULL AND line_type = 'SERVICE_PATTERN' AND attempt_no BETWEEN 1 AND 2)
  OR
  (traffic_type = 'CAMPAIGN' AND campaign_recipient_id IS NOT NULL AND campaign_id IS NOT NULL
   AND otp_dispatch_id IS NULL AND otp_dispatch_created_at IS NULL AND client_app_id IS NULL AND otp_template_id IS NULL AND line_type = 'PROMOTIONAL' AND attempt_no > 0)
);
ALTER TABLE sms_dispatch_attempts ADD CONSTRAINT fk_sms_attempt_otp FOREIGN KEY (otp_dispatch_id, otp_dispatch_created_at, client_app_id) REFERENCES otp_dispatch_keys (dispatch_id, dispatch_created_at, client_app_id);
ALTER TABLE sms_dispatch_attempts ADD CONSTRAINT fk_sms_attempt_campaign FOREIGN KEY (campaign_recipient_id, campaign_id) REFERENCES campaign_recipients (campaign_recipient_id, campaign_id);
ALTER TABLE sms_dispatch_attempts ADD CONSTRAINT fk_sms_attempt_line FOREIGN KEY (provider_id, line_id, line_type) REFERENCES sms_sender_lines (provider_id, line_id, line_type);
ALTER TABLE sms_dispatch_attempts ADD CONSTRAINT fk_sms_attempt_template FOREIGN KEY (otp_template_id, provider_id, line_id) REFERENCES otp_templates (template_id, provider_id, line_id);
ALTER TABLE sms_dispatch_attempts ADD CONSTRAINT fk_sms_attempt_tariff FOREIGN KEY (tariff_id, provider_id) REFERENCES provider_tariffs (tariff_id, provider_id);
CREATE UNIQUE INDEX ux_sms_attempt_otp_no ON sms_dispatch_attempts (otp_dispatch_id, attempt_no) WHERE traffic_type = 'OTP';
CREATE UNIQUE INDEX ux_sms_attempt_otp_route ON sms_dispatch_attempts (otp_dispatch_id, provider_id) WHERE traffic_type = 'OTP';
CREATE UNIQUE INDEX ux_sms_attempt_campaign_no ON sms_dispatch_attempts (campaign_recipient_id, attempt_no) WHERE traffic_type = 'CAMPAIGN';
CREATE UNIQUE INDEX ux_sms_attempt_campaign_live ON sms_dispatch_attempts (campaign_recipient_id) WHERE traffic_type = 'CAMPAIGN' AND outcome IN ('IN_FLIGHT','AMBIGUOUS','ACCEPTED');
CREATE UNIQUE INDEX ux_sms_attempt_local_id ON sms_dispatch_attempts (provider_id, local_id);
CREATE UNIQUE INDEX ux_sms_attempt_vendor_id ON sms_dispatch_attempts (provider_id, provider_message_id) WHERE provider_message_id IS NOT NULL;
CREATE UNIQUE INDEX ux_sms_attempt_provider ON sms_dispatch_attempts (attempt_id, provider_id, traffic_type);
CREATE UNIQUE INDEX ux_sms_attempt_ledger_scope ON sms_dispatch_attempts (attempt_id, traffic_type, reference_dispatch_id, scope_id, provider_id, line_id, tariff_id);
CREATE INDEX ix_sms_attempt_dlr_due ON sms_dispatch_attempts (traffic_type, next_dlr_poll_at, attempt_id) WHERE next_dlr_poll_at IS NOT NULL;
```

`BR-SMS-203` ایجاد تلاش و برآورد با قفل dispatch یا گیرنده و کلید یکتا پیش از I/O ثبت می‌شوند. worker پیش از تماس، `attempt_started_at` را ثبت می‌کند. ازسرگیری بعد از این نقطه به تطبیق یا تصمیم سیاست می‌رود. retry بروکر تماس همان تلاش را تکرار نمی‌کند. برای OTP، انتخاب تلاش دوم با قفل dispatch و کنترل پترن، حساب ثانویه و پوشش معتبر انجام می‌شود. پاسخ نامعلوم همراه `local_id` در صف DLR همان ترافیک رویت می‌شود. بدون قابلیت تطبیق معتبر، گزارش در انتظار انتساب باقی می‌ماند و فقدان DLR اثبات عدم پذیرش نیست.

#### `event_dedup_keys`

ذخیره‌سازی رجیستری غیرپارتیشن‌دار هویت رویداد میان ماه‌ها. حجم ۱۲ماهه `24,000,000` سطر، حدود `3,456 MB` heap. نگهداری هم‌زمان با داده یا طولانی‌تر از بازپخش؛ فقط پس از حذف مرجع و خروج از پنجرهٔ ورود قابل کاهش.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `namespace` | `TEXT` | `N` | — | جزء PK، CLICK، DLR_CAMPAIGN، DLR_OTP یا BILLING | `I0` | جداسازی مصرف‌کنندگان |
| `dedup_key` | `BYTEA` | `N` | — | جزء PK، 32 بایت digest هویت قطعی | `P1` | کلید پایدار |
| `event_at` | `TIMESTAMPTZ` | `N` | — | زمان اولین ثبت قطعی یا Edge برای CLICK | `I0` | مرجع پارتیشن |
| `expires_at` | `TIMESTAMPTZ` | `N` | — | >= event_at و تابع دورهٔ نگهداری نوع | `I0` | پاک‌سازی پس از قطع مرجع |

```sql
ALTER TABLE event_dedup_keys ADD PRIMARY KEY (namespace, dedup_key);
CREATE UNIQUE INDEX ux_event_dedup_partition_ref ON event_dedup_keys (namespace, dedup_key, event_at);
CREATE INDEX ix_event_dedup_expiry ON event_dedup_keys (expires_at, namespace);
```

`BR-SYS-201` ابتدا INSERT رجیستری و سپس INSERT رویداد و اثرهای جانبی در یک commit انجام می‌شود. در تعارض `(namespace,dedup_key)`، `event_at` سابق و نتیجهٔ قبلی معتبر است. اختلاف محتوای هم‌کلید، تعارض برای بررسی است. `CLICK` از UUID رخداد، DLR از مرجع نرمال حساب/پیام و هویت گزارش یا امضای canonical وضعیت، و `BILLING` از کوشش و هویت ثابت سند مالی استفاده می‌کنند. زمان مشاهدهٔ webhook یا poll به‌تنهایی کلید تکرارپذیری نیست.

#### `sms_dlr_events`

ذخیره‌سازی inbox و تاریخچهٔ DLR با `RANGE (received_at)` ماهانه. حجم ۱۲ماهه `13,000,000` سطر، حدود `4,992 MB` heap. نگهداری `RET-DLR`، نگهداری نتیجهٔ نرمال و حذف گزارش خام.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `received_at` | `TIMESTAMPTZ` | `N` | — | جزء PK و RANGE، زمان اولین ثبت | `I0` | زمان پذیرش inbox |
| `dlr_event_id` | `UUID` | `N` | — | جزء PK، UUIDv7 | `P1` | شناسهٔ رخداد |
| `traffic_type` | `traffic_type` | `N` | — | مطابق lane و نوع حساب | `I0` | جداکنندهٔ OTP و کمپین |
| `dedup_namespace` | `TEXT` | `N` | — | DLR_OTP برای OTP، DLR_CAMPAIGN برای CAMPAIGN | `I0` | دامنهٔ ثبت |
| `dedup_key` | `BYTEA` | `N` | — | 32 بایت، FK رجیستری با received_at | `P1` | کلید canonical |
| `provider_id` | `UUID` | `N` | — | FK sms_providers | `I0` | حساب منبع |
| `attempt_id` | `UUID` | `Y` | — | FK مرکب با provider_id و traffic_type | `P1` | ممکن است در inbox هنوز منتسب نشده باشد |
| `local_id` | `VARCHAR(100)` | `Y` | — | مرجع تأییدشدهٔ آداپتور | `P1` | کلید استعلام |
| `provider_message_id` | `VARCHAR(160)` | `Y` | — | حداقل یکی از attempt_id، local_id یا provider_message_id لازم | `P1` | مرجع تحویل بیرونی |
| `ingest_source` | `TEXT` | `N` | — | WEBHOOK یا POLL | `I0` | مسیر ورود |
| `provider_event_id` | `VARCHAR(160)` | `Y` | — | فقط شناسهٔ غیرحساس | `P1` | مرجع ثبت فروشنده |
| `provider_reported_at` | `TIMESTAMPTZ` | `Y` | — | زمان معتبر ارائه‌دهنده | `I0` | زمان گزارش |
| `reported_status` | `sms_delivery_status` | `N` | — | وضعیت canonical پذیرفته‌شده برای DLR | `I0` | نتیجهٔ مشاهده |
| `provider_status_code` | `VARCHAR(64)` | `Y` | — | کد نرمال، بدون payload | `I0` | جزئیات تطبیق |
| `processing_status` | `TEXT` | `N` | `PENDING` | PENDING، APPLIED یا QUARANTINED | `I0` | وضعیت inbox |
| `processed_at` | `TIMESTAMPTZ` | `Y` | — | برای نتیجهٔ نهایی لازم | `I0` | زمان پردازش |

```sql
ALTER TABLE sms_dlr_events ADD PRIMARY KEY (received_at, dlr_event_id);
ALTER TABLE sms_dlr_events ADD CONSTRAINT ck_sms_dlr_lane CHECK (
  (traffic_type = 'OTP' AND dedup_namespace = 'DLR_OTP') OR
  (traffic_type = 'CAMPAIGN' AND dedup_namespace = 'DLR_CAMPAIGN')
);
ALTER TABLE sms_dlr_events ADD CONSTRAINT fk_sms_dlr_attempt FOREIGN KEY (attempt_id, provider_id, traffic_type) REFERENCES sms_dispatch_attempts (attempt_id, provider_id, traffic_type);
ALTER TABLE sms_dlr_events ADD CONSTRAINT fk_sms_dlr_dedup FOREIGN KEY (dedup_namespace, dedup_key, received_at) REFERENCES event_dedup_keys (namespace, dedup_key, event_at);
CREATE UNIQUE INDEX ux_sms_dlr_replay ON sms_dlr_events (received_at, dedup_namespace, dedup_key);
CREATE INDEX ix_sms_dlr_attempt_time ON sms_dlr_events (attempt_id, received_at DESC) WHERE attempt_id IS NOT NULL;
CREATE INDEX ix_sms_dlr_pending ON sms_dlr_events (traffic_type, received_at, dlr_event_id) WHERE processing_status = 'PENDING';
```

`BR-SMS-204` تطبیق با هویت حساب، نوع خط و مرجع تلاش انجام می‌شود. DLR معتبر ولی بدون انتساب قطعی در `QUARANTINED` باقی می‌ماند. اتصال آن به تلاش فقط پس از شاهد قابل بررسی انجام می‌شود. پیام دیررس تاریخچه می‌سازد و بدون قاعدهٔ بخش ۵ وضعیت نهایی را پس نمی‌زند. برنامهٔ استعلام پذیرفته‌شده‌ها مطابق `ADR-004-A1` است. استعلام ابهام به `local_id` یا مرجع معتبر مستقل هر تلاش متکی است. پس از پایان پنجرهٔ تطبیق، مشاهدهٔ دیررس هنوز می‌تواند سند مالی معتبر ایجاد کند.

#### `sms_cost_ledger`

ذخیره‌سازی دفتر فقط‌افزودنی، `RANGE (created_at)` ماهانه. حجم ۱۲ماهه `10,000,000` سطر، حدود `4,480 MB` heap. نگهداری `RET-FIN`، بایگانی تغییرناپذیر با کنترل شمار و جمع.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `created_at` | `TIMESTAMPTZ` | `N` | — | جزء PK و RANGE، زمان قطعی درج | `I0` | مهر ثبت مالی |
| `ledger_entry_id` | `UUID` | `N` | — | جزء PK، UUIDv7 | `P1` | شناسهٔ مدخل |
| `dedup_namespace` | `TEXT` | `N` | `BILLING` | فقط BILLING | `I0` | دامنهٔ تکرارپذیری |
| `dedup_key` | `BYTEA` | `N` | — | 32 بایت، FK مرکب registry | `P1` | شناسهٔ پایدار واقعیت مالی |
| `traffic_type` | `traffic_type` | `N` | — | XOR کمپین و برنامه | `I0` | CAMPAIGN یا OTP |
| `campaign_id` | `UUID` | `Y` | — | فقط CAMPAIGN | `P1` | صاحب هزینه |
| `client_app_id` | `UUID` | `Y` | — | فقط OTP | `P1` | صاحب هزینه |
| `scope_id` | `UUID` | `N` | `GENERATED ALWAYS` | COALESCE(client_app_id,campaign_id) STORED | `P1` | قلمرو FK مرکب |
| `reference_dispatch_id` | `UUID` | `N` | — | جزء FK کوشش | `P1` | dispatch منطقی یا گیرندهٔ کمپین |
| `attempt_id` | `UUID` | `N` | — | جزء FK مرکب sms_dispatch_attempts | `P1` | کوشش صورتحساب‌پذیر واقعی |
| `provider_id` | `UUID` | `N` | — | جزء FK کوشش و تعرفه | `I0` | حساب هزینه |
| `line_id` | `UUID` | `N` | — | جزء FK کوشش | `I0` | خط |
| `tariff_id` | `UUID` | `N` | — | جزء FK کوشش و تعرفه | `I0` | نسخهٔ مؤثر |
| `encoding` | `sms_encoding` | `N` | — | جزء FK تعرفه | `I0` | رمزگذاری برآورد |
| `part_count` | `INTEGER` | `N` | — | > 0 | `I0` | قطعهٔ مرجع تعرفه |
| `unit_tariff_irr` | `BIGINT` | `N` | — | >= 0، جزء FK تعرفه | `I0` | نرخ نسخهٔ ثابت |
| `estimated_cost_irr` | `BIGINT` | `N` | — | >= 0، برآورد همان کوشش | `I0` | برای همهٔ ثبت‌های همان کوشش ثابت |
| `final_billed_cost_irr` | `BIGINT` | `Y` | — | NULL در ESTIMATE، در ثبت مالی مبلغ خالص تجمعی >= 0 | `I0` | پس از این رویداد |
| `billed_delta_irr` | `BIGINT` | `N` | `0` | صفر در ESTIMATE، REFUND منفی | `I0` | تغییر خالص قابل جمع |
| `entry_type` | `cost_entry_type` | `N` | — | enum | `I0` | برآورد، تطبیق یا بازپرداخت |
| `provider_fact_ref` | `VARCHAR(160)` | `Y` | — | برای ثبت مالی واقعی لازم، بدون PII | `P1` | سطر صورتحساب یا بازپرداخت |
| `delivery_status` | `sms_delivery_status` | `N` | — | عکس وضعیت در زمان ثبت | `I0` | مدرک تطبیق |

```sql
ALTER TABLE sms_cost_ledger ADD PRIMARY KEY (created_at, ledger_entry_id);
ALTER TABLE sms_cost_ledger ADD CONSTRAINT ck_sms_cost_ledger_scope CHECK (
  (traffic_type = 'OTP' AND client_app_id IS NOT NULL AND campaign_id IS NULL) OR
  (traffic_type = 'CAMPAIGN' AND campaign_id IS NOT NULL AND client_app_id IS NULL)
);
ALTER TABLE sms_cost_ledger ADD CONSTRAINT ck_sms_cost_entry CHECK (
  (entry_type = 'ESTIMATE' AND final_billed_cost_irr IS NULL AND billed_delta_irr = 0 AND provider_fact_ref IS NULL)
  OR (entry_type <> 'ESTIMATE' AND final_billed_cost_irr IS NOT NULL AND final_billed_cost_irr >= 0 AND provider_fact_ref IS NOT NULL
      AND (entry_type <> 'REFUND' OR billed_delta_irr < 0))
);
ALTER TABLE sms_cost_ledger ADD CONSTRAINT fk_sms_cost_attempt FOREIGN KEY (attempt_id, traffic_type, reference_dispatch_id, scope_id, provider_id, line_id, tariff_id) REFERENCES sms_dispatch_attempts (attempt_id, traffic_type, reference_dispatch_id, scope_id, provider_id, line_id, tariff_id);
ALTER TABLE sms_cost_ledger ADD CONSTRAINT fk_sms_cost_tariff FOREIGN KEY (tariff_id, provider_id, encoding, unit_tariff_irr) REFERENCES provider_tariffs (tariff_id, provider_id, encoding, unit_tariff_irr);
ALTER TABLE sms_cost_ledger ADD CONSTRAINT fk_sms_cost_dedup FOREIGN KEY (dedup_namespace, dedup_key, created_at) REFERENCES event_dedup_keys (namespace, dedup_key, event_at);
CREATE UNIQUE INDEX ux_sms_cost_replay ON sms_cost_ledger (created_at, dedup_namespace, dedup_key);
CREATE INDEX ix_sms_cost_attempt_time ON sms_cost_ledger (attempt_id, created_at DESC, ledger_entry_id DESC);
CREATE INDEX ix_sms_cost_campaign_time ON sms_cost_ledger (campaign_id, created_at DESC) WHERE campaign_id IS NOT NULL;
CREATE INDEX ix_sms_cost_app_time ON sms_cost_ledger (client_app_id, created_at DESC) WHERE client_app_id IS NOT NULL;
CREATE INDEX ix_sms_cost_provider_time ON sms_cost_ledger (provider_id, created_at DESC);
```

`BR-SMS-205` یک `ESTIMATE` به‌ازای کوشش و یک مدخل جدید به‌ازای واقعیت مالی معتبر ثبت می‌شود. تراکنش دفتر، کوشش را قفل می‌کند، واقعیت مالی را در رجیستری claim می‌کند و `billed_delta_irr = final_billed_cost_irr - prior_net_irr` را از ماندهٔ تأییدشدهٔ همان کوشش با احتساب بایگانی می‌سازد. اولین مانده مبلغ صفر دارد. ترتیب و نسخهٔ سند مالی به‌ازای حساب کنترل می‌شود تا صورت‌حساب تجمعی دیررس مبلغ اخیر را بازنویسی نکند. وضعیت DLR به‌تنهایی سند مبلغ نیست. جمع برآورد فقط سطرهای `ESTIMATE` را می‌خواند. مبلغ قطعی کمپین یا OTP جمع `billed_delta_irr` همهٔ کوشش‌های مربوط است. برای OTP دوپذیرش، هر دو کوشش حتی پس از پایان اعتبار OTP جدا تطبیق می‌شوند.

#### `message_outbox`

ذخیره‌سازی outbox تراکنشی با `LIST (lane)` و نقش انتشار جدا. حجم ۱۲ماهه `19,000,000` سطر، حدود `3,800 MB` heap. نگهداری `RET-OPS`، دادهٔ موقت و حذف با رکورد وضعیت پس از تحویل.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `lane` | `TEXT` | `N` | — | جزء PK، OTP_DISPATCH، OTP_DLR، BULK_DISPATCH، BULK_DLR، CLICK_FORWARD یا OCR_EXTRACT | `I0` | قلمرو انتشار |
| `outbox_id` | `UUID` | `N` | — | جزء PK، UUIDv7 | `P1` | شناسهٔ کار |
| `reference_id` | `UUID` | `N` | — | ارجاع بدون بدنه، بر اساس lane | `P1` | dispatch/recipient/DLR/event/image |
| `reference_at` | `TIMESTAMPTZ` | `Y` | — | برای مرجع پارتیشن‌دار لازم | `I0` | زمان مرجع |
| `event_key` | `BYTEA` | `N` | — | 32 بایت، UNIQUE همراه lane | `P1` | کلید پایدار انتشار |
| `available_at` | `TIMESTAMPTZ` | `N` | `now()` | زمان claim | `I0` | کار آماده |
| `locked_until` | `TIMESTAMPTZ` | `Y` | — | هم‌تهی با claim_token | `I0` | lease موقت |
| `claim_token` | `UUID` | `Y` | — | هم‌تهی با locked_until | `S1` | lease مالک |
| `published_at` | `TIMESTAMPTZ` | `Y` | — | فقط پس از publisher confirm یا ثبت پاسخ Matomo | `I0` | اتمام موفق |
| `dead_at` | `TIMESTAMPTZ` | `Y` | — | فقط در شکست نهایی، هم‌زمان با published_at ممنوع | `I0` | اتمام ناموفق |
| `attempt_count` | `SMALLINT` | `N` | `0` | >= 0 | `I0` | شمار تحویل |
| `created_at` | `TIMESTAMPTZ` | `N` | `now()` | — | `I0` | ثبت تراکنشی |

```sql
ALTER TABLE message_outbox ADD PRIMARY KEY (lane, outbox_id);
CREATE UNIQUE INDEX ux_message_outbox_event ON message_outbox (lane, event_key);
CREATE INDEX ix_message_outbox_available ON message_outbox (lane, available_at, outbox_id) WHERE published_at IS NULL AND dead_at IS NULL;
CREATE INDEX ix_message_outbox_retention ON message_outbox (lane, created_at) WHERE published_at IS NOT NULL OR dead_at IS NOT NULL;
```

`BR-SYS-202` برای هر lane یک پارتیشن و نقش لازم تعریف می‌شود. `OTP_DISPATCH` به `otp.dispatch`، `OTP_DLR` به `otp.dlr.reconcile`، `BULK_DISPATCH` به `campaign.bulk`، `BULK_DLR` به `dlr.reconcile` و `OCR_EXTRACT` به `ocr.extract` می‌روند. `CLICK_FORWARD` کار خصوصی Matomo پس از ورود `analytics.click` است. هر نقش فقط به leaf lane خودش دسترسی دارد و parent به relayها grant نمی‌شود. هویت مرجع از تراکنش نویسنده تضمین می‌شود. claim با `FOR UPDATE SKIP LOCKED` در همان leaf و lease قابل تمدید انجام می‌شود. ACK مصرف‌کننده پس از commit است. تأیید نامعلوم بازپخش با همان هویت را در broker ممکن می‌کند، اما Matomo بعد از I/O مبهم بدون امکان تشخیص تحویل دوباره فراخوانی نمی‌شود.


### 3.7. ورود تصویر محلی و بازبینی

#### `ocr_table_templates`

ذخیره‌سازی نسخهٔ ثابت تعریف جدول چاپی. حجم ۱۲ماهه `120` سطر، حدود `0.492 MB` heap. نگهداری نگهداری نسخهٔ مصرف‌شده در دسته و بازنشستگی قالب قبلی.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `template_id` | `UUID` | `N` | — | PK، UUIDv7 | `I0` | شناسهٔ یک نسخه |
| `template_key` | `VARCHAR(64)` | `N` | — | slug ثابت | `I0` | هویت قالب |
| `template_version` | `INTEGER` | `N` | — | > 0 و UNIQUE همراه template_key | `I0` | نسخه |
| `name_fa` | `VARCHAR(120)` | `N` | — | غیرخالی | `I0` | نام نمایشی |
| `layout` | `JSONB` | `N` | — | ابعاد مرجع، grid و مختصات معتبر | `I0` | پروفایل برداشت |
| `field_mapping` | `JSONB` | `N` | — | نگاشت ستون به core یا کلید رجیستری مجاز | `I0` | قرارداد ستون |
| `created_by` | `UUID` | `N` | — | FK admin_users | `P1` | سازنده |
| `created_at` | `TIMESTAMPTZ` | `N` | `now()` | — | `I0` | ایجاد |
| `retired_at` | `TIMESTAMPTZ` | `Y` | — | >= created_at | `I0` | توقف ورود جدید |

```sql
CREATE UNIQUE INDEX ux_ocr_templates_version ON ocr_table_templates (template_key, template_version);
CREATE INDEX ix_ocr_templates_active ON ocr_table_templates (template_key, template_version DESC) WHERE retired_at IS NULL;
```

`BR-OCR-201` `layout` شامل `schema_version`، `reference_width`، `reference_height`، `body_top`، `row_height` و آرایهٔ `columns` با `column_key` و `x1/x2` است. مختصات در دستگاه تصویر dewarp‌شده و با `0 <= x1 < x2 <= reference_width` کنترل می‌شوند. `field_mapping` برای هر کلید ستون، `target` و `recognition_profile` از `NUMERIC_PHONE`، `NUMERIC_AGE` یا `PERSIAN_TEXT` دارد. شماره دقیقاً یک ستون لازم دارد. برای نسخهٔ مصرف‌شده تغییر محتوا مجاز نیست.

#### `import_batches`

ذخیره‌سازی مرجع `OCR Staging Batch` و قفل بازبینی/ثبت. حجم ۱۲ماهه `1,200` سطر، حدود `0.73 MB` heap. نگهداری `RET-OCR`، فرادادهٔ بدون محتوای OCR برای منشأ مخاطب حفظ می‌شود.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `import_batch_id` | `UUID` | `N` | — | PK، UUIDv7 | `P1` | هویت دسته |
| `template_id` | `UUID` | `N` | — | FK ocr_table_templates | `I0` | نسخهٔ ثابت قالب |
| `status` | `ocr_batch_status` | `N` | `UPLOADED` | چرخهٔ بخش ۵ | `I0` | وضعیت دسته |
| `merge_policy` | `ocr_merge_policy` | `Y` | — | قبل از تأیید commit لازم | `I0` | سیاست ادغام |
| `source_image_count` | `INTEGER` | `N` | `0` | >= 0 | `I0` | تعداد منابع ثبت‌شده |
| `staged_row_count` | `INTEGER` | `N` | `0` | >= 0 | `I0` | تعداد ردیف نتیجه |
| `approved_row_count` | `INTEGER` | `N` | `0` | 0..staged_row_count | `I0` | مجموع ردیف تأییدشده |
| `review_revision` | `BIGINT` | `N` | `1` | > 0 | `I0` | نسخهٔ مجموعهٔ بازبینی |
| `approved_revision` | `BIGINT` | `Y` | — | در زمان commit دقیقاً برابر review_revision | `I0` | نسخهٔ تأیید سراسری |
| `commit_key` | `UUID` | `Y` | — | برای COMMITTING و COMPLETED لازم، یکتا | `P1` | تکرارپذیری تلاش ثبت |
| `uploaded_by` | `UUID` | `N` | — | FK admin_users | `P1` | بارگذار |
| `approved_by` | `UUID` | `Y` | — | FK admin_users، هم‌تهی با approved_revision | `P1` | عامل تأیید |
| `committed_by` | `UUID` | `Y` | — | FK admin_users، هم‌تهی با committed_at | `P1` | عامل ثبت |
| `committed_at` | `TIMESTAMPTZ` | `Y` | — | فقط COMPLETED، >= created_at | `I0` | زمان ثبت اتمیک |
| `purged_at` | `TIMESTAMPTZ` | `Y` | — | فقط پس از احراز نبود اصل و تمام مشتقات همهٔ منابع دسته | `I0` | رسید حذف فیزیکی دسته |
| `purge_status` | `TEXT` | `Y` | — | NULL قبل از تصمیم نهایی، سپس PENDING، RETRYING، DEAD_LETTER یا PURGED | `I0` | وضعیت داخلی حذف، مستقل از status |
| `failure_reason_code` | `VARCHAR(64)` | `Y` | — | کد استاندارد، بدون raw payload | `I0` | علت خطا |
| `created_at` | `TIMESTAMPTZ` | `N` | `now()` | ثابت | `I0` | زمان ایجاد |
| `updated_at` | `TIMESTAMPTZ` | `N` | `now()` | >= created_at | `I0` | آخرین تغییر |

```sql
ALTER TABLE import_batches ADD CONSTRAINT ck_import_batches_purge CHECK (
  (status IN ('COMPLETED', 'CANCELLED')) = (purge_status IS NOT NULL)
  AND (purge_status IS NULL OR purge_status IN ('PENDING','RETRYING','DEAD_LETTER','PURGED'))
  AND (purged_at IS NOT NULL) = (purge_status IS NOT DISTINCT FROM 'PURGED')
);
CREATE UNIQUE INDEX ux_import_batches_commit_key ON import_batches (commit_key) WHERE commit_key IS NOT NULL;
CREATE INDEX ix_import_batches_active ON import_batches (status, updated_at, import_batch_id) WHERE status IN ('UPLOADED','PREPROCESSING','EXTRACTING','READY_FOR_REVIEW','COMMITTING');
CREATE INDEX ix_import_batches_uploader ON import_batches (uploaded_by, created_at DESC);
```

#### `import_source_images`

ذخیره‌سازی فرادادهٔ تصویر در DB، فایل و مشتقات در MinIO خصوصی. حجم ۱۲ماهه `12,000` سطر، حدود `10.752 MB` heap. نگهداری `RET-OCR`، purge فیزیکی نسخهٔ اصل و مشتقات با حفظ فرادادهٔ حداقلی.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `source_image_id` | `UUID` | `N` | — | PK، UUIDv7 | `P1` | شناسه |
| `import_batch_id` | `UUID` | `N` | — | FK import_batches | `P1` | مالک |
| `sha256` | `BYTEA` | `N` | — | 32 بایت از محتوای اصل، UNIQUE در همان دسته | `P1` | هش تکرار |
| `duplicate_of_image_id` | `UUID` | `Y` | — | FK به سطر قبلی که همین SHA-256 دارد | `P1` | تکرار بین دسته‌ای |
| `object_key` | `VARCHAR(512)` | `Y` | — | کلید داخلی بدون نام شخص، فقط تا حذف فایل | `P2` | کلید اصل در bucket خصوصی |
| `object_version_id` | `VARCHAR(256)` | `Y` | — | نسخهٔ MinIO برای حذف دقیق | `P1` | مرجع شیء اصل |
| `derived_objects` | `JSONB` | `N` | `'[]'::jsonb` | آرایهٔ key/version خصوصی | `P2` | مشتقات و برش‌ها |
| `content_type` | `VARCHAR(64)` | `N` | — | MIME از allowlist معتبر و محتوای بررسی‌شده | `I0` | نوع فایل |
| `size_bytes` | `BIGINT` | `N` | — | > 0 و تا سقف ingest | `I0` | حجم اصل |
| `purge_after_at` | `TIMESTAMPTZ` | `Y` | — | موعد بدون تأخیر از تراکنش COMPLETED یا CANCELLED | `I0` | موعد حذف |
| `purged_at` | `TIMESTAMPTZ` | `Y` | — | >= purge_after_at و تنها پس از موفقیت کامل | `I0` | رسید حذف |
| `purge_error_code` | `VARCHAR(64)` | `Y` | — | کد بدون نام فایل یا محتوا | `I0` | خطای قابل تلاش مجدد |
| `created_at` | `TIMESTAMPTZ` | `N` | `now()` | — | `I0` | زمان دریافت |

```sql
CREATE UNIQUE INDEX ux_import_images_batch_hash ON import_source_images (import_batch_id, sha256);
CREATE UNIQUE INDEX ux_import_images_scope ON import_source_images (source_image_id, import_batch_id);
CREATE INDEX ix_import_images_hash ON import_source_images (sha256, created_at);
CREATE INDEX ix_import_images_purge ON import_source_images (purge_after_at, source_image_id) WHERE purged_at IS NULL AND purge_after_at IS NOT NULL;
```

تکرار در همان دسته به مرجع موجود برمی‌گردد. در دسته‌های متفاوت نخستین تصویر با هش یکسان در تراکنش تحت قفل کلید هش جست‌وجو و تکرار برای بازبین علامت‌گذاری می‌شود. حذف فایل قبلی به معنی معتبر بودن نتیجهٔ استخراج برای دستهٔ تازه نیست.

#### `staged_contacts`

ذخیره‌سازی خروجی ساخت‌یافتهٔ موقت و وضعیت تصمیم انسانی. حجم ۱۲ماهه `480,000` سطر، حدود `768 MB` heap. نگهداری `RET-OCR`، PII موقت مستقل از سابقهٔ منشأ مخاطب حذف می‌شود.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `staged_contact_id` | `UUID` | `N` | — | PK، UUIDv7 | `P1` | شناسهٔ ردیف |
| `import_batch_id` | `UUID` | `N` | — | FK مرکب import_source_images، جزء دامنهٔ بازبینی | `P1` | دسته |
| `source_image_id` | `UUID` | `N` | — | FK مرکب import_source_images | `P1` | تصویر |
| `source_row_index` | `INTEGER` | `N` | — | >= 0 و UNIQUE با تصویر | `I0` | اندیس ردیف در قالب |
| `source_regions` | `JSONB` | `N` | `'{}'::jsonb` | شیء ارجاع ستون و مختصات تصویر | `P1` | نمای کنار تصویر |
| `raw_extracted_payload` | `JSONB` | `N` | — | شیء خروجی خام نسخه‌دار، بدون چاپ در log | `P2` | همان مقادیر استخراج‌شده |
| `phone_e164` | `phone_e164_t` | `Y` | — | NULL برای شمارهٔ نامعتبر تا اصلاح، برای تأیید لازم | `P2` | شمارهٔ ویرایش‌شده یا نرمال |
| `first_name` | `VARCHAR(100)` | `Y` | — | trim و نرمال | `P2` | نام |
| `last_name` | `VARCHAR(100)` | `Y` | — | trim و نرمال | `P2` | نام خانوادگی |
| `gender` | `contact_gender` | `Y` | — | enum | `P2` | جنسیت |
| `birth_date` | `DATE` | `Y` | — | میلادی پس از تبدیل جلالی | `P2` | روز تولد |
| `birth_year` | `SMALLINT` | `Y` | — | 1..9999 و همسان با تاریخ در صورت وجود | `P2` | سال تولد |
| `age_recorded_at` | `TIMESTAMPTZ` | `Y` | — | مستلزم سال تخمینی و بدون تاریخ دقیق | `P2` | زمان نمونه |
| `province_id` | `SMALLINT` | `Y` | — | FK iran_provinces | `P2` | استان |
| `city_id` | `INTEGER` | `Y` | — | اگر پر است province_id پر و FK مرکب معتبر | `P2` | شهر |
| `custom_attributes` | `JSONB` | `N` | `'{}'::jsonb` | رجیستری هنگام commit دوباره بررسی می‌شود | `P2` | ویژگی‌های نرمال |
| `field_confidence` | `JSONB` | `N` | — | شیء با مقادیر عددی 0..1 و همان کلیدهای فیلد | `P1` | اطمینان هر فیلد |
| `row_classification` | `ocr_row_classification` | `N` | — | گروه نتیجهٔ تکرار و اعتبارسنجی | `I0` | طبقه‌بندی ردیف |
| `validation_errors` | `JSONB` | `N` | `'[]'::jsonb` | آرایهٔ object با field و code و severity | `I0` | بدون مقدار خام |
| `matched_contact_id` | `UUID` | `Y` | — | FK contacts | `P1` | رکورد موجود در زمان ارزیابی |
| `matched_contact_version` | `BIGINT` | `Y` | — | > 0، هم‌تهی با matched_contact_id | `I0` | نسخه برای تشخیص تعارض |
| `reviewer_edits` | `JSONB` | `N` | `'{}'::jsonb` | شیء patch مجاز، قابل اعمال به فیلدهای تعریف‌شده | `P2` | مقادیر بازبین |
| `approval_decision` | `TEXT` | `N` | `PENDING` | PENDING، APPROVED یا REJECTED | `I0` | تصمیم |
| `reviewed_revision` | `BIGINT` | `Y` | — | برای تصمیم نهایی لازم | `I0` | نسخهٔ دسته |
| `reviewed_by` | `UUID` | `Y` | — | FK admin_users، برای تصمیم نهایی لازم | `P1` | بازبین |
| `reviewed_at` | `TIMESTAMPTZ` | `Y` | — | برای تصمیم نهایی لازم | `I0` | زمان بازبینی |
| `created_at` | `TIMESTAMPTZ` | `N` | `now()` | — | `I0` | زمان دریافت نتیجه |
| `updated_at` | `TIMESTAMPTZ` | `N` | `now()` | >= created_at | `I0` | زمان ثبت نتیجه یا ویرایش |

```sql
ALTER TABLE staged_contacts ADD CONSTRAINT fk_staged_contacts_image FOREIGN KEY (source_image_id, import_batch_id) REFERENCES import_source_images (source_image_id, import_batch_id);
ALTER TABLE staged_contacts ADD CONSTRAINT fk_staged_contacts_city FOREIGN KEY (province_id, city_id) REFERENCES iran_cities (province_id, city_id);
ALTER TABLE staged_contacts ADD CONSTRAINT ck_staged_city_scope CHECK (city_id IS NULL OR province_id IS NOT NULL);
CREATE UNIQUE INDEX ux_staged_contacts_image_row ON staged_contacts (source_image_id, source_row_index);
CREATE INDEX ix_staged_contacts_phone_batch ON staged_contacts (import_batch_id, phone_e164) WHERE phone_e164 IS NOT NULL;
CREATE INDEX ix_staged_contacts_review ON staged_contacts (import_batch_id, approval_decision, row_classification, staged_contact_id);
```

`BR-OCR-202` worker فقط اصل خصوصی و API staging را می‌بیند و به `contacts` مجوز ندارد. Core رقم و نویسهٔ فارسی/عربی و شماره را نرمال، تاریخ جلالی را تبدیل و تطبیق شهر را اعتبارسنجی می‌کند. در شمارهٔ نامعتبر اولویت `INVALID` است. پس از آن تکرار درون دسته با ترتیب `(image.created_at, source_image_id, source_row_index)`، سپس `EXACT_DUPLICATE` یا `CONFLICT_UPDATE` در صورت وجود تماس، و در غیر این صورت `NEW` است. حداکثر یک ردیف نهایی برای هر شماره قابل تأیید است. Core دسته و ردیف‌های تماس موجود را قفل می‌کند و در ورود شمارهٔ تازه، تعارض یکتایی را به بازبینی جدید می‌فرستد. `SKIP_EXISTING` تماس موجود را نگه می‌دارد، `FILL_EMPTY_ONLY` فقط فیلد فاقد مقدار را پر می‌کند و `OVERWRITE_WITH_NEW` فقط مقادیر غیرتهیِ تأییدشده را جایگزین می‌کند. ردیف‌های بازبینی‌شده با بازپخش OCR جایگزین نمی‌شوند.


### 3.8. نقش مدیریتی و حسابرسی

#### `admin_users`

ذخیره‌سازی هویت سازمانی و نقش‌های کاربردی پنل. حجم ۱۲ماهه `150` سطر، حدود `0.062 MB` heap. نگهداری غیرفعال‌سازی، حفظ شناسهٔ غیرقابل تخصیص مجدد برای سابقهٔ ممیزی.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `admin_user_id` | `UUID` | `N` | — | PK، UUIDv7 | `P1` | شناسهٔ داخلی |
| `identity_issuer` | `TEXT` | `N` | — | مبدأ احراز هویت مجاز | `I0` | قلمرو هویت |
| `identity_subject` | `VARCHAR(256)` | `N` | — | UNIQUE همراه issuer | `P1` | شناسهٔ پایدار کاربر |
| `display_name` | `VARCHAR(120)` | `Y` | — | trim، بدون خروج در log | `P2` | نام نمایشی |
| `roles` | `TEXT[]` | `N` | `'{}'` | بدون NULL و تکرار، allowlist نقش‌ها | `I0` | مجوزهای کاربردی |
| `is_active` | `BOOLEAN` | `N` | `false` | true فقط با هویت معتبر و نقش فعال | `I0` | وضعیت دسترسی |
| `created_at` | `TIMESTAMPTZ` | `N` | `now()` | — | `I0` | ایجاد |
| `updated_at` | `TIMESTAMPTZ` | `N` | `now()` | >= created_at | `I0` | ویرایش |
| `disabled_at` | `TIMESTAMPTZ` | `Y` | — | اگر پر است is_active=false | `I0` | زمان لغو دسترسی |

```sql
CREATE UNIQUE INDEX ux_admin_users_identity ON admin_users (identity_issuer, identity_subject);
CREATE INDEX ix_admin_users_active_roles ON admin_users USING GIN (roles) WHERE is_active;
```

نقش‌های مجاز `PLATFORM_ADMIN`، `CAMPAIGN_MANAGER`، `CRM_OCR_OPERATOR` و `ANALYST` با `ACT-01` تا `ACT-04` متناظرند. نقش کاربردی به معنای نقش SQL نیست. وضعیت `is_active` در کنترل دسترسی Core بررسی می‌شود. ماتریس اختیار در `SPEC-05` تکمیل می‌شود.

#### `audit_logs`

ذخیره‌سازی سابقهٔ فقط‌افزودنی اقدام‌های مدیریتی و سرویس. حجم ۱۲ماهه `600,000` سطر، حدود `336 MB` heap. نگهداری `RET-AUDIT`، ثبت گزینشی همراه بایگانی و حذف تحت نقش نگهداری.

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `audit_log_id` | `UUID` | `N` | — | PK، UUIDv7 | `P1` | هویت رخداد |
| `actor_user_id` | `UUID` | `Y` | — | FK admin_users، XOR با actor_service | `P1` | عامل انسانی |
| `actor_service` | `VARCHAR(64)` | `Y` | — | شناسهٔ مجاز فرایند، XOR با actor_user_id | `I0` | عامل ماشینی |
| `action` | `VARCHAR(80)` | `N` | — | کد action از allowlist | `I0` | نوع عمل |
| `resource_type` | `VARCHAR(64)` | `N` | — | نام موجودیت مجاز | `I0` | دامنه |
| `resource_id` | `UUID` | `Y` | — | ارجاع منطقی بدون FK و فقط شناسهٔ داخلی | `P1` | موجودیت هدف |
| `operation_key` | `BYTEA` | `N` | — | UNIQUE، 32 بایت digest کلید عملیات و action | `P1` | جلوگیری از ممیزی تکراری |
| `trace_id` | `VARCHAR(64)` | `Y` | — | شناسه تصادفی، بدون payload | `P1` | هم‌بستگی |
| `outcome` | `TEXT` | `N` | — | SUCCEEDED، REJECTED یا FAILED | `I0` | نتیجه |
| `safe_details` | `JSONB` | `N` | `'{}'::jsonb` | شیء allowlist کد علت، نسخه و شمارش، فاقد دادهٔ خام | `I0` | فرادادهٔ حداقلی |
| `created_at` | `TIMESTAMPTZ` | `N` | `now()` | تغییرناپذیر | `I0` | زمان ثبت |

```sql
ALTER TABLE audit_logs ADD CONSTRAINT ck_audit_actor CHECK ((actor_user_id IS NOT NULL) <> (actor_service IS NOT NULL));
CREATE UNIQUE INDEX ux_audit_logs_operation ON audit_logs (operation_key);
CREATE INDEX ix_audit_logs_resource_time ON audit_logs (resource_type, resource_id, created_at DESC);
CREATE INDEX ix_audit_logs_actor_time ON audit_logs (actor_user_id, created_at DESC) WHERE actor_user_id IS NOT NULL;
CREATE INDEX ix_audit_logs_retention ON audit_logs (created_at);
```



## 4. قرارداد Redis

| Redis instance | سیاست حافظه و دسترسی |
| --- | --- |
| `redis-otp` | `noeviction`، شبکه و سخت‌افزار مستقل از bulk و Edge، TLS و ACL اختصاصی OTP. پوشش OTP با رمزگذاری AEAD و کلید بیرون Redis، بدون AOF/RDB و بدون backup. پذیرش تازه هنگام فقدان کنترل نرخ یا رزرو معتبر متوقف می‌شود. |
| `redis-edge` | `allkeys-lru`، شبکه و ACL جدا. کش قابل بازسازی از `v_edge_short_links` است. خرابی کش و miss هیچ اتصال به CRM ایجاد نمی‌کنند. |

| Key | Type and value | TTL / قواعد |
| --- | --- | --- |
| `otp:idem:{app}:{key_hmac}` | hash با `dispatch_id`، `created_at`، `fingerprint_hmac`، `state` و `owner_token` | حداکثر تا `idempotency_expires_at`. رزرو کوتاه‌مدت، سپس نتیجهٔ commit. رجیستری PostgreSQL در miss یا بازیابی منبع قطعی است. |
| `otp:sealed:{dispatch_id}` | string باینری با `version`، `key_id`، `nonce` و `ciphertext`. دادهٔ همراه رمز شامل dispatch، برنامه و نسخهٔ پترن است. | حداکثر تا `expires_at` همان dispatch و پس از قطعی شدن تصمیم ارسال پاک می‌شود. هیچ تمدید با retry یا failover مجاز نیست. |
| `otp:cd:{app}:{purpose}:{phone_hmac}` | string از `dispatch_id` مالک cooldown | `phone_cooldown_seconds` یا مقدار پایه. بازپخش همان کلید cooldown تازه ایجاد نمی‌کند. |
| `otp:hour:{phone_hmac}` | ZSET، عضو `dispatch_id` و score زمان پذیرش epoch ms | `3600 s` از آخرین درج، پنجرهٔ لغزان یک ساعت با حذف اعضای خارج از بازه. |
| `otp:day:{phone_hmac}` | ZSET با همان قرارداد | `86400 s` از آخرین درج، پنجرهٔ لغزان ۲۴ ساعت. |
| `otp:hour:app:{app}:{phone_hmac}` و `otp:day:app:{app}:{phone_hmac}` | ZSET متناظر برای override برنامه، حد عمومی تلفن جدا اعمال می‌شود. | `3600/86400 s` بر اساس پنجره. در صورت نبود override ایجاد نمی‌شوند. |
| `otp:rps:{app}` | hash با `tokens_milli` و `refill_at_ms`، token bucket با نرخ و ظرفیت برابر `rps_limit` | `2 s` از آخرین درخواست مؤثر، refill در ساعت سرور و سقف ظرفیت پیکربندی‌شده. |
| `otp:cb:{provider_id}` | hash با `state`، `failure_count`، `open_until_ms` و `probe_token` | تا پایان پنجرهٔ کنترل و مهلت probe. یک مالک `HALF_OPEN`. TTL و آستانه در تنظیم آداپتور مجزا ثبت می‌شوند. |
| `sl:{short_code}` | رکورد JSON با `destination_url`، `utm_params`، `expires_at`، `cached_at` و نشان بولی `token_lookup_required` برای نگاشت opt-in. مقدار توکن در cache ذخیره نمی‌شود | حداکثر `60 s` از شروع lookup و همواره محدود به زمان واقعی انقضای لینک. تعطیلی Redis از طریق خواندن نمای لبه با سقف اتصال پوشش داده می‌شود. |

`DM-ASM-02` [ASSUMPTION - Pending Supervisor Confirmation] TTL ضبط کلید OTP `24 h` و TTL رزرو اولیه حداکثر `30 s` است. توکن‌باکت `2 s` و TTL لبه `60 s` نقطهٔ شروع آزمون هستند. مدت اعتبار OTP از قرارداد برنامه و محدودیت ارائه‌دهنده به دست می‌آید و هرگز از TTL تکرارپذیری بیشتر نیست. کلید شماره فقط HMAC با کلید خارج Redis است.

`BR-OTP-203` بررسی هم‌زمان حد برنامه و شماره، cooldown و رزرو تکرارپذیری در اجرای اتمی Redis OTP هم‌مکان انجام می‌شوند. به‌ازای یک dispatch یک رزرو اعمال می‌شود. اگر commit PostgreSQL شکست بخورد، پردازشگر تنها پس از احراز قطعیت عدم commit می‌تواند رزرو متعلق به خودش را جبران کند. خطای Redis نامعلوم با تثبیت پذیرش تازه جواب داده نمی‌شود. در راه‌اندازی پس از از دست رفتن Redis، پذیرش تا بازیابی شمارنده‌ها از پنجرهٔ dispatch پایدار یا پایان پنجرهٔ محافظه‌کارانه متوقف است. OTP خوانا و IP یا شمارهٔ خام در نام کلیدها قرار نمی‌گیرند. مدت و آستانهٔ مدارشکن، نرخ و هزینهٔ عملیات NOEVICTION در `SPEC-05` آزموده می‌شوند. [سیاست‌های حافظهٔ Redis](https://redis.io/docs/latest/develop/reference/eviction/)

`BR-LNK-204` ناشر پس از commit نمای لبه، ورودی cache همان کد را invalid می‌کند. مبدأ TTL از شروع خواندن تفریق می‌شود تا خواندن در جریان نتواند مهلت دادهٔ قدیمی را تمدید کند. حداکثر پنجرهٔ کهنگی cache برابر TTL لبه است. ابطال اضطراری که این پنجره را برنمی‌تابد، cache hit همان کد را با کنترل اجرایی لبه مسدود می‌کند تا read-through نمای به‌روز ادامه یابد. انتخاب سازوکار هماهنگ‌سازی ابطال در `SPEC-04-LNK` آزموده می‌شود.

## 5. چرخه‌های وضعیت

`DM-007` ستون وضعیتی با `UPDATE` شرطی روی نسخه و وضعیت مجاز تغییر می‌کند. تصمیم، audit/outbox و اثر دامنهٔ مرتبط در همان commit ثبت می‌شوند. هر یال خارج از جدول، از جمله پرش دستی یا بازگشت از وضعیت نهایی، ممنوع است. گزارش دیررس می‌تواند واقعیت تطبیق مالی ایجاد کند و الزاماً تغییر lifecycle ایجاد نمی‌کند.

### 5.1. CampaignStatus

```mermaid
stateDiagram-v2
    [*] --> DRAFT
    DRAFT --> SCHEDULED : schedule
    DRAFT --> CANCELLED : cancel
    SCHEDULED --> PREPARING_SNAPSHOT : prepare
    SCHEDULED --> CANCELLED : cancel
    PREPARING_SNAPSHOT --> READY_FOR_APPROVAL : finalize
    PREPARING_SNAPSHOT --> FAILED : fatal_error
    PREPARING_SNAPSHOT --> CANCELLED : cancel
    READY_FOR_APPROVAL --> PREPARING_SNAPSHOT : revise
    READY_FOR_APPROVAL --> RUNNING : release
    READY_FOR_APPROVAL --> CANCELLED : cancel
    RUNNING --> PAUSED : pause
    PAUSED --> RUNNING : resume
    RUNNING --> COMPLETED : drain
    RUNNING --> CANCELLED : cancel
    RUNNING --> FAILED : fatal_error
    PAUSED --> CANCELLED : cancel
    PAUSED --> FAILED : fatal_error
    COMPLETED --> [*]
    CANCELLED --> [*]
    FAILED --> [*]
```

| Rule ID | From State | Trigger | To State | Guard | Side Effects |
| --- | --- | --- | --- | --- | --- |
| `BR-CMP-210` | `[*]` | `create` | `DRAFT` | عامل مجاز و الگوی اولیه معتبر | ثبت نسخهٔ اولیه |
| `BR-CMP-211` | `DRAFT` | `schedule` | `SCHEDULED` | زمان معتبر، بخش فعال و template معتبر | ذخیرهٔ موعد در UTC و برنامهٔ آماده‌سازی |
| `BR-CMP-212` | `SCHEDULED` | `prepare` | `PREPARING_SNAPSHOT` | موعد ساخت تصویر و claim نسخهٔ کمپین | خواندن نمای سازگار و رزرو مقصد |
| `BR-CMP-213` | `PREPARING_SNAPSHOT` | `finalize` | `READY_FOR_APPROVAL` | نسخهٔ کامل با داده، کد، متن و برآورد یکسان | ثبت اتمیک آمار و مرجع revision |
| `BR-CMP-214` | `READY_FOR_APPROVAL` | `revise` | `PREPARING_SNAPSHOT` | release انجام نشده و تغییر مستلزم برآورد تازه است | ابطال approval و تأیید نمای قبلی، ساخت نسخهٔ جدید |
| `BR-CMP-215` | `READY_FOR_APPROVAL` | `release` | `RUNNING` | زمان رسیده، مجوز نسخه، اعتبار بودجه، موجودی و تأیید projection برای هر پیوند | ثبت release و outbox. worker کنترل ساعات سکوت را پیش از تماس انجام می‌دهد. |
| `BR-CMP-216` | `RUNNING` | `pause` | `PAUSED` | دستور مجاز یا اجرای guard ساعات سکوت/اختلال | توقف claim تازه، حفظ کوشش و تعیین موعد لازم |
| `BR-CMP-217` | `PAUSED` | `resume` | `RUNNING` | پنجرهٔ مجاز `Asia/Tehran` و رفع علت توقف | انتشار فقط گیرندهٔ pending یا retryable واجد شرایط |
| `BR-CMP-218` | `RUNNING` | `drain` | `COMPLETED` | کار dispatch قابل اجرا و claim در جریان صفر | نهایی کردن اجرای کمپین، ادامهٔ تطبیق DLR و مالی |
| `BR-CMP-219` | `DRAFT`، `SCHEDULED`، `PREPARING_SNAPSHOT`، `READY_FOR_APPROVAL`، `RUNNING`، `PAUSED` | `cancel` | `CANCELLED` | مجوز و قفل توقف claim تازه | علامت‌گذاری گیرندگان ارسال‌نشده، حفظ ارسال‌های پذیرفته یا نامعلوم |
| `BR-CMP-220` | `PREPARING_SNAPSHOT`، `RUNNING`، `PAUSED` | `fatal_error` | `FAILED` | خطای غیرقابل بازیابی یا پایان سیاست تلاش | توقف claim و ثبت علت، ادامهٔ تطبیق کوشش‌های ایجادشده |

پرش `DRAFT → RUNNING`، بازسازی snapshot بعد از release، و بازنشانی گیرندهٔ پذیرفته‌شده به انتظار ممنوع است. پایان کمپین به معنی نهایی شدن همهٔ DLRها نیست.

### 5.2. SmsDeliveryStatus

```mermaid
stateDiagram-v2
    [*] --> QUEUED
    QUEUED --> DISPATCHING : claim
    QUEUED --> EXPIRED : expire
    DISPATCHING --> ACCEPTED_BY_PROVIDER : accepted
    DISPATCHING --> FAILED_BLACKLIST : rejected_blacklist
    DISPATCHING --> FAILED_INVALID_NUMBER : rejected_number
    DISPATCHING --> FAILED_PROVIDER : rejected_provider
    DISPATCHING --> EXPIRED : expire
    ACCEPTED_BY_PROVIDER --> DELIVERED : delivered_dlr
    ACCEPTED_BY_PROVIDER --> FAILED_BLACKLIST : blacklist_dlr
    ACCEPTED_BY_PROVIDER --> FAILED_INVALID_NUMBER : invalid_dlr
    ACCEPTED_BY_PROVIDER --> FAILED_OPERATOR : operator_dlr
    ACCEPTED_BY_PROVIDER --> FAILED_PROVIDER : provider_dlr
    ACCEPTED_BY_PROVIDER --> EXPIRED : expire
    DELIVERED --> [*]
    FAILED_BLACKLIST --> [*]
    FAILED_INVALID_NUMBER --> [*]
    FAILED_OPERATOR --> [*]
    FAILED_PROVIDER --> [*]
    EXPIRED --> [*]
```

| Rule ID | From State | Trigger | To State | Guard | Side Effects |
| --- | --- | --- | --- | --- | --- |
| `BR-SMS-210` | `[*]` | `enqueue` | `QUEUED` | هویت کوشش یکتا، حساب و خط معتبر | درج محاولة و برآورد |
| `BR-SMS-211` | `QUEUED` | `claim` | `DISPATCHING` | lease معتبر و اجازهٔ نوع خط، زمان و درخواست | ثبت آغاز کوشش پیش از I/O |
| `BR-SMS-212` | `DISPATCHING` | `accepted` | `ACCEPTED_BY_PROVIDER` | پاسخ یا شاهد معتبر پذیرش، شامل DLR قطعی قابل انتساب | ذخیرهٔ مرجع پیام و موعد poll |
| `BR-SMS-213` | `DISPATCHING` | `rejected_blacklist`، `rejected_number` یا `rejected_provider` | به‌ترتیب `FAILED_BLACKLIST`، `FAILED_INVALID_NUMBER` یا `FAILED_PROVIDER` | رد قطعی آداپتور | ثبت علت، عدم شمارش به‌عنوان تحویل |
| `BR-SMS-214` | `ACCEPTED_BY_PROVIDER` | `delivered_dlr` | `DELIVERED` | گزارش نهایی معتبر و غیرتکراری با مرجع کوشش | ثبت وضعیت و موعد صفر |
| `BR-SMS-215` | `ACCEPTED_BY_PROVIDER` | `blacklist_dlr`، `invalid_dlr`، `operator_dlr` یا `provider_dlr` | به‌ترتیب `FAILED_BLACKLIST`، `FAILED_INVALID_NUMBER`، `FAILED_OPERATOR` یا `FAILED_PROVIDER` | دلیل نهایی قطعی مطابق نگاشت آداپتور | ثبت وضعیت، به‌روزرسانی سیگنال blacklist فقط در مسیر تبلیغاتی |
| `BR-SMS-216` | `QUEUED`، `DISPATCHING`، `ACCEPTED_BY_PROVIDER` | `expire` | `EXPIRED` | گذشت مهلت ارسال برای QUEUED، یا پایان پنجرهٔ تطبیق بدون نتیجهٔ نهایی برای فعال‌ها | منع ارسال تازه از همان کوشش، حفظ شواهد و تطبیق صورتحساب دیررس |

ابهام تماس در `outcome=AMBIGUOUS` ثبت می‌شود و معادل رد یا تحویل نیست. گزارش نهایی معتبر که قبل از ثبت پذیرش برسد می‌تواند دو گذار مجاز پذیرش و نتیجه را در یک commit ثبت کند. `DELIVERED → QUEUED` و بازگشت گزارش نهایی یا منقضی به وضعیت عملیاتی ممنوع است. دادهٔ مالی دیررس مستقل ثبت می‌شود.

### 5.3. OtpDispatchStatus

```mermaid
stateDiagram-v2
    [*] --> QUEUED
    QUEUED --> DISPATCHING : claim
    QUEUED --> EXPIRED : expire
    QUEUED --> FAILED : envelope_lost
    DISPATCHING --> ACCEPTED_BY_PROVIDER : accepted
    DISPATCHING --> FAILOVER_ATTEMPTING : choose_secondary
    DISPATCHING --> AMBIGUOUS_PENDING_DLR : hold_or_unavailable
    DISPATCHING --> FAILED : terminal_rejection
    DISPATCHING --> EXPIRED : expire
    FAILOVER_ATTEMPTING --> ACCEPTED_BY_PROVIDER : accepted
    FAILOVER_ATTEMPTING --> AMBIGUOUS_PENDING_DLR : unresolved
    FAILOVER_ATTEMPTING --> FAILED : both_rejected
    FAILOVER_ATTEMPTING --> EXPIRED : expire
    AMBIGUOUS_PENDING_DLR --> ACCEPTED_BY_PROVIDER : dlr_accepts
    AMBIGUOUS_PENDING_DLR --> FAILOVER_ATTEMPTING : nonacceptance_confirmed
    AMBIGUOUS_PENDING_DLR --> FAILED : negative_evidence
    AMBIGUOUS_PENDING_DLR --> EXPIRED : reconciliation_deadline
    ACCEPTED_BY_PROVIDER --> [*]
    FAILED --> [*]
    EXPIRED --> [*]
```

| Rule ID | From State | Trigger | To State | Guard | Side Effects |
| --- | --- | --- | --- | --- | --- |
| `BR-OTP-210` | `[*]` | `admit` | `QUEUED` | برنامه و scope مجاز، شماره canonical، کلید تازه و سهمیهٔ معتبر | ذخیرهٔ یک dispatch، پوشش کوتاه‌عمر و outbox |
| `BR-OTP-211` | `QUEUED` | `claim` | `DISPATCHING` | مهلت و پوشش معتبر و بدون claim قبلی | رزرو تلاش اول با `local_id` |
| `BR-OTP-212` | `QUEUED` | `envelope_lost` | `FAILED` | پوشش پیش از ارسال در دسترس نیست | ثبت خطا بدون تماس |
| `BR-OTP-213` | `QUEUED`، `DISPATCHING`، `FAILOVER_ATTEMPTING` | `expire` | `EXPIRED` | پایان مهلت و عدم ارسال نامعلوم در جریان. اگر پذیرش نامعلوم مانده، مسیر انتظار DLR اعمال می‌شود. | منع تماس تازه، حفظ شواهد مالی |
| `BR-OTP-214` | `DISPATCHING`، `FAILOVER_ATTEMPTING` | `accepted` | `ACCEPTED_BY_PROVIDER` | پذیرش قطعی دست‌کم یک تلاش به‌طور معتبر | تثبیت اولین مرجع قطعی ثبت‌شده و ادامهٔ تطبیق هر تلاش |
| `BR-OTP-215` | `DISPATCHING` | `choose_secondary` | `FAILOVER_ATTEMPTING` | عدم پذیرش قطعی ناشی از connect/TLS/DNS failure، `INSUFFICIENT_CREDIT`، `PROVIDER_UNAVAILABLE` قطعی، مدار باز یا `RATE_LIMITED` با شاهد قطعی عدم ورود به صف. همچنین ابهام حل‌نشده با `FAILOVER_ON_AMBIGUOUS_TIMEOUT` پس از check ممکن. پترن و پوشش معتبر، فقط یک تلاش ثانویه. | claim کوشش ثانویه و ارسال همان کد برنامه، بدون مصرف دوبارهٔ سهمیه |
| `BR-OTP-216` | `DISPATCHING` | `hold_or_unavailable` | `AMBIGUOUS_PENDING_DLR` | نتیجهٔ read timeout بیش از `3 s`، `HTTP 5xx` یا `RATE_LIMITED` با پذیرش نامعلوم پس از استعلام ممکن همچنان نامعلوم است و سیاست hold یا مسیر جایگزین غیرقابل استفاده است | نشان `ambiguous_duplicate_risk=true` در تلاش، زمان‌بندی تطبیق |
| `BR-OTP-217` | `DISPATCHING` | `terminal_rejection` | `FAILED` | `INVALID_RECIPIENT` یا `TEMPLATE_NOT_APPROVED`، یا رد قطعی و نبود مسیر مجاز | ثبت نتیجه و صفر ارسال ثانویه برای دو خطای نهایی |
| `BR-OTP-218` | `FAILOVER_ATTEMPTING` | `unresolved` | `AMBIGUOUS_PENDING_DLR` | هیچ پذیرش قطعی و دست‌کم یک تلاش نامعلوم | علامت‌گذاری ریسک روی هر تلاش مبهم و poll جداگانه |
| `BR-OTP-219` | `FAILOVER_ATTEMPTING` | `both_rejected` | `FAILED` | هر دو تلاش بدون پذیرش و نتیجه قطعی | منع تلاش سوم |
| `BR-OTP-220` | `AMBIGUOUS_PENDING_DLR` | `dlr_accepts` | `ACCEPTED_BY_PROVIDER` | شاهد قطعی پذیرش در پنجرهٔ تطبیق | تثبیت receipt قبلی با نتیجه و ثبت شواهد هر کوشش |
| `BR-OTP-221` | `AMBIGUOUS_PENDING_DLR` | `nonacceptance_confirmed` | `FAILOVER_ATTEMPTING` | فقط کوشش اول رد قطعی، هیچ کوشش دوم، مهلت ارسال و پوشش و نگاشت مسیر معتبر و پاسخ از نوع نهاییِ منع failover نیست | claim ثانویه به‌ازای همان dispatch |
| `BR-OTP-222` | `AMBIGUOUS_PENDING_DLR` | `negative_evidence` | `FAILED` | نتیجهٔ منفی قطعی برای همهٔ کوشش‌های ایجادشده و مسیر تازه مجاز نیست | ثبت نتیجه و حفظ رسید هزینه |
| `BR-OTP-223` | `AMBIGUOUS_PENDING_DLR` | `reconciliation_deadline` | `EXPIRED` | اتمام پنجرهٔ تطبیق و عدم پذیرش ثبت‌شده | بستن گردش منطقی و ادامهٔ تطبیق صورتحساب دیررس |

`BR-OTP-224` در هر read timeout مبهم یا `HTTP 5xx`، قبل از اعمال سیاست ریسک روی کوشش ثبت می‌شود. استعلام قطعی و کران‌دار با `local_id` هنگام پشتیبانی و وجود بودجهٔ زمانی، پذیرش یا عدم پذیرش را تعیین می‌کند. پس از خطاهای `INVALID_RECIPIENT` و `TEMPLATE_NOT_APPROVED` failover مجاز نیست. تلاش سوم، بازپخش تماس Primary، مصرف سهمیهٔ دوباره و تغییر وضعیت نهایی dispatch ممنوع است. نتیجهٔ هر کوشش بعد از پایان اعتبار OTP همچنان برای تطبیق هزینه بررسی می‌شود. [ADR-004](../adrs/ADR-004-iranian-sms-provider-adapter-and-failover.md)

### 5.4. OcrImportBatchStatus

```mermaid
stateDiagram-v2
    [*] --> UPLOADED
    UPLOADED --> PREPROCESSING : start_preprocessing
    UPLOADED --> CANCELLED : cancel
    PREPROCESSING --> EXTRACTING : preprocess_ready
    PREPROCESSING --> FAILED : exhausted
    PREPROCESSING --> CANCELLED : cancel
    EXTRACTING --> READY_FOR_REVIEW : staging_ready
    EXTRACTING --> FAILED : exhausted
    EXTRACTING --> CANCELLED : cancel
    READY_FOR_REVIEW --> COMMITTING : approve
    READY_FOR_REVIEW --> CANCELLED : cancel
    COMMITTING --> READY_FOR_REVIEW : stale_review
    COMMITTING --> COMPLETED : atomic_commit
    COMMITTING --> FAILED : unrecoverable
    COMPLETED --> [*]
    FAILED --> [*]
    CANCELLED --> [*]
```

| Rule ID | From State | Trigger | To State | Guard | Side Effects |
| --- | --- | --- | --- | --- | --- |
| `BR-OCR-210` | `[*]` | `upload` | `UPLOADED` | عامل مجاز، ذخیرهٔ فایل خصوصی و نسخهٔ معتبر قالب | ثبت SHA-256، دسته، تصویر و outbox |
| `BR-OCR-211` | `UPLOADED` | `start_preprocessing` | `PREPROCESSING` | منابع نهایی ثبت شده و claim معتبر | آغاز پردازش محلی با قالب ثابت |
| `BR-OCR-212` | `PREPROCESSING` | `preprocess_ready` | `EXTRACTING` | برش یا وضعیت خطای هر تصویر معلوم و دست‌کم یک منبع قابل پردازش | اجرای OCR ستون‌محور و صحه‌گذاری قرارداد |
| `BR-OCR-213` | `EXTRACTING` | `staging_ready` | `READY_FOR_REVIEW` | نتیجهٔ هر کار پردازش یا علت خطا ثبت شده و ردیف موقت قابل بازبینی موجود است | ثبت اعتبارسنجی، ردیف‌های staged و شمارش |
| `BR-OCR-214` | `PREPROCESSING`، `EXTRACTING` | `exhausted` | `FAILED` | خطای نهایی یا اتمام retry و نبود خروجی قابل بازبینی | ثبت علت بدون تغییر contacts، مسدودکردن preview و due کردن purge |
| `BR-OCR-215` | `UPLOADED`، `PREPROCESSING`، `EXTRACTING`، `READY_FOR_REVIEW` | `cancel` | `CANCELLED` | مجوز و عدم claim ثبت | جلوگیری از commit، رد نتیجهٔ دیررس worker، مسدودکردن preview و due کردن purge |
| `BR-OCR-216` | `READY_FOR_REVIEW` | `approve` | `COMMITTING` | بازبین مجاز، نسخهٔ دسته و ردیف‌ها برابر، تصمیم انسانی صریح، merge policy و کلید یکتا | ثبت مجوز و رزرو commit |
| `BR-OCR-217` | `COMMITTING` | `stale_review` | `READY_FOR_REVIEW` | نسخهٔ پروفایل، شماره یا قاعدهٔ اعتبارسنجی تغییر کرده | rollback همهٔ تغییرات تماس، ابطال نسخهٔ تأیید و ثبت درخواست بازبینی جدید |
| `BR-OCR-218` | `COMMITTING` | `atomic_commit` | `COMPLETED` | شماره، شهر، تکرار و نسخه در تراکنش معتبر و همان commit_key فعال | اعمال `SKIP_EXISTING`، `FILL_EMPTY_ONLY` یا `OVERWRITE_WITH_NEW`، ثبت منشأ، مسدودکردن preview و due کردن purge |
| `BR-OCR-219` | `COMMITTING` | `unrecoverable` | `FAILED` | خطای نهایی و rollback قطعی | ثبت علت، صفر تغییر جزئی در جدول contacts، مسدودکردن preview و due کردن purge |

برای `COMMITTING`، نتیجهٔ قطعی با `commit_key` بازیابی می‌شود. retry پس از خرابی فرایند همان claim و revision را می‌خواند. `CANCELLED → COMMITTING`، ثبت قبل از `APPROVED` و جایگزینی بازبینی به‌وسیلهٔ خروجی دیررس OCR ممنوع است. تغییر رضایت تبلیغاتی، شناسهٔ شمارهٔ تماس موجود یا دادهٔ مالکیت در ادغام OCR مجاز نیست.


## 6. پارتیشن‌بندی، بایگانی و نگهداری PII

`DM-008` والدهای `click_events RANGE(clicked_at)`، `otp_dispatches RANGE(created_at)`، `sms_dlr_events RANGE(received_at)` و `sms_cost_ledger RANGE(created_at)` تقسیم ماهانه با کران `[first_day_00:00Z, next_month_00:00Z)` دارند. کلید اصلی هر والد زمان پارتیشن را در بر دارد. یکتایی میان ماه‌ها در `event_dedup_keys` یا `otp_dispatch_keys` اعمال می‌شود. همهٔ تاریخ‌های FK به رجیستری همان زمان ثبت اولیه هستند. کلید پارتیشن در update عادی تغییر نمی‌کند. [مستند پارتیشن‌بندی PostgreSQL 16](https://www.postgresql.org/docs/16/ddl-partitioning.html)

```sql
CREATE TABLE click_events_202701 PARTITION OF click_events
FOR VALUES FROM ('2027-01-01T00:00:00Z') TO ('2027-02-01T00:00:00Z');
CREATE TABLE otp_dispatches_202701 PARTITION OF otp_dispatches
FOR VALUES FROM ('2027-01-01T00:00:00Z') TO ('2027-02-01T00:00:00Z');
CREATE TABLE sms_dlr_events_202701 PARTITION OF sms_dlr_events
FOR VALUES FROM ('2027-01-01T00:00:00Z') TO ('2027-02-01T00:00:00Z');
CREATE TABLE sms_cost_ledger_202701 PARTITION OF sms_cost_ledger
FOR VALUES FROM ('2027-01-01T00:00:00Z') TO ('2027-02-01T00:00:00Z');
```

- `DM-009` job نگهداری با advisory lock هر والد، پارتیشن ماه جاری و دو ماه آینده را قبل از ورود داده می‌سازد و کران UTC، شاخص و ACL را بررسی می‌کند. پارتیشن `DEFAULT` ایجاد نمی‌شود. فقدان پارتیشن خطای عملیاتی است. صف با کلید یکسان retry می‌شود یا به DLQ می‌رود. در OTP پذیرش فقط پس از commit معتبر است.
- `DM-010` گزارش‌ها محدودهٔ UTC صریح دارند تا pruning فعال باشد. replay رویداد timestamp اولیه را حفظ می‌کند. click خارج از پنجرهٔ نگهداری دوباره پذیرفته نمی‌شود. گزارش DLR دیررس زمان مشاهدهٔ خودش را در پارتیشن جاری ثبت می‌کند و در صورت قطعی‌بودن رفتار مالی همان تلاش را تطبیق می‌دهد. زمان مشاهده به‌تنهایی هویت گزارش نیست.
- `DM-011` پارتیشن فقط پس از عبور کران بالایی از cutoff، پایان نگهداری حداقلی، کنترل legal hold و اتمام کارهای باز مجاز به detach است. برای مالی، شمار سطر و جمع دلتا بر اساس حساب و نوع ترافیک، checksum و نتیجهٔ بازیابی آزمایشی در manifest بایگانی ثبت می‌شود. برای PII، فقط خروجی تجمیعی غیرپیوندپذیر پس از purge حفظ می‌شود. نسخه‌های پشتیبان برنامهٔ مستقل انقضا دارند و بازیابی منع پردازش دادهٔ از پیش purge‌شده را دوباره اعمال می‌کند.
- `DM-012` نخست وابستگی worker/outbox و دسترسی کاربری قطع و سپس `DETACH PARTITION` با بررسی manifest و طبق پنجرهٔ نگهداری اجرا می‌شود. پاک‌کردن رجیستری فقط پس از رفع همهٔ FKهای دادهٔ مشمول و پایان پنجرهٔ بازپخش مجاز است. کوشش، رجیستری OTP و شناسه‌های کمپین لازم برای سند مالی پس از حذف جزئیات PII باقی می‌مانند. گزارش اقلام قدیمی از بایگانی مالی مجاز خوانده می‌شود.

### ماتریس نگهداری

`DM-ASM-03` [ASSUMPTION - Pending Supervisor Confirmation] افق‌های زیر مبنای برنامه‌ریزی‌اند و به تأیید مالک داده و `SPEC-05` نیاز دارند. سیاست فوری تصویر در `RET-OCR` طبق رأی سرپرست و `ADR-007` اعمال می‌شود.

| Policy | داده و پنجرهٔ پیشنهادی | حذف یا بایگانی و محدودیت |
| --- | --- | --- |
| `RET-CRM` | پروفایل فعال تا پایان نیاز سازمان. پس از حذف نرم، پاک‌سازی PII اختیاری پس از `90 d`. | نام، تاریخ و ویژگی‌ها پاک یا پوشانده می‌شوند. شناسه و حداقل شمارهٔ لازم برای یکتایی و رعایت عدم ارسال تحت دسترسی محدود می‌مانند. حذف کامل هویت موضوع `DM-OQ-02` است. |
| `RET-CONSENT` | رخداد رضایت تا مدت استفاده از هویت و دست‌کم `36 months` از رخداد | فقط‌افزودنی، بایگانی رمزگذاری‌شده با شناسهٔ حداقلی. نقش برنامه حق ویرایش یا حذف ندارد. |
| `RET-CAM` | جزئیات عملیاتی و snapshot تا `12 months` از خاتمه، متن و شمارهٔ ارسال تا `90 d` از خاتمه یا پایان کار باز، هرکدام دیرتر است | متن و شماره پس از موعد پاک می‌شوند. پس از مهلت snapshot فقط ابعاد تجمیعی و شناسه‌های مرجع مالی می‌مانند. |
| `RET-LNK` | کلیک خام تا `12 months` بر اساس `clicked_at`. نگاشت نمای Edge تا انقضا/ابطال و حاشیهٔ تشخیص `30 d` | حذف پارتیشن خام پس از ثبت آمار غیرپیوندپذیر. حذف نگاشت Edge پس از حاشیهٔ کش و تشخیص. کد داخلی مصرف‌شده دوباره واگذار نمی‌شود. |
| `RET-OTP` | جزئیات با شماره تا `90 d` بر اساس `created_at`. HMAC تکرارپذیری تا `idempotency_expires_at` | پارتیشن جزئیات و HMAC فعال در موعد حذف می‌شوند. شناسهٔ مالی و کوشش‌ها بدون شماره تا `RET-FIN` حفظ می‌شوند. پوشش OTP تا `expires_at` یا پایان تصمیم ارسال، هرکدام زودتر است، باقی می‌ماند. |
| `RET-DLR` | گزارش نرمال تا `12 months` بر اساس `received_at` | payload خام ذخیره نمی‌شود. واقعیت مالی قبل از purge به دفتر منتقل می‌شود. DLR نامنتسب نیازمند تعیین تکلیف است. |
| `RET-FIN` | اقلام مالی و حداقل مرجع نسخه و کوشش `7 years` | دفتر تغییرناپذیر، بایگانی سرد رمزگذاری‌شده پس از `12 months`. |
| `RET-OCR` | `IMMEDIATE_POST_COMMIT_PURGE` برای اصل و تمام مشتقات MinIO در `COMPLETED`، `CANCELLED` یا `FAILED`. TTL ایمنی `7 d` فقط برای `UPLOADED` یا `READY_FOR_REVIEW` رهاشده. دادهٔ خام staging و ویرایش‌ها `90 d` پس از خاتمهٔ دسته | حذف فیزیکی نسخه‌ها و ثبت `purged_at` پس از احراز. فرادادهٔ بدون محتوای OCR برای منشأ حفظ می‌شود. |
| `RET-OPS` | فرادادهٔ outbox نهایی تا `30 d` از تحویل یا dead-letter | purge پس از ثبت وضعیت، پایان پنجرهٔ بازپخش و کنترل عدم نیاز به مرجع. |
| `RET-AUDIT` | حسابرسی مدیریت تا `36 months` | فقط‌افزودنی با حداقل شناسه و کد. حذف فیزیکی بنا به مصوبه تحت نقش نگهداری. |

`BR-OCR-230` تراکنش پایانی `COMPLETED`، `CANCELLED` یا `FAILED` در دسته، `purge_status=PENDING` و برای تمام منابع `purge_after_at` را برابر زمان تصمیم نهایی ثبت می‌کند. همان تراکنش preview را مسدود و کار را بدون مهلت نگهداری از outbox آماده می‌کند. TTL ایمنی `7 d` از آخرین فعالیت فقط برای `UPLOADED` یا `READY_FOR_REVIEW` (مرحلهٔ کسب‌وکاری `STAGED`) است. کار ایمنی زیر قفل دسته، وضعیت و زمان و نبود claim فعال را دوباره کنترل می‌کند، سپس از گذار موجود `CANCELLED` استفاده می‌کند.

worker حذف، اصل، مشتقات، نسخه‌ها، فایل‌های موقت و upload ناتمام متعلق به دسته را با شناسهٔ دقیق حذف می‌کند. موفقیت یا نبود اثبات‌شدهٔ هر شیء امکان retry تکرارپذیر را می‌دهد. پس از احراز نبود تمام نسخه‌ها، کلیدهای شیء پاک و `purged_at` هر منبع و سپس دسته ثبت می‌شود. شکست موقت با `RETRYING` و پس از اتمام retry با `DEAD_LETTER` و کد علت پوشیده ثبت می‌شود. replay مجاز همان کار را تکرار می‌کند. در MinIO سالم هدف حذف `<=60 s` است. عکس و مشتقات وارد backup یا replica ماندگار نمی‌شوند. [SPEC-04E](04-module-ocr-ingestion-spec.md)، [SPEC-05](05-nfr-scale-security-compliance.md)

## 7. راستی‌آزمایی و پرسش‌های باز

| قید | کنترل مدل و آزمون مورد انتظار |
| --- | --- |
| `INV-001` | FK مقید به نوع حساب و خط و XOR تلاش. درج OTP با PROMOTIONAL و کمپین با SERVICE_PATTERN رد می‌شود. |
| `INV-002` | `phone_e164_t`، یکتایی contacts و ingress مشترک. ورودی `09…` و ارقام فارسی به همان هویت می‌رسند. ستون سن ثابت وجود ندارد. |
| `INV-003` | قطعه‌بندی متن منجمد، تعرفهٔ نسخه‌دار و ثبت فقط‌افزودنی. تکرار گزارش و دو پذیرش OTP با دو شناسهٔ کوشش جدا تطبیق داده می‌شوند. |
| `INV-004` | scope مرکب پیوند، `302` در لبه، view بدون فیلد پروفایل و گزارش click با ربات پالایش‌شده. |
| `INV-005` | نبود دسترسی worker به contacts، تأیید revision و تراکنش ثبت. تعارض هم‌زمان کل commit را rollback می‌کند. |
| `INV-006` | فناوری مطابق ADRهای مصوب است. OpenAPI و آزمون عملکردی در `SPEC-03` تا `SPEC-06` تکمیل می‌شوند. |

| ID | پرسش باز |
| --- | --- |
| `DM-OQ-01` | حجم و دوره‌های `DM-ASM-01` تا `DM-ASM-03`، ظرفیت واقعی heap و شاخص، پنجرهٔ backup و hold باید تأیید شوند. |
| `DM-OQ-02` | سیاست حذف سخت هویت و نگهداری شمارهٔ حذف‌شده در انتظار تأیید مالک داده است (تکلیف تصویر در وضعیت `FAILED` به `IMMEDIATE_POST_COMMIT_PURGE` پیوست). |
| `DM-OQ-03` | امکان استعلام قطعی `local_id`، یکتایی مرجع پیام در حساب و مهلت هر ارائه‌دهنده با شواهد حساب واقعی تعیین می‌شوند. بودجهٔ استعلام `min(remaining_budget, provider_cap_ms)` با پیش‌فرض `250 ms` در بازهٔ `250–500 ms` است. |
| `DM-OQ-04` | سقف و override نرخ OTP، حدود AST و ورودی OCR، سازوکار ابطال فوری کش لبه، و SLA اعمال لغو تبلیغات در قراردادهای بعدی تکمیل می‌شوند. |

آزمون‌های مهاجرت باید یکتایی میان پارتیشن‌ها، اتصال قیدهای مرکب، رد خط نامعتبر، منع UPDATE دفتر، و SELECT محدود `smshub_dev_edge_ro` روی `v_edge_short_links` را صرفاً در پایگاه منطقی `smshub_dev` روی میزبان `postgress` بررسی کنند (دسترسی به `smshub_prod` یا سایر پایگاه‌های هم‌میزبان ممنوع است). آزمون‌های رفتاری شامل replay هم‌زمان، DLR دیررس، اختلاف هزینهٔ دو provider، قطعهٔ مرزی و تعارض هم‌زمان بازبینی OCR در `SPEC-06` ردیابی می‌شوند.

## 8. مالکیت نشان‌ها در [ADR-008](../adrs/ADR-008-multi-business-domains-and-matomo.md)

مهاجرت `003` چهار جدول می‌افزاید. کلیدهای تهی متعلق به دادهٔ پیشین هستند. رابطهٔ مرکب روی کمپین مالکیت دامنه را تضمین می‌کند. قیدهای جاری کد کوتاه و پارتیشن‌های ماهانه حفظ می‌شوند. مجوز نوشتن رضایت با ثبت هم‌زمان سابقه اعمال می‌شود.

#### `businesses`

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `business_id` | `UUID` | `N` | — | `PRIMARY KEY` | `I0` | شناسهٔ کسب‌وکار |
| `code` | `TEXT` | `N` | — | `NOT NULL UNIQUE` | `I0` | کد یکتای کسب‌وکار |
| `name_fa` | `TEXT` | `N` | — | `NOT NULL` | `I0` | نام نمایشی فارسی |
| `status` | `TEXT` | `N` | 'ACTIVE' | `NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE','SUSPENDED','ARCHIVED'))` | `I0` | طبق ADR-008 |
| `matomo_site_id` | `INTEGER` | `Y` | — | `CHECK (matomo_site_id IS NULL OR matomo_site_id > 0)` | `I0` | طبق ADR-008 |
| `matomo_token_ref` | `TEXT` | `Y` | — | — | `I0` | ارجاع مخزن اسرار |
| `default_utm_source` | `TEXT` | `N` | 'sms', | `NOT NULL DEFAULT 'sms'` | `I0` | طبق ADR-008 |
| `is_default` | `BOOLEAN` | `N` | `FALSE` | `NOT NULL DEFAULT FALSE` | `I0` | طبق ADR-008 |
| `created_at` | `TIMESTAMPTZ` | `N` | now(), | `NOT NULL DEFAULT now()` | `I0` | طبق ADR-008 |
| `updated_at` | `TIMESTAMPTZ` | `N` | now() | `NOT NULL DEFAULT now()` | `I0` | طبق ADR-008 |

#### `business_domains`

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `domain_id` | `UUID` | `N` | — | `PRIMARY KEY` | `I0` | طبق ADR-008 |
| `business_id` | `UUID` | `N` | — | `NOT NULL REFERENCES public.businesses(business_id)` | `I0` | شناسهٔ کسب‌وکار |
| `hostname` | `TEXT` | `N` | — | `NOT NULL UNIQUE CHECK (hostname = lower(hostname) AND hostname = btrim(hostname) AND hostname <> '')` | `I0` | نام استاندارد و انحصاری |
| `domain_role` | `TEXT` | `N` | — | `NOT NULL CHECK (domain_role IN ('SHORT_LINK','FIRST_PARTY_DESTINATION','MATOMO_TRACKER'))` | `I0` | طبق ADR-008 |
| `is_primary` | `BOOLEAN` | `N` | `FALSE` | `NOT NULL DEFAULT FALSE` | `I0` | طبق ADR-008 |
| `status` | `TEXT` | `N` | 'PENDING_DNS' | `NOT NULL DEFAULT 'PENDING_DNS' CHECK (status IN ('PENDING_DNS','DNS_VERIFIED','ACTIVE','SUSPENDED'))` | `I0` | طبق ADR-008 |
| `matomo_site_id_override` | `INTEGER` | `Y` | — | `CHECK (matomo_site_id_override IS NULL OR matomo_site_id_override > 0)` | `I0` | طبق ADR-008 |
| `tls_status` | `TEXT` | `N` | 'PENDING' | `NOT NULL DEFAULT 'PENDING' CHECK (tls_status IN ('PENDING','ACTIVE','ERROR'))` | `I0` | طبق ADR-008 |
| `verified_at` | `TIMESTAMPTZ` | `Y` | — | — | `I0` | زمان تأیید مالکیت |
| `created_at` | `TIMESTAMPTZ` | `N` | now(), | `NOT NULL DEFAULT now()` | `I0` | طبق ADR-008 |
| `updated_at` | `TIMESTAMPTZ` | `N` | now(), | `NOT NULL DEFAULT now()` | `I0` | طبق ADR-008 |

#### `business_sender_lines`

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `business_id` | `UUID` | `N` | — | `NOT NULL REFERENCES public.businesses(business_id)` | `I0` | شناسهٔ کسب‌وکار |
| `sender_line_id` | `UUID` | `N` | — | `NOT NULL REFERENCES public.sms_sender_lines(line_id)` | `I0` | ارجاع به sms_sender_lines.line_id |
| `is_default` | `BOOLEAN` | `N` | `FALSE` | `NOT NULL DEFAULT FALSE` | `I0` | طبق ADR-008 |
| `created_at` | `TIMESTAMPTZ` | `N` | now(), | `NOT NULL DEFAULT now()` | `I0` | طبق ADR-008 |

#### `contact_business_consents`

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `contact_id` | `UUID` | `N` | — | `NOT NULL REFERENCES public.contacts(contact_id)` | `P1` | طبق ADR-008 |
| `business_id` | `UUID` | `N` | — | `NOT NULL REFERENCES public.businesses(business_id)` | `I0` | شناسهٔ کسب‌وکار |
| `opted_out` | `BOOLEAN` | `N` | `FALSE` | `NOT NULL DEFAULT FALSE` | `P1` | منع تبلیغ همین نشان |
| `opted_out_at` | `TIMESTAMPTZ` | `Y` | — | — | `I0` | زمان منع محلی تبلیغ |
| `updated_at` | `TIMESTAMPTZ` | `N` | now(), | `NOT NULL DEFAULT now()` | `I0` | طبق ADR-008 |

#### `v_edge_active_domains`

| Column | Type | Nullable | Default | Constraints & Validation | PII Class | Notes |
| --- | --- | --- | --- | --- | --- | --- |
| `hostname` | `TEXT` | `N` | — | UNIQUE | `E0` | نام میزبان |
| `domain_role` | `TEXT` | `N` | — | ACTIVE | `E0` | نقش دامنه |

فقط دامنه و کسب‌وکار فعال قابل مشاهده‌اند. نقش لبه فقط دو نما را می‌خواند. شاخص‌های افزوده برای کنترل یکتایی جزئی و پیمایش روابط در ادامه آمده‌اند.

```sql
CREATE UNIQUE INDEX uq_business_default ON businesses (is_default) WHERE is_default = TRUE;
CREATE UNIQUE INDEX uq_business_primary_short_domain ON business_domains (business_id)
    WHERE domain_role = 'SHORT_LINK' AND is_primary = TRUE AND status = 'ACTIVE';
CREATE UNIQUE INDEX uq_business_default_sender_line ON business_sender_lines (business_id) WHERE is_default = TRUE;
CREATE INDEX ix_business_lines_sender ON business_sender_lines (sender_line_id);
CREATE INDEX ix_business_consents_lookup ON contact_business_consents (business_id, opted_out, contact_id);
CREATE INDEX ix_campaign_business ON campaigns (business_id);
CREATE INDEX ix_campaign_short_domain ON campaigns (short_domain_id);
CREATE UNIQUE INDEX uq_short_links_host_code ON short_links (short_domain_host, short_code) WHERE short_domain_host <> '';
CREATE UNIQUE INDEX uq_edge_short_links_host_code ON edge_short_links (short_domain_host, short_code) WHERE short_domain_host <> '';
CREATE INDEX ix_click_events_business ON click_events (business_id, clicked_at);
CREATE INDEX ix_consent_audit_business ON consent_audit_logs (business_id, contact_id);
CREATE INDEX ix_otp_client_business ON otp_client_apps (business_id);
```

### روابط و نگهداری

رابطهٔ `(business_id, short_domain_id)` به `business_domains(business_id, domain_id)` اشاره دارد. کلیدهای مرکب خطوط و رضایت به‌ترتیب `(business_id, sender_line_id)` و `(contact_id, business_id)` هستند. دادهٔ رضایت و نشان بایگانی می‌شود. حذف سطر مجوز فقط در جایگزینی مصوب خطوط مجاز است. مدت نگهداری کلیک و دفتر رضایت تابع سیاست جدول والد است. تا تکمیل نگاشت، یکتایی قدیمی کد و احراز هویت OTP حفظ می‌شوند. ستون جدید والد کلیک به همهٔ پارتیشن‌ها منتقل می‌شود.

```mermaid
erDiagram
    businesses ||--o{ business_domains : owns
    businesses ||--o{ business_sender_lines : permits
    sms_sender_lines ||--o{ business_sender_lines : shares
    contacts ||--o{ contact_business_consents : records
    businesses ||--o{ contact_business_consents : scopes
    businesses |o--o{ campaigns : sponsors
    business_domains |o--o{ campaigns : brands
    businesses |o--o{ consent_audit_logs : audits
    businesses |o--o{ click_events : attributes
    businesses |o--o{ otp_client_apps : identifies
```
