# 01 — طراحی سطح‌بالای معماری و تصمیم‌نامه‌ها

## 1. فراداده و ردیابی

| فیلد | مقدار |
| --- | --- |
| Document ID | `SPEC-01` |
| Version | `1.0.0` |
| Status | `Draft` |
| دامنه | `MVP Phase 1`، استقرار داخلی تک‌مستاجری |
| تعریف دامنه | [SPEC-00](00-system-overview-and-glossary.md) |
| تصمیم‌های مصوب | [ADR-001](../adrs/ADR-001-tech-stack-go-react-python-ocr.md)، [ADR-002](../adrs/ADR-002-primary-database-and-custom-attributes.md)، [ADR-003](../adrs/ADR-003-messaging-broker-and-bulkhead-isolation.md)، [ADR-004](../adrs/ADR-004-iranian-sms-provider-adapter-and-failover.md)، [ADR-005](../adrs/ADR-005-click-attribution-and-analytics-stack.md)، [ADR-006](../adrs/ADR-006-onprem-ocr-printed-table-pipeline.md)، [ADR-007](../adrs/ADR-007-deployment-and-shortlink-edge-topology.md) |

ظرفیت آزمون از `SPEC-00` به ارث می‌رسد و در انتظار تأیید سرپرست است. `ASM-01` برابر `100,000` مخاطب اولیه، `ASM-02` برابر `25,000` گیرنده در یک `Audience Snapshot`، `ASM-03` برابر `20 RPS` ورودی OTP به‌مدت `60 s` و `ASM-04` برابر `250 RPS` درخواست پیوند به‌مدت `60 s` است. `ASM-05` پنجرهٔ سکوت تبلیغات از `22:00` تا پیش از `08:00` روز بعد در `Asia/Tehran` است.

| Target ID | هدف طراحی در محیط آزمون | روش سنجش | وضعیت |
| --- | --- | --- | --- |
| `HLD-TGT-01` | `p95 <= 30 ms` برای پاسخ موفق `302` در بار `ASM-04`، شامل خواندن از مخزن لبه در cache miss | زمان‌سنجی از پذیرش درخواست تا آغاز پاسخ در Go Edge Redirector، با اجرای هم‌زمان نوشتن کلیک و اختلال Matomo | [ASSUMPTION - Pending Supervisor Confirmation] |
| `HLD-TGT-02` | `p95 <= 2 s` از ورود درخواست معتبر OTP تا پذیرش ارائه‌دهندهٔ سالم، شامل انتظار صف و بدون زمان تحویل اپراتور به گوشی | آزمون `ASM-03` هم‌زمان با اجرای کمپین `ASM-02` و بار OCR. زمان سناریوی failover جداگانه گزارش می‌شود. | [ASSUMPTION - Pending Supervisor Confirmation] |
| `HLD-TGT-03` | `p95 < 1 ms` برای lookup در Redis لبه در حالت cache hit | زمان رفت‌وبرگشت از فرایند Go به Redis داخل استقرار در بار `ASM-04` | [ASSUMPTION - Pending Supervisor Confirmation] |
| `HLD-TGT-04` | مهلت هر تماس ارسال OTP با ارائه‌دهنده `3 s`، شامل برقراری اتصال و خواندن پاسخ | تزریق timeout و بررسی انتخاب مسیر بعدی و حالت پذیرش نامعلوم مطابق `ADR-004` | [ASSUMPTION - Pending Supervisor Confirmation] |

| هدف دامنه | مسیر معماری | شواهد مورد انتظار در `SPEC-06` |
| --- | --- | --- |
| `BG-001` | `CRM`، Go Core API، `Filter AST` و PostgreSQL | تطبیق نتیجهٔ قواعد پایه و سفارشی با دادهٔ مرجع در `ASM-01` |
| `BG-002`، `BG-003` | `CMP` و `SMS`، جریان B و بخشی از جریان A | تثبیت مخاطب و متن، کنترل بودجه و رضایت، آزمون مرز قطعه و تطبیق هزینه در بازپخش DLR |
| `BG-004` | `LNK`، جریان C | آزمون جهش، کلیک ربات، انتساب با تصویر ثابت، قطع Matomo و بررسی نبود PII در خروجی |
| `BG-005` | `OCR` و `CRM`، جریان D | آزمون تعارض هم‌زمان در بازبینی، منع ثبت پیش از تأیید و بازیابی پس از خطای استخراج |
| `BG-006` | `OTP` و `SMS`، جریان A | آزمون بار هم‌زمان، تکرار درخواست، سقف نرخ، قطع ارائه‌دهنده و جداسازی ریسک ارسال |

| قید `SPEC-00` | محل اعمال و آزمون |
| --- | --- |
| `INV-001` | `ADR-003` و `ADR-004`. مسدودشدن انتشار در کارگزار non-OTP و ارسال هم‌زمان کمپین نباید OTP را به منابع یا خط تبلیغاتی منتقل کند. |
| `INV-002` | هستهٔ نرمال‌سازی ورودی در Go Core API و Go OTP Gateway، با آزمون یکسان برای ورود مستقیم و ورود OCR. رقم فارسی و عربی به ASCII تبدیل می‌شود و فاصله، جداکننده و نویسه‌های نامرئی مانند `ZWNJ`، `LRM` و `RLM` از شماره حذف می‌شوند. صورت‌های `09…`، `989…`، `00989…` و `+989…` به `+989XXXXXXXXX` می‌رسند. شمارهٔ ثابت یا نامعتبر رد می‌شود و تبدیل به قالب ارائه‌دهنده فقط در آداپتور است. |
| `INV-003` | جریان B و `ADR-004`. آزمون مرز قطعه و بازپخش DLR و صورتحساب، مانند کاراکتر افزونهٔ `GSM-7`، `ZWNJ` در متن پیام، و تطبیق تعدیل بدون بازنویسی سطر قبلی. |
| `INV-004` | جریان C و `ADR-005`. آزمون کد یکتا، `302`، ربات پیش‌نمایش، گمنام‌سازی خروجی و پاسخ در قطع Matomo. |
| `INV-005` | جریان D و `ADR-006`. آزمون منع تغییر `contacts` پیش از تأیید صریح و ثبت اتمیک نسخهٔ تأییدشده. |
| `INV-006` | رجیستری تصمیم‌ها. انتخاب فناوری از `ADR-001` تا `ADR-007` ردیابی می‌شود و قراردادها از مرز پورت و دامنه عبور می‌کنند. |

