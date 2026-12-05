#!/usr/bin/env python3
"""Regenerate the application icon files from the built-in drawing.

The design source is assets/icon/asagao.svg; this script draws the
same design with Pillow and writes the files the release packaging
uses:

    assets/icon/asagao.png   (512x512, Linux desktop entry)
    assets/icon/asagao.ico   (Windows, 16..256 px)
    assets/icon/asagao.icns  (macOS app bundle)

Usage: python3 scripts/make-icons.py   (requires Pillow)
"""

import math
import os

from PIL import Image, ImageDraw

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "..", "assets", "icon")
S = 1024  # master size


def rounded_gradient(size):
    """Vertical sky-blue gradient on a rounded square."""
    top = (142, 201, 248)
    bottom = (47, 111, 208)
    base = Image.new("RGB", (1, size))
    for y in range(size):
        t = y / (size - 1)
        base.putpixel((0, y), tuple(round(top[i] + (bottom[i] - top[i]) * t) for i in range(3)))
    img = base.resize((size, size)).convert("RGBA")
    mask = Image.new("L", (size, size), 0)
    d = ImageDraw.Draw(mask)
    d.rounded_rectangle([0, 0, size - 1, size - 1], radius=int(size * 0.176), fill=255)
    img.putalpha(mask)
    return img


def petal_layer(size, ex, ey, rx, ry, color, center):
    """Five petals: one ellipse pointing up from the flower's centre,
    rotated around that centre in 72-degree steps."""
    layer = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    d = ImageDraw.Draw(layer)
    d.ellipse([ex - rx, ey - ry, ex + rx, ey + ry], fill=color)
    out = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    for k in range(5):
        out.alpha_composite(layer.rotate(72 * k, resample=Image.BICUBIC, center=center))
    return out


def draw_master():
    img = rounded_gradient(S)
    d = ImageDraw.Draw(img)
    # Vine from the flower down to the leaf, and the leaf itself.
    d.line([(620, 640), (700, 730), (742, 800)], fill=(46, 125, 70, 255), width=36, joint="curve")
    d.polygon([(742, 806), (636, 726), (520, 736), (452, 838),
               (566, 898), (690, 884)], fill=(61, 163, 93, 255))
    # Petals: white rim behind, violet-blue in front. The flower's
    # centre is (512, 450); each petal ellipse sits above it.
    img.alpha_composite(petal_layer(S, 512, 316, 148, 224, (253, 253, 255, 255), (512, 450)))
    img.alpha_composite(petal_layer(S, 512, 330, 122, 192, (106, 95, 224, 235), (512, 450)))
    d = ImageDraw.Draw(img)
    d.ellipse([512 - 118, 450 - 118, 512 + 118, 450 + 118], fill=(253, 253, 255, 255))
    d.ellipse([512 - 62, 450 - 62, 512 + 62, 450 + 62], fill=(255, 217, 77, 255))
    return img


def main():
    os.makedirs(OUT, exist_ok=True)
    master = draw_master()
    master.resize((512, 512), Image.LANCZOS).save(os.path.join(OUT, "asagao.png"))
    sizes = [(n, n) for n in (16, 24, 32, 48, 64, 128, 256)]
    master.save(os.path.join(OUT, "asagao.ico"), format="ICO", sizes=sizes)
    icns_sizes = [(n, n) for n in (16, 32, 64, 128, 256, 512, 1024)]
    master.save(os.path.join(OUT, "asagao.icns"), format="ICNS", sizes=icns_sizes)
    print("wrote asagao.png / asagao.ico / asagao.icns to", os.path.normpath(OUT))


if __name__ == "__main__":
    main()
