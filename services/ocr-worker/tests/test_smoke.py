"""Unit tests for zero-egress Python ocr-worker scaffold."""

from __future__ import annotations

import io
import json
import sys
import unittest
from pathlib import Path

SRC_DIR = Path(__file__).resolve().parents[1] / "src"
if str(SRC_DIR) not in sys.path:
    sys.path.insert(0, str(SRC_DIR))

from ocr_worker.config import IsolationViolationError, load_config  # noqa: E402
from ocr_worker.main import emit_json_log  # noqa: E402
from ocr_worker.ports import (  # noqa: E402
    OcrExtractedRow,
    OcrExtractionResult,
    OcrExtractorPort,
    OcrImageInput,
)


class _DummyExtractor:
    def extract(self, image: OcrImageInput) -> OcrExtractionResult:
        return OcrExtractionResult(
            batch_id=image.batch_id,
            image_id=image.image_id,
            extractor_profile=image.extractor_profile,
            rows=(OcrExtractedRow(row_index=1, confidence=0.95),),
        )


class OcrWorkerSmokeTests(unittest.TestCase):
    def test_default_config_matches_spec04e_and_spec05(self) -> None:
        cfg = load_config({})
        self.assertEqual(cfg.extractor_profile, "DBEAVER_GRID_12COL")
        self.assertEqual(cfg.queue_name, "ocr.extract")
        self.assertEqual(cfg.minio_bucket, "ocr-transient")
        self.assertEqual(cfg.retention_policy, "IMMEDIATE_POST_COMMIT_PURGE")

    def test_config_rejects_database_env_vars(self) -> None:
        with self.assertRaises(IsolationViolationError):
            load_config({"SMSHUB_DB_APP_URL": "postgres://smshub_dev_app:pw@192.168.1.27:5432/smshub_dev"})

    def test_extractor_port_protocol_compatibility(self) -> None:
        extractor = _DummyExtractor()
        self.assertIsInstance(extractor, OcrExtractorPort)
        res = extractor.extract(
            OcrImageInput(
                batch_id="batch-1",
                image_id="img-1",
                object_key="ocr/batch-1/img-1.heic",
                media_type="image/heic",
            )
        )
        self.assertEqual(len(res.rows), 1)
        self.assertEqual(res.extractor_profile, "DBEAVER_GRID_12COL")

    def test_json_logger_redacts_pii_and_credentials(self) -> None:
        buf = io.StringIO()
        emit_json_log(
            "info",
            "processed contact +989123456789 and 09351112233",
            trace_id="tr-99",
            request_id="req-88",
            actor_id="system",
            error_code="",
            raw_phone="+989123456789",
            secret_key="minio-secret",
            stream=buf,
        )
        raw = buf.getvalue()
        for sensitive in ("9123456789", "09351112233", "minio-secret"):
            self.assertNotIn(sensitive, raw)

        parsed = json.loads(raw)
        for required_key in ("timestamp", "level", "service", "plane", "trace_id", "request_id", "actor_id", "error_code"):
            self.assertIn(required_key, parsed)
        self.assertEqual(parsed["raw_phone"], "[REDACTED]")
        self.assertEqual(parsed["secret_key"], "[REDACTED]")
        self.assertIn("+989***6789", parsed["msg"])


if __name__ == "__main__":
    unittest.main()