<a id="runtime-planes"></a>

## 2. چهار صفحهٔ اجرا و مرزهای شبکه

| Runtime Plane | اجزا و مرز دسترسی | جداسازی و رفتار در اختلال |
| --- | --- | --- |
| Control Plane | React SPA در شبکهٔ خصوصی یا VPN و Go Core API برای `CRM`، `CMP`، بازبینی `OCR` و گزارش `LNK`. کنترل نقش در API اعمال می‌شود. | مرورگر فقط با رابط‌های مجاز کار می‌کند. کلیدهای سرویس و مجوزهای پایگاه داده به‌ازای نقش اجرایی جدا هستند. سقف اتصال و زمان اجرای درخواست گزارش مستقل از مرور و ثبت عملیاتی است. |
| OTP Gateway Plane | Go OTP Gateway و Go OTP Dispatch Worker پشت شبکهٔ خصوصی، با RabbitMQ و Redis اختصاصی OTP، هویت ماشینی هر `client_app_id` و مسیرهای اختصاصی `Service Line` و `Pattern/Lookup`. | کارگزار OTP در قلمرو منابع جدا از بار غیر OTP اجرا می‌شود. پردازش DLR مربوط به OTP نیز صف و مصرف‌کنندهٔ جدا از ارسال OTP و DLR تبلیغاتی دارد. محدودکنندهٔ نرخ تبلیغاتی و کمبود منابع OCR در مسیر ارسال OTP مشارکت ندارند. |
| Bulk Campaign & OCR Ingestion Plane | Go Bulk Campaign Worker، Go DLR Poller و Python On-Prem OCR Worker با صف‌ها و حساب‌های ماشین مستقل. تصاویر و مشتقات داخل Private Object Storage هستند. | تلاش مجدد، سقف هم‌زمانی و فشار برگشتی برای هر صف جدا است. OCR فقط نتیجهٔ ساخت‌یافته به مسیر staging می‌دهد. ارسال انبوه در ساعات سکوت یا نبود شرایط dispatch معلق می‌شود، با حفظ وضعیت گیرندگان. |
| Public Redirector/Analytics Plane | Go Edge Redirector تنها سطح عمومی `GET /{short_code}` روی دامنهٔ برند است. DLR Webhook Receiver سطح عمومی جداگانه برای ارائه‌دهندگان است. Click Ingestion Worker، Analytics Forwarder و Self-Hosted Matomo خصوصی‌اند. | Edge فقط `redis-edge` روی `SMS-hub`، نمای خواندنی `v_edge_short_links` روی `postgress` با نقش `smshub_*_edge_ro` و مجوز انتشار رویداد محدود دارد. دسترسی به جداول تراکنشی PostgreSQL و سرویس‌های OTP و CRM ندارد. قطع Matomo یا تأخیر ثبت کلیک مسیر پاسخ `302` را مسدود نمی‌کند. |

ورود از اینترنت فقط برای تغییرمسیر و وب‌هوک DLR روی میزبان `SMS-hub` (`192.168.1.28`) است. کلیهٔ باینری‌های کانتینری Go (`api`، `redirector`، `worker-otp`، `worker-bulk`، `worker-analytics` و غیره)، `ocr-worker` پایتون، رابط وب React و سرویس‌های غیرپایگاه‌داده‌ای (`RabbitMQ`، `redis-otp`، `redis-edge`، `MinIO` خصوصی و `Self-Hosted Matomo`) صرفاً بر روی `SMS-hub` اجرا می‌شوند، در حالی که مستندسازی و کنترل مخزن در محیط macOS (`/Users/ahmad/Desktop/work/sms-hub`) باقی می‌ماند. پایگاه دادهٔ `PostgreSQL 16+` به‌جای کانتینر محلی، بر روی میزبان اشتراکی تک‌نمونه‌ای `postgress` (`192.168.1.27`) با دو پایگاه منطقی مجزای `smshub_dev` و `smshub_prod`، نقش‌های کم‌دسترسی (`smshub_*_app`، `smshub_*_migrator`، `smshub_*_edge_ro`) و بدون تغییر در پیکربندی سراسری سرور یا اخلال در سایر برنامه‌های هم‌میزبان مستقر است. مبدأ وب‌هوک با امضای قابل اعتبارسنجی یا فهرست IPهای مجاز ارائه‌دهنده، مطابق قابلیت تأییدشدهٔ هر آداپتور، کنترل می‌شود. در صورت وجود هر دو کنترل اعمال می‌شوند. سرویس‌های ارسال فقط مسیر خروجی لازم به ارائه‌دهنده را دارند. `ocr-worker` در شبکهٔ `ocr_isolated` بدون خروج به اینترنت (`egress = DENY ALL`) و بدون مسیر شبکه به `postgress` اجرا می‌شود. رمزگذاری در محل ذخیره، `TLS` سازگار با تنظیمات موجود `postgress` برای انتقال داده، پوشاندن شماره و حذف OTP خوانا، کلید ارائه‌دهنده و دادهٔ کامل تصویر از لاگ برای مرزهای مرتبط اعمال می‌شوند. محدودیت منابع میزبان، سقف اتصال هر نقش (`CONNECTION LIMIT` / `pgxpool`) و مجوز شبکه در استقرار و آزمون خطا بررسی می‌شوند. [ADR-007](../adrs/ADR-007-deployment-and-shortlink-edge-topology.md)

