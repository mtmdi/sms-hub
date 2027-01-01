# 06 — ماتریس ردیابی و برنامهٔ جامع آزمون

## ۱. فراداده و موجودی کلان مشخصات

این سند مرجع نهایی راستی‌آزمایی و ردیابی سرتاسری برای مجموعهٔ مشخصات `MVP Phase 1` است و پیوند قطعی میان اهداف کسب‌وکار (`BG-*`)، قیود ثابت معماری (`INV-*`)، الزامات کارکردی (`FR-*`)، قواعد دامنه (`BR-*`)، سناریوهای پذیرش (`AC-*`)، قراردادهای API و خطاهای استاندارد (`ERR-*`)، جداول مدل داده و الزامات غیرکارکردی (`NFR-*`) را برقرار می‌کند. تا پیش از تایید نهایی سرپرست، وضعیت این سند `Draft` است و پس از پذیرش PR مربوط، برچسب پایهٔ `v0.2.0-spec.complete` صادر می‌شود.

| فیلد | مقدار |
| --- | --- |
| Document ID | `SPEC-06` |
| Version | `1.0.0` |
| Status | `Draft` |
| Release Target | `v0.2.0-spec.complete` (Spec Freeze) -> `v1.0.0` (Production Release) |
| Governance Base | [AGENTS.md](../../AGENTS.md)، [modular-spec-templates.md](../../.agents/skills/enterprise-spec-architect/references/modular-spec-templates.md)، [quality-checklist.md](../../.agents/skills/enterprise-spec-architect/references/quality-checklist.md)، [dashboard-design](../../.agents/skills/dashboard-design/SKILL.md) |

### ۱.۱. موجودی جامع اسناد مشخصات و تصمیم‌های معماری (`SPEC-00..06` و `ADR-001..007`)

| Document ID | مسیر فایل | وضعیت | دامنه و مسئولیت اصلی |
| --- | --- | --- | --- |
| `SPEC-00` | [00-system-overview-and-glossary.md](00-system-overview-and-glossary.md) | `Draft` | مرزهای `MVP`، نقش‌های `ACT-01..06`، واژه‌نامهٔ دامنه، `BG-001..006`، `INV-001..006` و فرض‌های `ASM-01..05` |
| `SPEC-01` | [01-hld-architecture-and-adrs.md](01-hld-architecture-and-adrs.md) | `Draft` | صفحات اجرای چهارگانه، نمودارهای `C4`، جریان‌های `Flow A..D` و رجیستری تصمیم‌های معماری |
| `SPEC-02` | [02-data-model-and-lifecycles.md](02-data-model-and-lifecycles.md) | `Draft` | `32` جدول تراکنشی/پارتیشن‌بندی‌شده، `1` نمای لبه (`v_edge_short_links`)، `4` ماشین وضعیت و ماتریس نگهداری |
| `SPEC-03` | [03-api-contracts-and-errors.md](03-api-contracts-and-errors.md) | `Draft` | `51` عملیات HTTP، `2` قرارداد پایه (`API-OTP-00`, `API-OCR-00`)، `OpenAPI 3.1` و کاتالوگ `56` خطای RFC 7807 (`ERR-*`) |
| `SPEC-04-CRM` | [04-module-crm-segmentation-spec.md](04-module-crm-segmentation-spec.md) | `Draft` | `FR-CRM-001..008`، `BR-CRM-001..024`، `Filter AST`، پیش‌نمایش و تثبیت `Audience Snapshot` (`34` سناریوی `AC-CRM`) |
| `SPEC-04-CMP` | [04-module-campaigns-cost-spec.md](04-module-campaigns-cost-spec.md) | `Draft` | `FR-CMP-001..006`، `FR-SMS-001..005`، قطعات `GSM7/UCS2`، دفتر هزینه و `DLR` (`40` سناریوی `AC-CMP/SMS`) |
| `SPEC-04-OTP` | [04-module-otp-gateway-spec.md](04-module-otp-gateway-spec.md) | `Draft` | `FR-OTP-001..007`، جداسازی bulkhead، ضدپمپاژ `redis-otp`، استعلام `local_id` و failover (`30` سناریوی `AC-OTP`) |
| `SPEC-04-LNK` | [04-module-shortlink-analytics-spec.md](04-module-shortlink-analytics-spec.md) | `Draft` | `FR-LNK-001..008`، لبهٔ `302`، پالایش ربات، `sms_cid` `32` نویسه‌ای Base64url و Matomo (`27` سناریوی `AC-LNK`) |
| `SPEC-04-OCR` | [04-module-ocr-ingestion-spec.md](04-module-ocr-ingestion-spec.md) | `Draft` | `FR-OCR-001..006`، پروفایل `DBEAVER_GRID_12COL`، بازبینی staging و `IMMEDIATE_POST_COMMIT_PURGE` (`21` سناریوی `AC-OCR`) |
| `SPEC-05` | [05-nfr-scale-security-compliance.md](05-nfr-scale-security-compliance.md) | `Draft` | ظرفیت ۳ساله، `SLO`، پایداری جهش، امنیت شبکه، مشاهده‌پذیری و انطباق مخابراتی (`34` الزام `NFR-*`) |
| `SPEC-06` | [06-traceability-and-test-plan.md](06-traceability-and-test-plan.md) | `Draft` | ماتریس ردیابی ۱۰۰٪، هرم آزمون ۶لایه، چک‌پوینت‌های میدانی `CP-01..04`، نقشهٔ پیاده‌سازی و چک‌لیست `Spec Freeze` |
| `ADR-001` | [ADR-001-tech-stack-go-react-python-ocr.md](../adrs/ADR-001-tech-stack-go-react-python-ocr.md) | `Accepted` | پشتهٔ پیاده‌سازی: `Go` (هسته، OTP و Redirector)، `Python` (OCR محلی) و `React/TypeScript` (پنل RTL) |
| `ADR-002` | [ADR-002-primary-database-and-custom-attributes.md](../adrs/ADR-002-primary-database-and-custom-attributes.md) | `Accepted` | `PostgreSQL 16+` روی میزبان اشتراکی تک‌نمونه‌ای `postgress` (`smshub_dev` / `smshub_prod` با جداسازی نقش، `JSONB/GIN` و پارتیشن ماهانهٔ UTC) |
| `ADR-003` | [ADR-003-messaging-broker-and-bulkhead-isolation.md](../adrs/ADR-003-messaging-broker-and-bulkhead-isolation.md) | `Accepted` | `RabbitMQ` با جداسازی کامل OTP/non-OTP و `DLX/DLQ`، و دو `Redis` مجزا (`redis-otp` و `redis-edge`) |
| `ADR-004` | [ADR-004-iranian-sms-provider-adapter-and-failover.md](../adrs/ADR-004-iranian-sms-provider-adapter-and-failover.md) | `Accepted` | `SmsProviderPort`، تفکیک `RATE_LIMITED` قطعی از timeout مبهم، استعلام `local_id`، DLR دوگانه و دفتر مالی |
| `ADR-005` | [ADR-005-click-attribution-and-analytics-stack.md](../adrs/ADR-005-click-attribution-and-analytics-stack.md) | `Accepted` | دفتر دست‌اول `PostgreSQL` به‌عنوان منبع مرجع + `Self-Hosted Matomo` با دادهٔ بدون `PII` |
| `ADR-006` | [ADR-006-onprem-ocr-printed-table-pipeline.md](../adrs/ADR-006-onprem-ocr-printed-table-pipeline.md) | `Accepted` | پایپ‌لاین محلی بدون اینترنت (`egress=DENY ALL`) برای شبکهٔ مانیتور `DBEAVER_GRID_12COL` و بازبینی انسانی |
| `ADR-007` | [ADR-007-deployment-and-shortlink-edge-topology.md](../adrs/ADR-007-deployment-and-shortlink-edge-topology.md) | `Accepted` | استقرار تک‌مستاجری کانتینری برنامه در `SMS-hub` متصل به `postgress` مشترک (نگارش مستندات روی macOS)، دو سطح عمومی (`Edge` و `DLR`) و `IMMEDIATE_POST_COMMIT_PURGE` در `COMPLETED/CANCELLED/FAILED` |

### ۱.۲. شاخص‌های تجمیعی پوشش مشخصات

| معیار موجودی | شمارش قطعی | وضعیت ردیابی در `SPEC-06` |
| --- | ---: | --- |
| اهداف کسب‌وکار (`BG-*`) | `6` | `100%` (۶ از ۶ در جدول ۲A) |
| قیود ثابت معماری (`INV-*`) | `6` | `100%` (۶ از ۶ در جدول ۲D) |
| الزامات کارکردی (`FR-*`) | `40` | `100%` (۴۰ از ۴۰ در جدول ۲B) |
| قواعد دامنه و مدل داده (`BR-*`) | `198` (`151` ماژول + `47` مدل/چرخه) | `100%` (پوشش‌داده‌شده در ماتریس ماژول‌ها، `SPEC-02` و لایهٔ واحد/تراکنش) |
| سناریوهای پذیرش Gherkin (`AC-*`) | `152` | `100%` (۱۵۲ از ۱۵۲ متصل به `FR-*` و دسته‌های آزمون) |
| الزامات غیرکارکردی (`NFR-*`) | `34` | `100%` (۳۴ از ۳۴ در جدول ۲E و بخش ۳) |
| کدهای خطای کاتالوگ (`ERR-*`) | `56` | `100%` (۵۶ از ۵۶ در جدول ۲C) |
| موجودیت‌های مدل داده (`SPEC-02`) | `32` جدول + `1` نمای لبه + `4` ماشین وضعیت | `100%` (پوشش‌داده‌شده در آزمون‌های مهاجرت `sqlc` و جدول ۲B) |
| عملیات قرارداد (`SPEC-03`) | `51` مسیر HTTP + `2` قرارداد پایه (`API-OTP-00`, `API-OCR-00`) | `100%` (پوشش‌داده‌شده در جدول ۲B، جدول ۲C و آزمون قرارداد `OpenAPI 3.1`) |

---

## ۲. ماتریس ردیابی سرتاسری (پوشش ۱۰۰٪ بدون گسست)

### ۲A. ردیابی اهداف کسب‌وکار (`BG-*`) به ماژول‌ها، تصمیم‌های معماری و `NFR-*`

