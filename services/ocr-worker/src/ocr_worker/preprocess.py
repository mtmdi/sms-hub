"""Local image registration, grid validation and inverse-mapped review boxes."""
from io import BytesIO

import cv2
import numpy as np
from PIL import Image, ImageOps, UnidentifiedImageError
from pillow_heif import register_heif_opener

register_heif_opener()
MAX_PIXELS = 32_000_000
GRID = "ntionlcd jbcd sex edu mblno pstcd tel bthdt brnch bthcty trnsct actlv".split()


class QualityError(ValueError):
    """A stable, non-PII rejection reason."""


def decode(data):
    if not 0 < len(data) <= 10 << 20:
        raise QualityError("SIZE")
    try:
        with Image.open(BytesIO(data), formats=["JPEG", "PNG", "WEBP", "HEIF"]) as im:
            if min(im.size) < 180 or im.width * im.height > MAX_PIXELS:
                raise QualityError("RESOLUTION")
            upright = ImageOps.exif_transpose(im)
            gray = np.array(upright.convert("L"))
    except (UnidentifiedImageError, OSError, Image.DecompressionBombError) as exc:
        raise QualityError("DECODE") from exc
    if cv2.Laplacian(gray, cv2.CV_64F).var() < 12:
        raise QualityError("BLUR")
    return gray


def normalize_light(gray):
    smooth = cv2.bilateralFilter(gray, 5, 24, 5)
    # Remove periodic LCD stripes estimated from row medians, not glyphs.
    signal = np.median(smooth, axis=1)
    freq = np.fft.rfft(signal - signal.mean())
    freq[:max(2, len(signal) // 24)] = 0
    freq[np.abs(freq) < max(1, np.median(np.abs(freq))) * 12] = 0
    stripe = np.fft.irfft(freq, n=len(signal)).clip(-18, 18)
    flat = np.clip(smooth - stripe[:, None], 0, 255).astype(np.uint8)
    return cv2.divide(flat, cv2.GaussianBlur(flat, (31, 31), 0), scale=245)


def ink(gray):
    return cv2.adaptiveThreshold(gray, 255, cv2.ADAPTIVE_THRESH_GAUSSIAN_C,
                                 cv2.THRESH_BINARY_INV, 31, 9)


def rectify(gray, width, height, strict):
    if min(width, height) < 16 or width * height > MAX_PIXELS:
        raise QualityError("LAYOUT")
    h, w = gray.shape
    contours, _ = cv2.findContours(ink(gray), cv2.RETR_EXTERNAL, cv2.CHAIN_APPROX_SIMPLE)
    src = None
    for contour in sorted(contours, key=cv2.contourArea, reverse=True)[:8]:
        if cv2.contourArea(contour) < h*w*.3:
            break
        points = cv2.approxPolyDP(contour, .02*cv2.arcLength(contour, True), True)
        if len(points) == 4 and cv2.isContourConvex(points):
            xy = points.reshape(4, 2)
            total, delta = xy.sum(axis=1), xy[:, 0]-xy[:, 1]
            order = [total.argmin(), delta.argmax(), total.argmax(), delta.argmin()]
            if len(set(order)) == 4:
                src = np.float32(xy[order])
                break
    if src is None:
        if strict or abs(w/h - width/height) > .02*width/height:
            raise QualityError("TABLE_BOUNDS")
        src = np.float32([[0, 0], [w-1, 0], [w-1, h-1], [0, h-1]])
    dst = np.float32([[0, 0], [width-1, 0], [width-1, height-1], [0, height-1]])
    matrix = cv2.getPerspectiveTransform(src, dst)
    return cv2.warpPerspective(gray, matrix, (width, height)), np.linalg.inv(matrix)


def lines(mask, vertical):
    if vertical:
        mask = mask.T.copy()
    k = cv2.getStructuringElement(cv2.MORPH_RECT, (max(10, mask.shape[1]//3), 1))
    result = cv2.morphologyEx(mask, cv2.MORPH_OPEN, k)
    indices = np.flatnonzero(result.mean(axis=1) > 125)
    clusters = np.split(indices, np.where(np.diff(indices) > 3)[0]+1)
    return [int(round(g.mean())) for g in clusters if g.size]


def segment(gray, layout, grid):
    w, h = layout["reference_width"], layout["reference_height"]
    flat, inverse = rectify(normalize_light(gray), w, h, grid)
    cols = layout["columns"]
    top, step = layout["body_top"], layout["row_height"]
    if not 1 <= len(cols) <= 64 or not 0 <= top < h or step < 4:
        raise QualityError("GEOMETRY")
    xs = [(c["x1"], c["x2"]) for c in cols]
    if grid:
        if [c["column_key"] for c in cols] != GRID:
            raise QualityError("HEADER")
        mask = ink(flat)
        xlines, ylines = lines(mask, True), lines(mask, False)
        # An index gutter is allowed only before the mapped header.
        if len(xlines) not in (13, 14) or len(ylines) < 3:
            raise QualityError("GRID")
        xlines = xlines[-13:]
        observed = list(zip(xlines, xlines[1:]))
        if any(max(abs(a-x), abs(b-y)) > w*.025 for (a,b),(x,y) in zip(xs, observed)):
            raise QualityError("HEADER")
        xs = observed
        if abs(ylines[1]-top) > max(5, step*.5):
            raise QualityError("HEADER")
        ys = list(zip(ylines[1:], ylines[2:]))
        if any(not .55*step <= b-a <= 1.55*step for a,b in ys):
            raise QualityError("PARTIAL_ROW")
    else:
        ys = [(y, y+step) for y in range(top, h-step+1, step)]
    if not 1 <= len(ys) <= 80:
        raise QualityError("ROW_COUNT")
    for y1,y2 in ys:
        cells = {}
        for col,(x1,x2) in zip(cols,xs):
            if not 0 <= x1 < x2 <= w or min(x2-x1, y2-y1) <= 5:
                raise QualityError("CELL")
            box = np.float32([[[x1,y1],[x2,y1],[x2,y2],[x1,y2]]])
            x,y,bw,bh = cv2.boundingRect(cv2.perspectiveTransform(box, inverse))
            cell = flat[y1+2:y2-2,x1+2:x2-2]
            if np.median(cell) < 120:
                cell = 255-cell
            cells[col["column_key"]] = (cell, dict(x=x, y=y, width=bw, height=bh))
        yield cells