## 3. C4 Level 1 — زمینهٔ سامانه

```mermaid
flowchart LR
  admin["ACT-01 Platform Administrator"]
  manager["ACT-02 Campaign Manager"]
  reviewer["ACT-03 CRM and OCR Reviewer"]
  analyst["ACT-04 Analyst"]
  recipient["ACT-05 SMS Recipient"]
  client["ACT-06 Internal OTP Consumer App"]
  providers["External System: Iranian SMS Providers"]
  landing["External System: Campaign Landing Sites"]
  subgraph systemBoundary["System Boundary: Internal CRM and Messaging Platform"]
    platform["Software System: Contacts, Campaigns, SMS, OTP, Links, OCR"]
  end
  admin -->|"Manage access and settings"| platform
  manager -->|"Segment and launch campaigns"| platform
  reviewer -->|"Review contact imports"| platform
  analyst -->|"Read authorized reports"| platform
  client -->|"Private OTP API"| platform
  recipient -->|"Open branded link"| platform
  platform -->|"Send and reconcile SMS"| providers
  providers -->|"Deliver SMS"| recipient
  providers -->|"Authenticated DLR webhook"| platform
  platform -->|"302 Location with campaign UTM"| landing
  recipient -->|"Visit destination"| landing
  landing -->|"Approved private analytics integration"| platform
```

<a id="container-view"></a>

## 4. C4 Level 2 — کانتینرها و محدودهٔ دسترسی

```mermaid
flowchart LR
  staff["ACT-01 to ACT-04"]
  client["ACT-06 Internal OTP Consumer App"]
  recipient["ACT-05 SMS Recipient"]
  providers["External Iranian SMS Providers"]
  landing["External Landing Site or Backend"]
  subgraph platform["System Boundary: Internal CRM and Messaging Platform"]
    subgraph smsHubHost["Application Execution Host: SMS-hub - 192.168.1.28"]
      subgraph dmz["Public ingress zone"]
        edge["Go Edge Redirector"]
        dlrIn["Go DLR Webhook Receiver"]
      end
      subgraph privateNet["Private application and non-DB services"]
        spa["React SPA"]
        core["Go Core API and Outbox Relay"]
        otpApi["Go OTP Gateway"]
        otpWorker["Go OTP Dispatch Worker"]
        bulk["Go Bulk Campaign Worker"]
        dlrPoll["Go DLR Poller and Reconciler - separate pools"]
        clicks["Go Click Ingestion Worker"]
        forwarder["Go Analytics Forwarder"]
        projection["Go Link Projection Publisher"]
        redisEdge[("Redis Edge Cache")]
        redisOtp[("Redis OTP")]
        rmqOtp["RabbitMQ OTP"]
        rmqOther["RabbitMQ Non-OTP"]
        storage[("Private S3-compatible MinIO")]
        matomo["Self-Hosted Matomo and its private datastore"]
      end
      subgraph ocrIsolated["ocr_isolated network - egress DENY ALL, no DB route"]
        ocr["Python On-Prem OCR Worker"]
      end
    end
    subgraph postgressHost["Shared Single-Instance DB Host: postgress - 192.168.1.27"]
      pg[("PostgreSQL 16+ Logical DBs: smshub_dev / smshub_prod")]
      edgePg[("v_edge_short_links via smshub_edge_ro role")]
    end
  end
  staff -->|"Private HTTPS"| spa
  spa -->|"HTTPS"| core
  client -->|"Private HTTPS"| otpApi
  recipient -->|"Public HTTPS"| edge
  edge -->|"302 Location"| recipient
  recipient -->|"Open destination"| landing
  providers -->|"Approved DLR HTTPS"| dlrIn
  dlrIn -->|"Validated DLR inbox only"| dlrPoll
  core --> pg
  core --> storage
  core --> rmqOther
  core --> projection
  projection -->|"Publish authorized link projection"| edgePg
  projection -->|"Invalidate or warm"| redisEdge
  otpApi --> redisOtp
  otpApi --> pg
  otpApi -->|"OTP outbox relay"| rmqOtp
  rmqOtp --> otpWorker
  otpWorker --> redisOtp
  otpWorker --> pg
  otpWorker -->|"Pattern request"| providers
  rmqOther --> bulk
  bulk --> pg
  bulk -->|"Promotional request"| providers
  dlrPoll -->|"Dedicated OTP DLR route"| rmqOtp
  dlrPoll -->|"Campaign DLR route"| rmqOther
  dlrPoll -->|"Poll by provider reference"| providers
  dlrPoll -->|"Delivery and cost records"| pg
  rmqOther --> ocr
  ocr --> storage
  ocr -->|"Private staging result API"| core
  edge -->|"Lookup only"| redisEdge
  edge -->|"Bounded read-only lookup"| edgePg
  edge -.->|"Asynchronous click publish only"| rmqOther
  rmqOther --> clicks
  clicks -->|"Click ledger and forwarding outbox"| pg
  pg -->|"Sanitized forwarding work"| forwarder
  forwarder -->|"Private Tracking API"| matomo
  landing -.->|"Approved private landing tracking"| forwarder
```

