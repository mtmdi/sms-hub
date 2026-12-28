import ast
from concurrent.futures import Future
from io import BytesIO
import json
from pathlib import Path
from types import SimpleNamespace
import tomllib
from unittest.mock import MagicMock
from uuid import uuid4

import cv2
import numpy as np
from PIL import Image
from minio.error import S3Error
import pytest

from ocr_worker.engine import LocalExtractor, numeric_quality
from ocr_worker.ports import OcrExtractorPort
from ocr_worker.preprocess import decode, GRID, QualityError, segment
from ocr_worker.runtime import process, relay, settle, validate, run
from ocr_worker.config import OcrWorkerConfig


def fixture(skew=False, grid=False):
    h, w = 360, 960
    canvas = np.full((h, w), 250, np.uint8)
    names = GRID if grid else ["phone", "name"]
    step = w//len(names)
    columns = []
    canvas[120:180] = 190
    for i, name in enumerate(names):
        x = step*i
        columns.append(dict(column_key=name, x1=x, x2=x+step))
        cv2.line(canvas, (x, 0), (x, h-1), 0, 3)
        for y in range(0,h,60):
            cv2.putText(canvas, str(i+1), (x+10,y+34), 0, .7, 30, 2)
    for y in range(0, h, 60):
        cv2.line(canvas, (0,y),(w-1,y), 0, 3)
    cv2.rectangle(canvas, (0,0), (w-1,h-1), 0, 4)
    if skew:
        matrix = cv2.getPerspectiveTransform(np.float32([[0,0],[959,0],[959,359],[0,359]]),
                                             np.float32([[60,15],[910,35],[946,328],[17,348]]))
        canvas = cv2.warpPerspective(canvas, matrix, (w,h), borderValue=255)
        canvas = (canvas*np.linspace(.58,1,w)).astype(np.uint8)
    return canvas, dict(reference_width=w, reference_height=h, columns=columns,
                        row_height=60, body_top=60, schema_version=1)


@pytest.mark.parametrize("skew", [False, True])
def test_registration(skew):
    img, layout = fixture(skew, True)
    rows = list(segment(img, layout, True))
    assert len(rows)==5 and list(rows[1])==GRID
    cell, region = rows[1]["mblno"]
    assert cell.size > 500 and region["width"] > 40
    layout["columns"].reverse()
    with pytest.raises(QualityError):
        list(segment(img, layout, True))


def test_exif_and_rejection():
    img, _ = fixture()
    buf = BytesIO()
    exif = Image.Exif()
    exif[274] = 6
    Image.fromarray(img).save(buf, "JPEG", exif=exif)
    assert decode(buf.getvalue()).shape == (960, 360)
    for shape in ((100,100),(500,500)):
        with pytest.raises(QualityError):
            decode(cv2.imencode(".png", np.ones(shape, np.uint8))[1].tobytes())
    with pytest.raises(QualityError):
        decode(b"broken")


def test_digits():
    assert numeric_quality("۹۰۰,٠٠٠,۰۰۰۰", "phone_e164", .93)==.93
    for digits in ("۴۶", "۵۰", "۲۳", "90,000,006", "0O1"):
        assert numeric_quality(digits, "phone_e164", .95)==0


def envelope(layout):
    batch, image = str(uuid4()),str(uuid4())
    return dict(batch_id=batch,image_id=image,object_key=f"abandoned/{batch}/{image}",
                template_key="printed",submitted_at="2026-12-01T12:00:00Z",
                layout=layout, extractor_profile="DBEAVER_GRID_12COL",
                field_mapping={"phone":dict(target="phone_e164", recognition_profile="NUMERIC_PHONE"),
                               "name":dict(target="first_name", recognition_profile="PERSIAN_TEXT")})


def response(data):
    source = MagicMock()
    source.read.return_value = data
    return source


def test_private_relay_and_rtl():
    img, layout = fixture(True)
    layout["columns"].reverse()
    job = envelope(layout)
    msg = json.dumps(job).encode()
    client, channel = MagicMock(), MagicMock()
    client.list_objects.return_value = [SimpleNamespace(object_name=job["object_key"]+".job")]
    client.get_object.side_effect = [response(msg),response(cv2.imencode(".png",img)[1].tobytes())]
    client.stat_object.side_effect = [S3Error(code="NoSuchKey", message="absent", resource="", request_id="", host_id="", response=None), None, None, None]
    relay(client, channel)
    assert channel.basic_publish.call_args.kwargs["routing_key"]=="ocr.extract"
    assert isinstance(LocalExtractor(job), OcrExtractorPort)
    process(client, msg, lambda job:LocalExtractor(job,lambda crop,numeric:("۹"*10 if numeric else "نام",.9)))
    process(client, msg)
    client.put_object.assert_called_once()
    bucket,key,data,_ = client.put_object.call_args.args
    assert bucket=="ocr-transient" and key.endswith(".result")
    rows = json.load(data)["rows"]
    assert len(rows)==5 and rows[0]["raw_first_name"]=="نام"
    assert rows[0]["raw_phone"]=="۹"*10
    boxes = rows[0]["source_regions"]
    assert boxes["phone_e164"]["x"] < boxes["first_name"]["x"]
    assert rows[0]["field_confidence"]["phone_e164"]==.9


def test_invalid_and_dlq():
    with pytest.raises(ValueError):
        validate(dict(envelope({}),object_key="../other"))
    with pytest.raises(ValueError):
        process(MagicMock(), b"invalid")
    c = MagicMock()
    for err,expected in ((ValueError(),False),(OSError(),True)):
        f=Future()
        f.set_exception(err)
        settle(c, SimpleNamespace(delivery_tag=2,redelivered=False), f)
        c.basic_nack.assert_called_with(2,requeue=expected)
    c.basic_ack.assert_not_called()
    with pytest.raises(ValueError):
        run(OcrWorkerConfig(minio_endpoint="outside.invalid"), None, None)


def test_isolation():
    root = Path(__file__).resolve().parents[1]
    project = tomllib.loads((root/"pyproject.toml").read_text())["project"]
    allowed={"numpy","opencv-python-headless","pillow","pillow-heif","pytesseract","pika","minio","pytest"}
    for dep in project["dependencies"]+project["optional-dependencies"]["dev"]:
        assert dep.split(">")[0] in allowed
    import sys
    modules = set(sys.stdlib_module_names)|{"cv2","numpy","PIL","pillow_heif","pytesseract","minio","pika","pytest","ocr_worker"}
    for path in [*(root/"src").rglob("*.py"), *(root/"tests").rglob("*.py")]:
        source = path.read_text()
        assert "SMSHUB_"+"DB_" not in source
        for node in ast.walk(ast.parse(source)):
            if isinstance(node,ast.Import):
                assert all(item.name.split(".")[0] in modules for item in node.names)
            if isinstance(node,ast.ImportFrom) and not node.level:
                assert node.module.split(".")[0] in modules