| `BG ID` | هدف کسب‌وکار (`SPEC-00`) | الزامات کارکردی مالک (`FR-*`) | تصمیم‌های معماری مرتبط (`ADR-*`) | الزامات غیرکارکردی تأییدکننده (`NFR-*`) |
| --- | --- | --- | --- | --- |
| `BG-001` | ساخت گروه مخاطب از مشخصات پایه و ویژگی‌های سفارشی | `FR-CRM-001`، `FR-CRM-002`، `FR-CRM-003`، `FR-CRM-004`، `FR-CRM-006`، `FR-CRM-007` | `ADR-001`، `ADR-002` | `NFR-PERF-001`، `NFR-SCALE-001`، `NFR-SCALE-002`، `NFR-SEC-003`، `NFR-SEC-005` |
| `BG-002` | اجرای زمان‌بندی‌شده روی گیرندگان تثبیت‌شده با رعایت محدودیت ارسال | `FR-CRM-005`، `FR-CRM-008`، `FR-CMP-001` تا `FR-CMP-005`، `FR-SMS-003`، `FR-SMS-005` | `ADR-001`، `ADR-002`، `ADR-003`، `ADR-004`، `ADR-007` | `NFR-REL-001`، `NFR-REL-002`، `NFR-REL-004`، `NFR-PERF-005`، `NFR-COMP-001`، `NFR-COMP-002`، `NFR-COMP-003` |
| `BG-003` | ثبت حجم و هزینهٔ قابل تطبیق با داده‌های ارائه‌دهنده | `FR-CMP-001`، `FR-CMP-003`، `FR-CMP-006`، `FR-SMS-001` تا `FR-SMS-005`، `FR-OTP-006`، `FR-OTP-007` | `ADR-002`، `ADR-004` | `NFR-COMP-001`، `NFR-COMP-004`، `NFR-REL-005`، `NFR-REL-006`، `NFR-OBS-003`، `NFR-OBS-004` |
| `BG-004` | انتساب کلیک پیامک به گیرنده و مشاهدهٔ رفتار پس از ورود به صفحهٔ مقصد | `FR-CMP-002`، `FR-CRM-008`، `FR-LNK-001` تا `FR-LNK-008` | `ADR-001`، `ADR-002`، `ADR-003`، `ADR-005`، `ADR-007` | `NFR-PERF-003`، `NFR-PERF-004`، `NFR-SCALE-001`، `NFR-SCALE-003`، `NFR-SCALE-005`، `NFR-REL-001`، `NFR-REL-003`، `NFR-SEC-001`، `NFR-COMP-005` |
| `BG-005` | تبدیل اطلاعات تصاویر به دادهٔ مخاطب با تأیید مستند | `FR-CRM-002`، `FR-OCR-001` تا `FR-OCR-006` | `ADR-001`، `ADR-002`، `ADR-003`، `ADR-006`، `ADR-007` | `NFR-PERF-006`، `NFR-SCALE-004`، `NFR-SCALE-005`، `NFR-SCALE-006`، `NFR-SEC-002`، `NFR-SEC-003`، `NFR-SEC-006`، `NFR-COMP-006` |
| `BG-006` | ارائهٔ مسیر مستقل OTP به برنامه‌های داخلی | `FR-OTP-001` تا `FR-OTP-007`، `FR-SMS-002`، `FR-SMS-004` | `ADR-001`، `ADR-003`، `ADR-004`، `ADR-007` | `NFR-PERF-002`، `NFR-SCALE-001`، `NFR-SCALE-003`، `NFR-SCALE-005`، `NFR-SCALE-006`، `NFR-REL-001`، `NFR-REL-002`، `NFR-REL-003`، `NFR-SEC-004`، `NFR-OBS-001`، `NFR-OBS-002`، `NFR-COMP-001`، `NFR-COMP-003` |

### ۲B. ماتریس جامع ردیابی الزامات کارکردی (`ALL 40 FR-*`)