رابط ثبت DLR در شبکهٔ خصوصی فقط از گیرندهٔ معتبر DLR دسترسی دارد و با هویت و سهمیهٔ مستقل هر نوع ترافیک رخداد را در inbox پایدار می‌نویسد. Redis برای lookup و عملیات اتمی نرخ و تکرارپذیری است. ظرفیت محدودکنندهٔ بازاریابی مستقل از Redis OTP تخصیص می‌یابد. نمای لبه صرفاً کد، مقصد اعتبارسنجی‌شده، برچسب مجاز کمپین و اعتبار پیوند را دارد. زمان تحویل پیام به گوشی خارج از محدودهٔ تأخیر داخلی است.

<a id="component-view"></a>

## 5. C4 Level 3 — اجزا، پورت‌ها و توپولوژی پیام

```mermaid
flowchart LR
  subgraph control["Go Core API Component Boundary"]
    segment["Filter AST Compiler"]
    snapshot["Audience Snapshot and Cost Guard"]
    staging["OCR Staging Validation"]
    commit["Human-approved Contact Commit"]
    outbox["Transactional Outbox Relay"]
  end
  subgraph dispatch["Go Dispatch Containers"]
    admission["OTP Admission and Idempotency"]
    route["OTP Route State Machine"]
    campaignSend["Campaign Recipient Dispatch"]
    reconcile["DLR and Cost Reconciliation"]
    smsPort["SmsProviderPort"]
  end
  subgraph analytics["Redirector and Analytics Containers"]
    resolve["Short Link Resolver"]
    ingest["Preview-Bot Filtering and Ledger Writer"]
    analyticsPort["AnalyticsTrackerPort"]
  end
  subgraph extraction["Python Worker Component Boundary"]
    preprocess["OpenCV Table Preprocessor"]
    ocrPort["OcrExtractorPort"]
    ocrAdapter["Local Printed OCR Adapter"]
  end
  providerAdapter["Iranian Provider Adapters"]
  matomoAdapter["Private Matomo Tracking Adapter"]
  broker["RabbitMQ"]
  segment --> snapshot
  snapshot --> outbox
  outbox --> broker
  admission --> broker
  broker --> route
  broker --> campaignSend
  route --> smsPort
  campaignSend --> smsPort
  reconcile --> smsPort
  smsPort --> providerAdapter
  resolve -.-> broker
  broker --> ingest
  ingest --> analyticsPort
  analyticsPort --> matomoAdapter
  broker --> preprocess
  preprocess --> ocrPort
  ocrPort --> ocrAdapter
  ocrAdapter -->|"Private structured result"| staging
  staging -->|"Explicitly approved revision"| commit
```

| Port | مالک و قرارداد سطح معماری | آداپتور و مرز داده |
| --- | --- | --- |
| `SmsProviderPort` | `SMS`، `OTP` و تطبیق. عملیات `sendBulk()`، `sendPatternOtp()`، `fetchDeliveryStatus()`، `getAccountBalance()` و `normalizeError()`. | آداپتور به‌ازای ارائه‌دهنده با قابلیت‌های آشکار برای استعلام، پترن و شناسهٔ ارسال. شمارهٔ `+989XXXXXXXXX` فقط در آداپتور به قالب اختصاصی تبدیل می‌شود. |
| `AnalyticsTrackerPort` | `LNK`، انتشار ناهم‌زمان رویداد پالایش‌شده با قرارداد فیلدهای مجاز و کلید تکرارپذیری داخلی. | Self-Hosted Matomo HTTP Tracking API. رویداد مقصد از مسیر شبکهٔ خصوصی مجاز وارد می‌شود. UTM به‌شکل مستقل با GA4 سازگار است. |
| `OcrExtractorPort` | `OCR`، ورودی تصویر یا برش با نسخهٔ قالب و خروجی ساخت‌یافته، امتیاز اطمینان هر فیلد و ارجاع `(row, column)`. | OpenCV و موتور OCR محلی. Python فقط به مخزن خصوصی و رابط staging دسترسی دارد و حساب نوشتن در `contacts` ندارد. |

| RabbitMQ / Vhost | Exchange | Queue | Routing key | DLX → DLQ | Prefetch | سیاست تلاش مجدد |
| --- | --- | --- | --- | --- | --- | --- |
| OTP / `/otp` | `otp.dispatch.x` | `otp.dispatch` | `otp.dispatch` | `otp.dispatch.dlx` → `otp.dispatch.dlq` | `1` | `0` بازپخش خودکار درخواست ارائه‌دهنده با پذیرش نامعلوم. بازتحویل broker پیش از ارسال، فقط با کلید dispatch و تا مهلت اعتبار درخواست. |
| OTP / `/otp-dlr` | `otp.dlr.reconcile.x` | `otp.dlr.reconcile` | `otp.dlr.reconcile` | `otp.dlr.reconcile.dlx` → `otp.dlr.reconcile.dlq` | `4` | `P-RETRY` برای خطای گذرای پردازش. برنامهٔ استعلام مستقل از بازپخش صف است. |
| Non-OTP / `/campaign` | `campaign.bulk.x` | `campaign.bulk` | `campaign.bulk` | `campaign.bulk.dlx` → `campaign.bulk.dlq` | `8` | `P-RETRY` فقط برای خطای گذرای شناخته‌شده و گیرندهٔ فاقد پذیرش یا کوشش فعال. |
| Non-OTP / `/dlr` | `dlr.reconcile.x` | `dlr.reconcile` | `dlr.reconcile` | `dlr.reconcile.dlx` → `dlr.reconcile.dlq` | `4` | `P-RETRY` برای خطای گذرای پردازش و بدون ایجاد دوبارهٔ تعدیل. |
| Non-OTP / `/analytics` | `analytics.click.x` | `analytics.click` | `analytics.click` | `analytics.click.dlx` → `analytics.click.dlq` | `32` | `P-RETRY` با `event_id` ثابت. تحویل Matomo با outbox جدا و `P-RETRY` انجام می‌شود. |
| Non-OTP / `/ocr` | `ocr.extract.x` | `ocr.extract` | `ocr.extract` | `ocr.extract.dlx` → `ocr.extract.dlq` | `1` | `P-RETRY` روی خطای گذرا برای همان تصویر و نسخهٔ قالب. تصویر ناخوانا برای بازبینی علامت‌گذاری می‌شود. |

