#!/usr/bin/env python3
"""koligilo.app icon: two interlocked links, ink on paper (like the panel).

    python3 macapp/icon.py OUT.png   # 1024×1024, z niej iconutil robi .icns

Wynik jest zacommitowany jako macapp/icon.png i to jego bierze scripts/mac-app.sh
(there is no numpy/scipy on the Mac). This script runs only when the icon changes.

The icon is a full 1024 px grid (no transparent margin): macOS 26+ applies
its own mask to every icon, normalizes its size and adds a shadow and a bevel
at the edge. A custom frame shaped like a plain rounded rectangle is not
concentric with that mask -- it comes out thick at the sides, thin at the corners and the top.
So the frame is computed here in parallel with the system mask: macapp/icon-mask.png is
its shape (alpha channel of a black square rendered via NSWorkspace.icon(forFile:),
cropped to the solid), and the paper is the mask interior pulled in by a constant distance.
The top and bottom get a frame thicker by RULE_V - RULE, because the system bevel eats about
10% of the black there.
"""
import os
import sys

import numpy as np
from PIL import Image, ImageDraw
from scipy.ndimage import distance_transform_edt

S = 1024
SS = 2                     # supersampling instead of antialiasing, which ImageDraw lacks
PAPER = (247, 247, 244)
INK = (22, 22, 22)
RULE = 53                  # frame thickness on the sides (px of 1024) = 3/58 of the tile as in web/icon.svg
RULE_V = 60                # at the top and bottom

MASK = os.path.join(os.path.dirname(os.path.abspath(__file__)), "icon-mask.png")


def main(out):
    big = S * SS
    mask = np.array(Image.open(MASK).convert("L").resize((big, big), Image.LANCZOS)) > 127
    # pad: the edge of the grid is also an edge of the mask
    dist = distance_transform_edt(np.pad(mask, 1))[1:-1, 1:-1]

    # weight 1 at top/bottom, 0 at the sides; frame thickness blends smoothly between RULE and RULE_V
    t = np.abs(np.linspace(-1, 1, big))
    wv = t[:, None] ** 4 / (t[:, None] ** 4 + t[None, :] ** 4 + 1e-9)
    thick = (RULE + (RULE_V - RULE) * wv) * SS

    px = np.zeros((big, big, 4), np.uint8)
    px[..., :3] = INK
    px[..., 3] = 255
    px[dist > thick, :3] = PAPER
    im = Image.fromarray(px, "RGBA")
    d = ImageDraw.Draw(im)

    k = big / 58               # 64 grid as in web/icon.svg: tile 3..61 = the whole grid
    P = lambda v: big / 2 + (v - 32) * k

    def ring(cx, cy, r, w):
        # ImageDraw draws the outline inward from the box edge -- widen the box by half the thickness
        R = (r + w / 2) * k
        return (P(cx) - R, P(cy) - R, P(cx) + R, P(cy) + R), round(w * k)

    for cx in (25.5, 38.5):
        box, w = ring(cx, 32, 11.5, 4.4)
        d.ellipse(box, outline=INK, width=w)
    # at the lower crossing the left link passes over the right one
    box, w = ring(25.5, 32, 11.5, 8)
    d.arc(box, 35, 80, fill=PAPER, width=w)
    box, w = ring(25.5, 32, 11.5, 4.4)
    d.arc(box, 30, 85, fill=INK, width=w)

    im.resize((S, S), Image.LANCZOS).save(out)


if __name__ == "__main__":
    main(sys.argv[1] if len(sys.argv) > 1 else "icon.png")