| `FR ID` | سند ماژول | `BG-*` | نقاط پایانی `SPEC-03` / قرارداد داخلی | جداول و نماهای `SPEC-02` | خطاهای مرتبط (`ERR-*`) | سناریوهای `AC-*` (تعداد) | `NFR-*` مرتبط | دسته‌های اصلی آزمون |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `FR-CRM-001` | `SPEC-04-CRM` | `BG-001` | `API-CRM-01`، `API-CRM-02`، `API-CRM-03` | `custom_attribute_definitions`، `contacts`، `segments`، `audit_logs` | `ERR-CRM-001`، `ERR-CRM-002`، `ERR-CRM-003`، `ERR-SYS-004`، `ERR-AUTH-002` | `AC-CRM-001..003` (`3`) | `NFR-SEC-003`، `NFR-SEC-005` | `L1-Unit`, `L2-Contract`, `L3-Int-PG`, `L6-E2E` |
| `FR-CRM-002` | `SPEC-04-CRM` | `BG-001`, `BG-005` | `API-CRM-04`، `API-CRM-07` | `contacts`، `iran_provinces`، `iran_cities`، `custom_attribute_definitions` | `ERR-CRM-003`، `ERR-CRM-004`، `ERR-CRM-005`، `ERR-SYS-002..004`، `ERR-SYS-006` | `AC-CRM-004..008`, `AC-CRM-030` (`6`) | `NFR-COMP-001`، `NFR-SEC-003`، `NFR-SEC-005` | `L1-Unit`, `L2-Contract`, `L3-Int-PG`, `L5-Sec` |
| `FR-CRM-003` | `SPEC-04-CRM` | `BG-001` | `API-CRM-05`، `API-CRM-06` و فیلتر داخلی `tag` | `contacts`، `iran_provinces`، `iran_cities`، `tags`، `contact_tags` | `ERR-CRM-003`، `ERR-CRM-005`، `ERR-SYS-001`، `ERR-AUTH-001`، `ERR-AUTH-002` | `AC-CRM-009..012`, `AC-CRM-031` (`5`) | `NFR-PERF-001`، `NFR-SEC-003`، `NFR-OBS-001` | `L2-Contract`, `L3-Int-PG`, `L5-Sec` |
| `FR-CRM-004` | `SPEC-04-CRM` | `BG-001` | `CreateTag`, `AttachTags`, `DetachTags` (داخلی) | `tags`، `contact_tags`، `contacts`، `audit_logs` | کنترل نتیجهٔ دامنهٔ داخلی | `AC-CRM-013..015` (`3`) | `NFR-REL-005` | `L1-Unit`, `L3-Int-PG` |
| `FR-CRM-005` | `SPEC-04-CRM` | `BG-002` | `API-CRM-08`، `RecordConsentEvent` (داخلی) | `contacts`، `consent_audit_logs` | `ERR-CRM-005`، `ERR-AUTH-002`، `ERR-SYS-002` | `AC-CRM-016..019`, `AC-CRM-032`, `AC-CRM-033` (`6`) | `NFR-COMP-002`، `NFR-COMP-003`، `NFR-COMP-004`، `NFR-PERF-005` | `L1-Unit`, `L2-Contract`, `L3-Int-PG`, `L5-Sec` |
| `FR-CRM-006` | `SPEC-04-CRM` | `BG-001` | `API-CRM-09` | `contacts`، `custom_attribute_definitions`، `contact_tags`، `click_events`، `campaign_recipients` | `ERR-CRM-006`، `ERR-SYS-010`، `ERR-AUTH-002` | `AC-CRM-020..022` (`3`) | `NFR-PERF-001`، `NFR-SCALE-001`، `NFR-SCALE-006`، `NFR-SEC-005` | `L1-Unit`, `L2-Contract`, `L3-Int-PG`, `L4-Perf`, `L5-Sec` |
| `FR-CRM-007` | `SPEC-04-CRM` | `BG-001` | `API-CRM-10`، `API-CRM-11`، `API-CRM-12` | `segments`، `custom_attribute_definitions` | `ERR-CRM-006`، `ERR-CRM-007`، `ERR-SYS-004` | `AC-CRM-023..025` (`3`) | `NFR-PERF-001`، `NFR-SEC-005` | `L1-Unit`, `L2-Contract`, `L3-Int-PG`, `L6-E2E` |
| `FR-CRM-008` | `SPEC-04-CRM` | `BG-002`, `BG-004` | `API-CMP-05` + موتور snapshot داخلی `CRM` | `segments`، `contacts`، `custom_attribute_definitions`، `campaigns`، `campaign_recipients` | `ERR-CMP-003` (مرز CMP)، `ERR-CRM-006` | `AC-CRM-026..029`, `AC-CRM-034` (`5`) | `NFR-SCALE-001`، `NFR-COMP-002`، `NFR-COMP-003` | `L3-Int-PG`, `L4-Perf` |
| `FR-CMP-001` | `SPEC-04-CMP` | `BG-002`, `BG-003` | `API-CMP-01`، `API-CMP-04`، `API-SMS-01` | `campaigns`، `custom_attribute_definitions`، `audit_logs` | `ERR-CMP-001`، `ERR-CMP-002`، `ERR-CMP-003`، `ERR-SYS-004`، `ERR-SMS-001` | `AC-CMP-001..003` (`3`) | `NFR-COMP-001`، `NFR-COMP-002`، `NFR-SEC-005` | `L1-Unit`, `L2-Contract`, `L3-Int-PG`, `L6-E2E` |
| `FR-CMP-002` | `SPEC-04-CMP` | `BG-002`, `BG-004` | `API-CMP-05`، `FR-CRM-008`، رزرو داخلی `LNK` | `campaigns`، `campaign_recipients`، `short_links`، `contacts`، `segments`، `provider_tariffs`، `message_outbox` | `ERR-CMP-001`، `ERR-CMP-003` | `AC-CMP-004..007` (`4`) | `NFR-SCALE-001`، `NFR-COMP-001`، `NFR-COMP-003` | `L3-Int-PG`, `L3-Int-MQ`, `L4-Perf` |
| `FR-CMP-003` | `SPEC-04-CMP` | `BG-002`, `BG-003` | `API-CMP-04`، `API-CMP-06`، `API-SMS-03` | `campaigns`، `campaign_recipients`، `sms_providers`، `provider_tariffs`، `message_outbox` | `ERR-CMP-004`، `ERR-CMP-005`، `ERR-CMP-006` | `AC-CMP-008..012` (`5`) | `NFR-PERF-005`، `NFR-COMP-003`، `NFR-COMP-004` | `L2-Contract`, `L3-Int-PG`, `L6-E2E` |
| `FR-CMP-004` | `SPEC-04-CMP` | `BG-002` | `API-CMP-06`، صف `campaign.bulk`، `SmsProviderPort` | `campaign_recipients`، `contacts`، `sms_dispatch_attempts`، `sms_cost_ledger`، `message_outbox` | `ERR-CMP-003` | `AC-CMP-013..016` (`4`) | `NFR-REL-001`, `NFR-REL-002`, `NFR-REL-003`, `NFR-REL-004`, `NFR-SCALE-005`, `NFR-SCALE-006`, `NFR-COMP-001` | `L3-Int-MQ`, `L4-Chaos`, `L5-Sec` |
| `FR-CMP-005` | `SPEC-04-CMP` | `BG-002` | `API-CMP-07`، `API-CMP-08`، `API-CMP-09` | `campaigns`، `campaign_recipients`، `sms_dispatch_attempts`، `message_outbox` | `ERR-CMP-002`، `ERR-CMP-003`، `ERR-CMP-007` | `AC-CMP-017..019` (`3`) | `NFR-COMP-003`، `NFR-REL-004` | `L1-Unit`, `L2-Contract`, `L3-Int-PG`, `L3-Int-MQ` |
| `FR-CMP-006` | `SPEC-04-CMP` | `BG-003` | `API-CMP-02`، `API-CMP-03`، `API-SMS-05` | `campaigns`، `campaign_recipients`، `sms_dispatch_attempts`، `sms_dlr_events`، `sms_cost_ledger` | `ERR-AUTH-002`، `ERR-CMP-002`، `ERR-SMS-004` | `AC-CMP-020..022` (`3`) | `NFR-COMP-004`، `NFR-OBS-002` | `L2-Contract`, `L3-Int-PG`, `L6-E2E` |
| `FR-SMS-001` | `SPEC-04-CMP` | `BG-003` | `API-SMS-01` و موتور محاسبهٔ قطعه | `campaign_recipients` (`rendered_text_length`, `encoding`, `part_count`) | `ERR-SMS-001` | `AC-SMS-001..004` (`4`) | `NFR-COMP-001` | `L1-Unit`, `L2-Contract`, `L6-E2E` |
| `FR-SMS-002` | `SPEC-04-CMP` | `BG-003`, `BG-006` | `API-SMS-02`، `API-SMS-03`، `API-SMS-04` | `sms_providers`، `sms_sender_lines`، `provider_tariffs`، `audit_logs` | `ERR-SMS-002`، `ERR-SMS-003`، `ERR-AUTH-002` | `AC-SMS-005..007` (`3`) | `NFR-COMP-001`، `NFR-COMP-004`، `NFR-SEC-003` | `L2-Contract`, `L3-Int-PG`, `L5-Sec` |
| `FR-SMS-003` | `SPEC-04-CMP` | `BG-002`, `BG-003` | `API-SMS-06` و صف `dlr.reconcile` | `sms_dlr_events`، `event_dedup_keys`، `sms_dispatch_attempts`، `campaign_recipients`، `contacts` | `ERR-SMS-005`، `ERR-SMS-006`، `ERR-SMS-007`، `ERR-SMS-008` | `AC-SMS-008..011` (`4`) | `NFR-REL-001`, `NFR-REL-004`, `NFR-SEC-001`, `NFR-SCALE-005` | `L2-Contract`, `L3-Int-MQ`, `L3-Int-SMS`, `L5-Sec` |
| `FR-SMS-004` | `SPEC-04-CMP` | `BG-003`, `BG-006` | `API-SMS-05` و تطبیق مالی داخلی | `sms_cost_ledger`، `event_dedup_keys`، `sms_dispatch_attempts`، `provider_tariffs` | `ERR-SMS-004`، `ERR-AUTH-002` | `AC-SMS-012..014` (`3`) | `NFR-COMP-004`، `NFR-REL-005`، `NFR-REL-006` | `L1-Unit`, `L3-Int-PG`, `L5-Sec` |
| `FR-SMS-005` | `SPEC-04-CMP` | `BG-002`, `BG-003` | `API-SMS-03`، `RecordConsentEvent`، `FR-CRM-005` | `sms_providers`، `sms_sender_lines`، `message_outbox`، `audit_logs`، `contacts`، `consent_audit_logs` | `ERR-SMS-002`، `ERR-AUTH-002` | `AC-SMS-015..018` (`4`) | `NFR-PERF-005`، `NFR-COMP-002`، `NFR-OBS-003`، `NFR-OBS-004` | `L3-Int-SMS`, `L4-Perf`, `L5-Sec` |
| `FR-OTP-001` | `SPEC-04-OTP` | `BG-006` | `API-OTP-03`، `API-OTP-04`، `API-OTP-05` | `otp_client_apps`، `audit_logs` | `ERR-OTP-006`، `ERR-OTP-007`، `ERR-SYS-002`، `ERR-SYS-004` | `AC-OTP-001..004` (`4`) | `NFR-SEC-003`، `NFR-SEC-004` | `L1-Unit`, `L2-Contract`, `L3-Int-PG`, `L5-Sec` |
| `FR-OTP-002` | `SPEC-04-OTP` | `BG-006` | `API-OTP-06`، `API-OTP-07` | `otp_templates`، `sms_sender_lines`، `sms_providers` | `ERR-OTP-003`، `ERR-OTP-008` | `AC-OTP-005..008` (`4`) | `NFR-COMP-001`، `NFR-SEC-003` | `L2-Contract`, `L3-Int-PG` |
| `FR-OTP-003` | `SPEC-04-OTP` | `BG-006` | `API-OTP-01` و `API-OTP-00` | `otp_dispatch_keys`، `otp_dispatches`، `otp_templates`، `message_outbox` | `ERR-OTP-001`، `ERR-OTP-002`، `ERR-OTP-003`، `ERR-SYS-002`، `ERR-SYS-003` | `AC-OTP-009..013` (`5`) | `NFR-PERF-002`، `NFR-SEC-004`، `NFR-SEC-005`، `NFR-OBS-001` | `L1-Unit`, `L2-Contract`, `L3-Int-PG`, `L5-Sec` |
| `FR-OTP-004` | `SPEC-04-OTP` | `BG-006` | `API-OTP-01` و `redis-otp` | `otp_dispatch_keys`، `otp_dispatches` (+ `redis-otp` `noeviction`) | `ERR-OTP-004`، `ERR-OTP-005` | `AC-OTP-014..017` (`4`) | `NFR-SCALE-003`، `NFR-COMP-003`، `NFR-REL-002` | `L3-Int-Redis`, `L4-Chaos`, `L5-Sec` |
| `FR-OTP-005` | `SPEC-04-OTP` | `BG-006` | `API-OTP-01`، `API-OTP-02`، `API-OTP-00`، `otp.dispatch`، `SmsProviderPort` | `otp_dispatches`، `sms_dispatch_attempts`، `otp_templates`، `sms_providers` | `ERR-OTP-003` | `AC-OTP-018..023` (`6`) | `NFR-PERF-002`، `NFR-REL-001`..`004`، `NFR-SCALE-005`, `NFR-SCALE-006`, `NFR-COMP-001` | `L3-Int-MQ`, `L3-Int-SMS`, `L4-Chaos`, `L4-Perf` |
| `FR-OTP-006` | `SPEC-04-OTP` | `BG-003`, `BG-006` | `API-OTP-02`، `API-SMS-06`، `API-SMS-05`، `otp.dlr.reconcile` | `otp_dispatch_keys`، `otp_dispatches`، `sms_dispatch_attempts`، `sms_dlr_events`، `event_dedup_keys`، `sms_cost_ledger` | `ERR-OTP-006`، `ERR-SMS-005`، `ERR-SMS-008` | `AC-OTP-024..027` (`4`) | `NFR-COMP-004`، `NFR-REL-002`, `NFR-REL-004` | `L3-Int-MQ`, `L3-Int-SMS`, `L4-Chaos` |
| `FR-OTP-007` | `SPEC-04-OTP` | `BG-003`, `BG-006` | `API-SMS-05` و سلامت/تله‌متری عملیاتی داخلی | `otp_dispatches`، `sms_dispatch_attempts`، `sms_cost_ledger` | `ERR-SMS-004`، `ERR-AUTH-002` | `AC-OTP-028..030` (`3`) | `NFR-OBS-001`..`004`، `NFR-REL-002` | `L3-Int-PG`, `L4-Chaos`, `L6-E2E` |
| `FR-LNK-001` | `SPEC-04-LNK` | `BG-004` | `API-CMP-01`، `API-CMP-04` | `campaigns`، `short_links`، `first_party_tracking_domains` | `ERR-CMP-001`، `ERR-AUTH-002` | `AC-LNK-001..003` (`3`) | `NFR-COMP-005`، `NFR-SEC-005` | `L1-Unit`, `L2-Contract`, `L3-Int-PG`, `L5-Sec` |
| `FR-LNK-002` | `SPEC-04-LNK` | `BG-004` | `API-CMP-05`، `FR-CMP-002` و ناشر `Edge` | `campaign_recipients`، `short_links`، `edge_short_links`، `campaigns` | `ERR-CMP-003`، `ERR-CMP-001` | `AC-LNK-004..006` (`3`) | `NFR-COMP-005`، `NFR-SCALE-003` | `L1-Unit`, `L3-Int-PG`, `L3-Int-Redis` |
| `FR-LNK-003` | `SPEC-04-LNK` | `BG-004` | `API-LNK-01`، `API-LNK-02` | `v_edge_short_links`، `edge_short_links` (+ `redis-edge` `allkeys-lru`) | `ERR-LNK-001`، `ERR-LNK-002`، `ERR-LNK-003`، `ERR-SYS-008`، `ERR-SYS-011` | `AC-LNK-007..010` (`4`) | `NFR-PERF-003`، `NFR-SCALE-001`، `NFR-SCALE-003`، `NFR-REL-001`، `NFR-SEC-001`، `NFR-COMP-005` | `L2-Contract`, `L3-Int-Redis`, `L4-Perf`, `L4-Chaos`, `L5-Sec` |
| `FR-LNK-004` | `SPEC-04-LNK` | `BG-004` | `API-LNK-01`، `API-LNK-02`، صف `analytics.click` | `click_events`، `event_dedup_keys`، `short_links`، `campaign_recipients` | `ERR-LNK-001`، `ERR-SYS-011` | `AC-LNK-011..014` (`4`) | `NFR-PERF-004`، `NFR-SCALE-005`، `NFR-REL-004`، `NFR-COMP-005` | `L1-Unit`, `L3-Int-MQ`, `L4-Chaos` |
| `FR-LNK-005` | `SPEC-04-LNK` | `BG-004` | `API-CMP-01`، `API-CMP-04`، `API-LNK-01`، `API-LNK-02`، `AnalyticsTrackerPort` | `campaigns`، `short_links` (`opaque_click_token`)، `first_party_tracking_domains`، `click_events`، `message_outbox` | `ERR-CMP-001` | `AC-LNK-015..018` (`4`) | `NFR-COMP-005`، `NFR-REL-003`، `NFR-SEC-005` | `L1-Unit`, `L2-Contract`, `L3-Int-Matomo`, `L5-Sec` |
| `FR-LNK-006` | `SPEC-04-LNK` | `BG-004` | `API-LNK-03`، `API-LNK-04` | `click_events`، `campaign_recipients`، `sms_cost_ledger` | `ERR-AUTH-002`، `ERR-CMP-002`، `ERR-LNK-004` | `AC-LNK-019..021` (`3`) | `NFR-COMP-005`، `NFR-SEC-003` | `L2-Contract`, `L3-Int-PG`, `L6-E2E` |
| `FR-LNK-007` | `SPEC-04-LNK` | `BG-004` | `API-LNK-04` | `campaign_recipients` (`profile_snapshot`)، `click_events`، `contacts` | `ERR-LNK-004`، `ERR-CMP-002` | `AC-LNK-022..024` (`3`) | `NFR-COMP-005`، `NFR-SCALE-002` | `L2-Contract`, `L3-Int-PG`, `L6-E2E` |
| `FR-LNK-008` | `SPEC-04-LNK` | `BG-001`, `BG-004` | `API-CRM-09`، `API-LNK-03`، `API-LNK-01` | `click_events`، `campaign_recipients`، `contacts` | `ERR-CRM-006`، `ERR-LNK-003` | `AC-LNK-025..027` (`3`) | `NFR-PERF-001`، `NFR-PERF-004`، `NFR-COMP-005` | `L3-Int-PG`, `L4-Chaos`, `L6-E2E` |
| `FR-OCR-001` | `SPEC-04-OCR` | `BG-005` | `API-OCR-02`، `API-OCR-04` | `import_batches`، `import_source_images`، `ocr_table_templates`، `message_outbox` | `ERR-OCR-002`، `ERR-OCR-003`، `ERR-SYS-002` | `AC-OCR-001..003` (`3`) | `NFR-SCALE-004`، `NFR-SEC-003`، `NFR-SEC-005` | `L2-Contract`, `L3-Int-MinIO`, `L5-Sec` |
| `FR-OCR-002` | `SPEC-04-OCR` | `BG-005` | `API-OCR-01`، `API-OCR-03`، صف `ocr.extract`، `OcrExtractorPort` | `ocr_table_templates`، `import_source_images`، `import_batches` | `ERR-OCR-001` | `AC-OCR-004..006` (`3`) | `NFR-PERF-006`، `NFR-REL-001`، `NFR-SCALE-005`، `NFR-SEC-002`، `NFR-SEC-006` | `L1-Unit-Py`, `L3-Int-MQ`, `L3-Int-MinIO`, `L5-Sec` |
| `FR-OCR-003` | `SPEC-04-OCR` | `BG-005` | `API-OCR-06`، `API-OCR-08` | `staged_contacts`، `contacts`، `custom_attribute_definitions`، `iran_cities`، `iran_provinces` | `ERR-OCR-007` | `AC-OCR-007..010` (`4`) | `NFR-COMP-001`، `NFR-SEC-002` | `L1-Unit`, `L3-Int-PG` |
| `FR-OCR-004` | `SPEC-04-OCR` | `BG-005` | `API-OCR-05`، `API-OCR-06`، `API-OCR-07` | `import_batches`، `import_source_images`، `staged_contacts` | `ERR-OCR-004`، `ERR-OCR-005` | `AC-OCR-011..013` (`3`) | `NFR-SEC-003`، `NFR-COMP-006` | `L2-Contract`, `L3-Int-MinIO`, `L5-Sec`, `L6-E2E` |
| `FR-OCR-005` | `SPEC-04-OCR` | `BG-005` | `API-OCR-06`، `API-OCR-07`، `API-OCR-08` | `staged_contacts`، `import_batches`، `import_source_images` | `ERR-OCR-006`، `ERR-OCR-007`، `ERR-SYS-004` | `AC-OCR-014..017` (`4`) | `NFR-SEC-003`، `NFR-SEC-005` | `L2-Contract`, `L3-Int-PG`, `L6-E2E` |
| `FR-OCR-006` | `SPEC-04-OCR` | `BG-005` | `API-OCR-07`، `API-OCR-09`، `discard` داخلی و `purge worker` | `import_batches`، `staged_contacts`، `contacts`، `import_source_images`، `audit_logs` | `ERR-OCR-005`، `ERR-OCR-006`، `ERR-OCR-007` | `AC-OCR-018..021` (`4`) | `NFR-COMP-006`، `NFR-SCALE-004`، `NFR-REL-004`، `NFR-OBS-003` | `L3-Int-PG`, `L3-Int-MinIO`, `L4-Chaos`, `L6-E2E` |