مقادیر `prefetch` و `P-RETRY` در `HLD-ASM-01` [ASSUMPTION - Pending Supervisor Confirmation] هستند. `P-RETRY` شامل حداکثر 5 تلاش مجدد با تأخیر پایهٔ `1, 2, 4, 8, 16 s` و jitter یکنواخت `0–25%` رو به بالا است. تأخیر با انتشار زمان‌دار خارج از consumer فعال اعمال می‌شود. خطای دائمی یا اتمام تلاش‌ها به DLQ می‌رود. بازپخش DLQ با نقش عملیاتی، ثبت علت و همان کلید دامنه انجام می‌شود. محدودیت ظرفیت و هشدار عمر پیام برای هر مسیر جدا تعریف و در `SPEC-05` تنظیم می‌شوند. مسیر اختصاصی OTP برای کار داخلی پیش از تماس می‌تواند از outbox تا انقضا دوباره منتشر شود. این رفتار از failover آداپتور پس از تماس جداست.

ناشر از تأیید کارگزار استفاده می‌کند. در جریان‌های دارای تراکنش، ثبت وضعیت و outbox در یک commit انجام می‌شوند. مصرف‌کننده پس از ثبت پایدار وضعیت، `ACK` می‌فرستد. مصرف تکراری باید با کلیدهای `dispatch_id`، `campaign_recipient_id`، کلید یکتای رخداد DLR، `event_id` یا زوج `import_batch_id` و `source_image_id` به نتیجهٔ قبلی برسد. رویدادهای DLR دیررس با وضعیت موجود تطبیق داده می‌شوند. DLQ و رخدادهای عملیاتی فقط فرادادهٔ لازم با شناسهٔ داخلی دارند و بدنهٔ خام، OTP خوانا یا تصویر به آن‌ها منتقل نمی‌شود.

## 6. جریان‌های معماری مشترک

<a id="flow-a"></a>

### جریان A — ارسال OTP سازمانی

```mermaid
sequenceDiagram
  participant app as ACT-06
  participant api as Go OTP Gateway
  participant redis as Redis OTP
  participant db as PostgreSQL OTP State and Outbox
  participant q as RabbitMQ otp.dispatch
  participant worker as Go OTP Dispatch Worker
  participant primary as Primary Service Pattern Adapter
  participant secondary as Secondary Service Pattern Adapter
  app->>api: POST /v1/otp/send with Idempotency-Key
  api->>api: Authenticate scope and normalize phone
  api->>db: Lookup app-scoped key and request fingerprint
  alt Matching existing request
    api-->>app: Existing dispatch receipt
  else Same key with different request
    api-->>app: 409 Conflict
  else New request
    api->>redis: Serialize by key and reserve anti-pumping quotas
    alt Cooldown, cap or app quota exceeded
      api-->>app: 429 Too Many Requests
    else Admitted
      api->>redis: Keep sealed send parameters with expiry
      api->>db: Commit unique dispatch and reference-only outbox
      api-->>app: Accepted dispatch receipt
      db-->>q: Relay reference with publisher confirm
      q-->>worker: Deliver dispatch ID
      worker->>db: Claim valid dispatch and record attempt
      worker->>redis: Retrieve and open short-lived envelope
      worker->>primary: Route attempt through adapter and circuit breaker
      alt Accepted
        primary-->>worker: Provider reference
      else INVALID_RECIPIENT or TEMPLATE_NOT_APPROVED
        primary-->>worker: Terminal rejection
      else Confirmed non-acceptance
        worker->>db: Claim one secondary attempt immediately
        worker->>secondary: Send using the same app-supplied OTP
      else Read timeout over 3s or HTTP 5xx
        worker->>db: Set ambiguous_duplicate_risk on the attempt
        opt Deterministic lookup supported and budget remains
          worker->>primary: Bounded lookup by local_id
        end
        alt Accepted or terminal rejection confirmed
          worker->>db: Record authoritative result
        else Confirmed non-acceptance or unresolved with failover policy
          worker->>db: Claim one secondary attempt
          worker->>secondary: Send using the same app-supplied OTP
        else Unresolved with hold policy
          worker->>db: Store AMBIGUOUS_PENDING_DLR
        end
      end
      worker->>db: Record outcomes and reconcile billed cost per attempt
      worker-->>q: ACK after durable state
    end
  end
```

`Idempotency-Key` با `client_app_id` و اثرانگشت درخواست نرمال‌شده ثبت می‌شود. Redis رزرو را سریالی می‌کند و PostgreSQL مرجع یکتایی پایدار است. پس از گرفتن رزرو، ثبت پیشین دوباره بررسی می‌شود تا رقابت درخواست یکسان سهمیه را دوبار مصرف نکند. سقف‌ها شامل cooldown شماره در کاربرد و برنامه، سقف ساعتی و روزانهٔ شماره، و RPS هر برنامه هستند. دادهٔ لازم ارسال فقط به‌شکل پوشش رمز‌شدهٔ کوتاه‌عمر در Redis خصوصی OTP می‌ماند و در پایگاه داده، outbox و broker فقط ارجاع ثبت می‌شود. اگر عملیات ثبت پایدار قطع شود، مالک رزرو پیش از آزادکردن آن وضعیت ثبت را بررسی می‌کند. از دست رفتن پوشش، همان dispatch را بدون تماس جدید به وضعیت شکست یا انقضا می‌برد. اختلال در کنترل نرخ یا قفل، پذیرش درخواست تازه را تا بازگشت کنترل متوقف می‌کند. سیاست پذیرش نامعلوم در [ADR-004](../adrs/ADR-004-iranian-sms-provider-adapter-and-failover.md) آمده است.

