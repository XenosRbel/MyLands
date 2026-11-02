"""Seamless ground textures for the city board, made from the interior of the hex cell textures.

Random feathered patches are laid on a torus, so the result repeats without a seam and without a visible stamp.
Run: python scripts/make_ground_tiles.py  (writes public/ui/ground/<terrain>.webp)"""
from pathlib import Path

import numpy as np
from PIL import Image

ROOT = Path(__file__).resolve().parents[2]
SRC = ROOT / "packs/mylands/assets/terrain/cells_hex"
OUT = Path(__file__).resolve().parents[1] / "public/ui/ground"
SIZE, PATCH, COUNT = 512, 144, 120


def feather(n):
    t = np.linspace(-1, 1, n)
    w = np.clip(1.25 - np.hypot(*np.meshgrid(t, t)), 0, 1)
    return ((w * w * (3 - 2 * w)) ** 3)[..., None]  # a sharp winner keeps the detail; averaging many patches would blur it


def make(terrain, seed):
    rng = np.random.default_rng(seed)
    tile = np.asarray(Image.open(SRC / f"cell_terrain_{terrain}.webp").convert("RGB"), np.float32)
    inner = tile[8:216, 64:192]  # fully inside the hex: 208 x 128
    mean = inner.reshape(-1, 3).mean(0)
    base = 0.02  # a pixel no patch reaches takes the mean colour instead of turning black
    acc = np.broadcast_to(mean * base, (SIZE, SIZE, 3)).copy()
    wgt = np.full((SIZE, SIZE, 1), base, np.float32)
    f = feather(PATCH)
    for _ in range(COUNT):
        y = rng.integers(0, inner.shape[0] - PATCH + 1) if inner.shape[0] > PATCH else 0
        p = np.array(Image.fromarray(inner[y:y + PATCH, :].astype(np.uint8)).resize((PATCH, PATCH), Image.LANCZOS), np.float32)
        if rng.random() < 0.5:
            p = p[:, ::-1]
        if rng.random() < 0.5:
            p = p[::-1]
        oy, ox = rng.integers(0, SIZE, 2)
        ys, xs = (oy + np.arange(PATCH)) % SIZE, (ox + np.arange(PATCH)) % SIZE
        jitter = rng.random() * 0.15 + 0.85  # later patches win a little more often
        acc[np.ix_(ys, xs)] += p * f * jitter
        wgt[np.ix_(ys, xs)] += f * jitter
    out = acc / wgt
    out += mean - out.reshape(-1, 3).mean(0)  # keep the colour of the source
    return Image.fromarray(np.clip(out, 0, 255).astype(np.uint8))


def main():
    OUT.mkdir(parents=True, exist_ok=True)
    for i, terrain in enumerate(["mountains", "forest", "steppe", "desert", "underground"]):
        make(terrain, 7 + i).save(OUT / f"{terrain}.webp", "WEBP", quality=92, method=6)
        print("wrote", terrain)


if __name__ == "__main__":
    main()