### ۲C. ماتریس پوشش کامل کدهای خطا (`ALL 56 ERR-*`)

همهٔ ۵۶ کد خطای کاتالوگ `SPEC-03` در جدول زیر به لایهٔ آزمون قراردادی/منفی نگاشت شده‌اند. پنج کد احراز و میان‌افزار سیستم (`ERR-AUTH-003`, `ERR-AUTH-004`, `ERR-SYS-005`, `ERR-SYS-007`, `ERR-SYS-009`) که خارج از منطق اختصاصی یک ماژول در دروازهٔ HTTP/OIDC اجرا می‌شوند، در بستهٔ آزمون میان‌افزار و امنیت پوشش ۱۰۰٪ دارند.

| `ERR Code` | `HTTP` | مالک / لایهٔ اجرا | عملیات یا میان‌افزار مرجع | شناسهٔ آزمون قراردادی/منفی |
| --- | :---: | --- | --- | --- |
| `ERR-AUTH-001` | `401` | Gateway Auth Middleware | `API-AUTH-03` و کل مسیرهای `Bearer/X-API-Key` | `T-ERR-AUTH-001` (JWT/API key نامعتبر یا منقضی) |
| `ERR-AUTH-002` | `403` | Gateway RBAC / CSRF | کل عملیات مدیریتی + `API-AUTH-01/02` | `T-ERR-AUTH-002` (ماتریس نقش و Origin/CSRF) |
| `ERR-AUTH-003` | `401` | OIDC PKCE Login Gate | `API-AUTH-01` | `T-ERR-AUTH-003` (code مصرف‌شده یا عدم تطابق `code_verifier`) |
| `ERR-AUTH-004` | `401` | Refresh Token Rotation | `API-AUTH-02` | `T-ERR-AUTH-004` (replay یا انقضای کوکی `__Host-admin_refresh`) |
| `ERR-CRM-001` | `409` | `CRM` | `API-CRM-01` | `T-ERR-CRM-001` (`attribute_key` تکراری) |
| `ERR-CRM-002` | `404` | `CRM` | `API-CRM-03` | `T-ERR-CRM-002` (ویژگی ناموجود) |
| `ERR-CRM-003` | `422` | `CRM` | `API-CRM-01`, `03`, `04`, `05`, `07` | `T-ERR-CRM-003` (تعارض نوع، شهر/استان یا گزینهٔ رجیستری) |
| `ERR-CRM-004` | `409` | `CRM` | `API-CRM-04`, `API-CRM-07` | `T-ERR-CRM-004` (شمارهٔ یکتای تکراری یا حذف نرم‌شده) |
| `ERR-CRM-005` | `404` | `CRM` | `API-CRM-06`, `07`, `08` | `T-ERR-CRM-005` (مخاطب فعال پیدا نشد) |
| `ERR-CRM-006` | `422` | `CRM` | `API-CRM-09`, `10`, `12` | `T-ERR-CRM-006` (Filter AST عمق/گره/عملگر نامعتبر) |
| `ERR-CRM-007` | `404` | `CRM` | `API-CRM-12` | `T-ERR-CRM-007` (بخش قابل ویرایش ناموجود) |
| `ERR-CMP-001` | `422` | `CMP` / `LNK` | `API-CMP-01`, `04`, `05` | `T-ERR-CMP-001` (الگو، خط، مقصد یا `sms_cid` خارج allowlist) |
| `ERR-CMP-002` | `404` | `CMP` / `LNK` | `API-CMP-03`, `04`, `07..09`, `API-LNK-03/04` | `T-ERR-CMP-002` (کمپین مجاز پیدا نشد) |
| `ERR-CMP-003` | `409` | `CMP` | `API-CMP-04..09` | `T-ERR-CMP-003` (گذار نامجاز یا claim فعال) |
| `ERR-CMP-004` | `409` | `CMP` | `API-CMP-06` | `T-ERR-CMP-004` (عدم تطابق نسخهٔ `snapshot`) |
| `ERR-CMP-005` | `422` | `CMP` | `API-CMP-06` | `T-ERR-CMP-005` (برآورد هزینه بیشتر از بودجه) |
| `ERR-CMP-006` | `422` | `CMP` | `API-CMP-06` | `T-ERR-CMP-006` (ماندهٔ ناکافی یا نمونهٔ قدیمی‌تر از `5 min`) |
| `ERR-CMP-007` | `409` | `CMP` | `API-CMP-08` | `T-ERR-CMP-007` (تلاش ادامه در ساعات سکوت یا pause عملیاتی) |
| `ERR-SMS-001` | `422` | `SMS` | `API-SMS-01` | `T-ERR-SMS-001` (متن، جای‌نگهدار یا پیوند نامعتبر در پیش‌نمایش) |
| `ERR-SMS-002` | `404` | `SMS` | `API-SMS-03` | `T-ERR-SMS-002` (حساب ارائه‌دهنده ناموجود) |
| `ERR-SMS-003` | `409` | `SMS` | `API-SMS-04` | `T-ERR-SMS-003` (هم‌پوشانی بازهٔ تعرفه) |
| `ERR-SMS-004` | `422` | `SMS` / `OTP` | `API-SMS-05` | `T-ERR-SMS-004` (بازه یا فیلتر گزارش هزینه ناسازگار) |
| `ERR-SMS-005` | `401` | `SMS` DLR Ingress | `API-SMS-06` | `T-ERR-SMS-005` (امضای HMAC یا timestamp منقضی DLR) |
| `ERR-SMS-006` | `403` | `SMS` DLR Ingress | `API-SMS-06` | `T-ERR-SMS-006` (IP غیرمجاز یا حساب webhook غیرفعال) |
| `ERR-SMS-007` | `422` | `SMS` DLR Ingress | `API-SMS-06` | `T-ERR-SMS-007` (وضعیت یا مرجع DLR غیرقابل نگاشت) |
| `ERR-SMS-008` | `409` | `SMS` DLR Ingress | `API-SMS-06` | `T-ERR-SMS-008` (هویت DLR تکراری با معنای متعارض) |
| `ERR-OTP-001` | `422` | `OTP` | `API-OTP-01` | `T-ERR-OTP-001` (شمارهٔ ثابت یا نامعتبر در OTP) |
| `ERR-OTP-002` | `422` | `OTP` | `API-OTP-01` | `T-ERR-OTP-002` (`tokens` یا `purpose` نامنطبق با پترن) |
| `ERR-OTP-003` | `422` | `OTP` | `API-OTP-01`, `API-OTP-06` | `T-ERR-OTP-003` (نبود خط خدماتی یا پترن تأییدشده) |
| `ERR-OTP-004` | `429` | `OTP` | `API-OTP-01` (`redis-otp`) | `T-ERR-OTP-004` (`cooldown`، `5/h`، `10/d` یا RPS برنامه) |
| `ERR-OTP-005` | `503` | `OTP` | `API-OTP-01` (`redis-otp`) | `T-ERR-OTP-005` (fail-closed در قطع Redis/DB هنگام پذیرش) |
| `ERR-OTP-006` | `404` | `OTP` | `API-OTP-02`, `API-OTP-05`, `08` | `T-ERR-OTP-006` (`dispatch` یا برنامهٔ خارج مالکیت) |
| `ERR-OTP-007` | `409` | `OTP` | `API-OTP-03`, `API-OTP-05` | `T-ERR-OTP-007` (`app_key` تکراری یا تعارض چرخش) |
| `ERR-OTP-008` | `409` | `OTP` | `API-OTP-06` | `T-ERR-OTP-008` (نسخهٔ پترن تکراری برای حساب و خط) |
| `ERR-LNK-001` | `404` | `LNK` Edge | `API-LNK-01`, `API-LNK-02` | `T-ERR-LNK-001` (کد ناشناخته، ابطال‌شده یا شکل نامعتبر) |
| `ERR-LNK-002` | `410` | `LNK` Edge | `API-LNK-01`, `API-LNK-02` | `T-ERR-LNK-002` (کد منقضی‌شده بدون افشای مقصد) |
| `ERR-LNK-003` | `503` | `LNK` Edge | `API-LNK-01`, `API-LNK-02` | `T-ERR-LNK-003` (نبود cache و قطع `v_edge_short_links`) |
| `ERR-LNK-004` | `422` | `LNK` Analytics | `API-LNK-04` | `T-ERR-LNK-004` (بُعد `group_by` نامعتبر یا غیرمجاز) |
| `ERR-OCR-001` | `422` | `OCR` | `API-OCR-01`, `API-OCR-03` | `T-ERR-OCR-001` (هندسه یا نگاشت ستون قالب نامعتبر) |
| `ERR-OCR-002` | `404` | `OCR` | `API-OCR-03`, `API-OCR-04` | `T-ERR-OCR-002` (قالب یا نسخهٔ فعال پیدا نشد) |
| `ERR-OCR-003` | `413` | `OCR` | `API-OCR-04` | `T-ERR-OCR-003` (حجم فایل یا مجموع multipart فراتر از سقف) |
| `ERR-OCR-004` | `404` | `OCR` | `API-OCR-05..09` | `T-ERR-OCR-004` (دسته، تصویر یا ردیف خارج ACL) |
| `ERR-OCR-005` | `410` | `OCR` | `API-OCR-07` | `T-ERR-OCR-005` (تصویر پس از `IMMEDIATE_POST_COMMIT_PURGE`) |
| `ERR-OCR-006` | `409` | `OCR` | `API-OCR-08`, `API-OCR-09` | `T-ERR-OCR-006` (وضعیت غیرقابل بازبینی یا `review_revision` منقضی) |
| `ERR-OCR-007` | `422` | `OCR` | `API-OCR-08`, `API-OCR-09` | `T-ERR-OCR-007` (تأیید ردیف `INVALID` یا تعارض هویت باز) |
| `ERR-SYS-001` | `400` | Gateway Validation | کل مسیرهای JSON/Query/UUID | `T-ERR-SYS-001` (JSON خراب، UUID یا cursor نامعتبر، فقدان `Idempotency-Key`) |
| `ERR-SYS-002` | `409` | Idempotency Middleware | کل `POST`های تغییردهنده | `T-ERR-SYS-002` (بازاستفادهٔ کلید با fingerprint متفاوت) |
| `ERR-SYS-003` | `409` | Idempotency Middleware | کل `POST`های تغییردهنده | `T-ERR-SYS-003` (درخواست هم‌زمان حین ثبت مالک اول + `Retry-After`) |
| `ERR-SYS-004` | `412` | Optimistic Lock (`If-Match`) | کل `PATCH` و actionهای ETag | `T-ERR-SYS-004` (عدم تطابق `If-Match` با ETag جاری) |
| `ERR-SYS-005` | `415` | Content-Type / Magic-Byte | کل مسیرهای JSON و `API-OCR-04` | `T-ERR-SYS-005` (رسانه یا MIME واقعی بایت غیرمجاز) |
| `ERR-SYS-006` | `422` | DTO Schema Validator | کل مسیرهای دارای بدنهٔ JSON | `T-ERR-SYS-006` (فیلد ناشناخته یا نقض قید DTO با JSON Pointer) |
| `ERR-SYS-007` | `428` | Precondition Middleware | کل `PATCH` و actionهای نیازمند ETag | `T-ERR-SYS-007` (نبود اجباری هدر `If-Match`) |
| `ERR-SYS-008` | `429` | Edge & API Rate Limiter | کل مسیرهای محدود + `API-LNK-01/02` | `T-ERR-SYS-008` (عبور از بودجهٔ نرخ + `X-RateLimit-*`) |
| `ERR-SYS-009` | `500` | Panic & Unhandled Recovery | کل نقاط پایانی API | `T-ERR-SYS-009` (پاسخ RFC 7807 بدون stack trace یا PII) |
| `ERR-SYS-010` | `503` | Dependency Health / Timeout | `API-CRM-09`، گذرگاه عمومی و درگاه | `T-ERR-SYS-010` (قطع یا timeout وابستگی حیاتی) |
| `ERR-SYS-011` | `405` | Router Method Guard | `API-LNK-01/02` و کل مسیرها | `T-ERR-SYS-011` (روش `OPTIONS/POST` روی مسیر `GET/HEAD` با هدر `Allow`) |

