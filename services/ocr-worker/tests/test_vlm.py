import http.server
import json
from pathlib import Path
import shutil
import subprocess
import threading

import cv2
import numpy as np
import pytest

from ocr_worker.config import load_config, validate_local_vlm_url
from ocr_worker.engine import payload
from ocr_worker.ports import OcrImageInput
from ocr_worker.preprocess import rectify, slice_table_bands
from ocr_worker.vlm_extractor import LocalVLMExtractor, decode_rows, infer, local_socket, valid


@pytest.mark.parametrize("host",["127.0.0.1:11434","localhost","[::1]","vlm-bridge:11434",
                                 "host.docker.internal:11434","192.168.1.50:8000","172.16.4.1","10.0.0.1"])
def test_local(host):
    url = f"http://{host}/v1"
    assert validate_local_vlm_url(url)==url


@pytest.mark.parametrize("url",["https://api.openai.com/v1","https://generativelanguage.googleapis.com",
                                "http://1.1.1.1:11434/v1","ftp://localhost:11434","http://localhost@evil",
                                "http://169.254.169.254","http://0x08080808","http://[::ffff:808:808]"])
def test_refuse(url):
    with pytest.raises(ValueError):
        load_config({"OCR_EXTRACTOR_BACKEND":"local_vlm","OCR_VLM_BASE_URL":url})


def test_resolved_guard(monkeypatch):
    monkeypatch.setattr("socket.getaddrinfo", lambda *a,**k:[(2,1,6,"",("8.8.8.8",80))])
    with pytest.raises(ValueError):
        local_socket(("ollama",80),1)


def screen():
    img = np.full((1300,960),245,np.uint8)
    for i in range(52):
        cv2.line(img,(0,24*i+50),(959,24*i+50),0,1)
    for x in range(0,960,80):
        cv2.line(img,(x,0),(x,1299),0,1)
    cv2.putText(img,"MBLNO",(10,28),0,.7,0,2)
    return img


def test_edge_bands(monkeypatch):
    monkeypatch.setattr(cv2,"findContours",lambda *args:([],None))
    img=screen()
    assert rectify(img,960,1300,True)[0].shape==img.shape
    bands=list(slice_table_bands(img,max_width=640))
    assert len(bands)==6 and bands[-1][2]==1300
    for i,(jpg,start,end,_) in enumerate(bands):
        band=cv2.imdecode(np.frombuffer(jpg,np.uint8),0)
        assert band.shape[1]==640 and band[:25,:64].min()<50
        if i:
            assert start<bands[i-1][2]


def test_loopback(caplog):
    phone="09"+"0"*9
    name="نام ساختگی"
    def row(n,v):
        return dict(row_number=n,fields=dict(mobile=v,name=name,city="کیش"),
                    field_confidence=dict(mobile=.98,name=.95,city=.91))
    replies=["invalid", "```json\n"+json.dumps({"rows":[row(1,phone),row(2,"123")]})+"\n```",
             json.dumps({"rows":[row(2,phone),row(3,None)]})]
    class Mock(http.server.BaseHTTPRequestHandler):
        def log_message(self,*args):
            pass

        def do_POST(self):
            body=json.loads(self.rfile.read(int(self.headers["Content-Length"])))
            assert self.path=="/v1/chat/completions" and body["temperature"]==0
            assert "data:image/jpeg;base64," in json.dumps(body)
            self.send_response(200)
            self.end_headers()
            self.wfile.write(json.dumps({"choices":[{"message":{"content":replies.pop(0)}}]}).encode())

    server=http.server.HTTPServer(("127.0.0.1",0),Mock)
    thread=threading.Thread(target=server.serve_forever)
    thread.start()
    try:
        cfg=load_config({"OCR_VLM_BASE_URL":f"http://127.0.0.1:{server.server_port}",
                         "OCR_EXTRACTOR_BACKEND":"local_vlm","OCR_VLM_BAND_COUNT":"2"})
        job=dict(template_key="custom",layout=dict(reference_width=960,columns=[
            dict(column_key=k,x1=i*320,x2=(i+1)*320) for i,k in enumerate(["mobile","name","city"])]),
            field_mapping=dict(mobile=dict(target="phone_e164"),name=dict(target="first_name"),
                               city=dict(target="city_id")))
        image=OcrImageInput("batch","img","key","image/png",image_bytes=cv2.imencode(".png",screen())[1].tobytes())
        rows=payload(LocalVLMExtractor(job,cfg).extract(image))["rows"]
        assert [r["source_row_index"] for r in rows]==[0,1,2] and not replies
        assert rows[1]["raw_phone"]==phone and rows[1]["field_confidence"]["phone_e164"]<=.75
        assert rows[0]["raw_first_name"]==name and rows[0]["raw_city"]=="کیش"
        assert rows[2]["raw_phone"] is None and rows[0]["source_regions"]["phone_e164"]["width"]>0
        assert phone not in caplog.text and name not in caplog.text
        assert not valid("custom.national_code","۱۲۳")
    finally:
        server.shutdown()
        server.server_close()
        thread.join()


