# 05 — مقیاس، امنیت، مشاهده‌پذیری و انطباق

## 1. فراداده و SLO مسیرهای اجرا

| Field | Value |
| --- | --- |
| Document ID | `SPEC-05` |
| Version / Status | `1.0.0 / Draft` |
| Base | [SPEC-00](00-system-overview-and-glossary.md)، [SPEC-01](01-hld-architecture-and-adrs.md)، [SPEC-02](02-data-model-and-lifecycles.md)، [SPEC-03](03-api-contracts-and-errors.md) |
| Module contracts | [SPEC-04A](04-module-crm-segmentation-spec.md)، [SPEC-04B](04-module-campaigns-cost-spec.md)، [SPEC-04C](04-module-otp-gateway-spec.md)، [SPEC-04D](04-module-shortlink-analytics-spec.md)، [SPEC-04E](04-module-ocr-ingestion-spec.md) |
| ADRs | [ADR-001](../adrs/ADR-001-tech-stack-go-react-python-ocr.md)، [ADR-002](../adrs/ADR-002-primary-database-and-custom-attributes.md)، [ADR-003](../adrs/ADR-003-messaging-broker-and-bulkhead-isolation.md)، [ADR-004](../adrs/ADR-004-iranian-sms-provider-adapter-and-failover.md)، [ADR-005](../adrs/ADR-005-click-attribution-and-analytics-stack.md)، [ADR-006](../adrs/ADR-006-onprem-ocr-printed-table-pipeline.md)، [ADR-007](../adrs/ADR-007-deployment-and-shortlink-edge-topology.md) |
| Status of targets | هدف‌های عددی موروثی و هدف `15 s` OCR مبنای پذیرش این مرحله‌اند. SLO دسترس‌پذیری، p99، بودجهٔ منابع و projection سال دوم و سوم با برچسب فرض در بخش ۸ به اعتبارسنجی نیاز دارند. |

در `SPEC-01` چهار صفحهٔ معماری تعریف شده‌اند. برای اندازه‌گیری و بودجهٔ عملیاتی، مسیر مشترک Bulk/OCR در این سند به دو قلمرو مستقل شکسته می‌شود و نقش‌ها و سطوح عمومی همان `ADR-007` هستند.

| Runtime Plane | SLI / Good Event | Availability / 30 d | p95 / p99 | Error budget / 30 d | Blast radius |
| --- | --- | --- | --- | --- | --- |
| `OTP` (`cmd/api` روی استقرار مستقل OTP، `otp.dispatch`، `redis-otp`) | درخواست معتبر در سهمیه که پس از ثبت پایدار رسید می‌گیرد و در آزمون مسیر سالم حداقل یک پذیرش معتبر provider دارد. admission و dispatch دو سری جدا با مخرج مشخص‌اند. | `99.9%` برای هر SLI | `2 s / 3 s` برای healthy dispatch | `0.1%` رویداد واجد شرایط، معادل `43.2 min` برای SLI زمان‌محور | قطع Redis پذیرش تازهٔ OTP را می‌بندد. صف CRM، Edge، Bulk و OCR مستقل‌اند. |
| `Edge` (`cmd/redirector`، `redis-edge` و `v_edge_short_links`) | کد فعال و معتبر در سهمیه که `302` با مقصد و هدرهای مصوب می‌گیرد. | `99.9%` | `30 ms / 60 ms` تا آغاز پاسخ | `0.1%`، `43.2 min` | قطع broker یا Matomo باعث افت capture/forward می‌شود. با mapping معتبر، تغییرمسیر ادامه دارد. |
| `Bulk/DLR` (`campaign.bulk`، `dlr.reconcile` و pollerهای حساب) | گیرندهٔ واجد شرایط ارسال‌شدنی که شروع آن تا `120 s` بعد از موعد مؤثر ثبت شود. DLR معتبر از ورود تا ثبت مؤثر نیز SLI جدا دارد. | `99.5%` برای هر SLI | شروع ارسال `30 s / 120 s`، ورود DLR تا commit `30 s / 120 s` | `0.5%`، `216 min` | اختلال provider محدود به حساب و lane مربوط است. OTP، Edge و OCR سقف مستقل دارند. |
| `Control/CRM` (Admin UI، Filter AST، read model تحلیل) | درخواست مجاز در سهمیه که پاسخ قراردادی کسب‌وکار دارد. timeout و 5xx شکست‌اند. | `99.9%` | preview `500 ms / 1 s`، درخواست‌های خواندن دیگر `500 ms / 1 s` | `0.1%`، `43.2 min` | گزارش یا query کند فقط pool کنترل/تحلیل را مصرف می‌کند. Edge از projection موجود و OTP با مسیر مستقل کار می‌کنند. |
| `OCR` (`services/ocr-worker/`، `ocr.extract`، MinIO خصوصی) | فریم خوانا و مطابق پروفایل پذیرفته‌شده که به staging یا نتیجهٔ صریح و قابل بازبینی می‌رسد. خرابی موتور/ذخیره شکست است. | `99.0%` | `15 s / 25 s` برای پردازش فریم، جدا از صف و بازبینی | `1.0%`، `432 min` | توقف worker فقط پردازش تصویر را عقب می‌اندازد. preview و purge مهلت و سنجهٔ مستقل دارند. |

`NFR-REL-001` — error budget شمارشی برابر `eligible_events × (1 - SLO)` روی ۳۰ روز غلتان است. دقیقه‌های جدول فقط معادل پنجرهٔ زمان‌محور `43,200 min` هستند. خطای ورودی، `429` مشروع و کد ناموجود/منقضی از مخرج مرتبط خارج می‌شوند. برای Bulk، آغاز موعد مؤثر بعد از رضایت، ساعات مجاز و زمان واقعی مجاز حساب است و کاهش ظرفیت داخلی از مخرج خارج نمی‌شود. وضعیت جهانی و خطای provider نیز برای OTP و Bulk با cohort جداگانه منتشر می‌شوند. در پنجرهٔ بدون داده وضعیت `no_data` و آزمون مصنوعی داخلی با fixture مجاز گزارش می‌شود. در مصرف بیش از `50%` بودجه در `7 d` یا اتمام بودجهٔ ۳۰روزه، عرضهٔ تغییر همان plane تا triage مالک متوقف می‌شود. latency در histogramهای مستقل با تعداد نمونه و آزمون `SPEC-06` سنجیده می‌شود. خرابی همان استقرار در آزمون سایر SLIها نباید موجب عبور از هدف آن‌ها شود.

## 2. مدل ظرفیت و رشد ذخیره‌سازی

| Measure | Month 12 / Year 1 | Month 24 / Year 2 | Month 36 / Year 3 | Basis |
| --- | ---: | ---: | ---: | --- |
| مخاطب فعال و تاریخی برآوردی | 150,000 | 225,000 | 337,500 | `ASM-01` شروع 100,000، انتهای سال اول `DM-ASM-01`، سپس ضریب سالانه `1.5` |
| کمپین در ماه | 10 | 15 | 22.5 | از 120 در سال، میانگین سالانه. هر کمپین معمول `10,000` و سقف snapshot `25,000` است. |
| گیرنده/پیوند تازه در سال | 1,200,000 | 1,800,000 | 2,700,000 | کمپین × 10,000؛ کمپین پیونددار حداکثر یک لینک در هر گیرنده |
| OTP منطقی در سال | 3,650,000 | 5,475,000 | 8,212,500 | سال اول `10,000 OTP/day` و حدود `1%` تلاش ثانویه در مدل ظرفیت. اوج ورودی MVP `20 RPS / 60 s` است. |
| کلیک خام در سال | 600,000 | 900,000 | 1,350,000 | برآورد `DM-ASM-01`؛ peak Edge جدا از نرخ متوسط |
| رویداد DLR در سال | 13,000,000 | 19,500,000 | 29,250,000 | تعداد گزارش و تکرار قابل تطبیق. ظرفیت مستقل از پذیرش OTP. |
| دسته/فریم OCR در سال | 1,200 / 12,000 | 1,800 / 18,000 | 2,700 / 27,000 | میانگین ۱۰ فریم در دسته، در برآورد مرجع ۴۰ ردیف و در سنجش سقف تا ۸۰ |
| ردیف staging در سال در سقف فریم | 960,000 | 1,440,000 | 2,160,000 | تعداد فریم × ۸۰. برآورد اولیهٔ `480,000` سطر از متوسط ۴۰ حفظ می‌شود. |