### ۲D. نقشهٔ راستی‌آزمایی قیود ثابت معماری (`INV-001..INV-006`)

| `INV ID` | خلاصهٔ قید (`SPEC-00`) | دروازهٔ خودکار در CI و مدل داده | آزمون آشوب، امنیت و بار اثبات‌کننده |
| --- | --- | --- | --- |
| `INV-001` | جداسازی کامل `OTP` و ارسال انبوه | ممیزی FK نوع حساب/خط در `SPEC-02` (`PROMOTIONAL` در OTP و `SERVICE_PATTERN` در Bulk رد شوند) + ممیزی توپولوژی صف‌ها در `docker-compose`/manifest | `L4-Chaos-Bulkhead`: اجرای هم‌زمان کمپین `100,000` گیرنده (یا `ASM-02`) و بار `20 RPS` OTP؛ `p95 <= 2 s` و `0` پیام OTP در صف/خط Bulk |
| `INV-002` | هویت یکتای `+989XXXXXXXXX` | آزمون واحد `go test -race` برای ارقام فارسی/عربی، `ZWNJ/LRM/RLM/BOM`، پیشوندهای `09/989/00989/+989/9` و رد تلفن ثابت + قید `phone_e164_t` | آزمون مشترک در مرز `CRM`، `OTP` و `OCR` با یکسانی خروجی canonical و تبدیل فرمت ارائه‌دهنده فقط داخل `SmsProviderPort` |
| `INV-003` | قطعه از متن نهایی و دفتر هزینهٔ تغییرناپذیر | آزمون واحد دقیق مرزی `GSM-7` (`160/153` + دو سپتتی‌ها) و `UCS-2` (`70/67` + `ZWNJ`/ایموجی) + تست مجوز SQL منع `UPDATE/DELETE/TRUNCATE` روی `sms_cost_ledger` | `L3-Int-SMS`: تزریق `DLR` تکراری/دیررس و دو پذیرش مبهم OTP با ثبت سطر تعدیل بدون بازنویسی سابقه یا تعرفهٔ تاریخی |
| `INV-004` | پیوند یکتا، پالایش پیش‌نمایش و حفاظت `PII` | آزمون مهاجرت `v_edge_short_links` بدون ستون PII + آزمون واحد classifier (`PREVIEW_METHOD`, `KNOWN_BOT_UA`, `EARLY_DATACENTER`) | `L4-Perf-Edge` + `L5-Sec-PII`: `302` با `no-store`/`no-referrer`، `0` سهم ربات در `verified_human_clicks` و `0` PII/raw `sms_cid` در Matomo/GA4 |
| `INV-005` | ورود تصویر فقط با مرحلهٔ بازبینی | تست دسترسی DB که `services/ocr-worker/` اتصال مستقیم به `contacts` ندارد + قفل نسخهٔ `review_revision` در `API-OCR-09` | `L3-Int-MinIO` + `L5-Sec-Egress`: صفر تغییر در `contacts` پیش از `API-OCR-09`، rollback کامل در تعارض هم‌زمان و `egress=DENY ALL` |
| `INV-006` | انطباق پیاده‌سازی با ADRهای مصوب `001..007` | بررسی معماری مرزی پورت‌ها (`SmsProviderPort`, `AnalyticsTrackerPort`, `OcrExtractorPort`) و `OpenAPI 3.1` کدزایی‌شده (`oapi-codegen`, `openapi-typescript`) | بازبینی PR و انطباق استقرار با مرز کانتینری `ADR-007` پیش از `v0.3.0` و `v1.0.0` |

### ۲E. نگاشت کامل راستی‌آزمایی الزامات غیرکارکردی (`ALL 34 NFR-*`)

| `NFR ID` | رده | روش راستی‌آزمایی (`SPEC-05`) | دروازهٔ اجرا | بستهٔ آزمون (`SPEC-06`) |
| --- | --- | --- | --- | --- |
| `NFR-PERF-001` | `PERF` | `k6` با ۳ اجرای `100k`، AST نامعتبر و timeout `2 s` (`p95 <= 500 ms`) | `SPEC-06` | `L4-Perf-CRM` |
| `NFR-PERF-002` | `PERF` | `k6` با `20 RPS` + تزریق `3 s` stall و lookup `local_id` (`<= 250 ms` پیش‌فرض) | `SPEC-06` | `L4-Perf-OTP`, `L4-Chaos-OTP` |
| `NFR-PERF-003` | `PERF` | `k6` با `250 RPS / 60 s` (و حساسیت `30/120 s`) برای hit و miss سالم (`p95 <= 30 ms`) | `SPEC-06` | `L4-Perf-Edge` |
| `NFR-PERF-004` | `PERF` | آزمون آشوب قطع `RabbitMQ` و `Matomo`، پرشدن بافر `8192`، تداوم `302` و `click_capture_partial` | `SPEC-06` | `L4-Chaos-Edge` |
| `NFR-PERF-005` | `PERF` | آزمون ساعت کنترل‌شدهٔ opt-out (`p95 <= 60 s`)، ماندهٔ `<= 5 min` و TPS باکت ارائه‌دهنده | `SPEC-06` | `L4-Perf-Bulk`, `L5-Comp` |
| `NFR-PERF-006` | `PERF` | بنچمارک فریم `80×12` در `2 vCPU / 2 GiB` (`p95 <= 15 s`) و دقت شماره `>= 98%` | `SPEC-06` + `CP-04` | `L1-Unit-Py`, `L4-Perf-OCR` |
| `NFR-SCALE-001` | `SCALE` | آزمون ترکیبی `ASM-01..04` (۱۰۰k مخاطب، ۲۵k دسته، ۲۰ OTP/s، ۲۵۰ Edge/s) و watermark `70%` | `SPEC-06` | `L4-Perf-Combined` |
| `NFR-SCALE-002` | `SCALE` | ممیزی SQL، `pg_total_relation_size` و `EXPLAIN ANALYZE` بدون عبور از partition pruning | `Implementation Checkpoint` | `CP-01` (`L2-Schema`) |
| `NFR-SCALE-003` | `SCALE` | سنجش `MEMORY USAGE`/RSS در `redis-otp` (`noeviction`) و `redis-edge` (`allkeys-lru` + `sl:miss`) | `SPEC-06` | `L3-Int-Redis`, `L4-Perf-Edge` |
| `NFR-SCALE-004` | `SCALE` | مانور backlog و watermark `70%/85%` MinIO و پاک‌سازی orphan بدون حذف ردیف در حال بازبینی | `SPEC-06` | `L3-Int-MinIO`, `L4-Chaos-OCR` |
| `NFR-SCALE-005` | `SCALE` | اشباع ۶ صف `RabbitMQ`، بررسی `reject-publish`، prefetch و صفر حذف پیام آماده | `SPEC-06` | `L3-Int-MQ`, `L4-Chaos-MQ` |
| `NFR-SCALE-006` | `SCALE` | اشباع poolهای Bulk/Analytics درون سقف نقش `sms-hub` و اثبات صفر گرسنگی `pgxpool` در OTP (`24` اتصال مستقل) | `SPEC-06` | `L4-Chaos-Bulkhead` |
| `NFR-REL-001` | `REL` | شبیه‌سازی اختلال و محاسبهٔ شمارشی error budget سی‌روزه برای هر ۵ plane | `SPEC-06` | `L4-Chaos-SLI` |
| `NFR-REL-002` | `REL` | قطع کامل کارگزار و Redis غیر-OTP همراه پایداری مسیر OTP و بازسازی ایمن Redis OTP | `SPEC-06` | `L4-Chaos-Bulkhead` |
| `NFR-REL-003` | `REL` | تزریق ۵ خطا، circuit breaker (`OPEN=30 s`, `HALF_OPEN lease=5 s`) و توقف در `AUTH_ERROR` | `SPEC-06` | `L3-Int-SMS`, `L4-Chaos-OTP` |
| `NFR-REL-004` | `REL` | مانور `P-RETRY` (`1,2,4,8,16 s` + jitter)، بازپخش `DLQ` با گارد رضایت و منع تکرار مبهم | `SPEC-06` | `L3-Int-MQ`, `L4-Chaos-DLQ` |
| `NFR-REL-005` | `REL` | مانور بازیابی منطقی `smshub_prod` روی پایگاه بازیابی مجزا (هم‌راستا با سیاست WAL/backup موجود `postgress`) و سنجش `RPO/RTO` | `SPEC-06` | `L4-DR-Restore` |
| `NFR-REL-006` | `REL` | ممیزی SQL پارتیشن ۳ماه آینده، `DETACH PARTITION`، checksum manifest و نقش نگهداری | `Implementation Checkpoint` | `CP-01` (`L2-Schema`) |
| `NFR-SEC-001` | `SEC` | اسکن پورت/TLS (فقط Edge و DLR در DMZ) و آزمون HMAC/IP وب‌هوک با fixture منفی | `SPEC-06` | `L5-Sec-Edge`, `L5-Sec-DLR` |
| `NFR-SEC-002` | `SEC` | تست شبکهٔ کانتینر `services/ocr-worker/` روی `SMS-hub` (`egress=DENY ALL`) و نبود دسترسی مستقیم به `postgress` | `SPEC-06` | `L5-Sec-OCR-Net` |
| `NFR-SEC-003` | `SEC` | ماتریس RBAC چهار نقش مدیریتی + ACL دسته/تصویر + پوشش‌دادن خروجی | `SPEC-06` | `L5-Sec-RBAC` |
| `NFR-SEC-004` | `SEC` | اسکن ایستا secret، بررسی `HMAC-SHA-256` با pepper بیرون DB، چرخش کلید و TTL پوشش `otp:sealed` | `Implementation Checkpoint` | `L2-Static`, `L5-Sec-Secret` |
| `NFR-SEC-005` | `SEC` | آزمون واحد و DAST دفاعی ۱۰ کنترل OWASP (AST SQLi، SSRF redirect، MIME magic-byte، RFC 7807) | `SPEC-06` | `L5-Sec-OWASP` |
| `NFR-SEC-006` | `SEC` | تولید `SBOM`، قفل digest کانتینر/مدل و توقف merge در یافته‌های بحرانی یا secret | `Implementation Checkpoint` | `L2-Static` |
| `NFR-OBS-001` | `OBS` | lint ساختار لاگ و تست قناری redaction (صفر OTP خوانا، شمارهٔ کامل و `sms_cid` در لاگ/trace) | `Implementation Checkpoint` | `L2-Static`, `L5-Sec-Log` |
| `NFR-OBS-002` | `OBS` | آزمون scrape متریک‌های RED، عمق صف، کاردینالیتی برچسب و نبود نشت PII در `trace` | `SPEC-06` | `L3-Int-Obs` |
| `NFR-OBS-003` | `OBS` | آزمون `promtool test rules` با سری‌های مرزی و کم‌داده برای تمام هشدارهای `P1/P2/P3` | `Implementation Checkpoint` | `L2-Promtool` |
| `NFR-OBS-004` | `OBS` | مانور عملیاتی تزریق trigger هر هشدار و تطبیق runbook تا شرط خاتمه | `SPEC-06` | `L4-Chaos-Alert` |
| `NFR-COMP-001` | `COMP` | ممیزی FK خط، آزمون مسیر متقاطع منفی و fixture مرزی `GSM7/UCS2` با تعرفهٔ تاریخی | `SPEC-06` | `L1-Unit`, `L2-Schema`, `L3-Int-SMS` |
| `NFR-COMP-002` | `COMP` | آزمون ساعت کنترل‌شدهٔ لغو (`لغو11`)، بازپخش idempotent و منع ارسال بعد از commit (`p95 <= 60 s`) | `SPEC-06` | `L3-Int-SMS`, `L4-Perf-Bulk`, `L5-Comp` |
| `NFR-COMP-003` | `COMP` | آزمون مرزی ±۱ ثانیهٔ `22:00–08:00 Asia/Tehran`، سقف `2/168 h` و سهمیه‌های OTP روی `redis-otp` | `SPEC-06` | `L1-Unit`, `L3-Int-Redis`, `L4-Chaos` |
| `NFR-COMP-004` | `COMP` | ممیزی grantهای append-only و هم‌پوشانی وب‌هوک/poller با شمار یکسان سطر مالی | `SPEC-06` | `L2-Schema`, `L3-Int-PG`, `L3-Int-SMS` |
| `NFR-COMP-005` | `COMP` | ممیزی هدر `302` (`no-store`/`no-referrer`)، UTM، reject allowlist `sms_cid` (`422`) و ۳ سنجهٔ کلیک | `SPEC-06` | `L2-Contract`, `L3-Int-Matomo`, `L5-Sec-PII` |
| `NFR-COMP-006` | `COMP` | مانور `IMMEDIATE_POST_COMMIT_PURGE` MinIO برای `COMPLETED/CANCELLED/FAILED`، خطای delete، retry و `410` | `SPEC-06` | `L3-Int-MinIO`, `L4-Chaos-OCR`, `CP-04` |