def test_optional_bridge():
    if not shutil.which("docker"):
        pytest.skip("Compose CLI available on CI")
    root=Path(__file__).resolve().parents[3]
    subprocess.run(["docker","compose","--env-file",".env.example","-f","docker-compose.yml",
                    "-f","docker-compose.apps.yml","-f","docker-compose.ocr-vlm-bridge.yml",
                    "config","--quiet"],cwd=root,check=True)


@pytest.mark.parametrize("wrapper", [None, "r", "rows", "data"])
def test_row_shapes(wrapper):
    rows = [{"row_number": 1, "fields": {"a": 12}, "field_confidence": {"a": .85}},
            [0, 1.5, .92], ["short"], {"a": "", "b": None}]
    parsed = decode_rows(json.dumps({wrapper: rows} if wrapper else rows), ["a", "b"])
    assert parsed[0]["field_confidence"]["a"] == .85
    assert parsed[1]["fields"] == {"a": "0", "b": "1.5"}
    assert parsed[1]["field_confidence"] == {"a": .92, "b": .92}
    assert parsed[2]["fields"] == {"a": "short", "b": None}
    assert parsed[3]["fields"] == {"a": None, "b": None}


def test_length_boundary():
    text = '{"r":[["a",0.95],["b",0.99],["cut'
    rows = decode_rows(text, ["a"], truncated=True)
    assert [r["field_confidence"]["a"] for r in rows] == [.95, .70]
    assert [r["boundary"] for r in rows] == [False, True]
    assert len(decode_rows('[{"a":1},{"fields":{"a":', ["a"], True)) == 1
    with pytest.raises(ValueError):
        decode_rows(text, ["a"])
    with pytest.raises(ValueError):
        decode_rows('{"rows":[["cut', ["a"], True)


@pytest.mark.parametrize("option", ["response_format", "frequency_penalty"])
def test_format_fallback(option):
    requests = []

    class Mock(http.server.BaseHTTPRequestHandler):
        def log_message(self, *args):
            pass

        def do_POST(self):
            requests.append(json.loads(self.rfile.read(int(self.headers["Content-Length"]))))
            first = len(requests) == 1
            self.send_response(400 if first else 200)
            self.end_headers()
            self.wfile.write(b"unsupported " + option.encode() if first else json.dumps({
                "choices": [{"finish_reason": "length", "message": {"content": '[[1,0.9],[2,0.8],['}}]
            }).encode())

    with http.server.HTTPServer(("127.0.0.1", 0), Mock) as server:
        thread = threading.Thread(target=server.serve_forever)
        thread.start()
        try:
            cfg = load_config({"OCR_VLM_BASE_URL": f"http://127.0.0.1:{server.server_port}"})
            rows = infer(cfg, b"synthetic", ["a"])
            assert len(rows) == 2 and rows[-1]["field_confidence"]["a"] == .70
            assert len(requests) == 2
            assert requests[0]["response_format"] == {"type": "json_object"}
            assert requests[0]["frequency_penalty"] == .15
            prompt = requests[0]["messages"][1]["content"][0]["text"]
            assert "k0=a" in prompt and "q=confidence" in prompt and "gutter" in prompt
            del requests[0][option]
            assert requests[0] == requests[1]
        finally:
            server.shutdown()
            thread.join()


