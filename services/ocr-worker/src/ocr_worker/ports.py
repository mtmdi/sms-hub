"""Hexagonal OcrExtractorPort definition (ADR-006, SPEC-04E)."""

from __future__ import annotations

from dataclasses import dataclass, field
from typing import Literal, Protocol, runtime_checkable

ExtractorProfile = Literal["DBEAVER_GRID_12COL"]


@dataclass(frozen=True)
class OcrImageInput:
    """Transient MinIO object descriptor passed via ocr.extract queue."""

    batch_id: str
    image_id: str
    object_key: str
    media_type: str
    extractor_profile: ExtractorProfile = "DBEAVER_GRID_12COL"
    image_bytes: bytes = b""


@dataclass(frozen=True)
class OcrExtractedRow:
    """Staging-ready candidate row extracted from an image grid."""

    row_index: int
    raw_phone: str | None = None
    full_name: str | None = None
    city_raw: str | None = None
    province_raw: str | None = None
    confidence: float = 0.0
    columns: dict[str, str] = field(default_factory=dict)


@dataclass(frozen=True)
class OcrExtractionResult:
    """Result envelope produced for control-plane staging ingestion."""

    batch_id: str
    image_id: str
    extractor_profile: ExtractorProfile
    rows: tuple[OcrExtractedRow, ...] = ()
    warnings: tuple[str, ...] = ()


@runtime_checkable
class OcrExtractorPort(Protocol):
    """Port separating OCR preprocessing/extraction engines from pipeline workers."""

    def extract(self, image: OcrImageInput) -> OcrExtractionResult:
        """Extract candidate contact rows from a transient image payload."""
        ...
