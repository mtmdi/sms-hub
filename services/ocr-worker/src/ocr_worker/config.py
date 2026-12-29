"""Configuration loader enforcing zero-DB isolation for ocr-worker."""

from __future__ import annotations

import os
from dataclasses import dataclass
from typing import Mapping


class IsolationViolationError(ValueError):
    """Raised when forbidden database credentials enter the ocr_isolated runtime."""


@dataclass(frozen=True)
class OcrWorkerConfig:
    """Immutable runtime settings for ocr-worker."""

    service_name: str = "ocr-worker"
    plane: str = "ocr-isolated"
    extractor_profile: str = "DBEAVER_GRID_12COL"
    rabbitmq_url: str = "amqp://rabbitmq:5672/ocr.extract"
    queue_name: str = "ocr.extract"
    minio_endpoint: str = "minio:9000"
    minio_bucket: str = "ocr-transient"
    minio_access_key: str = ""
    minio_secret_key: str = ""
    retention_policy: str = "IMMEDIATE_POST_COMMIT_PURGE"
    backend: str = "tesseract"
    vlm_base_url: str = "http://vlm-bridge:11434/v1"
    vlm_model: str = "qwen2.5vl:7b"
    timeout: int = 180
    bands: int = 6
    vlm_frequency_penalty: float = 0.15
    max_width: int = 1600
    overlap: float = 0.15
    max_tokens: int = 4096
    timezone: str = "Asia/Tehran"


FORBIDDEN_DB_ENV_VARS = ("PGHOST", "PGDATABASE", "PGUSER", "PGPASSWORD", "DATABASE_URL")


def load_config(environ: Mapping[str, str] | None = None) -> OcrWorkerConfig:
    """Load configuration from environ and verify zero-DB isolation invariants."""
    env = os.environ if environ is None else environ

    for forbidden in env:
        if forbidden not in FORBIDDEN_DB_ENV_VARS and not forbidden.startswith("SMSHUB_" + "DB_"):
            continue
        if str(env.get(forbidden, "")).strip():
            raise IsolationViolationError(
                f"ocr-worker runs in ocr_isolated and must not receive DB env var {forbidden}"
            )

    profile = env.get("OCR_EXTRACTOR_PROFILE", "DBEAVER_GRID_12COL").strip() or "DBEAVER_GRID_12COL"
    if profile != "DBEAVER_GRID_12COL":
        raise ValueError(f"unsupported OCR_EXTRACTOR_PROFILE: {profile}")

    backend = env.get("OCR_EXTRACTOR_BACKEND", "tesseract")
    if backend not in ("tesseract", "local_vlm"):
        raise ValueError("unsupported OCR backend")
    url = env.get("OCR_VLM_BASE_URL", OcrWorkerConfig.vlm_base_url)
    if backend == "local_vlm":
        url = validate_local_vlm_url(url)
    config = OcrWorkerConfig(
        backend=backend, vlm_base_url=url,
        vlm_model=env.get("OCR_VLM_MODEL", "qwen2.5vl:7b"),
        timeout=int(env.get("OCR_VLM_TIMEOUT_SECONDS", "180")),
        bands=int(env.get("OCR_VLM_BAND_COUNT", "6")),
        vlm_frequency_penalty=float(env.get("OCR_VLM_FREQUENCY_PENALTY", "0.15")),
        max_width=int(env.get("OCR_VLM_MAX_WIDTH", "1600")),
        overlap=float(env.get("OCR_VLM_BAND_OVERLAP_RATIO", "0.15")),
        max_tokens=int(env.get("OCR_VLM_MAX_TOKENS", "4096")),
        extractor_profile=profile,
        rabbitmq_url=env.get("RABBITMQ_OCR_URL", "amqp://rabbitmq:5672/ocr.extract").strip()
        or "amqp://rabbitmq:5672/ocr.extract",
        queue_name=env.get("OCR_QUEUE_NAME", "ocr.extract").strip() or "ocr.extract",
        minio_endpoint=env.get("MINIO_ENDPOINT", "minio:9000").strip() or "minio:9000",
        minio_bucket=env.get("MINIO_BUCKET", "ocr-transient").strip() or "ocr-transient",
        minio_access_key=env.get("MINIO_ROOT_USER", "").strip(),
        minio_secret_key=env.get("MINIO_ROOT_PASSWORD", "").strip(),
        timezone=env.get("TZ", "Asia/Tehran").strip() or "Asia/Tehran",
    )


    if not (1 <= config.bands <= 12 and 0 <= config.overlap <= .4
            and 0 <= config.vlm_frequency_penalty <= 2
            and 640 <= config.max_width <= 4096 and 1 <= config.timeout <= 300 and 128 <= config.max_tokens <= 32768
            and config.vlm_model.strip()):
        raise ValueError("invalid VLM limits")
    return config


def validate_local_vlm_url(url: str) -> str:
    import ipaddress
    import re
    from urllib.parse import urlsplit

    if not url.isascii() or any(ord(c) <= 32 or ord(c) == 127 for c in url):
        raise ValueError("invalid local VLM URL")
    u = urlsplit(url)
    host = u.hostname or ""
    if (u.scheme not in ("http", "https") or not host or u.username is not None
            or u.query or u.fragment or u.port == 0 or u.path.rstrip("/") not in ("", "/v1")
            or "%" in host or "\\" in url or u.netloc.endswith(":")):
        raise ValueError("invalid local VLM endpoint")
    try:
        ip = ipaddress.ip_address(host)
    except ValueError:
        if host != "host.docker.internal" and not re.fullmatch(
                r"[a-z](?:[a-z0-9-]{0,61}[a-z0-9])?", host):
            raise ValueError("public VLM hostname forbidden") from None
    else:
        if ip not in (ipaddress.ip_address("::1"), ipaddress.ip_address("127.0.0.1")) and not any(
                ip in ipaddress.ip_network(net) for net in ("10.0.0.0/8","172.16.0.0/12","192.168.0.0/16")):
            raise ValueError("non-local VLM address forbidden")
    return url.rstrip("/") + ("" if u.path.rstrip("/") else "/v1")