---

## ۳. هرم آزمون، محیط‌ها و معماری ابزارهای راستی‌آزمایی (`ADR-001..007`)

تمام آزمون‌های سامانه در شش لایهٔ سلسله‌مراتبی و تکرارپذیر سازمان‌دهی می‌شوند تا هر تغییر کد یا قرارداد پیش از ادغام به `main` به‌صورت خودکار سنجیده شود.

**توپولوژی محیط‌های نگارش، اجرا و آزمون (`CHORE-INFRA-TOPOLOGY-SYNC`):**
- **ایستگاه نگارش و قراردادها (`macOS`):** محیط کار `/Users/ahmad/Desktop/work/sms-hub` مرجع نگهداری مشخصات (`SPEC-00..06`)، ADRها، `OpenAPI 3.1`، `docs/PROGRESS-LOG.md` و عملیات Git/PR است.
- **میزبان اجرای برنامه و سرویس‌های غیر-DB (`SMS-hub`، `192.168.1.28`):** اجرای پشتهٔ Docker Compose شامل سرویس‌های کانتینری Go (`api`، `redirector`، `worker-otp`، `worker-bulk`، `worker-analytics`)، `ocr-worker` پایتون (`ocr_isolated`)، `web`، و سرویس‌های پشتیبان غیرپایگاه‌داده‌ای (`RabbitMQ`، `redis-otp`، `redis-edge`، `MinIO` و `Self-Hosted Matomo`). هیچ کانتینر محلی `PostgreSQL` روی `SMS-hub` یا macOS اجرا نمی‌شود.
- **پایگاه دادهٔ هدف آزمون (`postgress`، `192.168.1.27`):** آزمون‌های `L2-Schema`، `L3-Int-PG` و `CP-01` منحصراً روی پایگاه منطقی `smshub_dev` با نقش‌های `smshub_dev_migrator` / `smshub_dev_app` / `smshub_dev_edge_ro` اجرا می‌شوند؛ هرگونه اتصال، مهاجرت، seed یا آزمون روی `smshub_prod` یا سایر پایگاه‌های هم‌میزبان، و هرگونه تغییر در `postgresql.conf`/`pg_hba.conf`/تنظیمات کلاستر اکیداً ممنوع است.

### ۳.۱. لایهٔ ۱ — آزمون‌های واحد قطعی (`L1-Unit` و `L1-Unit-Py`)

