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

    return OcrWorkerConfig(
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
