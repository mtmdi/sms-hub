# 04E — ورود مخاطب از عکس شبکهٔ عددی نمایشگر در زیرساخت داخلی

## 1. فراداده و محدودهٔ ماژول

| فیلد | مقدار |
| --- | --- |
| Document ID | `SPEC-04E` |
| Version | `1.0.0` |
| Status | `Draft` |
| Module | `OCR` |
| اهداف | `BG-005` برای استخراج، بازبینی و ثبت انسانی و `BG-001` برای هویت و پروفایل معتبر مخاطب |
| منابع | [SPEC-00](00-system-overview-and-glossary.md)، [SPEC-01 / Flow D](01-hld-architecture-and-adrs.md#flow-d)، [SPEC-02](02-data-model-and-lifecycles.md)، [SPEC-03](03-api-contracts-and-errors.md)، [SPEC-04A](04-module-crm-segmentation-spec.md) |
| تصمیم‌ها | [ADR-006](../adrs/ADR-006-onprem-ocr-printed-table-pipeline.md)، [ADR-007](../adrs/ADR-007-deployment-and-shortlink-edge-topology.md) |
| قالب | `DBEAVER_GRID_12COL`، عکس گوشی از شبکهٔ نتایج SQL در DBeaver، ۱۲ ستون داده، معمولاً ۳۵ تا ۵۵ ردیف و حداکثر ۸۰ ردیف در هر فریم |

`ACT-01` نسخهٔ قالب و دسترسی‌ها را مدیریت می‌کند. `ACT-03` با نقش `CRM_OCR_OPERATOR` عکس را وارد و نتیجه را بازبینی می‌کند. فقط Go Core API پس از تأیید صریح، تراکنش `CRM` را انجام می‌دهد. Python Worker خروجی ساخت‌یافته را فقط به مرز staging می‌دهد. تشخیص دست‌خط، نام و متن آزاد و شبکهٔ ناشناخته خارج از دامنهٔ `DBEAVER_GRID_12COL` است.

## 2. قواعد دامنه

| Rule ID | قاعده و اثر قابل مشاهده |
| --- | --- |
| `BR-OCR-001` | `API-OCR-04` از شبکهٔ خصوصی/VPN با JWT و نقش مجاز، multipart دارای `template_id` و `images` می‌پذیرد. قرارداد فعلی `1..10` فایل `JPEG/PNG/WebP`، `10 MiB` برای هر فایل و `50 MiB` مجموع دارد. پروفایل نمایشگر ورودی `HEIC/HEIF`، `JPEG` و `PNG` را در decoder محلی با تشخیص نوع از بایت، جهت EXIF، سقف پیکسل و transcode داخلی پشتیبانی می‌کند. پذیرش مستقیم `image/heic` و `image/heif` در HTTP تا `CHORE-SPEC-SYNC` غیرفعال است و JPEG/PNG مسیر فعال‌اند. پیش‌نمایش مشتق فقط به فرمت مصوب پاسخ تبدیل می‌شود. نقض اندازه `413 ERR-OCR-003` و نسخهٔ ناموجود یا بازنشسته `404 ERR-OCR-002` است. |
| `BR-OCR-002` | `Idempotency-Key` UUIDv4 با principal، مسیر، قالب و SHA-256 فایل‌ها به ترتیب multipart پیوند دارد. بازپخش معتبر همان دسته را می‌دهد. تلاش متعارض از `API-SYS-07` پیروی می‌کند. `ux_import_images_batch_hash` بایت یکسان در همان دسته را به یک تصویر/کار محدود می‌کند. تکرار بین دسته‌ها فقط هشدار `DUPLICATE_IMAGE` است. `duplicate_of_image_id` در نبود ACL تهی می‌شود. |
| `BR-OCR-003` | پیش از `202`، اصل عکس با کلید داخلی مستقل از نام فایل در MinIO خصوصی، `import_batches` و `import_source_images` با `sha256`، و `message_outbox` هم‌بسته ثبت می‌شوند. صف `ocr.extract` فقط ارجاع پایدار تصویر و نسخهٔ قالب یا اطلاعات تشخیص کار را می‌گیرد. شکست نامعلوم با lookup نتیجه و جبران شیء یتیم پس از اثبات عدم commit مدیریت می‌شود. |
| `BR-OCR-004` | worker فقط MinIO خصوصی، broker متعلق به OCR و مرز داخلی staging را می‌بیند. deny-by-default، DNS داخلی، بدون fallback اینترنتی، بدون دانلود اینترنتی مدل و بدون ارسال telemetry تصویر اعمال می‌شوند. مدل‌ها و فایل زبان با شناسهٔ نسخه و checksum از مخزن داخلی می‌آیند. worker به `contacts`، اعتبارنامهٔ CRM، صف OTP و مسیر عمومی مجوز ندارد. |
| `BR-OCR-005` | نسخهٔ `ocr_table_templates` پس از مصرف ثابت است. ثبت و نسخه‌سازی طبق `API-OCR-01/03` و `BR-OCR-201` انجام می‌شود. `DBEAVER_GRID_12COL` دقیقاً دوازده کلید جدول ۲.۱ را به ترتیب چپ‌به‌راست می‌پذیرد. الگوی header، محدودیت خطای هندسی و حد ۸۰ ردیف در manifest داخلی bind به `template_id` هستند. `layout` فقط `schema_version/reference_width/reference_height/body_top/row_height/columns` مصوب را دارد. هندسهٔ ثابت در `layout` مرجع است. مرز واقعی هر ردیف از خطوط مشاهده‌شده به دست می‌آید. |
| `BR-OCR-006` | OpenCV ابتدا orientation عکس را از metadata اعمال می‌کند. فیلتر bilateral روی روشنایی برای لکهٔ LCD و band-stop محدود در حضور قلهٔ تناوبی برای banding/moiré به کار می‌رود. پهنای فیلتر با fixture رقم تأیید می‌شود تا شکل و کاما حذف نشوند. خطوط بلند بیرونی، header و الگوی ثابت دوازده عنوان از `NTIONLCD` تا `ACTLV` جهت‌گیری و انتخاب شبکه را تعیین می‌کنند. شناسایی header از تطبیق الگو یا هندسهٔ تأییدشدهٔ manifest انجام می‌شود. OCR سلول داده همچنان محدود به رقم و کاماست. مرز مبهم، header ناسازگار و قاب ناقص به بازبینی یا بارگذاری مجدد ارجاع می‌شوند. |
| `BR-OCR-007` | چهار تقاطع مرز بیرونی شبکه مرتب‌شدهٔ `TL/TR/BR/BL` با `getPerspectiveTransform` و `warpPerspective` به صفحهٔ تخت نگاشت می‌شوند. هم‌راستایی header، خطوط میانی مستقل و ترتیب ستون‌ها پس از dewarp سنجیده می‌شوند. پس از grayscale و تصحیح روشنایی محلی، mask خطوط و محتوای سلول جدا می‌شوند. رنگ زمینهٔ سطرهای متناوب و قاب فوکوس از روی تضاد روشنایی و پیوستگی خطوط عادی‌سازی می‌شوند. inverse warp مختصات هر سلول را برای بازبینی به عکس اصلی برمی‌گرداند. [OpenCV Geometric Image Transformations](https://docs.opencv.org/4.x/da/d54/group__imgproc__transform.html) |
| `BR-OCR-008` | ناحیهٔ داده پس از header و پیش از status bar است. SQL toolbar و status bar از شبکه جدا می‌شوند. gutter چپ شمارهٔ ترتیبی مانند `361..405` تنها با نبود عنوان داده، موقعیت قبل از `NTIONLCD` و توالی قابل تشخیص کنار گذاشته می‌شود. تقاطع خطوط افقی و عمودی، نه رنگ زمینه، سلول‌ها را تعیین می‌کند. ردیف انتخاب‌شده با highlight یا focus border همچنان در ترتیب باقی می‌ماند. ردیف کامل و قابل مشاهده از صفر اندیس می‌گیرد و ۱ تا ۸۰ ردیف مجاز است. فریم با ردیف ناقص یا بیش از ۸۰ بدون شمارش حدسی برای بازبینی ارجاع می‌شود. |
| `BR-OCR-009` | `OcrExtractorPort` از PaddleOCR یا Tesseract 5 LSTM محلی CPU طبق `ADR-006-R1` استفاده می‌کند. whitelist فقط ASCII `0-9`، کامای `,` و ارقام فارسی/عربی `۰-۹` و `٠-٩` است. decode محدود و کنترل ثانویه بر تعداد سلول و نویسه الزامی‌اند. public enumهای `NUMERIC_PHONE`، `NUMERIC_AGE` و `PERSIAN_TEXT` همان قرارداد می‌مانند. manifest این نسخهٔ شبکه را به profile داخلی هدایت می‌کند. هیچ سلول داده به OCR متن آزاد یا تخمین سن ارجاع نمی‌شود. |
| `BR-OCR-010` | اصل رشته، confidence سلول و ناحیه در `raw_extracted_payload`، `field_confidence` و `source_regions` می‌مانند. Core ارقام فارسی/عربی را به ASCII نگاشت و همهٔ کاماهای `,` را پیش از اعتبارسنجی حذف می‌کند. whitespace پیرامونی پاک می‌شود و `PSTCD` اجازهٔ حذف whitespace میانی هم دارد. کاراکتر دیگر به خطای فیلد مطابق قید ستون می‌انجامد. confidence در `[0,1]` است. نتیجهٔ کم‌اطمینان نیاز به بازبینی صریح دارد. |
| `BR-OCR-011` | `NTIONLCD` پس از حذف کاما در طول ۸ یا ۹ با `0` از چپ تا ده رقم پر می‌شود. ده رقم تکراری رد می‌شوند. `r = sum(d[i] * (10-i), i=0..8) mod 11` و رقم کنترل `r` برای `r<2` یا `11-r` است. طول، شکل یا checksum نامعتبر `WARNING` و مورد بازبینی است. فقط کد ملی معتبر در `custom.national_code` طبق رجیستری ذخیره می‌شود. کد مردود در evidence خام staging می‌ماند، برای تطبیق معتبر استفاده نمی‌شود و به‌تنهایی مانع ثبت موبایل معتبر پس از بررسی انسانی نیست. checksum فقط اعتبار ساختاری را می‌سنجد. [مرجع الگوریتم checksum](https://docs.rs/iran-kod-e-melli/latest/src/iran_kod_e_melli/lib.rs.html) |
| `BR-OCR-012` | `MBLNO` پس از حذف کاما و تبدیل رقم به `API-SYS-03` و `BR-CRM-001` می‌رود. نمایش ده‌رقمی `9XXXXXXXXX` با صفر محلی حذف‌شده در SQL معتبر است و به `^\+989[0-9]{9}$` می‌رسد. مقدار کوتاه مانند `90,000,006` پس از پاک‌سازی هشت رقم دارد و `INVALID` است. رقم مفقود موبایل حدس زده نمی‌شود. `TEL` اختیاری است. `0` و مقدار کوتاه مانند `7` به مقدار تهی با هشدار تبدیل می‌شوند. `SEX` فقط `0/1` می‌پذیرد. نگاشت پیشنهادی `0→MALE` و `1→FEMALE` تا تأیید سرپرست قطعی نیست. |
| `BR-OCR-013` | `BTHDT` پس از حذف کاما فقط هشت رقم جلالی `YYYYMMDD` دارد. ماه، روز، کبیسه، زمان آینده در `Asia/Tehran` و round-trip کنترل می‌شوند. `13700521` برابر `1991-08-12` و `13600101`، از جمله ورودی `13,600,101`، برابر `1981-03-21` است. `birth_year` از تاریخ میلادی استخراج می‌شود. تاریخ دقیق `age_recorded_at=null` دارد. سن ثابت در `contacts` ثبت نمی‌شود. |
| `BR-OCR-014` | `PSTCD` با برچسب متن `AZ` بعد از حذف whitespace و کاما ده رقم می‌خواهد. مقدار خالی یا نامعتبر قابل هشدار و غایب است. `JBCD` و `EDU` کد عددی رجیستری هستند. `JBCD=0` به معنی نامشخص و مجاز است. `EDU` مانند `0..9` مثال است. `BRNCH/BTHCTY/TRNSCT/ACTLV` عدد و عضو رجیستری نسخهٔ تأییدشده‌اند. `TRNSCT` شهر فعالیت و استان را از lookup یکتا تعیین می‌کند. `BTHCTY` کد شهر تولد را جدا حفظ می‌کند. کد lookup نامعلوم هشدار و بدون نگاشت حدسی است. |
| `BR-OCR-015` | شماره، کیفیت فیلد و checksum ابتدا سنجیده می‌شوند. موبایل و کد ملی معتبر در همان دسته و در `contacts` با scope مجاز تطبیق می‌یابند. تقدم درون دسته `(image.created_at,source_image_id,source_row_index)` است. دو شناسهٔ معتبر روی تماس‌های متفاوت یا کد ملی معتبر متعلق به شمارهٔ دیگری، تعارض هویتِ مسدودکننده است. کد ملی تهی یا نامعتبر پس از رسیدگی به هشدار از تطبیق حذف می‌شود و فقط موبایل معتبر مبنای تصمیم است. نبود پوشش قابل اتکا برای lookup کد ملی معتبر نیازمند رسیدگی پیش از ثبت همان ردیف است. |
| `BR-OCR-016` | `row_classification` فقط `INVALID`، `IN_BATCH_DUPLICATE`، `EXACT_DUPLICATE`، `CONFLICT_UPDATE` یا `NEW` دارد. `INVALID` برای شمارهٔ نامعتبر اولویت دارد. «DUPLICATE_STAGED» برچسب `IN_BATCH_DUPLICATE` است. «UPDATE» برای `CONFLICT_UPDATE` قابل بازبینی و «CONFLICT_EXISTING» همان کلاس با خطای مسدودکنندهٔ هویت است. خطاهای `ERROR/WARNING` از `validation_errors` می‌آیند. هیچ تعارض هویت به ادغام خودکار منجر نمی‌شود. |
| `BR-OCR-017` | worker نتیجه را به Core تحویل می‌دهد. درج idempotent با `ux_staged_contacts_image_row` و نسخهٔ قالب زیر قفل دسته انجام می‌شود. replay همان تصویر یا پیام دیررس پس از ویرایش بازبین، لغو یا شروع commit اثر تازه ندارد. کار صف با publisher confirm و بعد از ثبت پایدار ACK می‌شود. `P-RETRY` و DLQ مصوب فقط برای شکست انتقال/پردازش گذرا هستند. |
| `BR-OCR-018` | `READY_FOR_REVIEW`، ACL دسته، ETag و `review_revision` شرط patch هستند. DTO بخشی از مقادیر مجاز را با `reviewer_edits` اصلاح می‌کند و `approval_decision` یکی از `PENDING/APPROVED/REJECTED` است. تغییر محتوا validator و dedup را دوباره اجرا، revision را زیاد و تصمیم ردیف‌های متأثر را reset می‌کند. تصمیم بی‌ویرایش در همان revision ثبت می‌شود. confidence ماشین حفظ و منبع اصلاح از metadata بازبین مشخص می‌شود. |
| `BR-OCR-019` | مرور کنارهم با `API-OCR-05/06/07`، ACL و `Cache-Control: no-store` انجام می‌شود. Core بایت تصویر را داخلی stream می‌کند و URL مستقیم MinIO یا presigned به مرورگر نمی‌دهد. UI شمارهٔ ردیف، مرجع سلول، مقدار خام، normalized، confidence، خطا و `conflict_diff` مجاز را نشان می‌دهد. کم‌اطمینانی زیر آستانهٔ مؤثر باید با بررسی سلول رفع یا مستند تأیید شود. هیچ `INVALID` یا خطای `ERROR` باز قابل تأیید نیست. |
| `BR-OCR-020` | `API-OCR-09` فقط از `READY_FOR_REVIEW` با ETag، `review_revision`، `Idempotency-Key` و `merge_policy` مجاز است. `commit_key` و `approved_revision` قبل از اجرا claim می‌شوند. Core شماره، شناسهٔ ملی، نسخهٔ تماس و تعاریف سفارشی را در یک تراکنش با قفل‌های مرتب بازسنجی می‌کند. فقط ردیف APPROVED معتبر وارد می‌شود. تعارض تازه همهٔ اثرها را rollback و بازبینی تازه ایجاد می‌کند. تغییر رضایت بازاریابی یا شمارهٔ تماس موجود ممنوع است. |
| `BR-OCR-021` | `SKIP_EXISTING` فقط NEW را درج می‌کند. `FILL_EMPTY_ONLY` فقط مقادیر تهی موجود را پر و `OVERWRITE_WITH_NEW` فقط مقادیر غیرتهی تأییدشده را جایگزین می‌کند. `source_type=IMAGE_OCR` و `source_batch_id` روی تماس واقعاً تغییرکرده ثبت می‌شوند. discard به گذار داخلی مجاز `CANCELLED` زیر همان قفل نیاز دارد و هیچ تماس را ثبت نمی‌کند. `SPEC-03` مسیر عمومی discard و فهرست batch ندارد. |
| `BR-OCR-022` | سیاست `IMMEDIATE_POST_COMMIT_PURGE` برای `DBEAVER_GRID_12COL` موعد اصل و مشتقات را در تراکنش پایانی `COMPLETED`، `CANCELLED` یا `FAILED` برابر زمان نهایی‌شدن تعیین می‌کند. بلافاصله preview بسته و purge اجرا می‌شود. حذف دقیق همهٔ نسخه‌ها، مشتقات، فایل موقت و upload ناتمامِ متعلق به batch و اثبات نبود آن‌ها، شرط `purged_at` است. خرابی MinIO purge را due، غیرقابل preview و قابل retry نگه می‌دارد. هیچ نگهداری برنامه‌ریزی‌شدهٔ بلندمدت برای اصل، کپی، replica یا backup عکس مجاز نیست. [MinIO Object Versioning](https://github.com/minio/minio/blob/master/docs/bucket/versioning/README.md) |

### 2.1. نگاشت چپ‌به‌راست DBEAVER_GRID_12COL

ترتیب ستون‌ها پس از حذف gutter شمارهٔ سطر از چپ به راست است. جایگاه x از تقاطع gridline با header شبکهٔ همان فریم به دست می‌آید و با manifest نسخهٔ قالب سنجیده می‌شود. کدهای صرفاً عددی تا زمانی که معنای عددی محاسباتی ندارند رشته می‌مانند تا صفر آغازین از دست نرود. نام‌های `custom.*` کلیدهای پیشنهادی ثبت در رجیستری موجودند و ستون رابطه‌ای تازه نیستند.

| موقعیت | ستون | قید | مقصد نرمال |
| --- | --- | --- | --- |
| 1 | `NTIONLCD` | حذف کاما، padding چپ برای ۸–۹ رقم، mod-11 و هشدار خرابی | کلید محافظت‌شدهٔ تطبیق `custom.national_code` پس از تأیید رجیستری |
| 2 | `JBCD` | کد عددی عضو کاتالوگ شغلی، ۰ نامشخص | `custom.job_code` |
| 3 | `SEX` | `0/1` | `gender` به `MALE/FEMALE`، نگاشت پیشنهادی |
| 4 | `EDU` | کد عضو فهرست تحصیلات | `custom.education_code` |
| 5 | `MBLNO` | شمارهٔ همراه ایران | `phone_e164` |
| 6 | `PSTCD` | متن AZ، ده رقم یا هشدار اختیاری | `custom.postal_code` |
| 7 | `TEL` | تلفن ثابت، مقدار صفر/کوتاه تهی با هشدار | `custom.landline` |
| 8 | `BTHDT` | جلالی `YYYYMMDD` دقیق | `birth_date` و `birth_year` مشتق‌شده |
| 9 | `BRNCH` | کد عضو مرجع شعبه | `custom.branch_code` |
| 10 | `BTHCTY` | کد شهر تولد عضو مرجع | `custom.birth_city_code` |
| 11 | `TRNSCT` | کد معتبر شهر فعالیت | `city_id` و `province_id` مشتق‌شده |
| 12 | `ACTLV` | سطح عضو کاتالوگ معتبر؛ `1..10` نمونه | `custom.activity_level` |

موبایل معتبر برای ثبت `DBEAVER_GRID_12COL` لازم است. کد ملی در حالت معتبر به تطبیق اضافه می‌شود. هشدار کد ملی به بازبینی می‌رود. سلول اختیاری خالی مقدار `null`/غایب تولید می‌کند و پاک‌کردن ضمنی پروفایل نیست. `first_name` و `last_name` از این فرم تولید نمی‌شوند. برچسب‌های `tags` و `contact_tags` با عملیات مستقل CRM اداره می‌شوند.

### 2.2. چرخهٔ دسته و تصمیم تطبیق

| مرحلهٔ عملیاتی | وضعیت‌های واقعی `ocr_batch_status` | شرط حرکت |
| --- | --- | --- |
| `UPLOADED` | `UPLOADED` | ثبت پایدار اصل و کار استخراج |
| `PROCESSING` | `PREPROCESSING`، `EXTRACTING` | claim معتبر، حداقل یک منبع قابل پردازش و نتیجهٔ معلوم هر منبع |
| `STAGED` | `READY_FOR_REVIEW` | نتیجهٔ همهٔ کارها/خطاها و حداقل یک ردیف قابل بازبینی |
| در حال ثبت | `COMMITTING` | تأیید با `approved_revision`، قفل و `commit_key` |
| `COMMITTED` | `COMPLETED` | commit اتمیک CRM و ثبت purge due |
| `DISCARDED` | `CANCELLED` | لغو مجاز قبل از claim commit، بدون تغییر CRM و با purge due |
| خطای نهایی | `FAILED` | پایان retry و نبود خروجی بازبینی، یا rollback قطعی ثبت و ثبت purge due |

`BR-OCR-210` تا `BR-OCR-219` گذار دقیق را تعیین می‌کنند. `COMMITTING → READY_FOR_REVIEW` برای بازبینی کهنه معتبر است. لغو از `COMMITTING` و بازگشایی حالت نهایی مجاز نیست. `ocr_batches` عنوان مفهومی `import_batches` است. labelهای فرایند در wire یا DB enum تازه نمی‌سازند.

| وضعیت مقایسه | row_classification و اثر |
| --- | --- |
| شماره غیرقابل نرمال‌سازی | `INVALID`، منع تأیید |
| نامزد تکراری همان دسته، بدون هویت متعارض | `IN_BATCH_DUPLICATE`، حداکثر یک ردیف کاربردی قابل تأیید |
| هر دو هویت به یک تماس و مقادیر غیرتهی برابر | `EXACT_DUPLICATE`، صفر تغییر |
| همان تماس و دادهٔ فعال متفاوت یا قابل تکمیل | `CONFLICT_UPDATE` با diff و تصمیم بازبین |
| هویت‌های متقاطع یا چند تطابق | خطای `ERROR`؛ در تعارض هویت `CONFLICT_UPDATE` و توقف، حتی با `OVERWRITE_WITH_NEW` |
| بدون تطابق معتبر و بدون مانع | `NEW` |

### 2.3. مرز purge و بازیابی

SQL و MinIO commit مشترک ندارند. Core درخواست commit را با `202 COMMITTING` می‌پذیرد. تراکنش نهایی، تغییر CRM و `purge_after_at` را با هم ثبت می‌کند. cleanup بلافاصله پس از commit قطعی بدون انتظار برای job دوره‌ای شروع می‌شود. هم‌زمان scanner پایدار با index `ix_import_images_purge` هر due باقی‌مانده پس از crash را claim می‌کند. در discard و خطای نهایی نیز همان الگو با گذارهای پایانی `CANCELLED` یا `FAILED` کار می‌کند. ACL preview در لحظهٔ نهایی‌شدن قطع می‌شود. درخواست در حال جریان باید متوقف شود و cache مرورگر یا واسط تصویر را نگه ندارد.

bucket نسخهٔ جدید `DBEAVER_GRID_12COL` با منع replication/backup عکس و بدون Object Lock مانع حذف راه‌اندازی می‌شود. purge همهٔ object keyهای همان دسته و مشتقات ثبت‌شده را فهرست می‌کند. در bucket دارای versioning حذف با هر version ID انجام می‌شود. delete marker به تنهایی موفقیت نیست. دسترسی به فهرست، صحت احراز نبود نسخه‌ها و نبود مشتقات شرط تأیید است. نبود شیء اثبات‌شده، retry را idempotent می‌کند. پس از اثبات، `object_key` و `object_version_id` تهی، `derived_objects` خالی و `purged_at` ثبت می‌شوند. `purge_error_code` فقط علت پوشیدهٔ retry است. لغو upload موقت یا حذف برش‌های disk متناسب با مالکیت batch کنترل می‌شود.

عدم دسترسی هنگام purge با retry کران‌دار پیگیری می‌شود. اتمام retry خودکار برای همان مرجع تصویر، `purge_error_code` و رخداد dead-letter در `audit_logs` ثبت می‌کند و کار due با هشدار عملیاتی و replay مجاز باقی می‌ماند. صف یا وضعیت wire تازه تعریف نمی‌شود. موفقیت `COMPLETED` فقط ثبت CRM را می‌رساند. ثبت پاک‌شدن عکس از `purged_at` احراز می‌شود. `API-OCR-07` بعد از پاک‌سازی موفق برای عامل مجاز `410 ERR-OCR-005` می‌دهد. برای اشتباه ACL یا مرجع نامعتبر `404 ERR-OCR-004` است. مسیر حذف دیگر هیچ عکس، فایل بازبینی یا preview قابل دریافت باقی نمی‌گذارد. این قاعده برای `DBEAVER_GRID_12COL` رأی جدید سرپرست دربارهٔ پنجرهٔ ۳۰ تا ۹۰ روز `RET-OCR` است. هماهنگ‌سازی متن سراسری در پرسش‌های باز ثبت شده است.

### 2.4. قراردادهای HTTP موجود

| API ID | روش و مسیر | نقش و کنترل | پاسخ |
| --- | --- | --- | --- |
| `API-OCR-01` | [`POST /api/v1/ocr/templates`](03-api-contracts-and-errors.md#post-apiv1ocrtemplates) | `PLATFORM_ADMIN`، `write`، `Idempotency-Key` UUIDv4 | `201 OcrTableTemplate` با ETag |
| `API-OCR-02` | [`GET /api/v1/ocr/templates`](03-api-contracts-and-errors.md#get-apiv1ocrtemplates) | `PLATFORM_ADMIN/CRM_OCR_OPERATOR`، `read`، `cursor/limit/template_key/active_only` | `200 Page<OcrTableTemplate>` |
| `API-OCR-03` | [`PATCH /api/v1/ocr/templates/{template_id}`](03-api-contracts-and-errors.md#patch-apiv1ocrtemplatestemplate_id) | `PLATFORM_ADMIN`، `write`، `If-Match` و `Idempotency-Key` برای نسخه‌سازی | `201 OcrTableTemplate` با ETag |
| `API-OCR-04` | [`POST /api/v1/ocr/batches`](03-api-contracts-and-errors.md#post-apiv1ocrbatches) | `PLATFORM_ADMIN/CRM_OCR_OPERATOR`، `upload`، multipart و `Idempotency-Key` | `202 OcrBatch` با Location |
| `API-OCR-05` | [`GET /api/v1/ocr/batches/{batch_id}`](03-api-contracts-and-errors.md#get-apiv1ocrbatchesbatch_id) | هر دو نقش، ACL دسته و `read` | `200 OcrBatch` با ETag |
| `API-OCR-06` | [`GET /api/v1/ocr/batches/{batch_id}/staged-contacts`](03-api-contracts-and-errors.md#get-apiv1ocrbatchesbatch_idstaged-contacts) | هر دو نقش، ACL بازبین، `read`، `cursor/limit/row_classification/low_confidence_only` | `200 Page<StagedContact>` |
| `API-OCR-07` | [`GET /api/v1/ocr/batches/{batch_id}/images/{source_image_id}`](03-api-contracts-and-errors.md#get-apiv1ocrbatchesbatch_idimagessource_image_id) | هر دو نقش، ACL دسته و تصویر، `read` | `200 OcrImage`، stream و no-store |
| `API-OCR-08` | [`PATCH /api/v1/ocr/batches/{batch_id}/staged-contacts/{staged_row_id}`](03-api-contracts-and-errors.md#patch-apiv1ocrbatchesbatch_idstaged-contactsstaged_row_id) | هر دو نقش، ACL بازبین، `write`، `If-Match`، `review_revision` | `200 StagedReview` با ETag |
| `API-OCR-09` | [`POST /api/v1/ocr/batches/{batch_id}/commit`](03-api-contracts-and-errors.md#post-apiv1ocrbatchesbatch_idcommit) | هر دو نقش، حق ثبت، `write`، `If-Match`، `Idempotency-Key`، `review_revision` و `merge_policy` | `202 OcrBatch` با ETag |

DTO، شکل خطا و قیود هر عملیات از پیوند همان سطر می‌آیند. همهٔ مسیرها خصوصی و مبتنی بر Bearer JWT هستند. محدودیت‌های `upload=6/min`، `read=120/min` و `write=30/min` به‌ازای principal و عملیات‌اند. `cursor` از ACL و فیلتر همان صفحه جدا نمی‌شود. `validation_errors` در staging به معنای خطای فیلد است، خطای HTTP در سطح عملیات از RFC 7807 پیروی می‌کند.

## 3. الزامات کارکردی

### FR-OCR-001 — ورود عکس و ذخیرهٔ خصوصی

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، `ACT-03` و `ACT-01` |
| API و خطا | `API-OCR-04` و lookup `API-OCR-02`. `ERR-OCR-002` قالب نامعتبر و `ERR-OCR-003` اندازه. `ERR-SYS-002` اختلاف fingerprint. |
| داده و قواعد | `ocr_table_templates`، `import_batches`، `import_source_images`، `message_outbox`، `BR-OCR-001` تا `BR-OCR-004`. |
| لبه و خروجی | `202` فقط پس از ثبت پایدار و فایل خصوصی. تکرار بایت در یک دسته یک کار استخراج دارد. |

```gherkin
Feature: Admit photographed numeric forms to private storage

  Scenario: AC-OCR-001 - Happy Path
    Given ACT-03 has upload access and an active DBEAVER_GRID_12COL template
    When one supported JPEG is uploaded with a valid Idempotency-Key
    Then HTTP 202 returns UPLOADED with the private batch Location
    And one private image, its SHA-256 and one outbox reference exist

  Scenario: AC-OCR-002 - Validation/Auth Failure
    Given a multipart request has a file larger than 10 MiB
    When Core applies the upload limits
    Then HTTP 413 returns ERR-OCR-003
    And no committed batch or extraction work is created

  Scenario: AC-OCR-003 - Edge/Concurrency
    Given two concurrent retries use the same template, ordered file bytes and Idempotency-Key
    When the upload scope and fingerprint are resolved
    Then at most one batch and one extraction work item per unique image are committed
    And a valid replay resolves to the same batch without replacing another owner's reference
```

### FR-OCR-002 — dewarp محلی و استخراج سلول عددی

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، Python Worker و `ACT-01` |
| API و خطا | `API-OCR-01` و `API-OCR-03`، `422 ERR-OCR-001` هندسهٔ نامعتبر. خطای عکس بعد از پذیرش به‌صورت فرادادهٔ دستهٔ موجود ثبت می‌شود. |
| داده و قواعد | `ocr_table_templates`، `import_source_images`، `import_batches`، `BR-OCR-004` تا `BR-OCR-010` و `BR-OCR-017`. |
| لبه و خروجی | برازش مرز بیرونی شبکه و header، مهار moiré و banding، حذف gutter و نوارهای UI، حفظ ردیف منتخب و صفر درخواست بیرونی. |

```gherkin
Feature: Dewarp and extract the calibrated DBEAVER_GRID_12COL grid locally

  Scenario: AC-OCR-004 - Happy Path
    Given a phone photo shows 45 visible grid rows numbered 361 through 405 including a selected row
    When the worker rectifies the border and header and segments detected gridlines
    Then the local numeric engine processes 540 data cells including the selected row
    And the worker excludes the row index and toolbar and emits cell regions without internet egress

  Scenario: AC-OCR-005 - Validation/Auth Failure
    Given a proposed DBEAVER_GRID_12COL template has overlapping column intervals
    When ACT-01 submits the template through its private registration operation
    Then HTTP 422 returns ERR-OCR-001
    And no active template version is registered for that geometry

  Scenario: AC-OCR-006 - Edge/Concurrency
    Given the same banded monitor image is redelivered and header alignment cannot be verified
    When each worker evaluates its versioned input
    Then no guessed row or direct CRM write is produced
    And failure is recorded once for that image and version
```

### FR-OCR-003 — اعتبارسنجی staging و تطبیق دو هویت

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، Core و `ACT-03` |
| API و خطا | `API-OCR-06` برای خواندن و `API-OCR-08` برای تصمیم. `ERR-OCR-007` رد تأیید خطای باز. |
| داده و قواعد | `staged_contacts`، `contacts`، `custom_attribute_definitions`، `iran_cities` و `iran_provinces`. `BR-OCR-010` تا `BR-OCR-017`. |
| لبه و خروجی | confidence هر سلول، اعتبار قطعی و طبقهٔ مصوب مستقل‌اند. تطبیق شمارهٔ ملی و موبایل متعارض، حتی با merge policy جایگزینی، مانع ثبت است. |

```gherkin
Feature: Validate and classify staged numeric contacts

  Scenario: AC-OCR-007 - Happy Path
    Given the approved numeric fixture has a valid checksum and no matching national code or mobile
    When Core normalizes its digits and reads a valid Jalali BTHDT value of 13700521
    Then the staged row is NEW with birth_date 1991-08-12 and birth_year 1991
    And no master contact is changed before review and commit

  Scenario: AC-OCR-008 - Validation/Auth Failure
    Given a staged row has an incomplete eight-digit mobile and a blocking ERROR
    When the reviewer tries to set approval_decision APPROVED
    Then HTTP 422 returns ERR-OCR-007
    And the error stays on the staged mobile field without echoing the raw value

  Scenario: AC-OCR-009 - Edge/Concurrency
    Given two rows normalize to the same valid mobile and the same national code
    When the rows reach Core in reverse extraction order
    Then duplicate precedence uses the stable image and row order
    And no batch can commit more than one selected row for that identity

  Scenario: AC-OCR-010 - Edge/Concurrency cross-identity conflict
    Given a staged national code belongs to one master contact and its mobile belongs to another
    When Core validates the staged row
    Then the review carries a blocking identity conflict as CONFLICT_UPDATE
    And no merge policy can silently combine the contacts
```

### FR-OCR-004 — دریافت دسته، هشدارها و پیش‌نمایش خصوصی

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، `ACT-03` و `ACT-01` دارای ACL |
| API و خطا | `API-OCR-05/06/07`. `ERR-OCR-004` برای مرجع یا ACL و `ERR-OCR-005` برای تصویر پاک‌شده. |
| داده و قواعد | `import_batches`، `import_source_images` و `staged_contacts`. `BR-OCR-002`، `BR-OCR-010`، `BR-OCR-019` و `BR-OCR-022`. |
| لبه و خروجی | جزئیات دسته شمار، revision و هشدار تکرار را می‌دهد. high-risk flag از ردیف و خطا می‌آید. پروندهٔ تصویری مستقیم MinIO در API نیست. |

```gherkin
Feature: Read a staged batch and its protected review material

  Scenario: AC-OCR-011 - Happy Path
    Given the batch is READY_FOR_REVIEW and the operator is the authorized reviewer
    When the operator reads the batch, staged rows and source preview
    Then the batch returns current ETag, counts and duplicate image warnings
    And staged confidence and field errors are visible with a no-store internal preview

  Scenario: AC-OCR-012 - Validation/Auth Failure
    Given an authenticated operator lacks this batch ACL
    When the operator requests its details or image
    Then HTTP 404 returns ERR-OCR-004
    And no private object key or cross-batch identifier is disclosed

  Scenario: AC-OCR-013 - Edge/Concurrency
    Given an authorized reviewer requests a fresh preview after the source has been permanently purged
    When Core reads the verified purged_at result
    Then HTTP 410 returns ERR-OCR-005
    And the batch keeps its permitted non-image provenance
```

### FR-OCR-005 — بازبینی کنارهم و اصلاح جزئی ردیف

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، `ACT-03` و `ACT-01` دارای ACL |
| API و خطا | `API-OCR-06/07/08`. `ERR-OCR-006` وضعیت/revision، `ERR-OCR-007` تصمیم نامعتبر، `ERR-SYS-004` ETag منقضی. |
| داده و قواعد | `staged_contacts`، `import_batches`، `import_source_images`. `BR-OCR-010`، `BR-OCR-016` تا `BR-OCR-019`. |
| لبه و خروجی | اصلاح، دادهٔ خام را نگه می‌دارد، revalidation را در staging انجام می‌دهد و می‌تواند approval قبلی را باطل کند. |

```gherkin
Feature: Correct staged contacts with explicit human review

  Scenario: AC-OCR-014 - Happy Path
    Given a reviewer sees a low-confidence SEX cell and the original image side by side
    When the reviewer corrects the mapped gender and approves the valid row with the current ETag
    Then HTTP 200 returns StagedReview with the updated revision and decision
    And the original raw extraction and machine confidence remain reviewable

  Scenario: AC-OCR-015 - Validation/Auth Failure
    Given the target batch is no longer READY_FOR_REVIEW
    When an authorized reviewer patches a staged row with the latest ETag
    Then HTTP 409 returns ERR-OCR-006
    And no review decision or master contact changes

  Scenario: AC-OCR-016 - Edge/Concurrency
    Given two reviewers hold the same ETag for the same revision
    When one review edit commits before the second request
    Then the stale request returns HTTP 412 and ERR-SYS-004
    And the newer decision and raw evidence stay consistent

  Scenario: AC-OCR-017 - Edge/Concurrency late extractor result
    Given a valid extraction result is retried after a human patch
    When Core receives the same source row identity
    Then the existing reviewed row is retained
    And its reviewer edits and decision are not overwritten
```

### FR-OCR-006 — ثبت اتمیک، انصراف و پاک‌سازی آنی

| جنبه | قرارداد |
| --- | --- |
| اولویت و Actor | `P0`، `ACT-03` مجاز، `ACT-01` و سرویس purge |
| API و خطا | `API-OCR-09` و `API-OCR-07`. `ERR-OCR-006` برای رقابت یا وضعیت، `ERR-OCR-007` برای ردیف نامعتبر و `ERR-OCR-005` بعد از purge تأییدشده. discard عملیات دامنهٔ داخلی است. |
| داده و قواعد | `import_batches`، `staged_contacts`، `contacts`، `import_source_images` و `audit_logs`. `BR-OCR-020` تا `BR-OCR-022` و `BR-OCR-230`. |
| لبه و خروجی | `202` به معنای شروع عملیات است. پس از نهایی‌شدن، دسترسی عکس قطع و حذف نسخه‌ها فوراً آغاز می‌شود. خطای حذف به rollback تماس یا ادعای پاک‌سازی منجر نمی‌شود. |

```gherkin
Feature: Finalize reviewed contacts and immediately purge source photos

  Scenario: AC-OCR-018 - Happy Path
    Given a reviewed DBEAVER_GRID_12COL revision has an approved valid row and private source versions
    When the commit request supplies the current ETag, Idempotency-Key and FILL_EMPTY_ONLY
    Then HTTP 202 returns COMMITTING and Core later commits the approved changes atomically
    And all source versions are immediately scheduled for deletion at finalization and purged_at requires verified absence

  Scenario: AC-OCR-019 - Validation/Auth Failure
    Given a selected row still has a blocking identity conflict
    When the operator requests batch commit
    Then HTTP 422 returns ERR-OCR-007
    And neither the contact data nor the reviewable source image is destroyed

  Scenario: AC-OCR-020 - Edge/Concurrency
    Given a reviewer approves a profile version that changes before the merge worker acquires its lock
    When the worker attempts commit
    Then the whole merge rolls back to READY_FOR_REVIEW with approval invalidated
    And the image is retained for renewed review

  Scenario: AC-OCR-021 - Edge/Concurrency discard and purge retry
    Given an authorized internal discard wins the batch lock and MinIO is temporarily unavailable
    When a retry worker later reaches every stored object version
    Then the batch stays CANCELLED with no master contact changes and no preview access
    And purged_at is set once after all original and derived versions are verified absent
```

## 4. نمونه‌های مرجع

نمونه‌های HTTP زیر قرارداد موجود `SPEC-03` را بدون تغییر نشان می‌دهند. نمونهٔ staging مرجع wire است و شکل عمومی آن مختص `DBEAVER_GRID_12COL` نیست. fixture داخلی شبکه فقط دادهٔ ساختگی دارد. معیار کیفیت تصویر و هندسهٔ monitor با عکس مجاز در محیط خصوصی آزموده می‌شوند.

### 4.1. بارگذاری multipart و رسید اولیهٔ API-OCR-04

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

### 4.2. جزئیات دسته و صفحهٔ staging در API-OCR-05 و API-OCR-06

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

### 4.3. اصلاح ردیف در API-OCR-08

```json
{
  "review_revision": 1,
  "reviewer_edits": {
    "first_name": "نگار"
  },
  "approval_decision": "APPROVED"
}
```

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

### 4.4. درخواست و رسید commit در API-OCR-09

```json
{
  "review_revision": 2,
  "merge_policy": "FILL_EMPTY_ONLY"
}
```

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

### 4.5. نمونهٔ عددی DBEAVER_GRID_12COL در همان شکل StagedContact

مختصات نمونه ساختگی است و به کالیبراسیون تصویر مرجع تعلق ندارد. ده‌رقم صفر نمونهٔ عمداً مردود است. هشدار checksum برای بازبینی است و مقدار مردود به پروفایل اصلی وارد نمی‌شود.

```json
{
  "staged_contact_id": "0193a7b0-1000-7000-8000-000000000014",
  "batch_id": "0193a7b0-1000-7000-8000-000000000013",
  "source_image_id": "0193a7b0-1000-7000-8000-000000000012",
  "source_row_index": 0,
  "image_preview_ref": "/api/v1/ocr/batches/0193a7b0-1000-7000-8000-000000000013/images/0193a7b0-1000-7000-8000-000000000012",
  "source_regions": {
    "MBLNO": {
      "x": 700,
      "y": 120,
      "width": 280,
      "height": 30
    },
    "NTIONLCD": {
      "x": 10,
      "y": 120,
      "width": 100,
      "height": 30
    }
  },
  "raw_extracted_payload": {
    "schema_version": 1,
    "raw_phone": "۰۹۱۲۰۰۰۱۲۳۴",
    "raw_gender": "۱",
    "raw_age_or_birth": "۱۳۷۰۰۵۲۱",
    "raw_extra_attributes": {
      "NTIONLCD": "۰۰۰۰۰۰۰۰۰۰"
    }
  },
  "normalized": {
    "phone_e164": "+989120001234",
    "first_name": null,
    "last_name": null,
    "gender": "FEMALE",
    "birth_date": "1991-08-12",
    "birth_year": 1991,
    "age_recorded_at": null,
    "province_id": null,
    "city_id": null,
    "custom_attributes": {}
  },
  "field_confidence": {
    "phone_e164": 0.98,
    "gender": 0.96,
    "birth_date": 0.94,
    "custom.national_code": 0.73
  },
  "row_classification": "CONFLICT_UPDATE",
  "validation_errors": [
    {
      "field": "custom.national_code",
      "code": "NATIONAL_CODE_CHECKSUM",
      "severity": "WARNING"
    }
  ],
  "matched_contact_id": "0193a7b0-1000-7000-8000-000000000002",
  "matched_contact_version": 1,
  "conflict_diff": [
    {
      "field": "gender",
      "current_value": null,
      "staged_value": "FEMALE"
    }
  ],
  "reviewer_edits": {},
  "approval_decision": "PENDING",
  "reviewed_revision": null,
  "reviewed_by": null,
  "reviewed_at": null
}
```

### 4.6. fixtureهای نرمال‌سازی شبکه

این نمونه‌ها فقط برای آزمون parser هستند. ردیف `MBLNO` ناقص هیچ مخاطب قابل commit ایجاد نمی‌کند.

```json
{
  "birth_dates": [
    {"display": "۱۳۷۰۰۵۲۱", "jalali": "13700521", "birth_date": "1991-08-12", "birth_year": 1991},
    {"display": "13,600,101", "jalali": "13600101", "birth_date": "1981-03-21", "birth_year": 1981}
  ],
  "national_codes": [
    {"display": "10,000,004", "normalized": "0010000004", "checksum_valid": false}
  ],
  "mobile_numbers": [
    {"display": "90,000,006", "normalized": null},
    {"display": "۹,۱۲۰,۰۰۱,۲۳۴", "normalized": "+989120001234"},
    {"display": "۹٬۱۲۰٬۰۰۱٬۲۳۴", "normalized": null}
  ]
}
```

کاما در whitelist فقط `U+002C` است. جداکنندهٔ دیگر نیاز به بازبینی یا اصلاح دارد و به‌طور ضمنی جایگزین نمی‌شود.

## 5. نمودارهای توالی

### 5.1. بارگذاری و استخراج محلی

```mermaid
sequenceDiagram
    participant operator as CRM OCR operator
    participant core as Private Core API
    participant minio as Private MinIO
    participant db as PostgreSQL and outbox
    participant q as RabbitMQ ocr.extract
    participant worker as Isolated Python worker
    operator->>core: Upload multipart with template and Idempotency-Key
    core->>core: Validate MIME, bytes, layout version and hashes
    core->>minio: Put private original by stable image reference
    core->>db: Commit batch, image metadata and extraction work
    core-->>operator: 202 OcrBatch UPLOADED
    db-->>q: Relay reference with publisher confirm
    q->>worker: Deliver image and template reference
    worker->>minio: Read the authorized image
    worker->>worker: Orient image, suppress moire and rectify grid borders and header
    worker->>worker: Segment gridlines, preserve selected row and recognize digits and commas
    worker->>core: Submit row, cell and confidence evidence
    core->>db: Commit staging outcome under image row identity
    worker-->>q: ACK after durable outcome
```

### 5.2. تطبیق و اصلاح ردیف در staging

```mermaid
sequenceDiagram
    participant worker as OCR worker
    participant core as Staging service
    participant db as Staging and CRM readers
    participant reviewer as Authorized reviewer
    worker->>core: Submit numeric extraction and source regions
    core->>core: Strip commas, normalize digits and validate mobile, checksum and Jalali date
    core->>db: Compare batch and master mobile and national identities
    core->>db: Store private staged rows and validation evidence
    reviewer->>core: GET batch, staged rows and authenticated preview
    core-->>reviewer: Revision, cells, confidence and conflict diff
    reviewer->>core: PATCH reviewed row with If-Match and review_revision
    alt Valid current edit and decision
        core->>db: Revalidate and commit staging revision only
        core-->>reviewer: 200 StagedReview and current ETag
    else Stale or still invalid
        core-->>reviewer: Problem response without a master write
    end
```

### 5.3. نهایی‌سازی و حذف اصل و نسخه‌ها

```mermaid
sequenceDiagram
    participant operator as Authorized operator
    participant core as OCR finalization service
    participant db as PostgreSQL contacts and purge metadata
    participant purge as Dedicated purge worker
    participant minio as Private MinIO
    alt Commit reviewed revision
        operator->>core: POST commit with revision, merge policy and Idempotency-Key
        core->>db: Reserve COMMITTING for the current review
        core-->>operator: 202 OcrBatch COMMITTING
        core->>db: Revalidate and commit CRM changes and purge due atomically
    else Authorized internal discard
        operator->>core: Request internal discard
        core->>db: Commit CANCELLED and purge due without CRM writes
    else Terminal FAILED batch
        core->>db: Commit FAILED and purge due without CRM writes
    end
    db-->>purge: Claim overdue or newly due images after terminal commit
    purge->>minio: Delete all registered versions and derived image objects
    alt Verified absence
        purge->>db: Record purged_at and clear object references
    else Deletion unconfirmed
        purge->>db: Record safe purge error and retry due
    end
```

## 6. ماتریس ردیابی

| FR | قواعد اصلی | API | خطاهای مرتبط | AC |
| --- | --- | --- | --- | --- |
| `FR-OCR-001` | `BR-OCR-001` تا `BR-OCR-004` | `API-OCR-02`، `API-OCR-04` | `ERR-OCR-002`، `ERR-OCR-003`، `ERR-SYS-002` | `AC-OCR-001` تا `AC-OCR-003` |
| `FR-OCR-002` | `BR-OCR-004` تا `BR-OCR-010`، `BR-OCR-017` | `API-OCR-01`، `API-OCR-03`، `ocr.extract` | `ERR-OCR-001` | `AC-OCR-004` تا `AC-OCR-006` |
| `FR-OCR-003` | `BR-OCR-010` تا `BR-OCR-017` | `API-OCR-06`، `API-OCR-08` | `ERR-OCR-007` | `AC-OCR-007` تا `AC-OCR-010` |
| `FR-OCR-004` | `BR-OCR-002`، `BR-OCR-010`، `BR-OCR-019`، `BR-OCR-022` | `API-OCR-05`، `API-OCR-06`، `API-OCR-07` | `ERR-OCR-004`، `ERR-OCR-005` | `AC-OCR-011` تا `AC-OCR-013` |
| `FR-OCR-005` | `BR-OCR-010`، `BR-OCR-016` تا `BR-OCR-019` | `API-OCR-06`، `API-OCR-07`، `API-OCR-08` | `ERR-OCR-006`، `ERR-OCR-007`، `ERR-SYS-004` | `AC-OCR-014` تا `AC-OCR-017` |
| `FR-OCR-006` | `BR-OCR-020` تا `BR-OCR-022`، `BR-OCR-230` | `API-OCR-07`، `API-OCR-09` و discard داخلی | `ERR-OCR-005`، `ERR-OCR-006`، `ERR-OCR-007` | `AC-OCR-018` تا `AC-OCR-021` |

## 7. فرض‌ها و هماهنگی قراردادی معوق

| ID | موضوع |
| --- | --- |
| `OCR-ASM-01` | [ASSUMPTION - Pending Supervisor Confirmation] آستانهٔ بازبینی `0.85` از `API-OCR-06` و سقف decode پیشنهادی `24 MP` است. شدت فیلتر moiré، آستانهٔ خطوط، کیفیت بازتاب و نسبت اطمینان header باید با عکس‌های مجاز از مانیتور در محیط خصوصی سنجیده شوند. عکس نمونه در این workspace بررسی نشده است. |
| `OCR-ASM-02` | [ASSUMPTION - Pending Supervisor Confirmation] شروع purge در مسیر مستقیم پس از نهایی‌شدن است. هدف پیشنهادی آزمون در MinIO سالم تکمیل purge حداکثر `60 s` پس از نهایی‌شدن و پایش فوری باقی‌ماندهٔ due است. قطعی، شکست و بازیابی باید با آزمون حذف همهٔ نسخه‌ها و بازیابی backup سنجیده شوند. |
| `OCR-OQ-01` | تأیید نگاشت `SEX: 0→MALE, 1→FEMALE` و مراجع `BTHCTY/TRNSCT/JBCD/EDU` با مالک داده لازم است. در نبود نگاشت جنسیت یا کد قطعی، فیلد به‌صورت unresolved برای بازبینی می‌ماند و با دادهٔ حدسی پر نمی‌شود. `custom.national_code` فقط طبق رجیستری، ACL و پوشش یکتایی مصوب master فعال می‌شود. |
| `OCR-OQ-02` | سیاست `IMMEDIATE_POST_COMMIT_PURGE` برای وضعیت‌های پایانی `COMPLETED`، `CANCELLED` و `FAILED` در `RET-OCR` و `ADR-007` همسو شده است؛ تنظیمات بدون backup عکس در محیط هدف در چک‌پوینت استقرار تأیید می‌شود. |
| `OCR-OQ-03` | `SPEC-03` مسیر فهرست batch و discard یا مسیر `/rows/{row_id}` ندارد. قرارداد موجود از `/staged-contacts/{staged_row_id}` استفاده می‌کند. انتشار فهرست و فرمان discard برای اپراتور به API مستقل نیاز دارد. پرچم موفقیت purge در DTO کنونی نیست و رسید داخلی از `purged_at` خوانده می‌شود. |
| `OCR-OQ-04` | پروفایل عددی ستون‌ها در manifest داخلی bind می‌شود. نمایش اختصاصی آن در DTO یا افزودن profile enum نیازمند تغییر قرارداد است. آزمون `ADR-006-R1` نرخ انطباق شماره را روی دو مجموعهٔ مستقلِ حداقل ۵۰۰ سلول با آستانهٔ ۹۸٪ بررسی می‌کند. |
| `OCR-OQ-05` | `CHORE-SPEC-SYNC` نحوهٔ پذیرش MIME `image/heic` و `image/heif` در `SPEC-03`، preview مشتق JPG/PNG، انتقال wording جدول چاپی از `API-OCR-00/ADR-006` به شبکهٔ مانیتور، و خط مبنای ظرفیت تا ۸۰ ردیف را همسو می‌کند. قبل از آن JPEG/PNG مسیر HTTP فعال این پروفایل است. |
