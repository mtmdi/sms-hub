# Multi-stage zero-egress container image for ocr-worker on SMS-hub (192.168.1.28).
# All OS libraries, Tesseract Persian/English traineddata, and Python wheels are
# pre-baked at build time so runtime runs inside ocr_isolated (egress = DENY ALL).

FROM python:3.12-slim-bookworm AS builder

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    PIP_NO_CACHE_DIR=1

RUN apt-get update && apt-get install -y --no-install-recommends \
    build-essential \
    libgl1 \
    libglib2.0-0 \
    libheif1 \
    tesseract-ocr \
    tesseract-ocr-eng \
    tesseract-ocr-fas \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /build
COPY pyproject.toml ./
COPY src ./src

RUN python -m venv /opt/venv \
    && /opt/venv/bin/pip install --upgrade pip \
    && /opt/venv/bin/pip install .

FROM python:3.12-slim-bookworm AS runtime

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    PATH="/opt/venv/bin:$PATH" \
    TZ="Asia/Tehran"

RUN apt-get update && apt-get install -y --no-install-recommends \
    libgl1 \
    libglib2.0-0 \
    libheif1 \
    tesseract-ocr \
    tesseract-ocr-eng \
    tesseract-ocr-fas \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --system --gid 10001 ocruser \
    && useradd --system --uid 10001 --gid ocruser --home-dir /app --shell /usr/sbin/nologin ocruser

COPY --from=builder /opt/venv /opt/venv
WORKDIR /app
COPY src ./src

USER ocruser

ENTRYPOINT ["python", "-m", "ocr_worker.main"]
