"""Zero-egress Python OCR worker entrypoint with SPEC-05 zero-PII JSON logging."""

from __future__ import annotations

import json
import re
import signal
import sys
import threading
from datetime import datetime, timezone
from typing import Any, TextIO

from ocr_worker.config import load_config

_IRAN_E164_RE = re.compile(r"\+989\d{5}(\d{4})")
_IRAN_LOCAL_RE = re.compile(r"\b09\d{5}(\d{4})\b")
_SENSITIVE_KEY_TOKENS = (
    "password",
    "secret",
    "token",
    "access_key",
    "secret_key",
    "authorization",
    "raw_phone",
    "phone",
    "mobile",
    "full_name",
    "raw_text",
)


def mask_pii(text: str) -> str:
    """Mask Iranian mobile phone patterns in free-form strings."""
    masked = _IRAN_E164_RE.sub(r"+989***\1", text)
    return _IRAN_LOCAL_RE.sub(r"09***\1", masked)


def sanitize_log_fields(fields: dict[str, Any]) -> dict[str, Any]:
    """Redact credential and PII attributes recursively before JSON emission."""
    cleaned: dict[str, Any] = {}
    for key, value in fields.items():
        lower_key = key.lower()
        if any(token in lower_key for token in _SENSITIVE_KEY_TOKENS):
            cleaned[key] = "[REDACTED]"
        elif isinstance(value, str):
            cleaned[key] = mask_pii(value)
        elif isinstance(value, dict):
            cleaned[key] = sanitize_log_fields(value)
        else:
            cleaned[key] = value
    return cleaned


def emit_json_log(
    level: str,
    message: str,
    *,
    service: str = "ocr-worker",
    plane: str = "ocr-isolated",
    trace_id: str = "",
    request_id: str = "",
    actor_id: str = "",
    error_code: str = "",
    stream: TextIO | None = None,
    **extra: Any,
) -> str:
    """Format and emit one SPEC-05 structured JSON log line."""
    record: dict[str, Any] = {
        "timestamp": datetime.now(timezone.utc).isoformat(),
        "level": level.lower(),
        "service": service,
        "plane": plane,
        "trace_id": trace_id,
        "request_id": request_id,
        "actor_id": actor_id,
        "error_code": error_code,
        "msg": mask_pii(message),
    }
    record.update(sanitize_log_fields(extra))
    line = json.dumps(record, ensure_ascii=False)
    target = sys.stdout if stream is None else stream
    target.write(line + "\n")
    target.flush()
    return line


def main() -> int:
    """Bootstrap ocr-worker inside ocr_isolated and wait for shutdown signal."""
    cfg = load_config()
    stop_event = threading.Event()

    def _handle_signal(_signum: int, _frame: Any) -> None:
        stop_event.set()

    signal.signal(signal.SIGINT, _handle_signal)
    signal.signal(signal.SIGTERM, _handle_signal)

    emit_json_log(
        "info",
        "OCR worker starting inside ocr_isolated",
        service=cfg.service_name,
        plane=cfg.plane,
        extractor_profile=cfg.extractor_profile,
        queue=cfg.queue_name,
        bucket=cfg.minio_bucket,
    )
    from .runtime import run
    run(cfg, stop_event, emit_json_log)
    emit_json_log("info", "shutting down ocr-worker", service=cfg.service_name, plane=cfg.plane)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