def test_width_and_bands():
    cfg = load_config({})
    assert (cfg.max_width, cfg.bands, cfg.timeout, cfg.max_tokens) == (1600, 6, 180, 4096)
    for width in ("639", "4097"):
        with pytest.raises(ValueError):
            load_config({"OCR_VLM_MAX_WIDTH": width})


def test_proxy_isolation():
    root = Path(__file__).resolve().parents[3]
    proxy = (root / "docker-compose.ocr-vlm-bridge.yml").read_text()
    assert "proxy_set_header Host 127.0.0.1:11434;" in proxy
    assert "restart: unless-stopped" in proxy
    assert "proxy_read_timeout 300s;" in proxy
    apps = (root / "docker-compose.apps.yml").read_text()
    worker = apps.split("  ocr-worker:", 1)[1].split("\n\n", 1)[0]
    assert not any(line.strip().startswith("SMSHUB_") for line in worker.splitlines())
    assert worker.split("networks:", 1)[1].strip() == "- ocr_isolated"


GRID_KEYS = ["national_code", "jbcd", "sex", "edu", "mblno", "pstcd", "tel",
             "birth_date", "branch_code", "bthcty", "trnsct", "actlv"]


@pytest.mark.parametrize("tail, expected", [
    (0, 0), (1, 1), ("0.92", .92), ("95", .95), ("100", 1), ("88%", .88),
    (92, .92), ("۰.۹۰", .90), (" ٩٩ % ", .99), (87.5, .875),
])
def test_grid_confidence(tail, expected):
    row = decode_rows(json.dumps({"r": [["1"] * 12 + [tail]]}), GRID_KEYS)[0]
    assert row["field_confidence"] == dict.fromkeys(GRID_KEYS, expected)


@pytest.mark.parametrize("tail", ["105", "-5", "extra_text", "NaN", "inf", None, True, {}])
def test_invalid_tail_is_reviewable(tail, caplog):
    rows = decode_rows(json.dumps([["private_cell"] * 12 + [tail], ["2"] * 12 + [.93]]), GRID_KEYS)
    assert rows[0]["field_confidence"] == dict.fromkeys(GRID_KEYS, .75)
    assert rows[1]["field_confidence"]["sex"] == .93
    assert caplog.messages == ["vlm_confidence_fallback_count=1"]
    assert "private_cell" not in caplog.text and str(tail) not in caplog.text


def parse_grid(cells):
    cols = [dict(column_key=k, x1=i*10, x2=i*10+10) for i, k in enumerate(GRID_KEYS)]
    targets = {"mblno": "phone_e164", "national_code": "custom.national_code"}
    job = dict(template_key="DBEAVER_GRID_12COL", layout=dict(reference_width=120),
               field_mapping={k: dict(target=targets.get(k, k)) for k in GRID_KEYS})
    raw = decode_rows(json.dumps([cells]), GRID_KEYS)
    return LocalVLMExtractor(job, load_config({})).parse(raw, cols, (40, 120), 0, 40, np.eye(3))


def test_omitted_tail_and_syntax_caps():
    cells = ["123", "", None, 0, "90,123,456"] + ["1"] * 7
    scores = parse_grid(cells)[0][1].field_confidence
    assert scores["jbcd"] == scores["sex"] == 0
    assert scores["edu"] == scores["actlv"] == .82
    assert scores["phone_e164"] == scores["custom.national_code"] == .75


def test_legacy_scores_and_text():
    fields = {"name": "علی، رضا", "city": "بندر عباس", "birth_date": "1374/05/12",
              "date": "1374-05-12", "note": "تست ۱،۲"}
    scores = dict(zip(fields, ["95%", "۹۰", "bad", .85, "0.9"]))
    row = decode_rows(json.dumps([dict(fields=fields, field_confidence=scores,
                                       row_number="۱٬۲۳۴")]), list(fields))[0]
    assert row["fields"] == fields and row["row_number"] == "1234"
    assert list(row["field_confidence"].values()) == [.95, .90, .75, .85, .90]