- **دامنهٔ `Go` (`go test -race ./...`):**
  - نرمال‌سازی شمارهٔ همراه (`INV-002`): ارقام فارسی/عربی، حذف `ZWNJ/LRM/RLM/BOM`، پیشوندهای `09`/`989`/`00989`/`+989`/`9` ده‌رقمی و رد تلفن ثابت (`021...`).
  - محاسبه‌گر قطعه و رمزگذاری (`FR-SMS-001`): جدول `GSM-7` (حد `160/153`)، نویسه‌های دو سپتتی (`^`, `{`, `}`, `\`, `[`, `~`, `]`, `|`, `€`)، جهش فوری به `UCS-2` (`70/67`) با تک‌نویسهٔ فارسی، ایموجی یا `ZWNJ` روی متن نهایی حاوی پیوند و `\nلغو11`.
  - موتور `Filter AST` و پارامتری‌سازی SQL: عمق حداکثر `8`، `100` گره، `20` فرزند `AND/OR`، تبدیل میانبر `not_in`، محاسبهٔ `computed_age` با تاریخ مرجع `Asia/Tehran` و نگاشت مقدار مفقود به `false`.
  - تبدیل تاریخ جلالی `YYYYMMDD` به میلادی، اعتبارسنجی `Mod-11` کد ملی با padding هشت/نُه‌رقمی و حذف کاما، مولد کد کوتاه `Base62` (`6..8` نویسه) و توکن `sms_cid` دقیقاً `32` نویسه‌ای Base64url (`24` بایت CSPRNG مطابق `^[A-Za-z0-9_-]{32}$`).
  - طبقه‌بند ربات پیش‌نمایش (`BR-LNK-017`): ترتیب قطعی `PREVIEW_METHOD` (`HEAD`/`OPTIONS`) -> `KNOWN_BOT_UA` -> `EARLY_DATACENTER` (`0 <= delta < 2 s`) -> کلیک انسانی.
- **دامنهٔ `Python` (`pytest` در `services/ocr-worker/`):**
  - پیش‌پردازش `OpenCV` برای پروفایل `DBEAVER_GRID_12COL`: اصلاح چرخش `EXIF`، تشخیص کانتور مانیتور، dewarp چهارنقطه‌ای، کاهش موجک moiré، همسان‌سازی نور/هایلایت سطر فعال، برش ۱۲ ستون از چپ به راست، حذف کاما، حفظ صفر آغازین رشته‌های عددی و نمرهٔ اطمینان سلول (`0.0..1.0`).

### ۳.۲. لایهٔ ۲ — آزمون‌های شِما، قرارداد و تحلیل ایستا (`L2-Schema`, `L2-Contract`, `L2-Static`)

- **پایگاه داده و کوئری (`PostgreSQL 16` + `sqlc verify`):** اجرای کامل مهاجرت‌ها روی نمونهٔ واقعی `PostgreSQL 16`، اثبات وجود `32` جدول + `1` نمای `v_edge_short_links`، تأیید نبود هرگونه ستون PII (`contact_id`, `phone_e164`, `first_name`, `last_name`) در `v_edge_short_links`، تأیید `GRANT`های فقط‌افزودنی برای نقش برنامه روی `consent_audit_logs`, `audit_logs`, `sms_cost_ledger` و بررسی قید XOR خط در `sms_dispatch_attempts`.
- **قرارداد `OpenAPI 3.1` و `RFC 7807`:** تولید کد و تطبیق خودکار `oapi-codegen` (Go) و `openapi-typescript` (React)، اعتبارسنجی تمامی `51` عملیات HTTP و تطبیق JSON Schema برای تمامی `56` کد خطای `application/problem+json` در جدول ۲C (از جمله تبدیل دقیق `*_irr` به `int64`/`bigint` بدون افت دقت ممیز شناور).
- **تحلیل ایستا و قوانین مشاهده‌پذیری:** اجرای `golangci-lint`, `ruff`, اسکنر راز (`gitleaks`), تولید `SBOM`, بررسی `promtool test rules` برای هشدارهای `P1/P2/P3` (`NFR-OBS-003`) و lint ساختار لاگ برای نبود دادهٔ حساس (`NFR-OBS-001`).

### ۳.۳. لایهٔ ۳ — آزمون‌های یکپارچگی با کانتینرهای مجزا (`L3-Int-*`)

اجرا از طریق `Testcontainers` / پروفایل ایزولهٔ Compose با وابستگی‌های واقعی:
- **`PostgreSQL 16` پارتیشن‌شده (`L3-Int-PG`):** آزمون ثبت و خواندن در پارتیشن‌های ماهانه (`click_events`, `otp_dispatches`, `sms_dlr_events`, `sms_cost_ledger`)، یکتایی میان‌ماهی در `event_dedup_keys` و `otp_dispatch_keys`، تثبیت `Audience Snapshot` و برگشت کامل commit در تعارض `review_revision` OCR.
- **`RabbitMQ` و `DLX/DLQ` (`L3-Int-MQ`):** تفکیک کامل `vhost`/اتصال `OTP` (`otp.dispatch`, `otp.dlr.reconcile`) از صف‌های `non-OTP` (`campaign.bulk`, `dlr.reconcile`, `analytics.click`, `ocr.extract`)، publisher confirm، ACK پس از commit و سیاست `P-RETRY` تا انتقال به `DLQ`.
- **`Redis` دوگانه (`L3-Int-Redis`):** آزمون `redis-otp` با سیاست `noeviction` برای cooldown و سقف‌های `5/h` و `10/d` و قفل `otp:idem` / `otp:sealed`، در برابر `redis-edge` با `allkeys-lru`، کش `60 s` کد کوتاه و کش منفی `sl:miss:{short_code}` با `TTL=5 s`.
- **`MinIO` خصوصی (`L3-Int-MinIO`):** بارگذاری چندنسخه‌ای/HEIC، پیش‌نمایش streaming بدون presigned URL، اجرای `IMMEDIATE_POST_COMMIT_PURGE` در هر سه وضعیت پایانی `COMPLETED`، `CANCELLED` و `FAILED`، حذف تمام نسخه‌ها و مشتقات، شبیه‌سازی قطع MinIO و replay تا ثبت قطعی `purged_at` و دریافت `410 ERR-OCR-005`.
- **آداپتور شبیه‌سازی‌شدهٔ پیامک و `Matomo` (`L3-Int-SMS`, `L3-Int-Matomo`):** پوشش هر ۸ خطای نرمال‌شدهٔ `SmsProviderPort`، تاخیر و استعلام `local_id` با سقف `250 ms`، تداخل وب‌هوک امضاشده و `DLR` poller در یک تلاش واحد، ثبت لغو دریافت (`لغو11`) و ارسال server-side پاک‌سازی‌شده به کانتینر `Self-Hosted Matomo` بدون انتقال `sms_cid` یا PII.

### ۳.۴. لایهٔ ۴ — آزمون‌های کارایی، جهش بار و مهندسی آشوب (`L4-Perf`, `L4-Chaos`)

**پادمان آزمون بار روی میزبان مشترک (`Shared-Instance Load-Testing Guardrail`):** از آنجا که `smshub_dev` و `smshub_prod` به‌همراه سایر برنامه‌های سازمانی بر روی نمونهٔ واحد `postgress` قرار دارند، آزمون‌های بار `k6` (`L4-Perf-*` و `L4-Chaos-Bulkhead`) روی `smshub_dev` باید با سقف بستهٔ `pgxpool` و `CONNECTION LIMIT` نقش‌های `smshub_dev_*` و منحصراً در پنجرهٔ کم‌بار تأییدشده اجرا شوند؛ هرگونه آزمون اشباع کامل پایگاه داده که ظرفیت اتصال یا I/O کلاستر را تا مرز اشباع ببرد باید روی پایگاه آزمون ایزولهٔ موقت خارج از بار عملیاتی تولید اجرا گردد تا `smshub_prod` و برنامه‌های هم‌میزبان روی `postgress` هرگز افت کیفیت نبینند.

| شناسهٔ سناریو | ابزار و ورودی | شرط تزریق خطا یا فشار | معیار قطعی عبور (`Pass/Fail`) |
| --- | --- | --- | --- |
| `L4-Perf-Edge` / `L4-Chaos-Edge` | `k6` با `250 RPS / 60 s` (حساسیت `30/120 s`، جهش `10x–50x`) روی hit، miss و `sl:miss` | قطع `RabbitMQ` و قطع `Matomo`، اشباع بافر `8192` رویداد | `p95 <= 30 ms`، `p99 <= 60 ms` برای `302`، پاسخ‌های `404/410` در miss/انقضا، `0` توقف در تغییرمسیر و ثبت دقیق `click_capture_partial=true` |
| `L4-Chaos-Bulkhead` | `k6` هم‌زمان: کمپین `100,000` گیرنده (و خط مبنای `ASM-02=25k`) + `20 RPS` OTP به مدت `60 s` | اشباع pool و صف‌های `Bulk/DLR` و قطع کامل کارگزار `non-OTP` | `OTP p95 <= 2 s`، `p99 <= 3 s`، `0%` گرسنگی `pgxpool` و `0` درخواست OTP مسیریابی‌شده به صف/خط تبلیغاتی |
| `L4-Perf-CRM` | `k6` با ۳ اجرای متوالی روی `1,000,000` مخاطب مصنوعی (و مبنای `100k`) با `Filter AST` تو در تو و `JSONB` | اجرای هم‌زمان AST غیرمجاز/سنگین و timeout `2 s` | `preview p95 <= 500 ms`، قطع قطعی کوئری کند در `<= 2 s` و `0` برگرداندن شمار ناقص |
| `L4-Chaos-OTP` | `k6` + شبیه‌ساز ارائه‌دهنده در `20 RPS` با هم‌زمانی کلید `Idempotency-Key` | تاخیر `3 s` در ارائه‌دهنده اول -> استعلام `250 ms` `local_id` + تست هم‌زمان `60 s / 5/h / 10/d` | اعمال دقیق هر دو سیاست `FAILOVER_ON_AMBIGUOUS_TIMEOUT` و `HOLD_ON_AMBIGUOUS_TIMEOUT`، `0` دورزدن محدودیت نرخ و برگشت `503` هنگام قطع `redis-otp` |

### ۳.۵. لایهٔ ۵ — بستهٔ آزمون امنیت، حریم خصوصی و انطباق (`L5-Sec`, `L5-Comp`)

- **OWASP API Top 10 و Fuzzing (`L5-Sec-OWASP`):** فازیابی `Filter AST` در برابر SQL Injection، آزمون SSRF/Open-Redirect روی `landing_url` و `API-LNK-01`، کنترل magic-byte فایل در `API-OCR-04` (`ERR-SYS-005`) و تأیید نبود stack trace در `ERR-SYS-009`.
- **ماتریس دسترسی و پوشش‌دهی PII (`L5-Sec-RBAC`, `L5-Sec-Log`):** آزمون ماتریس ۴ نقش (`PLATFORM_ADMIN`, `CAMPAIGN_MANAGER`, `CRM_OCR_OPERATOR`, `ANALYST`)، منع دسترسی متقاطع برنامه به `API-OTP-02`، ممیزی لاگ‌های JSON و traceهای OTel برای اطمینان از `0` نشت OTP خوانا، کلید API، JWT یا شمارهٔ کامل.
- **سخت‌گیری شبکهٔ OCR (`L5-Sec-OCR-Net`):** آزمون کانتینر واقعی `services/ocr-worker/` و اثبات خط مشی `egress = DENY ALL` به اینترنت و نبود مسیر TCP به پایگاه تراکنشی PostgreSQL.
- **انطباق `API-OQ-01` و `لغو11` (`L5-Comp`):** رد قاطع `attach_opaque_click_token=true` روی مقصد ثالث با `422 ERR-CMP-001` (`field=/attach_opaque_click_token`)، تایید حذف `sms_cid` از payload ارسالی به Matomo/GA4 و تایید اثرگذاری `لغو11` ظرف `p95 <= 60 s` بدون تأثیر بر دریافت `OTP`.

### ۳.۶. لایهٔ ۶ — آزمون E2E مرورگر و ممیزی UI داشبورد (`L6-E2E` با `Playwright`)

- **جریان‌های انتها-به-انتهای پنل فارسی RTL:**
  1. ساخت ویژگی سفارشی -> تعریف بخش با `Filter AST` -> پیش‌نمایش زنده -> ذخیرهٔ نسخه.
  2. ساخت پیش‌نویس کمپین -> آزمایش هشدار تبدیل `GSM-7` به `UCS-2` با ورود کاراکتر فارسی/ZWNJ -> آماده کردن `snapshot` -> تأیید بودجه و راه‌اندازی.
  3. بارگذاری عکس `DBEAVER_GRID_12COL` -> مشاهدهٔ تصویر کنار ردیف‌های staging و نشانگر کم‌اطمینانی -> اصلاح دستی و commit -> تأیید `410` در تلاش دوبارهٔ دریافت تصویر.
  4. مشاهدهٔ قیف کلیک و گزارش انتساب جمعیت‌شناختی در داشبورد تحلیل.
- **ممیزی اجباری `dashboard-design` (QA Pass پیش از Release):**
  - **تطابق دقیق اعداد با fixture ثابت:** مقادیر `raw_clicks`، `verified_human_clicks`، `unique_human_clickers`، `delivered_count` و هزینهٔ `IRR` در کارت‌های KPI، نمودارها و جدول‌های تفکیک باید دقیقاً یکسان باشند.
  - **نظم سلسله‌مراتب، بی‌کلامی و برجستگی خطا:** صفر جملهٔ توضیحی خارج از tooltip و حالت خالی؛ نمایش خطای بحرانی (نظیر عبور شکست OTP از `2%` یا افت موجودی) با رنگ هشدار در نگاه نخست ۳ثانیه‌ای.
  - **بازنمایی اعداد و زمینه:** استفادهٔ سراسری از `tabular-nums`، `—` برای نبود داده (نه صفر جعلی)، `<0.1%` برای مقادیر بسیار کوچک، برچسب «was N» روی پایهٔ کمتر از ۵ و نمایش خط‌چین برای بازهٔ ناتمام یا `dlr_reconciliation_pending`.
  - **سازگاری RTL فارسی و واکنش‌گرایی:** بررسی چیدمان آینه‌ای RTL در سه عرض نمایشگر (دسکتاپ عریض، لپ‌تاپ، موبایل) با حفظ `dir="ltr"` برای شماره‌های `+989...` و پیوندهای کوتاه و بررسی همهٔ حالت‌های `loading`, `stale`, `error`, `empty`, `tiny-base` و `partial-DLR`.

---

## ۴. چک‌پوینت‌های اجباری راستی‌آزمایی میدانی در محیط اجرا (`CP-01..CP-04`)

این چهار دروازه مستقیماً پرسش‌های باز محیطی و مفروضات عددی را پیش از ورود به مرحلهٔ نهایی `v1.0.0` روی زیرساخت و حساب‌های واقعی سازمان می‌سنجند:

| Checkpoint | عنوان و وابستگی | اقدامات میدانی اجباری | معیار قطعی عبور (`Pass/Fail`) |
| --- | --- | --- | --- |
| `CP-01` | پایگاه دادهٔ `PostgreSQL 16` زنده روی `postgress` (`smshub_dev` فقط)، پارتیشن‌بندی و `EXPLAIN ANALYZE` (`ADR-002`, `NFR-SCALE-002`, `NFR-REL-006`) | اجرای مهاجرت‌ها، تست `v_edge_short_links`، ساخت خودکار پارتیشن ۳ ماه آینده با advisory lock، تولید دادهٔ مصنوعی هم‌وزن `ASM-01..04` و اخذ `EXPLAIN ANALYZE` منحصراً روی `smshub_dev` با نقش‌های `smshub_dev_migrator` و `smshub_dev_edge_ro` (هرگونه اتصال یا تغییر روی `smshub_prod`، پایگاه‌های هم‌میزبان یا پیکربندی سراسری `postgress` اکیداً ممنوع است) | صفر sequential scan ناخواسته روی جداول پارتیشن‌دار (تأیید partition pruning)، `preview p95 <= 500 ms`، کنترل دسترسی محدود `smshub_dev_edge_ro` و موفقیت مانور بازیابی منطقی `smshub_dev` (هم‌راستا با سیاست backup/WAL موجود `postgress`) |
| `CP-02` | درگاه واقعی ارائه‌دهندگان پیامک ایران (`ADR-004`, `HLD-OQ-01`, `DM-OQ-03`) | اجرای آزمون sandbox/خط واقعی روی حساب‌های Kavenegar / MeliPayamak / FarazSMS / SMS.ir / Ghasedak: اندازه‌گیری زمان پاسخ `local_id`، پارامترهای Pattern/Lookup، دریافت `DLR` امضاشده و `DLR` poller | تأخیر استعلام `local_id` در بودجهٔ `250–500 ms`، تطابق ۱۰۰٪ پروفایل خطا با ۸ ردهٔ نرمال‌شده، صحت امضای HMAC/allowlist وب‌هوک و صفر مسیریابی متقاطع خط خدماتی/تبلیغاتی |
| `CP-03` | `Self-Hosted Matomo`، Geo-IP ایران و `API-OQ-01` (`ADR-005`, `HLD-OQ-04`) | تست اتصال داخلی از `AnalyticsTrackerPort` به Matomo، آزمون پایگاه Geo-IP محلی روی رنج IP اپراتورهای همراه ایران و تست کامل مصرف `sms_cid` در صفحهٔ مقصد اول‌شخص | تحویل ۱۰۰٪ رویدادهای پاک‌شده در شبکهٔ داخلی، تشخیص صحیح استان/ردهٔ شبکه بدون خروج دادهٔ خام، صفر `sms_cid` یا PII در گزارش Matomo و رد با `422 ERR-CMP-001` برای دامنهٔ خارج allowlist |
| `CP-04` | بنچمارک OCR روی عکس‌های واقعی مانیتور و مانور purge (`ADR-006`, `ADR-007`, `OCR-OQ-04`) | آزمون موتور محلی روی ۵ تا ۱۰ عکس مجاز واقعی مانیتور (`DBEAVER_GRID_12COL`، شامل `HEIC`، moiré، سطر فعال، کاما، صفر آغازین) و اجرای کامل چرخهٔ تا `IMMEDIATE_POST_COMMIT_PURGE` روی MinIO | انطباق دقیق شمارهٔ همراه `>= 98%` پیش از بازبینی روی حداقل ۵۰۰ سلول (`ADR-006-R1`)، `p95 <= 15 s` در `2 vCPU / 2 GiB`، تکمیل پاک‌سازی تمام نسخه‌های MinIO در `<= 60 s` و پاسخ `410 ERR-OCR-005` |

---

## ۵. نقشهٔ راه اجرایی کدنویسی و دروازه‌های خروج (`8-Step Order -> v1.0.0`)

پیاده‌سازی کد دقیقاً در هشت گام پیاپی و روی شاخه‌های کوتاه‌عمر منطبق با `enterprise-git-governance` (ادغام به `main` صرفاً پس از PR و تایید سرپرست) پیش می‌رود:

| گام | دامنهٔ کار اجرایی | الگوی شاخهٔ Git | لایه‌های آزمون و Checkpoint الزامی | نقطهٔ عطف SemVer |
| --- | --- | --- | --- | --- |
| **۰ (پیش‌نیاز)** | قفل‌شدن کامل مشخصات `SPEC-00..06` و `ADR-001..007` بدون تناقض | `spec/spec-06-traceability-test-plan` | ممیزی خودکار کل مخزن (Mermaid، JSON، لینک‌ها، `0` گسست ردیابی) | `v0.2.0-spec.complete` |
| **۱** | اسکلت Monorepo، پشتهٔ Docker Compose غیر-DB روی `SMS-hub` (بدون کانتینر محلی Postgres) متصل به `smshub_dev` روی `postgress` اشتراکی، مهاجرت‌های `PostgreSQL 16`، قرارداد `OpenAPI 3.1` (`oapi-codegen` / `openapi-typescript`) و زیرساخت لاگ/متریک بدون PII | `chore/repo-scaffold-pg16-openapi` | `L2-Schema`، `L2-Contract`، `L2-Static`، `CP-01` | `v0.3.0-mvp.core` |
| **۲** | کتابخانهٔ دامنهٔ مشترک در Go: نرمال‌سازی `+989`، محاسبه‌گر قطعه `GSM7/UCS2`، پورت `SmsProviderPort`، کلاینت‌های آداپتور و `RFC 7807` middleware | `feat/core-domain-sms-adapters` | `L1-Unit`، `L2-Contract`، `L3-Int-SMS`، `CP-02` | `v0.4.0-sms.domain` |
| **۳** | درگاه سازمانی OTP (`cmd/api` مسیر OTP + `otp.dispatch` + `redis-otp` + استعلام `local_id` و failover + ممیزی هزینه) | `feat/otp-gateway-bulkhead` | `L1-Unit`، `L3-Int-Redis`، `L3-Int-MQ`، `L4-Chaos-OTP`، `L5-Sec` | `v0.5.0-otp.gateway` |
| **۴** | ماژول CRM، رجیستری ویژگی‌های سفارشی، موتور پارامتری `Filter AST`، پیش‌نمایش زنده و مدیریت رضایت (`RecordConsentEvent`) | `feat/crm-profiles-filter-ast` | `L1-Unit`، `L2-Contract`، `L3-Int-PG`، `L4-Perf-CRM`، `L5-Sec-OWASP` | `v0.6.0-crm.segments` |
| **۵** | کمپین‌های تبلیغاتی، تثبیت `Audience Snapshot`، دفتر هزینه، ساعات سکوت، `DLR` دوگانه + `cmd/redirector` لبه، پالایش ربات و اتصال `Matomo` | `feat/campaigns-edge-redirector-matomo` | `L1-Unit`, `L3-Int-MQ`, `L3-Int-Matomo`, `L4-Perf-Edge`, `L4-Chaos-Bulkhead`, `CP-03` | `v0.7.0-campaigns.edge` |
| **۶** | پایپ‌لاین OCR محلی Python (`services/ocr-worker/` با `egress=DENY ALL`)، staging بازبینی در Go Core و `IMMEDIATE_POST_COMMIT_PURGE` روی MinIO | `feat/ocr-onprem-staging-purge` | `L1-Unit-Py`, `L3-Int-MinIO`, `L4-Perf-OCR`, `L5-Sec-OCR-Net`, `CP-04` | `v0.8.0-ocr.pipeline` |
| **۷** | رابط کاربری وب فارسی RTL (`React/TypeScript`) در سه اسپرینت (۷A: احراز هویت، CRM و بخش‌بندی؛ ۷B: ویرایشگر کمپین، هشدار UCS-2 و بازبینی OCR؛ ۷C: داشبورد تحلیل کلیک و سلامت OTP) | `feat/web-ui-rtl-sprint-{1,2,3}` | `L2-Contract` (`openapi-typescript`), `L6-E2E` (`Playwright`) و QA کامل `dashboard-design` | `v0.9.0-rc.1` |
| **۸** | آزمون‌های جامع یکپارچه، بار ترکیبی `ASM-01..04`، مانورهای DR/PITR، ممیزی امنیتی نهایی و بسته‌بندی انتشار | `chore/hardening-e2e-security-release` | عبور هم‌زمان تمام لایه‌های `L1..L6` و گذر از هر چهار `CP-01..04` | `v1.0.0` |

---

## ۶. پایپ‌لاین کنترل کیفیت و دروازه‌های CI/CD

نمودار زیر جریان اجباری آزمون و دروازه‌های کیفیت را از ثبت PR تا برچسب انتشار نشان می‌دهد:

```mermaid
flowchart LR
    pr["PR on Scoped Branch"] --> l1["L1 Unit Tests: go test -race and pytest"]
    pr --> l2["L2 Static, OpenAPI 3.1 Codegen, promtool and SQL Schema"]
    l1 --> l3["L3 Integration: PG16, RabbitMQ, Dual Redis, MinIO, Mock SMS, Matomo"]
    l2 --> l3
    l3 --> l5["L5 Security and Privacy: OWASP, RBAC, Zero-PII Logs, OCR Deny Egress"]
    l3 --> l4["L4 k6 Burst, OTP Bulkhead Isolation, Circuit Breaker and DR Chaos"]
    l5 --> l6["L6 Playwright E2E and dashboard-design Visual RTL QA"]
    l4 --> l6
    l6 --> cp["Field Checkpoints CP-01..CP-04 on Target Infrastructure"]
    cp --> gate{"Supervisor Review and Zero Critical Findings?"}
    gate -->|"Yes"| merge["Merge PR to main and Issue SemVer Tag"]
    gate -->|"No"| fix["Fix Forward on Feature Branch"]
```

---

## ۷. چک‌لیست آمادگی پیش از قفل مشخصات (`v0.2.0-spec.complete`)

| معیار ممیزی پیش از Spec Freeze | مبنای سنجش ماشینی در مخزن | وضعیت |
| --- | --- | --- |
| پوشش ۱۰۰٪ اهداف کسب‌وکار (`BG-001..006`) و قیود ثابت (`INV-001..006`) | هر ۶ هدف و هر ۶ قید در جداول ۲A و ۲D با شاهد آزمون مشخص‌شده ثبت شده‌اند. | `READY` |
| پوشش ۱۰۰٪ الزامات کارکردی (`40` شناسهٔ `FR-*`) و سناریوها (`152` شناسهٔ `AC-*`) | صفر `FR-*` یتیم و تطابق دقیق تک‌تک ۱۵۲ `AC-*` در جدول ۲B. | `READY` |
| پوشش ۱۰۰٪ الزامات غیرکارکردی (`34` شناسهٔ `NFR-*`) | هر ۳۴ شناسهٔ `SPEC-05` در جدول ۲E به بستهٔ آزمون یا Checkpoint متصل‌اند. | `READY` |
| پوشش ۱۰۰٪ کاتالوگ خطا (`56` کد `ERR-*`) | تمامی ۵۶ کد RFC 7807 `SPEC-03` در جدول ۲C نگاشت و به تست منفی متصل‌اند. | `READY` |
| سلامت ساختاری نمودارها، JSON و پیوندهای نسبی | تمام بلوک‌های `Mermaid` و `JSON` در `SPEC-00..06` و `ADR-001..007` بدون خطا parse می‌شوند و صفر لینک شکسته وجود دارد. | `READY` |
| هم‌ترازی کامل پس از بازبینی‌های نهایی (`CHORE-SPEC-SYNC` و هم‌راستاسازی پیش از قفل) | عرض `32` نویسه‌ای `opaque_click_token` Base64url، حذف تأخیر نگهداری در `Flow D` و شمول قطعی `FAILED` در `IMMEDIATE_POST_COMMIT_PURGE` در تمام اسناد همسان‌اند. | `READY` |
| ثبت شفاف مفروضات در انتظار تأیید محیطی | همهٔ مقادیر با برچسب `[ASSUMPTION - Pending Supervisor Confirmation]` (`ASM-01..05` و پیش‌فرض‌های ماژول‌ها) به چک‌پوینت‌های `CP-01..04` گره خورده‌اند تا در محیط واقعی تایید شوند. | `READY` |

## ۸. آزمون مرورگر در تمام مراحل رابط کاربری و یکپارچه‌سازی

پیش از ادغام هر تغییر در رابط کاربری یا کل پشته، اجرای محلی `make test-e2e-web` و قبولی کار `Playwright E2E & RTL QA` در CI الزامی است. آزمون‌ها در `web/e2e/` با Chromium، بستهٔ تولیدی Vite، دادهٔ ساختگی، زبان `fa-IR` و منطقهٔ زمانی `Asia/Tehran` اجرا می‌شوند. تغییر هر گردش کار باید آزمون همان مسیر را هم به‌روز کند.

| Scope | Acceptance gate |
|---|---|
| Auth / RBAC / Business | ورود، بازیابی نشست، منع دسترسی، انحصار دامنه و تفکیک خطوط خدماتی و تبلیغاتی |
| CRM / Campaigns | تبدیل شماره و تاریخ، رضایت در هر کسب‌وکار، پیش‌نمایش گروه و شمارش بخش‌های متن نهایی |
| OCR / OTP | اصلاح ردیف، تأیید صریح ثبت، کنترل نسخه و نمایش یک‌بارهٔ کلید |
| Analytics / Cost | تطبیق جمع‌ها، نمودار، مقدار ناموجود و هشدار اعتبار |
| RTL / Layout | هر مسیر اصلی در دو پوستهٔ روشن و تیره در ابعاد 1440×900، 1024×768 و 390×844 با `dir=rtl` و `lang=fa`، جهت چپ‌به‌راست شماره و میزبان و `scrollWidth <= clientWidth + 1` |
| Privacy / Network | صفر درخواست خارجی یا CDN، صفر خطای مدیریت‌نشده یا خطای برنامه در کنسول و صفر افشای دادهٔ شخصی، JWT یا کلید دسترسی |

گزارش شکست اجرای آفلاین فقط در CI و تا ۷ روز نگهداری می‌شود. ثبت گزارش، تصویر یا رد اجرای مرورگر در Git ممنوع است. در فاز ۸ با مجوز محیط مقصد، `make test-e2e-live` با `PLAYWRIGHT_BASE_URL` و `PLAYWRIGHT_LIVE=1` فقط آزمون‌های خواندنی `@live-smoke` را بدون شبیه‌سازی API اجرا می‌کند. نتیجهٔ این اجرا جدا از آزمون آفلاین ثبت می‌شود.
