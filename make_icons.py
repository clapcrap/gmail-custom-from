#!/usr/bin/env python3
"""Generate extension icons (dark rounded square + blue envelope).

Standard library only. Writes extension/icons/icon{16,32,48,128}.png
relative to this script's directory.
"""
import math
import os
import struct
import zlib

BG = (32, 33, 36, 255)        # #202124
BORDER = (60, 64, 67, 255)    # #3c4043
BLUE = (138, 180, 248, 255)   # #8ab4f8
TRANSPARENT = (0, 0, 0, 0)
SS = 4  # supersampling factor for anti-aliasing


def rounded_rect(x, y, w, h, r):
    """Signed distance to a rounded rectangle centered at origin-ish coords."""
    cx, cy = w / 2, h / 2
    dx = abs(x - cx) - (cx - r)
    dy = abs(y - cy) - (cy - r)
    ax, ay = max(dx, 0.0), max(dy, 0.0)
    return math.hypot(ax, ay) + min(max(dx, dy), 0.0) - r


def dist_to_segment(px, py, x1, y1, x2, y2):
    vx, vy = x2 - x1, y2 - y1
    wx, wy = px - x1, py - y1
    t = max(0.0, min(1.0, (wx * vx + wy * vy) / (vx * vx + vy * vy)))
    return math.hypot(px - (x1 + t * vx), py - (y1 + t * vy))


def pixel(x, y, size):
    """Color at supersampled coordinate (x, y) in a size*SS canvas."""
    s = size * SS
    # Background rounded square with border.
    d = rounded_rect(x, y, s, s, s * 0.22)
    if d > 0:
        return TRANSPARENT
    color = BG
    if d > -max(1.5 * SS * size / 128, 1.0):
        color = BORDER
    # Envelope outline.
    ex0, ey0 = s * 0.20, s * 0.30
    ex1, ey1 = s * 0.80, s * 0.70
    lw = max(s * 0.045, 1.2 * SS * size / 128)
    segments = [
        (ex0, ey0, ex1, ey0), (ex1, ey0, ex1, ey1),
        (ex1, ey1, ex0, ey1), (ex0, ey1, ex0, ey0),
        (ex0, ey0, s / 2, s * 0.55), (s / 2, s * 0.55, ex1, ey0),
    ]
    if min(dist_to_segment(x, y, *seg) for seg in segments) <= lw / 2:
        color = BLUE
    return color


def render(size):
    rows = []
    for yy in range(size):
        row = bytearray()
        for xx in range(size):
            acc = [0, 0, 0, 0]
            for sy in range(SS):
                for sx in range(SS):
                    c = pixel(xx * SS + sx + 0.5, yy * SS + sy + 0.5, size)
                    for i in range(4):
                        acc[i] += c[i]
            row.extend(min(255, round(a / (SS * SS))) for a in acc)
        rows.append(bytes(row))
    raw = b"".join(b"\x00" + r for r in rows)

    def chunk(tag, data):
        c = struct.pack(">I", len(data)) + tag + data
        return c + struct.pack(">I", zlib.crc32(tag + data) & 0xFFFFFFFF)

    ihdr = struct.pack(">IIBBBBB", size, size, 8, 6, 0, 0, 0)
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", ihdr)
            + chunk(b"IDAT", zlib.compress(raw)) + chunk(b"IEND", b""))


def main():
    out_dir = os.path.join(os.path.dirname(os.path.abspath(__file__)),
                           "extension", "icons")
    os.makedirs(out_dir, exist_ok=True)
    for size in (16, 32, 48, 128):
        path = os.path.join(out_dir, "icon%d.png" % size)
        with open(path, "wb") as f:
            f.write(render(size))
        print("wrote", path)


if __name__ == "__main__":
    main()