@pytest.mark.parametrize("mobile", ["912,000,0401", "۹۱۲٬۰۰۰٬۰۴۰۱", "٩١٢، ٠٠٠،٠٤٠١"])
def test_numeric_overlap(mobile):
    from ocr_worker.vlm_extractor import merge

    cells = ["001,234,5678", "0", "1", "1", mobile, None, None, "1374/05/12",
             "1,374", "1,234", "۱،۲۳۴", "1", .96]
    band = parse_grid(cells)
    row = band[0][1]
    assert row.values["phone_e164"] == "9120000401"
    assert row.values["custom.national_code"] == "0012345678"
    assert row.values["bthcty"] == row.values["trnsct"] == "1234"
    assert row.values["birth_date"] == "1374/05/12" and row.values["branch_code"] == "1374"
    assert row.field_confidence["phone_e164"] == row.field_confidence["custom.national_code"] == .96
    cells[0] = None  # Force overlap matching by phone alone.
    cells[4] = "9120000401"
    merged = merge(band, parse_grid(cells), .15)
    assert len(merged) == 1 and merged[0][1].field_confidence["phone_e164"] == .96


def test_sparse_grid_and_quality_slot():
    rows = decode_rows(json.dumps({"r": [
        {"mb": "912,000,0401", "gn": "1", "bd": "1374/05/12", "q": .94},
        {"al": "3"}, {"actlv": "3", "confidence": "92%"},
    ]}), GRID_KEYS)
    fields = rows[0]["fields"]
    assert fields["mblno"] == "9120000401" and fields["sex"] == "1"
    assert fields["birth_date"] == "1374/05/12" and fields["edu"] is None
    assert rows[0]["field_confidence"]["edu"] == 0
    assert rows[0]["field_confidence"]["mblno"] == .94
    assert rows[1]["fields"]["actlv"] == "3"
    assert rows[1]["field_confidence"]["actlv"] == .82
    assert rows[2]["field_confidence"]["actlv"] == .92


def test_custom_alias_collisions():
    from ocr_worker.vlm_extractor import short_keys

    keys = ["mblno", "phone", "mb", "k0", "q", "other"]
    mapping = short_keys(keys)
    assert list(mapping.values()) == keys and not set(mapping).intersection(keys)
    row = dict.fromkeys(mapping, "value")
    row["q"] = .96
    decoded = decode_rows(json.dumps([row]), keys)[0]
    assert decoded["fields"] == dict.fromkeys(keys, "value")


def test_quarantine(caplog):
    bad = [["private"] * n for n in (16, 17, 18)] + ["private", None, {"mb": []}, {}]
    rows = decode_rows(json.dumps([{"gn": "1"}, *bad, {"gn": "0"}]), GRID_KEYS)
    assert [r["fields"]["sex"] for r in rows] == ["1", "0"]
    assert caplog.messages == ["vlm_malformed_row_dropped_count=7"]


@pytest.mark.parametrize("retry", [[], [{"mb": "2"}, {"mb": "3"}]])
def test_loop_retry(monkeypatch, retry):
    penalties = []

    def request(cfg, jpeg, keys):
        penalties.append(cfg.vlm_frequency_penalty)
        rows = [{"mb": "1,234", "q": .98}, {"mb": "1234", "q": .97}] * 5
        if len(penalties) == 2:
            rows = retry
        return {"finish_reason": "length", "message": {"content": json.dumps(rows)}}

    monkeypatch.setattr("ocr_worker.vlm_extractor._request", request)
    rows = infer(load_config({}), b"synthetic", GRID_KEYS)
    assert penalties == [.15, .35]
    assert len(rows) == 2 and rows[-1]["field_confidence"]["mblno"] <= .70
    assert rows[0]["fields"]["mblno"] == ("2" if retry else "1234")
    trimmed = decode_rows(json.dumps([{"mb": "1", "q": .98}] * 10 + [{"mb": "2"}]), GRID_KEYS)
    assert len(trimmed) == 3 and trimmed[1]["field_confidence"]["mblno"] == .70