در timeout مبهم یا `HTTP 5xx`، پس از ثبت `ambiguous_duplicate_risk = true` روی تلاش، در صورت امکان یک استعلام قطعی کران‌دار با `local_id` انجام می‌شود. اگر نتیجه نامعلوم بماند، سیاست هر `client_app_id` اعمال می‌شود. `FAILOVER_ON_AMBIGUOUS_TIMEOUT` پیش‌فرض OTP انتقالی برای ارسال همان کد با حداکثر یک تلاش ثانویه است. `HOLD_ON_AMBIGUOUS_TIMEOUT` تا تطبیق DLR منتظر می‌ماند. عدم پذیرش قطعی شامل خرابی اتصال، TLS یا DNS پیش از ارسال، `INSUFFICIENT_CREDIT`، `PROVIDER_UNAVAILABLE` قطعی و مدار باز است و failover فوری دارد. `INVALID_RECIPIENT` و `TEMPLATE_NOT_APPROVED` مسیر ثانویه را فعال نمی‌کنند. DLR و هزینه برای هر تلاش مستقل تطبیق می‌شوند. این تصمیم بخش سیاست `HLD-OQ-01` را تعیین می‌کند. [ADR-004](../adrs/ADR-004-iranian-sms-provider-adapter-and-failover.md)

<a id="flow-b"></a>

### جریان B — تثبیت مخاطبان، هزینه و گزارش تحویل

```mermaid
sequenceDiagram
  participant manager as ACT-02
  participant core as Go Core API
  participant db as PostgreSQL and Cost Ledger
  participant edgeStore as Edge Projection Publisher
  participant q as RabbitMQ campaign.bulk
  participant bulk as Go Bulk Campaign Worker
  participant provider as Promotional Line Adapter
  participant dlr as Go DLR Receiver and Poller
  manager->>core: Schedule campaign
  core->>db: Freeze Audience Snapshot and reserve unique short codes
  core->>core: Render exact text and calculate parts and costs
  core->>db: Commit rendered revision and budget estimate
  core-->>manager: Present parts, budget and provider balance
  alt Budget and balance checks allow approved start
    manager->>core: Authorize frozen revision
    core->>edgeStore: Publish active mapping for approved links
    edgeStore-->>core: Projection available
    core->>db: Commit release and outbox entries
    db-->>q: Relay recipient dispatch work
    q-->>bulk: Deliver bounded work
    alt Quiet hours in Asia/Tehran
      bulk->>db: Persist PAUSED and defer pending recipients
      db-->>q: Resume pending work at allowed window
    else Allowed window
      bulk->>db: Recheck suppression, frequency cap and dispatch claim
      opt Eligible and not already sent
        bulk->>provider: Send frozen rendered text
        provider-->>bulk: Provider references or failure
        bulk->>db: Record outcome and append send cost facts
      end
    end
    par Provider webhook
      provider-->>dlr: Authenticated delivery report
    and Reconciliation
      dlr->>provider: Poll due provider references
      provider-->>dlr: Available statuses and billing facts
    end
    dlr->>db: Deduplicate and append status and cost adjustments
  else Guardrail holds campaign
    core-->>manager: Await eligible approval or funding
  end
```

در `PREPARING_SNAPSHOT` برای هر زوج `campaign_id` و `campaign_recipient_id` در کمپین دارای پیوند، کد رزرو و در بازبینی کمپین تثبیت می‌شود. `Rendered Message` از فیلدهای ثابت‌شده، URL دقیق و دستور لازم لغو دریافت به دست می‌آید. برای `GSM-7` ظرفیت تک‌قطعه‌ای `160` و چندقطعه‌ای `153` سپتت است و نویسهٔ افزونه دو سپتت مصرف می‌کند. برای `UCS-2` ظرفیت `70` و `67` واحد کد `UTF-16` است. بخش‌بندی نباید توالی افزونه یا زوج جانشین را قطع کند. تغییر متن، URL یا نسخهٔ مشمول تأیید، برآورد و تأیید مجدد می‌خواهد. حجم و هزینه از همین متن با تعرفهٔ نسخه‌دار به `IRR` محاسبه می‌شوند.

وضعیت `Marketing Suppression`، ساعات سکوت و سقف تکرار درست پیش از dispatch دوباره بررسی می‌شوند. رویداد لغو دریافت با سابقهٔ فقط‌افزودنی ثبت می‌شود و سیگنال `Telecom Blacklist` جدا نگه داشته می‌شود. توقف در ساعات سکوت ناوبری صف را تغییر می‌دهد و وضعیت گیرندهٔ پذیرفته‌شده را بازنشانی نمی‌کند. وب‌هوک و poller با یک مرجع تطبیق تکرارپذیر کار می‌کنند. دریافت DLR، ثبت تعدیل مالی و تغییر ماندهٔ ارائه‌دهنده مفاهیم جدا هستند. DLR وضعیت تحویل را تطبیق می‌دهد و هزینهٔ نهایی از دادهٔ مالی ارائه‌دهنده به دفتر فقط‌افزودنی می‌رسد. [ADR-004](../adrs/ADR-004-iranian-sms-provider-adapter-and-failover.md)

<a id="flow-c"></a>

### جریان C — تغییرمسیر عمومی و تحلیل کلیک