`NFR-SCALE-001` — آزمون پایه روی ۱۰۰٬۰۰۰ مخاطب، ۲۵٬۰۰۰ گیرنده، ۲۰ درخواست OTP بر ثانیه و ۲۵۰ RPS Edge به مدت ۶۰ ثانیه اجرا می‌شود. ظرفیت سال‌های دوم و سوم برآورد است. هر release ظرفیت در `70%` حد pool، CPU یا فضای دیسک به مدت `15 min` در سه اجرای load متوالی باید به مالک plane ارجاع شود. افزایش یک plane با حفظ سقف تعداد اتصال و حد vendor مجاز است.

| Monthly partition | Row width (bytes) | Year 1 rows / MB | Year 2 rows / MB | Year 3 rows / MB |
| --- | ---: | ---: | ---: | ---: |
| `click_events / clicked_at` | 640 | 50,000 / 32.00 | 75,000 / 48.00 | 112,500 / 72.00 |
| `otp_dispatches / created_at` | 480 | 304,167 / 146.00 | 456,250 / 219.00 | 684,375 / 328.50 |
| `sms_cost_ledger / created_at` | 448 | 833,333 / 373.33 | 1,250,000 / 560.00 | 1,875,000 / 840.00 |
| `sms_dlr_events / received_at` | 384 | 1,083,333 / 416.00 | 1,625,000 / 624.00 | 2,437,500 / 936.00 |

`NFR-SCALE-002` — MB ده‌دهی برابر `annual_rows × row_width / 12 / 1,000,000` است. عرض‌ها از heap مرجع `SPEC-02` مشتق شده‌اند. حافظهٔ شاخص، MVCC، WAL و بلاک آرشیو با اندازه‌گیری جداگانه بودجه می‌گیرند. برای pool دیسک آنلاین `2.5× heap` داغ (فرض شامل شاخص و MVCC) و سربار مستقل WAL و backup اندازه‌گیری می‌شود. `pg_total_relation_size` و مصرف واقعی هر ماه با projection مقایسه می‌شوند. partition pruning با `EXPLAIN` بدون شمارش واقعی ترافیک production کنترل می‌شود. رجیستری‌های dedup مشمول range فوق نیستند.

