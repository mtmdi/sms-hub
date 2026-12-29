"""Isolated relay and consumer. Only the OCR account can publish on this vhost."""
import json
import logging
import re
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime
from io import BytesIO
from urllib.parse import urlsplit
from uuid import UUID

import cv2
import pika
from minio import Minio
from minio.error import S3Error

from .engine import LocalExtractor, payload
from .ports import OcrImageInput
from .preprocess import decode, QualityError

LANE = "ocr.extract"
BUCKET = "ocr-transient"


def validate(job):
    if not isinstance(job, dict):
        raise ValueError("invalid envelope")
    for name in ("batch_id", "image_id"):
        if not isinstance(job.get(name), str) or str(UUID(job[name])) != job[name]:
            raise ValueError("invalid identifier")
    if job["object_key"] != f'abandoned/{job["batch_id"]}/{job["image_id"]}':
        raise ValueError("invalid object")
    if job["extractor_profile"] != "DBEAVER_GRID_12COL":
        raise ValueError("invalid profile")
    stamp = datetime.fromisoformat(job["submitted_at"])
    if stamp.tzinfo is None:
        raise ValueError("missing timezone")
    if not isinstance(job.get("layout"), dict) or not isinstance(job.get("field_mapping"), dict):
        raise ValueError("missing bound template")
    return job


def read(client, key, limit=10 << 20):
    response = client.get_object(BUCKET, key)
    try:
        data = response.read(limit+1)
        if len(data) > limit:
            raise QualityError("SIZE")
        return data
    finally:
        response.close()
        response.release_conn()


def write(client, key, data, mime):
    client.put_object(BUCKET, key, BytesIO(data), len(data), content_type=mime)


def process(client, body, factory=LocalExtractor):
    if len(body) > 1 << 20:
        raise ValueError("oversized job")
    job = validate(json.loads(body))
    key = job["object_key"]
    try:
        client.stat_object(BUCKET, key+".result")
        return  # confirmed sidecar from a previous delivery
    except S3Error as exc:
        if exc.code not in ("NoSuchKey", "NoSuchObject"):
            raise
    try:
        data = read(client, key)
        image = OcrImageInput(job["batch_id"], job["image_id"], key,
                              "application/octet-stream", image_bytes=data)
        result = payload(factory(job).extract(image))
        if data[4:8] == b"ftyp":
            ok, preview = cv2.imencode(".jpg", decode(data))
            if not ok:
                raise QualityError("PREVIEW")
            write(client, key+".preview", preview.tobytes(), "image/jpeg")
    except QualityError as exc:
        result = dict(batch_id=job["batch_id"], image_id=job["image_id"],
                      failure=str(exc), rows=[])
    # A private sidecar survives a consumer restart without introducing an
    # undeclared result queue. Never log the body, exception detail or image.
    client.stat_object(BUCKET, key)
    write(client, key+".result", json.dumps(result).encode(), "application/json")
    try:
        client.stat_object(BUCKET, key)
    except S3Error as exc:
        if exc.code in ("NoSuchKey", "NoSuchObject"):
            for suffix in (".preview", ".result"):
                client.remove_object(BUCKET, key+suffix)
        raise


def relay(client, channel):
    for item in client.list_objects(BUCKET, prefix="abandoned/", recursive=True):
        key = item.object_name
        if not re.fullmatch(r"abandoned/[0-9a-f-]{36}/[0-9a-f-]{36}\.job", key):
            continue
        data = read(client, key, 1 << 20)
        job = validate(json.loads(data))
        if job["object_key"]+".job" != key:
            raise ValueError("misbound manifest")
        channel.basic_publish(exchange=LANE, routing_key=LANE, body=data, mandatory=True,
                              properties=pika.BasicProperties(content_type="application/json",
                                                              delivery_mode=2, message_id=job["image_id"]))
        client.remove_object(BUCKET, key)
        break


def settle(channel, delivery, task):
    try:
        task.result()
    except (ValueError, KeyError, TypeError):
        channel.basic_nack(delivery.delivery_tag, requeue=False)
    except Exception:
        channel.basic_nack(delivery.delivery_tag, requeue=not delivery.redelivered)
    else:
        channel.basic_ack(delivery.delivery_tag)


def run(cfg, stop, log):
    endpoint = urlsplit(cfg.rabbitmq_url)
    if (endpoint.hostname != "rabbitmq" or endpoint.username != "ocr_runtime"
            or endpoint.scheme not in ("amqp", "amqps") or endpoint.path != "/"+LANE
            or cfg.queue_name != LANE or cfg.minio_endpoint != "minio:9000"
            or cfg.minio_bucket != BUCKET or not cfg.minio_access_key or not cfg.minio_secret_key):
        raise ValueError("invalid OCR isolation boundary")
    logging.getLogger("pika").setLevel(logging.CRITICAL)
    logging.getLogger("urllib3").setLevel(logging.CRITICAL)
    factory = LocalExtractor
    if cfg.backend == "local_vlm":
        from .vlm_extractor import LocalVLMExtractor
        from functools import partial
        factory = partial(LocalVLMExtractor, cfg=cfg)
    client = Minio(cfg.minio_endpoint, cfg.minio_access_key, cfg.minio_secret_key,
                   secure=False, region="us-east-1")
    with ThreadPoolExecutor(max_workers=1) as pool:
        while not stop.is_set():
            try:
                with pika.BlockingConnection(pika.URLParameters(cfg.rabbitmq_url)) as conn:
                    channel = conn.channel()
                    channel.confirm_delivery()
                    channel.basic_qos(prefetch_count=1)
                    while not stop.is_set():
                        relay(client, channel)
                        delivery, _, body = channel.basic_get(queue=LANE, auto_ack=False)
                        if delivery is None:
                            conn.sleep(1)
                            continue
                        future = pool.submit(process, client, body, factory)
                        while not future.done():
                            conn.process_data_events(time_limit=.2)
                        settle(channel, delivery, future)
            except Exception:
                log("error", "OCR transport unavailable")
                stop.wait(3)
