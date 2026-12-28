"""No model downloads. Both language packs are baked into the image."""
import re
from dataclasses import asdict

import cv2
import pytesseract
from pytesseract import Output

from .ports import OcrExtractedRow, OcrExtractionResult
from .preprocess import decode, segment, QualityError


DIGITS = "0123456789۰۱۲۳۴۵۶۷۸۹٠١٢٣٤٥٦٧٨٩"
TRANS = str.maketrans(DIGITS, "0123456789"*3, ",")


def numeric_quality(text, target, confidence):
    number = text.translate(TRANS)
    # Do not substitute ambiguous Persian glyphs or invent missing digits.
    if not re.fullmatch("[0-9]+", number):
        return 0.0
    lengths = {"phone_e164": (10, 11, 12, 14), "birth_date": (8,),
               "custom.national_code": (8, 9, 10), "custom.postal_code": (10,)}
    if target in lengths and len(number) not in lengths[target]:
        return 0.0
    return confidence


def read_cell(cell, numeric):
    profile = "--oem 1 --psm 7"
    if numeric:
        profile += " -c tessedit_char_whitelist=" + DIGITS + ","
    img = cv2.resize(cell, None, fx=2, fy=2, interpolation=cv2.INTER_CUBIC)
    d = pytesseract.image_to_data(img, lang="fas+eng", config=profile,
                                  output_type=Output.DICT, timeout=4)
    tokens = [(word.strip(), float(score)) for word, score in zip(d["text"], d["conf"])
              if word.strip()]
    return ("" if numeric else " ").join(word for word,_ in tokens), max(
        0., min(1., min((score for _,score in tokens), default=0)/100))


class LocalExtractor:
    def __init__(self, job, reader=read_cell):
        self.job, self.reader = job, reader

    def extract(self, image):
        grid = self.job["template_key"].upper() == "DBEAVER_GRID_12COL"
        mapping = self.job["field_mapping"]
        rows = []
        for index, cells in enumerate(segment(decode(image.image_bytes), self.job["layout"], grid)):
            row = OcrExtractedRow(row_index=index, grid=grid)
            for key,(crop,region) in cells.items():
                field = mapping[key]
                target = field["target"]
                numeric = grid or field["recognition_profile"] != "PERSIAN_TEXT"
                text, quality = self.reader(crop, numeric)
                if len(text) > 256:
                    raise QualityError("CELL_LENGTH")
                if numeric:
                    quality = numeric_quality(text, target, quality)
                row.columns[key] = text
                row.field_confidence[target] = quality
                row.source_regions[target] = region
                if target.startswith("custom."):
                    row.raw_extra_attributes[target[7:]] = text
                else:
                    row.values[target] = text
            rows.append(row)
        return OcrExtractionResult(image.batch_id, image.image_id, image.extractor_profile,
                                    tuple(rows))


def payload(result):
    rows = []
    for row in result.rows:
        obj = asdict(row)
        fields = obj.pop("values")
        obj.update(source_row_index=obj.pop("row_index"),
                   raw_phone=fields.get("phone_e164", row.raw_phone),
                   raw_first_name=fields.get("first_name"),
                   raw_last_name=fields.get("last_name"),
                   raw_gender=fields.get("gender"),
                   raw_age_or_birth=fields.get("birth_date") or fields.get("birth_year"),
                   raw_province=fields.get("province_id"), raw_city=fields.get("city_id"))
        rows.append(obj)
    return {"batch_id": result.batch_id, "image_id": result.image_id, "rows": rows}