def test_empty_quarantine_retry(monkeypatch):
    penalties = []

    def request(cfg, jpeg, keys):
        penalties.append(cfg.vlm_frequency_penalty)
        return {"message": {"content": "[null]" if len(penalties) == 1 else '[{"gn":"0"}]'}}

    monkeypatch.setattr("ocr_worker.vlm_extractor._request", request)
    cfg = load_config({"OCR_VLM_FREQUENCY_PENALTY": "1.95"})
    assert infer(cfg, b"synthetic", GRID_KEYS)[0]["fields"]["sex"] == "0"
    assert penalties == [1.95, 2.]
    for invalid in ("nan", "-0.1", "2.1"):
        with pytest.raises(ValueError):
            load_config({"OCR_VLM_FREQUENCY_PENALTY": invalid})


@pytest.mark.parametrize("postal", ["A-Z PSTCD", "AZ PSTCD"])
def test_cp04f_badged_grid(postal, caplog):
    fields = {
        "123 NTIONLCD": "001,234,5678", "123 JBCD": "12", "123 SEX": "1",
        "123 EDU": "4", "123 MBLNO": "912,000,0401", postal: "1234567890",
        "123 TEL": "02112345678", "123 BTHDT": "1374/05/12", "123 BRNCH": "101",
        "123 BTHCTY": "21", "123 TRNSCT": "21", "123 ACTLV": "3",
    }
    expected = ["0012345678", "12", "1", "4", "9120000401", "1234567890",
                "02112345678", "1374/05/12", "101", "21", "21", "3"]
    from ocr_worker.preprocess import GRID

    for keys in (GRID_KEYS, GRID):
        row = decode_rows(json.dumps({"r": [fields]}), keys)[0]
        assert row["fields"] == dict(zip(keys, expected))
        assert row["field_confidence"] == dict.fromkeys(keys, .82)
    assert not caplog.messages


@pytest.mark.parametrize("quality", ["Q", "CONF", "Confidence", "SCORE"])
def test_badge_confidence(quality):
    row = {"  KEY: 123_MbLnO  ": "12,345", "ABC-SEX": "0", quality: "94"}
    parsed = decode_rows(json.dumps([row]), GRID_KEYS)[0]
    assert parsed["fields"]["mblno"] == "12345"
    assert parsed["field_confidence"]["sex"] == .94
    assert parsed["field_confidence"]["edu"] == 0


def test_unknown_badge_count_only(caplog):
    rows = decode_rows('[{"FOO_UNKNOWN":"bar","Q":"94"}]', GRID_KEYS)
    assert rows == []
    assert caplog.messages == ["vlm_malformed_row_dropped_count=1"]
    assert "FOO_UNKNOWN" not in caplog.text and "bar" not in caplog.text


def test_template_headers_and_legacy_scores():
    columns = [dict(column_key="a", header="Cell Phone"), dict(column_key="b", label="Place"),
               dict(column_key="c", source_header="Home Address"),
               dict(column_key="d", target_field="custom.code")]
    fields = {"# CELL_PHONE": "01", "ABC:PLACE": "02", "★ Home-Address": "03",
              "KEY CUSTOM.CODE": "04"}
    row = decode_rows(json.dumps([dict(fields=fields, field_confidence={"CELL PHONE": "95"})]),
                      columns)[0]
    assert row["fields"] == dict(zip("abcd", fields.values()))
    assert row["field_confidence"]["a"] == .95


def test_exact_key_precedence_and_ambiguous_headers():
    columns = [dict(column_key="mobile", label="Same"), dict(column_key="phone", label="Same")]
    for row in ({"123 MBLNO": "secret"}, {"Same": "secret"}):
        assert decode_rows(json.dumps([row]), columns) == []
    mixed = {"mobile": "1", "123 MOBILE": "2", "MB": "3", "PHONE": "4"}
    for fields in (mixed, dict(reversed(list(mixed.items())))):
        assert decode_rows(json.dumps([fields]), columns)[0]["fields"] == {"mobile": "1", "phone": "4"}
