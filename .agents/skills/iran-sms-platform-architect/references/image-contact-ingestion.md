# Image-to-Contact Ingestion Pipeline (OCR and Vision Extraction)

Domain and engineering blueprint for extracting contact lists and profile attributes from images (photos of paper forms, handwritten registers, business cards, screenshots) and safely importing them into the master contacts database.

## 1. Core Design Principle: Staging-First, Human-in-the-Loop

OCR and Vision-LLM extraction on real-world Persian images (especially handwritten forms, mixed Persian/English numerals, skewed photos, or low-light captures) is probabilistic, never 100% deterministic.

- **Rule:** Never write extracted records directly into the production `contacts` table.
- Every image upload must create an immutable `import_batch` and populate `staged_contacts` rows that pass through deterministic validation, deduplication, and explicit operator review before committing.

## 2. Six-Stage Ingestion Pipeline

### Stage 1: Upload and Deduplication Guard

- Accept single or multi-image uploads (JPEG, PNG, WebP, HEIC, or PDF pages rendered to images) with file size and count caps.
- Compute SHA-256 hash of each uploaded file and flag if the exact image was already uploaded in a previous batch to prevent duplicate effort.
- Store original image in private object storage linked to `import_batch_id` and `source_image_id` so reviewers can verify rows side-by-side.

### Stage 2: Image Preprocessing

- Auto-orient using EXIF metadata, deskew rotated scans, normalize contrast/brightness, and split multi-page documents into individual page jobs.
- Reject unreadable or ultra-low-resolution images early with actionable feedback to the operator.

### Stage 3: Structured Extraction (OCR / Vision Adapter)

Abstract extraction behind an `OcrExtractorPort` interface (allowing ADR selection between Vision-LLMs, Persian OCR engines, or hybrid OCR + LLM structuring):

- Prompt/configure the extractor to emit strict structured JSON matching core fields plus any active custom attribute keys:
  - `raw_phone`, `raw_first_name`, `raw_last_name`, `raw_gender`, `raw_age_or_birth`, `raw_city`, `raw_extra_attributes`
  - `field_confidence` (0.0 to 1.0 per extracted field)
  - `source_row_index` or bounding region reference (when available)
- Preserve `raw_extracted_payload` verbatim alongside normalized values for audit and debugging.

### Stage 4: Deterministic Normalization and Validation

Run deterministic code (never trust the LLM alone for validation) on every extracted row:

1. **Phone Normalization:** Convert Persian/Arabic digits to ASCII, strip non-digits, normalize to `+989XXXXXXXXX`, and validate `^\+989[0-9]{9}$`.
2. **Persian Text Normalization:** Unify Arabic `ي` (`\u064a`) and `ك` (`\u0643`) to standard Persian `ی` (`\u06cc`) and `ک` (`\u06a9`), trim whitespace, collapse repeated spaces.
3. **City/Province Mapping:** Fuzzy-match extracted city/province names against the canonical Iranian city reference table; flag unmatched values for review.
4. **Age/Birth Handling:** If an age (e.g., `32`) is extracted, compute estimated `birth_year` using current Jalali/Gregorian year and store `age_recorded_at`; if a Jalali birth date (e.g., `1374/05/12`) is extracted, convert deterministically to Gregorian `birth_date`.
5. **Anomaly Flagging:** Flag missing/invalid phones, landlines (`021...`), suspiciously short/long numbers (e.g., 10 instead of 11 local digits), or low-confidence fields (`confidence < threshold`, default `0.85`).

### Stage 5: Deduplication and Conflict Classification

Evaluate each staged row against BOTH (a) other rows in the same batch and (b) existing production `contacts` by `phone_e164`:

- `NEW`: Valid phone not found in production or earlier in batch.
- `IN_BATCH_DUPLICATE`: Same phone appears multiple times in the uploaded images.
- `EXACT_DUPLICATE`: Phone exists in production and all extracted non-empty fields match.
- `CONFLICT_UPDATE`: Phone exists in production, but extracted name, city, or custom attributes differ or fill missing fields.
- `INVALID`: Phone failed deterministic validation and requires manual correction before import.

### Stage 6: Human Review, Merge Policy, and Atomic Commit

Provide an operator review workflow before writing to `contacts`:

- Show source image alongside extracted rows, highlighting `INVALID`, `CONFLICT_UPDATE`, and low-confidence fields.
- Allow inline editing, bulk row exclusion, and selection of a deterministic merge policy for existing contacts:
  - `SKIP_EXISTING` (import only `NEW` rows)
  - `FILL_EMPTY_ONLY` (keep existing non-null fields, populate only blank profile attributes)
  - `OVERWRITE_WITH_NEW` (replace conflicting attributes with newly verified values)
- Execute the approved commit atomically (or in idempotent chunks tied to `import_batch_id`), tagging every created/updated contact with `source_type = 'IMAGE_OCR'` and `source_batch_id`.
- Define a configurable image retention policy (e.g., auto-purge raw contact photos after 30 to 90 days post-commit) to minimize sensitive PII image storage.

## 3. Ingestion Batch State Machine

`UPLOADED -> PREPROCESSING -> EXTRACTING -> READY_FOR_REVIEW -> COMMITTING -> COMPLETED | FAILED | CANCELLED`

## 4. Common Persian OCR Failure Modes

- **Digit Confusion:** Persian `۴`/`۶`, `۵`/`۰`, and `۲`/`۳` are frequently misread in handwritten lists. Always run strict 11-digit (`09...`) length checks and highlight low-confidence phone digits in the review UI.
- **Right-to-Left (RTL) Column Reversal:** Generic OCR tools sometimes read Persian tables left-to-right, swapping first names with cities or reversing digit order in phone numbers. Vision-based layout-aware extraction plus regex prefix validation (`09`) catches reversed numbers immediately.
- **Jalali vs. Gregorian Dates:** Iranian paper forms almost always use Jalali (Shamsi) dates (e.g., `1370/02/15` or `70/2/15`). Explicitly detect two-digit and four-digit Jalali years and convert cleanly rather than rejecting them as invalid Gregorian dates.