```mermaid
sequenceDiagram
  participant recipient as ACT-05
  participant edge as Go Edge Redirector
  participant cache as Redis Edge Cache
  participant projection as postgress v_edge_short_links
  participant q as RabbitMQ analytics.click
  participant ledger as Click Ingestion and PostgreSQL Ledger
  participant tracker as Analytics Forwarder
  participant matomo as Self-Hosted Matomo
  participant landing as Campaign Landing Site
  recipient->>edge: GET /short_code
  edge->>cache: Lookup short_code
  opt Cache miss or cache unavailable
    edge->>projection: Bounded read-only lookup
    projection-->>edge: Validated mapping or miss
  end
  alt Valid active mapping
    edge->>edge: Offer sanitized capture to bounded async buffer
    edge-->>recipient: 302 Found with Cache-Control no-store
    recipient->>landing: Visit approved destination with campaign UTM
    edge-->>q: Publish raw click event asynchronously
    q-->>ledger: Deliver event_id and classified input signals
    ledger->>ledger: Deduplicate, classify and join internally to frozen recipient
    ledger-->>tracker: Sanitized forwarding outbox
    opt Approved private landing instrumentation
      landing-->>tracker: Sanitized post-click event
    end
    tracker->>matomo: Private HTTP Tracking API
  else Unknown or expired mapping
    edge-->>recipient: 404 Not Found or 410 Gone
  else Projection unavailable and no active cached mapping
    edge-->>recipient: 503 Service Unavailable
  end
```

سرویس کد غیرترتیبی را به مقصد ثبت‌شده نگاشت می‌کند و ورودی درخواست عمومی هرگز مقصد دلخواه تعیین نمی‌کند. پاسخ موفق `302 Found` با `Cache-Control: no-store` بازگردانده می‌شود. `Preview-Bot Filtering` بر مبنای روش HTTP، `User-Agent` شناخته‌شده و سیگنال زمان ارسال و درخواست است. درخواست‌های پیش‌نمایش مانند `HEAD` و `OPTIONS` می‌توانند در رویداد خام مشاهده شوند و در کلیک انسانی شمرده نمی‌شوند. `raw_clicks` شمار رویدادهای ثبت‌شده، `verified_human_clicks` شمار کلیک‌های عبورکرده از طبقه‌بندی و `unique_human_clickers` شمار `contact_id`های متمایز دارای کلیک انسانی در دامنهٔ گزارش است.

Edge ثبت هم‌زمان در پایگاه تراکنشی یا تماس هم‌زمان با Matomo ندارد. هنگام فشار برگشتی، بافر ثبت رخداد کران دارد. در سرریز یا قطع طولانی، پاسخ تغییرمسیر حفظ می‌شود، شمار ریزش ثبت و بازهٔ دادهٔ ناقص در گزارش مشخص می‌شود. کلیک دست‌اول و رسیدن به مقصد رویدادهای جدا هستند. URL مقصد، `Location` و دادهٔ رهگیری فقط از فیلدهای مجاز و UTM سطح کمپین ساخته می‌شوند. سیاست مبدأ ارجاع عمداً `Referrer-Policy: no-referrer` است تا کد یکتای گیرنده به مقصد نرسد. [ADR-005](../adrs/ADR-005-click-attribution-and-analytics-stack.md)

<a id="flow-d"></a>

### جریان D — استخراج جدول چاپی و ثبت پس از بازبینی

```mermaid
sequenceDiagram
  participant reviewer as ACT-03
  participant core as Go Core API
  participant store as Private Object Storage
  participant q as RabbitMQ ocr.extract
  participant worker as Python On-Prem OCR Worker
  participant ocr as OcrExtractorPort
  participant db as PostgreSQL Staging and Contacts
  reviewer->>core: Upload photo and identify fixed template
  core->>store: Store encrypted original by batch and image ID
  core->>db: Create batch with file hash and outbox
  db-->>q: Relay extraction reference
  q-->>worker: Deliver image and template reference
  worker->>store: Read authorized private object
  worker->>worker: Orient, detect table, dewarp and crop grid cells
  worker->>ocr: Recognize local cells using column profiles
  ocr-->>worker: Structured candidates with field confidence
  worker->>core: Submit authenticated staging result
  core->>core: Normalize phone and date, validate city and classify duplicates
  core->>db: Record staged_contacts and review revision
  db-->>core: Persisted staging result
  core-->>worker: Acknowledge stored result
  worker-->>q: ACK after staging persistence
  reviewer->>core: Review source and approve corrected revision and merge policy
  core->>db: Revalidate current contact conflicts and commit atomically
  alt Approved revision still valid
    db-->>core: Commit result and provenance
    core-->>reviewer: Committed batch
    core->>store: Trigger immediate post-commit purge without retention delay
  else Conflicting concurrent change
    db-->>core: Abort without contact writes
    core-->>reviewer: Require review of current revision
  end
```

پیش‌پردازش با EXIF، تشخیص کانتور، اصلاح پرسپکتیو چهار نقطه‌ای و نرمال‌سازی نور و سایه انجام می‌شود. هر برش به `(row, column)` و نسخهٔ قالب متصل است. موتور آفلاین به‌ازای ستون از نمایهٔ عددی تلفن و سن یا نمایهٔ متن فارسی/عربی استفاده می‌کند. لایهٔ قطعی، شمارهٔ موبایل را با الگوی `^\+989[0-9]{9}$` اعتبارسنجی می‌کند، تاریخ جلالی را تبدیل می‌کند، شهر را با مرجع ایران تطبیق می‌دهد و تکرار درون دسته و تعارض با `contacts` را علامت می‌زند. بازبین تصویر و ردیف را کنار هم می‌بیند. ثبت اتمیک در Go با نسخهٔ بازبینی تأییدشده، سیاست ادغام و کلید تکرارپذیری دسته انجام می‌شود. صحت و سیاست حذف فایل در [ADR-006](../adrs/ADR-006-onprem-ocr-printed-table-pipeline.md) و [ADR-007](../adrs/ADR-007-deployment-and-shortlink-edge-topology.md) ردیابی می‌شوند.