`NFR-SCALE-003` — `redis-otp` با `noeviction`، TLS و بدون AOF/RDB/backup است. نقطهٔ شروع sizing برابر `10,000` پذیرش روزانه × `2 KiB` برای مجموعهٔ HMAC/پنجره/lease و فرض پوشش `2 KiB` برای `1,200` در اوج یک دقیقه. حاصل با ضریب `3×` حدود `66 MiB` است. بودجهٔ پیشنهادی `maxmemory=256 MiB` و حافظهٔ کانتینر `512 MiB` است. `MEMORY USAGE` و RSS در سناریوی شماره‌های متمایز و refill سنجیده می‌شوند. `redis-edge` مستقل با `allkeys-lru` است. بودجهٔ `128 MiB` برای `25,000 × 3 KiB` mapping بدترین نمونه به‌علاوهٔ ظرفیت منفی و metadata پیشنهاد می‌شود. گرم‌کردن فقط mapping انتشارشده است. TTL مثبت `<=60 s` و تا انقضاست. کلید منفی پیشنهادی `sl:miss:{short_code}` با `5 s` فقط پس از miss قطعی است. [Redis Key Eviction](https://redis.io/docs/latest/develop/reference/eviction/)

`NFR-SCALE-004` — sizing MinIO از inventory بازبینی است. در سناریوی ورودی `100 frames/day` با `3 days` backlog، `300 × 10 MiB` برای اصل و فرض حداکثر `10 MiB` مشتق به ازای فریم برابر `6000 MiB` است. سقف آغازین `12 GiB` با watermark هشدار `70%` و توقف پذیرش تازه در `85%` پیشنهاد می‌شود. فضای آزاد برای purge و بررسی باقی می‌ماند. `3 days` سناریوی sizing است و مجوز حذف ردیف بررسی‌نشده نیست. پردازش ۱۰ فایل در سقف ۵۰ MiB multipart حفظ می‌شود. keyهای orphan با بررسی وضعیت commit پاک می‌شوند. عکس نهایی‌شده داخل سناریوی ظرفیت بلندمدت باقی نمی‌ماند.

`NFR-SCALE-005` — مرز اولیهٔ backlog بر حسب پیام آماده در جدول زیر است. broker overflow به شیوهٔ `reject-publish` با publisher confirm و بدون discard پیام قدیمی تنظیم می‌شود. outbox یا producer با فشار برگشتی کند می‌شود. صف awaiting retry و پیام unacked جدا پایش می‌شوند. سقف شمارنده همراه byte budget با فرض payload ارجاعی `<=4 KiB` به ازای پیام تنظیم می‌شود. payload تصویر، OTP و PII خام در broker مجاز نیست.

| Queue | Prefetch | Ready cap | Byte cap | Overflow |
| --- | ---: | ---: | ---: | --- |
| `otp.dispatch` | 1 | 1,200 | 4.69 MiB | outbox تا اعتبار dispatch. در فقدان ظرفیت قطعی پذیرش تازه متوقف می‌شود. |
| `otp.dlr.reconcile` | 4 | 5,000 | 19.53 MiB | حفظ inbox، poller مستقل |
| `campaign.bulk` | 8 | 25,000 | 97.66 MiB | scheduler توقف claim تازه و resume با همان هویت |
| `dlr.reconcile` | 4 | 25,000 | 97.66 MiB | inbox و زمان‌بندی تطبیق مستقل |
| `analytics.click` | 32 | 15,000 | 58.59 MiB | spill محدود Edge و ثبت افت |
| `ocr.extract` | 1 | 300 | 1.17 MiB | حفظ مرجع کار و توقف ingest تازه در فشار پایدار |

`NFR-SCALE-006` — `pgxpool` در کانتینرهای `SMS-hub` (`192.168.1.28`) و `CONNECTION LIMIT` / `statement_timeout` در سطح هر نقش `sms-hub` روی نمونهٔ واحد `postgress` (`192.168.1.27`) به‌صورت مجزا و بدون تغییر `postgresql.conf` سراسری تنظیم می‌شوند. بودجهٔ پیشنهادی کل اتصالات هم‌زمان هر محیط در `postgress` (در مجموع سقف نقش‌های `smshub_<env>_*`) شامل OTP `24`، Bulk/DLR `16`، Control/CRM `24`، analytics writer/read `12`، مرز OCR `8`، عملیات/مهاجرت `8` و خواندن لبه (`smshub_<env>_edge_ro` روی `v_edge_short_links` + ناشر لبه) `16+4` است؛ سقف `smshub_dev_*` سخت‌گیرانه‌تر بسته می‌شود تا آزمون توسعه یا گزارش تحلیلی هرگز ظرفیت `smshub_prod` یا سایر برنامه‌های هم‌میزبان در `postgress` را اشباع نکند. process OCR مستقیماً به `postgress` وصل نمی‌شود. سهم آزاد lane دیگر به bulk اجاره داده نمی‌شود. افزودن replica نیازمند توزیع مجدد سهم همان نقش درون همان سقف مجاز و آزمون عدم starvation OTP است.

## 3. کارایی و جذب جهش پس از ارسال

| NFR ID | Baseline / Acceptance | Source and Boundary |
| --- | --- | --- |
| `NFR-PERF-001` | preview CRM با `p95 <= 500 ms` و قطع query در `2 s`، حداکثر عمق AST `8` و `100` گره، حداکثر `20` فرزند AND/OR و یک فرزند NOT. در timeout شمار ناقص برنمی‌گردد. | `SPEC-04A / NFR-PERF-CRM-01` و `BR-CRM-019`. سه اجرا با دادهٔ ۱۰۰٬۰۰۰ و cache گرم. بازنگری با `ADR-002-R1`. |
| `NFR-PERF-002` | OTP در مسیر سالم `p95 <= 2 s` از ورود تا اولین پذیرش معتبر provider شامل صف، با `3 s` مهلت هر تماس. lookup `local_id` پیش‌فرض `250 ms` و سقف حساب `250–500 ms` و همواره `min(remaining_budget, provider_cap_ms)` است. | `HLD-TGT-02/04`، `ADR-004`، `BR-OTP-018/019/020`. `202` فقط پذیرش پایدار است. failover و تحویل handset در سری جدا سنجیده می‌شوند. |
| `NFR-PERF-003` | Edge با `p95 <= 30 ms` در `250 RPS / 60 s` برای hit و miss سالم. `redis-edge` در hit به `p95 < 1 ms` و deadline خواندن view پیشنهادی `12 ms` مقید است. | `HLD-TGT-01/03` و `LNK-ASM-01/02`. جهش `10x–50x` نسبت به `5–25 RPS`، سناریوی `60 s` معیار و `30 s / 120 s` آزمون حساسیت‌اند. |
| `NFR-PERF-004` | `8192` رویداد pending در حافظه به ازای Edge و spool اختیاری رمزگذاری‌شده تا `64 MiB` یا `15 min`، هرکدام زودتر. publisher confirm و disk در مسیر پاسخ اجرا نمی‌شوند. | `BR-LNK-014`، `LNK-ASM-02`. در سرریز شمار افت و `click_capture_partial`، mapping سالم `302` می‌دهد. نبود mapping قطعی تحت قرارداد `404/410/503` است. |
| `NFR-PERF-005` | اپت‌اوت معتبر تا commit رضایت `p95 <= 60 s`. سن آخرین نمونهٔ مانده در تأیید/release `<=5 min` و poll استاندارد هر `60 s`. هر batch به اندازهٔ جمع `part_count` از bucket حساب/خط سهم می‌گیرد. | `CMP-ASM-01` و `BR-CMP-009/014`. سقف TPS، درخواست و batch از fixture تأیید حساب می‌آید. در throttle موقت `next_attempt_at` ثبت و enqueue محدود می‌شود. اعتبار کمتر یا نمونهٔ کهنه launch را می‌بندد. |
| `NFR-PERF-006` | CPU OCR از آغاز decode تا commit خروجی staging برای فریم خوانای حداکثر `80` ردیف و `12` ستون، `p95 <= 15 s`. بودجهٔ آزمایش `2 vCPU` و `2 GiB` برای هر worker، prefetch `1`، سقف decode پیشنهادی `24 MP`، deadline اجرای فریم `30 s`. | `SPEC-04E / DBEAVER_GRID_12COL` و `ADR-006-R1`. صف و انتظار بازبین جدا گزارش می‌شوند. benchmark هر مدل باید حداقل `98%` تطبیق دقیق شماره قبل از بازبینی را طبق دو مجموعهٔ مستقل `500` سلولی بررسی کند. |

## 4. تاب‌آوری، انتشار مجدد و بازیابی

`NFR-REL-002` — `otp.dispatch` و `otp.dlr.reconcile` روی RabbitMQ OTP با حساب، اتصال، vhost و قلمرو منابع جدا هستند. `campaign.bulk`، `dlr.reconcile`، `analytics.click` و `ocr.extract` هر یک queue/worker/vhost مستقل در non-OTP دارند. ترافیک publish ابتدا outbox، سپس publisher confirm و برای مصرف ACK بعد از نتیجهٔ پایدار دارد. در آزمون فشار broker غیر OTP، شمار ارسال OTP به صف/خط دیگر و شمار مسدودی انتشار OTP به علت آلارم منابع non-OTP هر دو صفر هستند. هنگام خرابی Redis OTP، بازسازی state از DB و پنجرهٔ محافظه‌کارانهٔ `SPEC-04C` پیش از پذیرش تازه لازم است.

`NFR-REL-003` — breaker به ازای حساب SMS و نوع ترافیک، و به‌طور جدا برای مقصد Matomo نگهداری می‌شود. مبنای OTP طبق `OTP-ASM-02`، `5` شکست دسترسی متوالی ظرف `60 s`، `OPEN=30 s` و `HALF_OPEN lease=5 s` با یک probe مالک است. همین مقادیر برای Bulk و Matomo پیشنهاد است. Bulk در OPEN ارسال تازه را defer می‌کند. Matomo در OPEN outbox را نگه می‌دارد. موفقیت probe شمارنده را صفر می‌کند، شکست پنجرهٔ OPEN را دوباره آغاز می‌کند و نتیجهٔ دیررس probe منقضی‌شده اثر ندارد. برای SMS، خطای قطعی شماره، پترن یا احراز حساب به معنی رخداد availability نیست. OTP با `ADR-004` فقط یک مسیر ثانویهٔ خدماتی مجاز دارد. `AUTH_ERROR`، `INVALID_RECIPIENT` و `TEMPLATE_NOT_APPROVED` terminal هستند. `RATE_LIMITED` تنها با شاهد قطعی عدم enqueue مشمول تصمیم provider است. `429` ضدپمپاژ Gateway failover ایجاد نمی‌کند.

`NFR-REL-004` — `P-RETRY` طبق `HLD-ASM-01` حداکثر ۵ تکرار با `1, 2, 4, 8, 16 s` و jitter افزایشی `0–25%` خارج از consumer دارد. deadline دامنه بر زمان retry اولویت دارد. replay فقط توسط مالک lane، با ثبت علت، key پایدار و کنترل رضایت/TTL/حالت مجاز در زمان اجرای تازه انجام می‌شود. SLA بررسی از اولین پیام آمادهٔ DLQ و SLA تصمیم replay از زمان ثبت علت و رفع خطا سنجیده می‌شود. `P-RETRY` برای تکرار پردازش کاربرد دارد. برنامهٔ REST poller DLR طبق `ADR-004-A1` در `2 min, 15 min, 1 h, 6 h, 24 h` و انقضای `48 h` مستقل است.

| Queue / DLQ | Retry Bound | Inspect / Replay Decision | Replay Guard |
| --- | --- | --- | --- |
| `otp.dispatch / otp.dispatch.dlq` | بازتحویل کار پیش از I/O تا expiry، ۰ بازپخش ارسال مبهم | `5 min / 15 min` | کلید همان dispatch، اعتبار پوشش، بدون کوشش پذیرفته یا مبهم |
| `otp.dlr.reconcile / otp.dlr.reconcile.dlq` | `P-RETRY` برای پردازش | `15 min / 30 min` | `DLR_OTP` و هویت تلاش |
| `campaign.bulk / campaign.bulk.dlq` | `P-RETRY` فقط پیش از ارسال یا رد قطعی قابل‌تلاش | `15 min / 30 min` | وضعیت، خط، سهمیه، رضایت و ساعت مجاز |
| `dlr.reconcile / dlr.reconcile.dlq` | `P-RETRY` برای پردازش | `15 min / 60 min` | `DLR_CAMPAIGN` و عدم تکرار تعدیل |
| `analytics.click / analytics.click.dlq` | `P-RETRY` با `event_id` ثابت | `30 min / 2 h` | dedup و retention. فرستادن Matomo با outbox مجزا و بدون replay مبهم |
| `ocr.extract / ocr.extract.dlq` | `P-RETRY` با همان image/template | `30 min / 2 h` | ACL، موجود بودن عکس، وضعیت غیرنهایی و حفظ revision بازبین |

`NFR-REL-005` — بر بستر میزبان اشتراکی `postgress`، پشتیبان‌گیری و بازیابی `sms-hub` بدون تغییر پیکربندی سراسری سرور (`postgresql.conf`) یا اخلال در سایر برنامه‌های هم‌میزبان، با محدودهٔ منطقی انحصاری روی `smshub_prod` (نسخهٔ پشتیبان منطقی روزانهٔ رمزگذاری‌شده روی رسانهٔ جدا از `postgress` و `SMS-hub`، و بهره‌برداری از قابلیت PITR/WAL موجود میزبان در هماهنگی با DBA برای خط‌کش `RPO <= 5 min` در Core، ledger و consent) اجرا می‌شود. هدف `RTO <= 15 min` برای OTP و Edge، و `RTO <= 30 min` برای Control/Bulk و OCR metadata است. RTO از اعلام outage تا SLI سالم یا probe عملیاتی مجاز سنجیده می‌شود. restore drill فصلی روی پایگاه بازیابی مجزا (بدون بازنویسی `smshub_prod` یا سایر پایگاه‌های هم‌میزبان) انجام و با آخرین دادهٔ recoverable مقایسه می‌شود. نگاشت `edge_short_links` / `v_edge_short_links` در بازیابی می‌تواند از projection معتبر republish شود. Redis از دست‌رفتهٔ OTP از secret envelope آرشیوی بازسازی نمی‌شود. پس از بازیابی، ارسال با نتیجهٔ بیرونی نامعلوم تا dedup/تطبیق provider fence می‌شود. raw photo و مشتق OCR وارد backup/replica نمی‌شود. بازیابی OCR برای فریم معلقِ از دست رفته مسیر upload مجدد مجاز دارد. [PostgreSQL 16 Backup and Restore](https://www.postgresql.org/docs/16/backup.html)

`NFR-REL-006` — ایجاد partition ماه UTC دست‌کم `3 months` جلوتر، با job روزانهٔ idempotent و lock محدود توصیه می‌شود. کلید RANGE و unique/FK طبق `SPEC-02` آزموده می‌شوند. detach پس از cutoff، تأیید hold و snapshot archive با checksum، شمار ردیف و نمونهٔ restore است. `RET-LNK=12 months` raw و حاشیهٔ projection `30 d`، `RET-OTP=90 d` جزئیات و TTL تکرارپذیری `24 h`، `RET-DLR=12 months`، `RET-FIN=7 years` با بایگانی سرد پس از `12 months`، `RET-CONSENT>=36 months` هنگام ادامهٔ استفاده از هویت، `RET-OPS=30 d` و `RET-AUDIT=36 months` رعایت می‌شوند. `RET-CAM` تاریخچه تا `12 months` و متن/شماره تا `90 d` از خاتمه یا پایان کار باز، هرکدام دیرتر است. `RET-CRM` و حذف نرم و اختیار پاک‌سازی `90 d` تحت `DM-OQ-02` هستند. `RET-OCR` برای staging و ویرایش خام `90 d` است. تصویر و مشتقات `DBEAVER_GRID_12COL` تابع پاک‌سازی فوری بخش ۷ هستند. ledger یا consent برای اجرای retention با نقش کاربردی دستکاری نمی‌شوند.

## 5. امنیت، شبکه، IAM و OWASP

`NFR-SEC-001` — DMZ روی میزبان `SMS-hub` (`192.168.1.28`) فقط `cmd/redirector` (`GET/HEAD /{short_code}`) و endpoint مصوب DLR را منتشر می‌کند. TLS محیط بیرونی با `TLS 1.3` است و اتصال کلاینت `pgx/v5` از `SMS-hub` به میزبان مشترک `postgress` (`192.168.1.27`) از پارامتر `SSL/TLS` سازگار با تنظیمات موجود `postgress` استفاده می‌کند (بدون تغییر `pg_hba.conf`، `postgresql.conf` یا فایروال میزبان `postgress`). DLR علاوه بر TLS به allowlist IP معتبر و HMAC حساب روی بایت خام با قرارداد timestamp/replay `API-SMS-06` نیاز دارد. provider فاقد این کنترل‌ها فقط از poller خصوصی مصوب استفاده می‌کند. Admin، Core، OTP، RabbitMQ، Redis، MinIO و Matomo روی شبکهٔ خصوصی `SMS-hub` و مسیرهای مدیریتی فقط VPN/شبکهٔ مجاز هستند. درون `postgress` جداسازی منطقی با پایگاه‌های مجزای `smshub_dev` و `smshub_prod`، نقش‌های جداگانه (`smshub_*_app`، `smshub_*_migrator`، `smshub_*_edge_ro`) و اجرای `REVOKE CONNECT ON DATABASE smshub_prod FROM PUBLIC` و `REVOKE ALL ON SCHEMA public FROM PUBLIC` فقط روی پایگاه‌های `sms-hub` برقرار می‌شود. نقش Edge (`smshub_*_edge_ro`) فقط `SELECT` روی `v_edge_short_links` با schema عاری از شناسهٔ گیرنده، شماره و PII دارد. آزمون بیرونی باید صفر port کاربردی دیگر یافت کند. [TLS 1.3 / RFC 8446](https://www.rfc-editor.org/rfc/rfc8446)

`NFR-SEC-002` — کانتینر `services/ocr-worker/` روی `SMS-hub` در شبکهٔ `ocr_isolated` با سیاست `egress=DENY ALL` به اینترنت و deny-by-default به شبکهٔ داخلی اجرا می‌شود. ACL فقط RabbitMQ `ocr.extract`، MinIO خصوصی، API staging روی `SMS-hub` و DNS لازم داخلی با مقصد ثابت را باز می‌کند. مدل از مخزن داخلی در pipeline release و قبل از اجرا وارد و digest بررسی می‌شود. runtime به registry عمومی، SMTP، Cloud OCR و میزبان پایگاه دادهٔ `postgress` دسترسی ندارد. شمار اتصال موفق از container به اینترنت، شمار اتصال به `postgress` و تعداد write مستقیم `contacts` هر سه صفر است.

`NFR-SEC-003` — `ADMIN` و `OPERATOR` نام کسب‌وکاری `PLATFORM_ADMIN` و `CRM_OCR_OPERATOR` هستند. `OTP_CLIENT_APP` نمای `ACT-06` با `X-API-Key` و `otp:send` است و عضو role enum انسانی نیست. در جدول `D` رد، `R` خواندن، `RW` خواندن/نوشتن طبق عملیات مصوب و `ACL` کنترل مالکیت/قلمرو اجباری‌اند. اصل deny-by-default روی عملیات، object ID و فیلد است. هیچ grant تازه برای route جدید ایجاد نمی‌شود. وجود scope به‌تنهایی جای ACL را نمی‌گیرد.

| Capability | PLATFORM_ADMIN | CAMPAIGN_MANAGER | ANALYST | CRM_OCR_OPERATOR | OTP_CLIENT_APP |
| --- | --- | --- | --- | --- | --- |
| Admin session / self identity | R | R | R | R | D |
| Provision identities/roles | پیکربندی سازمانی | D | D | D | D |
| Contact list/detail/create/patch/opt-out | RW + ACL | D | D | RW + ACL | D |
| Custom attribute definitions | RW | R | D | R | D |
| Tags/merge-person داخلی CRM | RW با عملیات مجاز | D | D | RW در مرز مجاز CRM | D |
| Segment preview/list/write | RW | RW | D | RW | D |
| Campaign list/detail / launch, pause, cancel | RW + ACL | RW + ACL | R + ACL | D | D |
| Campaign short-domain configuration / API-OQ-01 | تنظیم داخلی و config کمپین | انتخاب مقصد مصوب در کمپین | D | D | D |
| SMS provider/balance | R، شامل حساب خدماتی | R فقط تبلیغاتی | D | D | D |
| SMS tariffs | RW طبق عملیات مصوب | D | D | D | D |
| Cost report | R، شامل OTP | R فقط تبلیغات | R شامل OTP | D | D |
| OTP application credentials / templates admin | RW | D | D | D | D |
| OTP send/status over private gateway | D | D | D | D | `otp:send` + مالک dispatch |
| Click summary / demographic breakdown | R + ACL | R + ACL | R + ACL | D | D |
| OCR template registration / retire by version | RW | D | D | R | D |
| OCR batch upload / staged rows / image / commit | RW + ACL | D | D | RW + ACL و اختیار commit | D |
| Public resolver / inbound DLR | resolver عمومی؛ DLR با identity ارائه‌دهنده | همان | همان | همان | همان |

افشای PII فقط در پاسخ مجاز خصوصی طبق `SPEC-03` و کلاس `DM-006` انجام می‌شود. در نمای UI، پیش‌فرض شمارهٔ پوشیده است و دیدن یا export از عملیات مجاز و ممیزی‌شده می‌آید. نقش‌های کمپین و تحلیلگر گزارش تجمیعی دریافت می‌کنند و هیچ دسترسی به raw OCR یا PII پروفایل از گزارش ندارند. credentials و template OTP رکوردهای متفاوت‌اند. secret کلید در create/rotate فقط طبق پنجرهٔ امن `60 s` برگشت رسید ممکن است.

`NFR-SEC-004` — برای API key با ۳۲ بایت entropy، ذخیرهٔ `HMAC-SHA-256` با pepper بیرون DB و مقایسهٔ زمان‌ثابت `hmac.Equal` طبق `BR-OTP-002` است. OTP در Redis تنها envelope `AEAD` با TTL حداکثر اعتبار dispatch و secret خارج Redis دارد. تعداد OTP خوانا در DB، broker، log، trace، metric و فایل backup صفر است. تصویر و مشتق MinIO با `SSE-KMS / AES-256` و کلید سازمانی در شبکهٔ خصوصی تا زمان حذف رمزگذاری می‌شوند. داده، WAL و backup مجاز نیز در محل رمز می‌شوند. انتقال PII واقعی از `smshub_prod` به `smshub_dev` مطلقاً ممنوع است و تنها دادهٔ مصنوعی یا ناشناس‌شده در `smshub_dev` به‌کار می‌رود. secret از secret store به فرایندهای `SMS-hub` تزریق می‌شود و Git (نگهداری‌شده روی macOS `/Users/ahmad/Desktop/work/sms-hub`)، dump محیط، image layer و job log صفر مقدار secret دارند. چرخش key و revocation اعتبار باید با آزمون replay و ETag اثبات شود.

`NFR-SEC-005` — همهٔ ده کنترل جدول قبل از release با نمونهٔ منفی و دست‌کم یک شاهد پذیرش آزموده می‌شوند. payload خطا فقط RFC 7807 قراردادی با کد مجاز دارد. SQL از binding نوع‌دار `pgx/v5`، identifier allowlist و بدون string interpolation برای دادهٔ کاربر استفاده می‌کند. CSP پیش‌فرض UI به `default-src 'self'` و `frame-ancestors 'none'` بسته است. CORS فقط origin دقیق کنسول مجاز، `Vary: Origin` و بدون wildcard credential است. `X-Content-Type-Options: nosniff` و `Cache-Control: no-store` روی عکس/PII اعمال می‌شوند. [OWASP API Security Top 10 (2023)](https://owasp.org/API-Security/editions/2023/en/0x11-t10/)

| OWASP ID | Specific Control | Verification |
| --- | --- | --- |
| `API1 Broken Object Level Authorization` | batch/image، campaign/dispatch و scope مالک در هر lookup | fixture دو principal مستقل. دسترسی owner نامرتبط صفر. |
| `API2 Broken Authentication` | JWT issuer/audience/expiry، Origin/CSRF refresh، OTP scope و چرخش key | درخواست منقضی یا کلید ابطال‌شده رد شود. |
| `API3 Broken Object Property Level Authorization` | DTO closed، allowlist فیلد patch، حذف secret/PII از aggregate و projection | schema diff و fixture فیلد غیرمجاز، صفر writable field اضافه. |
| `API4 Unrestricted Resource Consumption` | محدودیت `API-SYS-06`، anti-pumping، AST سقف `8/100`، decode cap و حداکثر bytes | آزمایش حجم، gzip/تصویر منبسط‌شونده و ترافیک محدود. |
| `API5 Broken Function Level Authorization` | جدول RBAC و مجوز finalize مؤثر در Core | آزمون هر role/capability، صفر دسترسی باز خارج مجوز. |
| `API6 Unrestricted Access to Sensitive Business Flows` | idempotency، cooldown/CAP و opt-out جدید هنگام شروع ارسال | اجرای رقابتی و replay با صفر SMS تکراری ناشی از retry client. |
| `API7 Server Side Request Forgery` | HTTPS و allowlist دقیق host/path، مسدودسازی loopback/private/link-local و هر override URL | DAST دفاعی با مقصد fixture، صفر اتصال بیرون allowlist و صفر redirect دلخواه. |
| `API8 Security Misconfiguration` | TLS 1.3، CSP/CORS محدود، no-store، ACL و ACL جدا روی queue و DB | scan شبکه، header check و آزمون تنظیمات production-like. |
| `API9 Improper Inventory Management` | inventory OpenAPI contract-first، شمارش مسیر عمومی و نسخهٔ release | diff مسیر اجرا با `SPEC-03`، صفر مسیر عمومی اضافه. |
| `API10 Unsafe Consumption of APIs` | parser محدود، HMAC/TLS DLR، timeout و allowlist ویژگی provider/Matomo | fixture پاسخ خراب و timeout، عدم انتشار raw response و عدم تغییر اثر تکراری. |

`NFR-SEC-006` — هر build فهرست SBOM، pin نسخه/digest و بررسی dependency/secret قبل از merge دارد. `0` secret و `0` یافتهٔ critical بدون حل در release لازم‌اند. بررسی dependency روزانه و SLA triage آسیب‌پذیری critical برابر `24 h` است. artifact امضاشده و hash مدل OCR با manifest تطبیق داده می‌شود. فرایند verifier سمت CI با آزمون artifact دستکاری‌شده باید ورود آن را رد کند.

پیش‌فرض `API-SYS-06` برای هر principal و عملیات `read=120/min`، `write=30/min`، `preview=20/min`، `report=30/min` و `upload=6/min` است. `identity=10/min` از IP و شناسهٔ معتبر، `webhook=300/min` به ازای حساب/مبدأ معتبر، `edge=1000/s` به ازای نمونه و `120/min` به‌ازای کلید شبکه و `otp-read=60/min` به‌ازای برنامه سنجیده می‌شود. `otp-send` از limit برنامه و anti-pumping پیروی می‌کند. ingest OCR پیش از decode قید `10 MiB` هر فایل، `50 MiB` مجموع و `1..10` فایل را اجرا می‌کند.

## 6. مشاهده‌پذیری، پالایش و هشدار

`NFR-OBS-001` — لاگ ساخت‌یافته UTF-8 با کلیدهای ثابت زیر است. `timestamp` زمان UTC، `trace_id` شناسهٔ OTel، `request_id` مطابق `X-Request-Id` و `actor_id` شناسهٔ عملیاتی غیرقابل استفاده برای lookup پروفایل است. به ازای رویداد بدون عامل یا بدون خطا مقادیر `null` پذیرفته می‌شوند. redaction پیش از serialize در logger و دوباره در collector انجام می‌شود. body، query کامل، referrer، شمارهٔ کامل، کد ملی، ETag حاوی داده، API key، session/OTP/token، متن SMS، OCR و نام/ایمیل از log و trace حذف می‌شوند. اگر شماره در بافت عملیاتی مجاز به ماسک باشد، فقط الگوی موجود `+989******12` حداکثر دو رقم انتهایی را نگه می‌دارد. کد ملی و OTP کامل حذف می‌شوند. تست fixture در تمام exporterها باید صفر تطابق مقدار خام نشان دهد.

```json
{
  "timestamp": "2026-12-17T07:20:00Z",
  "level": "WARN",
  "service": "otp-api",
  "plane": "OTP",
  "trace_id": "aab451a1a72a499081acadc9bd2d207a",
  "request_id": "fe64ca94-7d5d-4cdc-8e6f-b9c54a94324b",
  "actor_id": "acct-debug-a1",
  "error_code": "ERR-OTP-005"
}
```

`NFR-OBS-002` — Prometheus سنجه‌های RED، عمق و عمر queue، اتصال DB، RSS و watermarkها را scrape می‌کند. فاصلهٔ scrape و ارزیابی هشدار آغازین `15 s` است. OTel trace بین API و outbox و worker با carrier حداقلی و بدون baggage حساس ادامه می‌یابد. sampling پیشنهادی `1%` مسیر عادی و `100%` رخداد خطای پالایش‌شده است. labelها به plane، lane، نوع ترافیک، کد provider و دستهٔ outcome محدودند. `contact_id`، `client_app_id`، `short_code` و شماره label متریک نیستند. دادهٔ تفکیک برنامه از گزارش ACLدار SQL طبق `SPEC-04C` خوانده می‌شود. دقیقهٔ افت capture روی Edge از شمار drop aggregate و قطع مسیر forward جدا محاسبه می‌شود.

`NFR-OBS-003` — هشدارهای جدول با window و مدت پیوسته تعریف شده‌اند. `P1` واکنش تا `5 min`، `P2` تا `30 min` و `P3` تا `1 business day` نیاز دارد. آستانهٔ نسبت با `>=100` رخداد در پنجره اعمال می‌شود، مگر سطرهایی که شرط دیگری دارند. در نمونهٔ کمتر، probe مصنوعی label جدا و گزارش `low_sample` دارد. `P1` دادهٔ ازدست‌رفته یا ریسک نشت، `P2` نقض خدمت و `P3` انحراف ظرفیت را وارد runbook همان plane می‌کند.

| Alert | Metric or PromQL Concept | Severity | Threshold / Duration | Owner / Action |
| --- | --- | --- | --- | --- |
| `OtpDispatchSlow` | `histogram_quantile(0.95, rate(otp_admission_to_provider_seconds_bucket[5m]))` روی مسیر سالم | P1 | `>2 s / 5 min` | OTP / سنجش queue، Redis، provider و اجرای `ADR-003-R1` |
| `OtpFailoverSpike` | `rate(otp_failover_total[10m]) / rate(otp_attempted_dispatch_total[10m])` | P2 | `>5% / 10 min` | OTP / بررسی حساب و ثبت علت نتایج نامعلوم |
| `OtpRedisMemory` | `redis_used_memory_bytes / redis_maxmemory_bytes` با label OTP | P2 | `>75% / 5 min`، هر write rejection شرط P1 مستقل | Platform / مقایسهٔ RSS، guard منع پذیرش و بازسازی |
| `EdgeSlowOrErrors` | `redirect_duration_seconds` p95 یا نسبت `redirect_eligible_errors_total` به درخواست معتبر | P1 | `>30 ms` یا `5xx >0.1% / 5 min` | Edge / split hit/miss و pool مستقل view |
| `ClickDlqGrowth` | `increase(queue_dead_letter_total{queue="analytics.click"}[5m])` | P2 | `>0 / 5 min` | Analytics / قرنطینه، رفع علت و replay با event_id |
| `MatomoForwardingLoss` | `matomo_terminal_failure_total / matomo_eligible_total` | P2 | `>1% / 7 d` با `>=1,000` رخداد | Analytics / `ADR-005-R1`، عدم replay مبهم |
| `ProviderLowWallet` | `provider_balance_irr <= provider_low_balance_threshold_irr` | P2 | دو نمونهٔ متوالی در cadence `60 s`. خود اعلان دامنه از نمونهٔ اول ثبت می‌شود. | SMS / بررسی آخرین نمونه و مسدودبودن release ناکافی |
| `ProviderWalletStale` | `time() - provider_balance_observed_timestamp_seconds` | P2 | `>300 s / 1 min` | SMS / بررسی poller، refresh و guard release |
| `DlrCommitLag` | `oldest_dlr_inbox_uncommitted_seconds` به تفکیک OTP/Bulk | P2 | `>120 s / 5 min` | SMS / بررسی webhook و poller مستقل |
| `OcrQueueBacklog` | `queue_ready_messages{queue="ocr.extract"}` یا `ocr_queue_oldest_seconds` | P2 | `>240` پیام یا `>300 s / 5 min` | OCR / کنترل CPU، MinIO و پذیرش تازه |
| `OcrImmediatePurgeFailed` | `ocr_purge_failed_total` یا `ocr_purge_oldest_due_seconds` | P1 | یک خطای حذف یا `due_age>60 s` | OCR و Data / block preview، retry نسخه‌ها و ممیزی dead-letter |
| `PgPartitionHorizon` | `pg_monthly_partitions_ahead` به ازای parent | P3 | `<3` آینده در اجرای روزانه. نبود پارتیشن ماه جاری P1 است. | Database / pre-create و آزمون insert |
| `PgWalArchiveGap` | `time()-pg_last_verified_wal_timestamp_seconds` | P1 | `>300 s` در بازهٔ دارای WAL جدید | Database / بازیابی archive و اثبات RPO |
| `OptOutCommitSlow` | `marketing_optout_commit_seconds` p95 | P1 | `>60 s / 5 min`، یا یک مورد عبور ارسال از منع commit‌شده | SMS/CRM / کنترل تأیید ingress و pause کمپین آسیب‌دیده |

`NFR-OBS-004` — runbook هر هشدار باید owner، query، مسیر جمع‌آوری، SLA، guard fail-closed و معیار خاتمه داشته باشد. در `SPEC-06` حداقل یک تزریق fault برای هر ردیف و بازگشت به ناحیهٔ سلامت آزموده می‌شود. آرشیو telemetry پیشنهادی `30 d` بدون PII، و فرادادهٔ ممیزی طبق `RET-AUDIT` است.

## 7. انطباق مخابراتی و حریم خصوصی

`NFR-COMP-001` — `SERVICE_PATTERN` و خط خدماتی فقط با OTP و `PROMOTIONAL` فقط با Bulk استفاده می‌شوند. `SmsProviderPort` شمارهٔ canonical `+989XXXXXXXXX` را فقط در آداپتور به قالب vendor تبدیل می‌کند. FK نوع خط، مجوز صف و تست قرارداد باید ۰ مسیر متقاطع نشان دهند. حجم و هزینه بر `Rendered Message` با پیوند واقعی، نرخ نسخه‌دار و حدود `GSM7=160/153` و `UCS2=70/67` محاسبه می‌شوند. تست DLR متأخر یا دو پذیرش مبهم باید هزینه را به هر attempt و tariff مستقل نسبت دهد.

`NFR-COMP-002` — پسوند معتبر نمونهٔ `\nلغو11` در پیام تبلیغاتی و parser نسخه‌دار inbound رعایت می‌شود. `p95 <= 60 s` از دریافت تأییدشدهٔ لغو تا commit رضایت است. اثر منع برای هر اجازهٔ ارسال پس از commit لازم است. قرارداد فعلی poller خصوصی و `source=PROVIDER_SIGNAL` دارد. `INBOUND_KEYWORD` عنوان ورودی دامنه است و همگام‌سازی enum/ingress در بخش ۸ است. هر replay باید صفر رخداد رضایت تازه برای همان source key وارد کند. در خطای نامعلوم منبع یا تأیید، هیچ لغو/ارسال تکراری به‌طور حدسی انجام نمی‌شود.

`NFR-COMP-003` — سکوت تبلیغاتی پیش‌فرض `22:00–08:00 Asia/Tehran` با شروع شامل و پایان غیرشامل است. سقف تکرار `2` پیام برای contact در `168 h` غلتان، با کنترل دوباره پیش از I/O و override مدیریتی ممیزی‌شده فقط در قرارداد مجاز است. سهمیهٔ پایهٔ OTP `60 s` cooldown، `5/hour` و `10/day` برای شماره و limit RPS برنامه با `redis-otp` اتمیک اجرا می‌شود. سکوت و opt-out تبلیغاتی بر OTP اثر ندارند. `WARN_AND_OPTIONAL_SKIP` با `exclude_known_blacklisted=true` پیش‌فرض است. بودجه، مانده و override کانال CRM/تبلیغات تابع `SPEC-04B` می‌مانند.

`NFR-COMP-004` — `consent_audit_logs` و `sms_cost_ledger` برای نقش application فقط append هستند. `UPDATE/DELETE/TRUNCATE` آزمون رد دارند. rollback مالی با سطر جبرانی و key تکرارپذیری اجرا می‌شود. مصرف‌کنندهٔ DLR هم‌زمان با polling/webhook ledger را با هویت تلاش و سند مالی تطبیق می‌دهد و واردکردن تکراری باید صفر سطر هزینهٔ تازه ایجاد کند.

`NFR-COMP-005` — خروجی `302` با `Cache-Control: no-store, no-cache, must-revalidate` و `Referrer-Policy: no-referrer` و UTM سطح کمپین است. استفادهٔ اختیاری `attach_opaque_click_token=false` پیش‌فرض دارد. پس از `CHORE-SPEC-SYNC`، `sms_cid` فقط برای allowlist internal first-party Matomo و به شکل تصادفی و غیرقابل معکوس در resolve مجاز است. مقصد ثالث `422 ERR-CMP-001` می‌گیرد. raw phone، نام، ایمیل، `contact_id` و حتی `sms_cid` در دادهٔ ارسالی Matomo/GA4 وجود ندارند. `raw_clicks`، `verified_human_clicks` و `unique_human_clickers` جدا می‌مانند. آزمایش contract و packet trace باید ۰ دادهٔ ممنوع ثبت کند.

`NFR-COMP-006` — `IMMEDIATE_POST_COMMIT_PURGE` برای `DBEAVER_GRID_12COL` از همان commit نهایی `COMPLETED/CANCELLED/FAILED`، `purge_after_at` را due و preview را مسدود می‌کند. تلاش اولیه بدون تأخیر نگهداری آغاز می‌شود. هدف تکمیل در MinIO سالم `<=60 s` است. حذف اصل، مشتقات و همهٔ versionها با نبود backup/replica عکس شرط success است. نشان `purged_at` پس از اثبات نبود همهٔ نسخه‌ها ثبت می‌شود. شکست delete، DLQ منطقی با audit/کد پوشیده و replay مجاز دارد. `410 ERR-OCR-005` نتیجهٔ purge تأییدشده است. اجرای drill و فهرست نسخه‌ها شرط پذیرش‌اند.

### 7.1. شبکه و مرز اعتماد

```mermaid
flowchart LR
    internet["Public Internet"]
    sms["Allowlisted SMS providers"]
    staff["Staff over private VPN"]
    apps["Internal OTP apps"]
    subgraph smshub["Application Execution Host: SMS-hub - 192.168.1.28"]
        subgraph dmz["DMZ - TLS 1.3"]
            edge["Edge GET and HEAD"]
            hook["DLR allowlist and HMAC"]
        end
        subgraph privatezone["Private service network"]
            core["Control and CRM API"]
            otp["Private OTP API"]
            bulkw["Bulk and non-OTP DLR workers"]
            otpd["Dedicated OTP DLR inbox"]
            tracker["Analytics forwarder"]
            matomo["Private Matomo"]
            subgraph ocrzone["ocr_isolated - egress DENY ALL, no postgress route"]
                worker["Python OCR worker"]
                minio["Private MinIO"]
                stage["Staging API"]
                ocrq["ocr.extract"]
                worker --> minio
                worker --> stage
                ocrq --> worker
            end
        end
    end
    subgraph postgress["Shared Single-Instance DB Host: postgress - 192.168.1.27"]
        pgdb[("Logical DBs: smshub_dev / smshub_prod via smshub_app")]
        view["Read-only v_edge_short_links via smshub_edge_ro"]
    end
    internet --> edge
    sms --> hook
    staff --> core
    apps --> otp
    edge --> view
    core --> pgdb
    otp --> pgdb
    bulkw --> pgdb
    otpd --> pgdb
    hook --> bulkw
    hook --> otpd
    core --> ocrq
    tracker --> matomo
    stage --> core
```

### 7.2. جداسازی مسیرهای اجرا

```mermaid
flowchart LR
    otp["OTP API and worker"] --> otpq["OTP broker: dispatch and DLR"]
    otp --> otpr["redis-otp noeviction"]
    otp --> otpp["OTP role-bounded pgxpool"]
    bulk["Campaign and DLR"] --> bq["campaign.bulk and dlr.reconcile"]
    bulk --> bp["Bulk role-bounded pgxpool"]
    control["Control and CRM"] --> cp["Control role-bounded pgxpool"]
    edge["Edge resolver"] --> er["redis-edge allkeys-lru"]
    edge --> ep["Edge smshub_edge_ro pgxpool"]
    edge --> emit["Bounded click emitter"]
    emit --> aq["analytics.click"]
    emit --> loss["Capture visibility on overflow"]
    aq --> analytics["Click ledger then Matomo"]
    analytics --> ap["Analytics role-bounded pgxpool"]
    ocr["Isolated OCR worker"] --> oq["ocr.extract"]
    ocr --> stage["Staging API and dedicated pool"]
    otpr --> stop["Fail closed for new OTP on uncertainty"]
    er --> ep
```

## 8. ماتریس راستی‌آزمایی و فرض‌ها

| NFR ID | Exact Verification | Gate |
| --- | --- | --- |
| `NFR-PERF-001` | `k6` preview fixture سه اجرا، AST نامعتبر و slow query؛ p95 و cancel context | `SPEC-06` |
| `NFR-PERF-002` | `k6` در ۲۰ RPS + chaos پاسخ provider؛ ثبت زمان صف، lookup و پذیرش از log پاک‌شده | `SPEC-06` |
| `NFR-PERF-003` | `k6` در ۲۵۰ RPS برای ۶۰ ثانیه، hit/miss و بازه‌های حساسیت؛ اندازه‌گیری p95 | `SPEC-06` |
| `NFR-PERF-004` | Chaos قطع RabbitMQ و Matomo، پرکردن بافر و اندازه‌گیری 302 و drop | `SPEC-06` |
| `NFR-PERF-005` | clock-controlled opt-out همراه بار Bulk، stale wallet و fixture TPS provider | `SPEC-06` |
| `NFR-PERF-006` | Benchmark فریم ۸۰ردیفی در cgroup تعیین‌شده، ثبت p95 و دقت شماره | `SPEC-06` |
| `NFR-SCALE-001` | `k6` هم‌زمان با fixtureهای `ASM-01..04` و اندازه‌گیری watermark | `SPEC-06` |
| `NFR-SCALE-002` | SQL audit و `pg_total_relation_size` و `EXPLAIN` در دادهٔ حجمی، بدون skip partition pruning | `Implementation Checkpoint` |
| `NFR-SCALE-003` | `MEMORY USAGE`، RSS، saturation و آزمون cache miss/eviction | `SPEC-06` |
| `NFR-SCALE-004` | operational drill backlog و watermark MinIO، recovery بدون حدس حذف | `SPEC-06` |
| `NFR-SCALE-005` | Chaos broker saturation روی هر queue، confirm/reject و بدون loss قدیمی | `SPEC-06` |
| `NFR-SCALE-006` | load test اشباع pool bulk/analytics و metrics pool/SQL برای OTP | `SPEC-06` |
| `NFR-REL-001` | آزمون SLI simulated outage و حساب error budget با شمار رویداد واجد شرایط | `SPEC-06` |
| `NFR-REL-002` | Chaos انسداد broker non-OTP و Redis؛ انتشار و ردهای مسیر OTP را ثبت کنید. | `SPEC-06` |
| `NFR-REL-003` | Fault injection پنج شکست، lease probe، مدار باز و AUTH_ERROR terminal | `SPEC-06` |
| `NFR-REL-004` | Operational drill retry/DLQ هر lane، TTL replay و جلوگیری از ارسال مبهم دوباره | `SPEC-06` |
| `NFR-REL-005` | restore drill فصلی منطقی `smshub_prod` روی پایگاه بازیابی مجزا، مقایسه آخرین تراکنش/WAL و زمان probe (بدون تغییر تنظیمات سراسری `postgress`) | `SPEC-06` |
| `NFR-REL-006` | SQL audit افق سه ماه، retention cutoff، restore checksum و نقش detach | `Implementation Checkpoint` |
| `NFR-SEC-001` | اسکن دفاعی port/TLS/ACL و fixture HMAC بدون اعتبار حساب واقعی | `SPEC-06` |
| `NFR-SEC-002` | آزمون ACL داخل container برای اتصال مقصد fixture و منع write مستقیم ORM/SQL | `SPEC-06` |
| `NFR-SEC-003` | HTTP matrix برای هر نقش، ACL بین object و کنترل mask/export | `SPEC-06` |
| `NFR-SEC-004` | static secret scan، بررسی DB/Redis/bucket، چرخش کلید و آزمون envelope TTL | `Implementation Checkpoint` |
| `NFR-SEC-005` | DAST دفاعی/آزمون واحد ده کنترل OWASP و schema/header assertion | `SPEC-06` |
| `NFR-SEC-006` | CI SBOM/digest/secret scan و رد image یا مدل دستکاری‌شده | `Implementation Checkpoint` |
| `NFR-OBS-001` | static lint schema و test canary redaction در log، trace و collector | `Implementation Checkpoint` |
| `NFR-OBS-002` | آزمون scrape و propagation، cardinality label و کنترل عدم نشت baggage | `SPEC-06` |
| `NFR-OBS-003` | `promtool test rules` با series مرزی برای هر alert و data کم | `Implementation Checkpoint` |
| `NFR-OBS-004` | operational drill تزریق هر trigger، اندازه‌گیری پاسخ و شرط خاتمه | `SPEC-06` |
| `NFR-COMP-001` | SQL constraint audit، تست route منفی و fixture GSM7/UCS2 با نرخ ثابت | `SPEC-06` |
| `NFR-COMP-002` | clock test poller معتبر/نامعتبر، replay opt-out و رد ارسال پس از commit | `SPEC-06` |
| `NFR-COMP-003` | آزمون frozen clock ±۱ ثانیهٔ boundary، frequency و concurrency Redis OTP | `SPEC-06` |
| `NFR-COMP-004` | SQL grant audit و overlap DLR/webhook، شمار مدخل مالی قبل/بعد | `SPEC-06` |
| `NFR-COMP-005` | contract/egress audit برای headers، UTM و response allowlist، ۳ metric مجزا | `SPEC-06` |
| `NFR-COMP-006` | MinIO drill با original، derived، version/marker، قطعی و retry و probe `410` | `SPEC-06` |

| Assumption / Dependency | Review Item |
| --- | --- |
| `NFR-ASM-01` | [ASSUMPTION - Pending Supervisor Confirmation] SLOهای availability، p99، حدهای اولیهٔ منابع و رشد سال‌های ۲/۳ از آزمون و دادهٔ محیط هدف تأیید می‌شوند. baselineهای `ASM-01..05` و اهداف موروثی `SPEC-04A..04E` برای پذیرش استفاده می‌شوند. |
| `NFR-ASM-02` | [ASSUMPTION - Pending Supervisor Confirmation] budgetهای connection (`CONNECTION LIMIT` / `pgxpool` در `postgress`)، حافظه، OCR decode و آستانه‌های alert روی `SMS-hub` و `postgress` باید در drill واقعی با رعایت هم‌زیستی سایر برنامه‌های `postgress` اندازه‌گیری شوند. `ADR-001-R1`، `ADR-002-R1` و `ADR-003-R1` معیارهای تغییر مسیر معماری را تعیین می‌کنند. |
| `NFR-ASM-03` | [ASSUMPTION - Pending Supervisor Confirmation] قواعد `RPO/RTO` و backup منطقی `smshub_prod` نیازمند تأیید زیرساخت و هماهنگی با پیکربندی موجود WAL/PITR میزبان `postgress` (بدون تغییر `postgresql.conf` سراسری) هستند. کنترل hold و فاصلهٔ بازیابی PII حذف‌شده طبق مالک داده است. |
| `CHORE-SPEC-SYNC` | تطبیق `ADR-007/RET-OCR` با purge فوری، فعال‌سازی MIME `HEIC/HEIF` برای OCR، نگاشت `SEX` و کدهای FORM/CRM، و مدل projected `sms_cid` و negative cache در مراجع باقی‌اند. `INBOUND_KEYWORD` و `RATE_LIMITED` نیاز به همگام‌سازی متن مراجع دارند. فعال‌سازی مسیرهای وابسته طبق guard ماژول انجام می‌شود. |
