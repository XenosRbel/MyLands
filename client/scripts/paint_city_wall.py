"""Our own stand-in city wall, drawn with Pillow: a stone wall piece with towers at its ends and a gate in the same style.
Raster output only (public/ui/city/*.webp). Run: python scripts/paint_city_wall.py"""
from pathlib import Path

import numpy as np
from PIL import Image, ImageDraw, ImageFilter

OUT = Path(__file__).resolve().parents[1] / "public/ui/city"
SS = 2  # supersampling


def stone(w, h, seed, base=(150, 140, 124)):
    """A block texture: rows of blocks with mortar lines and a tone per block."""
    rng = np.random.default_rng(seed)
    img = Image.new("RGB", (w, h), base)
    d = ImageDraw.Draw(img)
    row_h = 22 * SS
    for r, y in enumerate(range(0, h, row_h)):
        x = -(r % 2) * 26 * SS
        while x < w:
            bw = int(rng.integers(40, 62)) * SS
            t = int(rng.integers(-14, 14))
            d.rectangle((x, y, x + bw, y + row_h), fill=tuple(max(0, min(255, c + t)) for c in base), outline=(86, 78, 68), width=SS)
            x += bw
    a = np.asarray(img, np.float32)
    shade = np.linspace(1.12, 0.78, h, dtype=np.float32)[:, None, None]  # lit top, dark foot
    a *= shade
    a += (rng.random((h, w, 1), dtype=np.float32) - 0.5) * 14
    return Image.fromarray(np.clip(a, 0, 255).astype(np.uint8))


def paste_shape(canvas, tex, mask_draw):
    mask = Image.new("L", canvas.size, 0)
    mask_draw(ImageDraw.Draw(mask))
    canvas.paste(tex, (0, 0), mask)
    return mask


def tower(canvas, x0, x1, top, bottom, seed):
    tex = stone(*canvas.size, seed)
    w = x1 - x0
    mer = w // 5

    def shape(d):
        d.rectangle((x0, top + 30 * SS, x1, bottom), fill=255)
        for i in range(0, 5, 2):  # merlons
            d.rectangle((x0 + i * mer, top, x0 + (i + 1) * mer, top + 34 * SS), fill=255)
    m = paste_shape(canvas, tex, shape)
    ImageDraw.Draw(canvas).rectangle((x0, top + 28 * SS, x1, top + 33 * SS), fill=(205, 196, 178))  # the lip
    return m


def wall(w=512, h=200, gate=None):
    W, H = w * SS, h * SS
    canvas = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    rgb = Image.new("RGB", (W, H))
    tow = 46 * SS
    body_top, body_bot = 78 * SS, 188 * SS
    if gate is None:
        tex = stone(W, H, 3)

        def body(d):
            d.rectangle((0, body_top + 14 * SS, W, body_bot), fill=255)
            step = 46 * SS
            for x in range(tow, W - tow, step):  # merlons along the top
                d.rectangle((x + 8 * SS, body_top - 6 * SS, x + step - 8 * SS, body_top + 16 * SS), fill=255)
        paste_shape(rgb, tex, body)
        mask_all = Image.new("L", (W, H), 0)
        body(ImageDraw.Draw(mask_all))
        tower_m = [tower(rgb, 0, tow, 36 * SS, body_bot + 2 * SS, 5), tower(rgb, W - tow, W, 36 * SS, body_bot + 2 * SS, 6)]
        alpha = mask_all
        for t in tower_m:
            alpha = Image.fromarray(np.maximum(np.asarray(alpha), np.asarray(t)))
        ImageDraw.Draw(rgb).line((tow, body_top + 15 * SS, W - tow, body_top + 15 * SS), fill=(205, 196, 178), width=3 * SS)
    else:
        # the gate: two taller towers and an arch between them; "open" shows the dark passage, "closed" a plank door
        tow = 78 * SS
        top = 10 * SS
        tex = stone(W, H, 9)
        mask_all = Image.new("L", (W, H), 0)

        def body(d):
            d.rectangle((tow - 4 * SS, 70 * SS, W - tow + 4 * SS, body_bot), fill=255)
        paste_shape(rgb, tex, body)
        body(ImageDraw.Draw(mask_all))
        tm = [tower(rgb, 0, tow, top, body_bot + 2 * SS, 11), tower(rgb, W - tow, W, top, body_bot + 2 * SS, 12)]
        alpha = mask_all
        for t in tm:
            alpha = Image.fromarray(np.maximum(np.asarray(alpha), np.asarray(t)))
        d = ImageDraw.Draw(rgb)
        ax0, ax1 = tow + 34 * SS, W - tow - 34 * SS
        arch_top = 96 * SS
        d.rounded_rectangle((ax0 - 8 * SS, arch_top - 8 * SS, ax1 + 8 * SS, body_bot + 20 * SS), radius=60 * SS, fill=(205, 196, 178))
        d.rounded_rectangle((ax0, arch_top, ax1, body_bot + 24 * SS), radius=52 * SS, fill=(28, 22, 18) if gate == "open" else (96, 64, 36))
        if gate == "closed":
            for x in range(ax0 + 14 * SS, ax1, 22 * SS):
                d.line((x, arch_top + 10 * SS, x, body_bot), fill=(58, 38, 20), width=2 * SS)
            d.line((ax0, 140 * SS, ax1, 140 * SS), fill=(40, 40, 44), width=5 * SS)
        alpha = Image.fromarray(np.maximum(np.asarray(alpha), np.asarray(Image.new("L", (W, H), 0))))
    canvas = rgb.convert("RGBA")
    canvas.putalpha(alpha.filter(ImageFilter.GaussianBlur(0.6 * SS)))
    shadow = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    shadow.putalpha(alpha.filter(ImageFilter.GaussianBlur(5 * SS)).point(lambda v: int(v * 0.4)))
    out = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    out.alpha_composite(shadow, (0, 4 * SS))
    out.alpha_composite(canvas)
    return out.resize((w, h), Image.LANCZOS)


def side(w=64, h=240):
    """The wall seen end-on, for sides that run along the line of sight: a stone column with two merlons on top."""
    W, H = w * SS, h * SS
    rgb = stone(W, H, 21)
    mask = Image.new("L", (W, H), 0)
    d = ImageDraw.Draw(mask)
    d.rectangle((0, 44 * SS, W, 228 * SS), fill=255)
    d.rectangle((0, 22 * SS, 20 * SS, 48 * SS), fill=255)
    d.rectangle((W - 20 * SS, 22 * SS, W, 48 * SS), fill=255)
    ImageDraw.Draw(rgb).rectangle((0, 44 * SS, W, 49 * SS), fill=(205, 196, 178))  # the lip
    img = rgb.convert("RGBA")
    img.putalpha(mask.filter(ImageFilter.GaussianBlur(0.6 * SS)))
    shadow = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    shadow.putalpha(mask.filter(ImageFilter.GaussianBlur(4 * SS)).point(lambda v: int(v * 0.4)))
    out = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    out.alpha_composite(shadow, (0, 3 * SS))
    out.alpha_composite(img)
    return out.resize((w, h), Image.LANCZOS)


def main():
    OUT.mkdir(parents=True, exist_ok=True)
    for name, img in [("wall", wall()), ("gate_closed", wall(512, 220, "closed")), ("gate_open", wall(512, 220, "open")), ("wall_side", side())]:
        img.save(OUT / f"{name}.webp", "WEBP", quality=94, method=6)
        print("wrote", name, img.size)


if __name__ == "__main__":
    main()