## 7. رجیستری تصمیم‌ها و خلاصهٔ اجرایی

| ADR | Status | تصمیم و اثر مستقیم |
| --- | --- | --- |
| [ADR-001](../adrs/ADR-001-tech-stack-go-react-python-ocr.md) | `Accepted` | Go برای هسته و مسیرهای اجرا، Python برای استخراج محلی و React/TypeScript برای پنل فارسی |
| [ADR-002](../adrs/ADR-002-primary-database-and-custom-attributes.md) | `Accepted` | PostgreSQL 16+ روی میزبان اشتراکی تک‌نمونه‌ای `postgress` (`smshub_dev` / `smshub_prod`) با نقش‌های کم‌دسترسی، ستون‌های پایه، JSONB/GIN و پارتیشن زمانی |
| [ADR-003](../adrs/ADR-003-messaging-broker-and-bulkhead-isolation.md) | `Accepted` | RabbitMQ با مرز منابع OTP، صف و DLX مستقل، Redis برای نرخ، تکرارپذیری و نگاشت لبه |
| [ADR-004](../adrs/ADR-004-iranian-sms-provider-adapter-and-failover.md) | `Accepted` | `SmsProviderPort`، مسیر جداگانهٔ خطوط، failover مرتب با تفکیک `RATE_LIMITED` قطعی از پذیرش مبهم و استعلام `local_id`، DLR دوگانه و دفتر هزینهٔ فقط‌افزودنی |
| [ADR-005](../adrs/ADR-005-click-attribution-and-analytics-stack.md) | `Accepted` | دفتر دست‌اول روی PostgreSQL با ورود RabbitMQ و Self-Hosted Matomo در شبکهٔ داخلی |
| [ADR-006](../adrs/ADR-006-onprem-ocr-printed-table-pipeline.md) | `Accepted` | OCR محلی نمایهٔ `DBEAVER_GRID_12COL` با OpenCV، صفر خروج به اینترنت و بازبینی انسانی |
| [ADR-007](../adrs/ADR-007-deployment-and-shortlink-edge-topology.md) | `Accepted` | استقرار تک‌مستاجری کانتینری برنامه روی `SMS-hub` متصل به `postgress` مشترک (نگارش مستندات روی macOS)، دو سطح عمومی و `IMMEDIATE_POST_COMMIT_PURGE` در مخزن خصوصی تصویر |
| [ADR-008](../adrs/ADR-008-multi-business-domains-and-matomo.md) | `Accepted` | مالکیت دامنه، رضایت هر نشان و مسیریابی Matomo |

`SPEC-02` مدل داده و چرخهٔ وضعیت، `SPEC-03` قرارداد OpenAPI 3.1 و خطاهای `application/problem+json`، اسناد `SPEC-04` قواعد تفصیلی و سناریوهای پذیرش، `SPEC-05` اهداف سطح خدمت و بازنشانی بحران، و `SPEC-06` آزمون‌های قابل ردیابی را تکمیل می‌کنند.

## 8. پرسش‌های باز (Open Questions)

| ID | موضوع باز برای سرپرست یا مرحلهٔ بعد |
| --- | --- |
| `HLD-OQ-01` | اعتبارنامه، ترتیب ارائه‌دهندگان، خطوط و پترن‌ها، سقف دسته، قابلیت استعلام نتیجهٔ نامعلوم و شرایط وب‌هوک باید روی حساب واقعی آزموده شوند. در صورت نبود شاهد قطعی، امکان فعال‌سازی مسیر خودکار برای آن حالت نیاز به تصمیم سرپرست دارد. |
| `HLD-OQ-02` | آستانهٔ موجودی، اختیار استثنای بودجه، رفتار با سیگنال `FAILED_BLACKLIST`، مسیر دریافت لغو تبلیغات، مهلت اعمال آن و سقف تکرار مطابق `OQ-002` و `OQ-003` در `SPEC-00` نیاز به تثبیت دارند. |
| `HLD-OQ-03` | مهلت کلید تکرارپذیری، سقف‌های ضدپمپاژ، ظرفیت دقیق بافر، اهداف بازیابی، و مدت نگهداری کلیک و فایل OCR در `SPEC-02`، `SPEC-03` و `SPEC-05` تعیین می‌شوند. |
| `HLD-OQ-04` | دامنه و محل استقرار، مسیر خصوصی صفحهٔ مقصد به Matomo، پوشش Geo-IP ایران، بنچمارک موتور OCR محلی و دسترسی به بسته‌ها و تصاویر کانتینری به اعتبارسنجی محیط هدف نیاز دارند. |
| `HLD-OQ-05` | مقادیر `HLD-TGT-01` تا `HLD-TGT-04`، `HLD-ASM-01`، برنامهٔ `ADR-004-A1` و حدود بازنگری ADRها، مبنای اولیهٔ پیشنهادی‌اند. آستانه‌های جزئی بدون اندازه‌گیری در محیط هدف به SLO تولید تبدیل نمی‌شوند. |

## الحاقیهٔ [ADR-008](../adrs/ADR-008-multi-business-domains-and-matomo.md)

در هلدینگ، CRM مشترک است. پنل مالک دامنه و خطوط را تعیین می‌کند. لبه فقط دو نمای خواندنی دارد. تحلیلگر مقصد هر کلیک را در پیام خروجی ثابت می‌کند. انتشار قرارداد در PR #28 و فعال‌سازی اجرا در PR #29 است.
