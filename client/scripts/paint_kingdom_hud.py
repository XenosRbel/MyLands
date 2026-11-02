#!/usr/bin/env python3
"""Original raster art of the kingdom window HUD (T-042): parchment scroll, carved backdrop, gold frames,
jewelled round buttons, embossed icons, compass and the hanging city plate.

Everything is drawn procedurally with Pillow and numpy: no reference image, no SVG, no other game's art.
Run: python3 client/scripts/paint_kingdom_hud.py   (needs Pillow and numpy)
The output lands in client/public/ui/kingdom/ and is committed. Pending art review like the other prototypes.
"""
import math
from pathlib import Path

import numpy as np
from PIL import Image, ImageChops, ImageDraw, ImageFilter

ROOT = Path(__file__).resolve().parents[2]
OUT = ROOT / "client" / "public" / "ui" / "kingdom"

GOLD = [(0.0, (62, 40, 12)), (0.10, (150, 104, 40)), (0.26, (250, 214, 118)), (0.48, (206, 154, 62)), (0.78, (122, 80, 28)), (1.0, (54, 34, 10))]
LIGHT = np.array([-0.62, -0.78], np.float32)


def fbm(w, h, scales=(6, 12, 24, 48, 96, 192), seed=0, stretch=(1, 1)):
    """Fractal value noise in 0..1; stretch makes the grain longer along x or y."""
    r = np.random.default_rng(seed)
    acc, amp, tot = np.zeros((h, w), np.float32), 1.0, 0.0
    for s in scales:
        gw, gh = max(2, int(w / (s * stretch[0])) + 2), max(2, int(h / (s * stretch[1])) + 2)
        grid = (r.random((gh, gw)) * 255).astype(np.uint8)
        acc += np.asarray(Image.fromarray(grid).resize((w, h), Image.BICUBIC), np.float32) / 255 * amp
        tot += amp
        amp *= 0.55
    return acc / tot


def ramp(t, stops):
    t = np.clip(t, 0, 1)
    out = np.zeros(t.shape + (3,), np.float32)
    for (p0, c0), (p1, c1) in zip(stops, stops[1:]):
        m = (t >= p0) & (t <= p1)
        u = ((t - p0) / (p1 - p0 + 1e-9))[m][:, None]
        out[m] = np.array(c0, np.float32) * (1 - u) + np.array(c1, np.float32) * u
    return out


def to_img(rgb, alpha=None):
    a = np.full(rgb.shape[:2], 255, np.float32) if alpha is None else alpha * 255
    return Image.fromarray(np.dstack([np.clip(rgb, 0, 255), np.clip(a, 0, 255)]).astype(np.uint8), "RGBA")


def bevel(depth, width, stops=GOLD, grain=0.016, seed=1):
    """Shade a band by the depth (pixels from its outer edge): the profile gives the colour, the slope gives the light."""
    gy, gx = np.gradient(depth.astype(np.float32))
    lit = 1.0 + 0.55 * -(gx * LIGHT[0] + gy * LIGHT[1])
    rgb = ramp(depth / width, stops) * lit[..., None]
    rgb *= (1 + (fbm(depth.shape[1], depth.shape[0], (2, 4), seed) - 0.5) * grain * 4)[..., None]
    return rgb


def sdf_round_rect(w, h, x0, y0, x1, y1, r):
    yy, xx = np.mgrid[0:h, 0:w].astype(np.float32)
    cx, cy, hx, hy = (x0 + x1) / 2, (y0 + y1) / 2, (x1 - x0) / 2, (y1 - y0) / 2
    qx, qy = np.abs(xx + 0.5 - cx) - (hx - r), np.abs(yy + 0.5 - cy) - (hy - r)
    return np.hypot(np.maximum(qx, 0), np.maximum(qy, 0)) + np.minimum(np.maximum(qx, qy), 0) - r


def aa(mask_sdf, soft=1.0):
    return np.clip(0.5 - mask_sdf / soft, 0, 1)


def save(img, name, quality=92):
    OUT.mkdir(parents=True, exist_ok=True)
    img.save(OUT / name, "WEBP", quality=quality, method=6)
    print("wrote", name, img.size)


# ---------------------------------------------------------------- gold frame for border-image
def gold_frame(size=192, band=34, radius=30):
    d = -sdf_round_rect(size, size, 0, 0, size, size, radius)  # depth inside the outer edge
    rgb = bevel(np.clip(d, 0, band), band)
    alpha = np.clip(d + 0.5, 0, 1) * np.clip(band - d + 0.5, 0, 1)  # the band only, soft edges
    img = to_img(rgb, alpha)
    for cx, cy in [(band * 0.62, band * 0.62), (size - band * 0.62, band * 0.62), (band * 0.62, size - band * 0.62), (size - band * 0.62, size - band * 0.62)]:
        rivet(img, cx, cy, band * 0.26)
    return img


def rivet(img, cx, cy, r):
    s = int(r * 4)
    yy, xx = np.mgrid[0:s, 0:s].astype(np.float32)
    dx, dy = (xx - s / 2) / (s / 2), (yy - s / 2) / (s / 2)
    rr = np.hypot(dx, dy)
    shade = 1.0 - 0.5 * (dx * 0.6 + dy * 0.78) - 0.35 * rr
    rgb = ramp(np.clip(shade, 0, 1) * 0.55 + 0.1, GOLD) * 1.0
    a = np.clip((1 - rr) * s / 4, 0, 1)
    sprite = to_img(rgb, a)
    sprite = sprite.resize((int(r * 2), int(r * 2)), Image.LANCZOS)
    img.alpha_composite(sprite, (int(cx - r), int(cy - r)))


# ---------------------------------------------------------------- round buttons and plates
def round_button(name, enamel_hi, enamel_lo, size=128):
    yy, xx = np.mgrid[0:size, 0:size].astype(np.float32)
    c = size / 2
    r = np.hypot(xx + 0.5 - c, yy + 0.5 - c)
    R, ring = size / 2 - 2, size * 0.115
    depth = np.clip(R - r, 0, ring)
    rgb = bevel(depth, ring)
    inside = r < R - ring
    # enamel: radial gradient lit from the upper left, dark rim shadow, specular glint
    hx, hy = c - size * 0.16, c - size * 0.2
    t = np.clip(np.hypot(xx - hx, yy - hy) / (size * 0.62), 0, 1)
    enamel = np.array(enamel_hi, np.float32) * (1 - t[..., None]) + np.array(enamel_lo, np.float32) * t[..., None]
    rim = np.clip((r - (R - ring - size * 0.1)) / (size * 0.1), 0, 1)
    enamel *= (1 - 0.45 * rim)[..., None]
    glint = np.clip(1 - np.hypot((xx - c + size * 0.12) / (size * 0.22), (yy - c + size * 0.24) / (size * 0.11)), 0, 1)
    enamel += (glint[..., None] * 120)
    rgb = np.where(inside[..., None], enamel, rgb)
    alpha = np.clip(R - r + 0.5, 0, 1)
    img = to_img(rgb, alpha)
    shadow = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    ImageDraw.Draw(shadow).ellipse((4, 7, size - 2, size), fill=(0, 0, 0, 120))
    shadow = shadow.filter(ImageFilter.GaussianBlur(3))
    shadow.alpha_composite(img)
    save(shadow, name)


def plate(name, w, h, chains=True, pad=0):
    img = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    top = 38 if chains else 0
    if chains:
        d = ImageDraw.Draw(img)
        for cx in (int(w * 0.17), int(w * 0.83)):
            for y in range(0, top + 6, 11):
                d.ellipse((cx - 5, y, cx + 5, y + 14), outline=(92, 64, 24, 255), width=3)
                d.ellipse((cx - 3, y + 2, cx + 3, y + 10), outline=(214, 168, 78, 255), width=1)
    sdf = sdf_round_rect(w, h, 3, top, w - 3, h - 3, min(34, (h - top) / 2))
    depth = np.clip(-sdf, 0, None)
    band = 10
    rgb = bevel(np.clip(depth, 0, band), band)
    yy = np.mgrid[0:h, 0:w][0].astype(np.float32)
    fill = ramp((yy - top) / max(1, h - top), [(0, (74, 52, 34)), (1, (34, 22, 14))]) * (0.9 + 0.2 * fbm(w, h, (3, 7), 4))[..., None]
    rgb = np.where((depth > band)[..., None], fill, rgb)
    body = to_img(rgb, aa(sdf))
    sh = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    ImageDraw.Draw(sh).rounded_rectangle((6, top + 6, w - 2, h), radius=30, fill=(0, 0, 0, 110))
    sh = sh.filter(ImageFilter.GaussianBlur(4))
    sh.alpha_composite(body)
    img.alpha_composite(sh)
    save(img, name)


# ---------------------------------------------------------------- icons
def icon_from_mask(mask, size=128, gloss=True, tint=None):
    """Embossed gold icon with a dark outline from a white-on-black mask drawn at 512 px."""
    big = mask.size[0]
    outline = mask.filter(ImageFilter.MaxFilter(15))
    ys = np.linspace(0, 1, big, dtype=np.float32)[:, None] * np.ones((1, big), np.float32)
    stops = GOLD if tint is None else tint
    body = ramp(0.14 + 0.5 * ys, stops)
    soft = np.asarray(mask.filter(ImageFilter.GaussianBlur(14)), np.float32) / 255
    body *= (0.72 + 0.28 * soft)[..., None]
    rim = np.asarray(ImageChops.subtract(mask, mask.filter(ImageFilter.MinFilter(9))).filter(ImageFilter.GaussianBlur(2)), np.float32) / 255
    body += rim[..., None] * 60
    img = Image.new("RGBA", (big, big), (0, 0, 0, 0))
    out = Image.new("RGBA", (big, big), (36, 20, 6, 255))
    out.putalpha(outline)
    shadow = out.filter(ImageFilter.GaussianBlur(6))
    img.alpha_composite(shadow, (0, 8))
    img.alpha_composite(out)
    img.alpha_composite(to_img(body, np.asarray(mask, np.float32) / 255))
    return img.resize((size, size), Image.LANCZOS)


def canvas():
    m = Image.new("L", (512, 512), 0)
    return m, ImageDraw.Draw(m)


def icon_chest():
    m, d = canvas()
    d.rounded_rectangle((70, 230, 442, 420), 18, fill=255)
    d.pieslice((70, 110, 442, 350), 180, 360, fill=255)
    for x in (150, 256, 362):
        d.rectangle((x - 9, 120, x + 9, 420), fill=0)
    d.line((70, 300, 442, 300), fill=0, width=14)
    d.rounded_rectangle((226, 262, 286, 346), 10, fill=0)
    d.rounded_rectangle((234, 270, 278, 338), 8, fill=255)
    d.ellipse((248, 292, 264, 308), fill=0)
    return icon_from_mask(m)


def icon_flask():
    m, d = canvas()
    d.rectangle((214, 70, 298, 100), fill=255)
    d.rectangle((226, 96, 286, 220), fill=255)
    d.ellipse((96, 190, 416, 470), fill=255)
    d.ellipse((140, 236, 372, 440), fill=0)
    d.rectangle((238, 100, 274, 212), fill=0)
    icon = icon_from_mask(m)
    liq = Image.new("L", (512, 512), 0)
    ImageDraw.Draw(liq).ellipse((136, 232, 376, 444), fill=255)
    ImageDraw.Draw(liq).rectangle((0, 0, 512, 300), fill=0)
    ImageDraw.Draw(liq).ellipse((136, 232, 376, 444), fill=255)
    ImageDraw.Draw(liq).rectangle((0, 0, 512, 296), fill=0)
    yy = np.linspace(0, 1, 512, dtype=np.float32)[:, None] * np.ones((1, 512), np.float32)
    green = ramp((yy - 0.55) * 2.4, [(0, (176, 246, 120)), (1, (44, 150, 52))])
    layer = to_img(green, np.asarray(liq.filter(ImageFilter.GaussianBlur(1)), np.float32) / 255).resize((icon.size[0], icon.size[1]), Image.LANCZOS)
    glass = Image.new("L", (512, 512), 0)
    ImageDraw.Draw(glass).ellipse((136, 232, 376, 444), fill=255)
    glass = glass.resize(icon.size, Image.LANCZOS)
    out = icon.copy()
    out.alpha_composite(layer)
    return out


def icon_castle():
    m, d = canvas()
    d.rectangle((120, 250, 392, 440), fill=255)
    for x0 in (96, 372):
        d.rectangle((x0, 170, x0 + 48, 440), fill=255)
        for k in range(3):
            d.rectangle((x0 + k * 18, 140, x0 + k * 18 + 12, 172), fill=255)
    d.rectangle((216, 130, 296, 250), fill=255)
    for k in range(3):
        d.rectangle((216 + k * 32, 100, 216 + k * 32 + 16, 132), fill=255)
    d.pieslice((206, 300, 306, 400), 180, 360, fill=0)
    d.rectangle((206, 350, 306, 440), fill=0)
    for x, y in ((240, 160), (146, 220), (396, 220)):
        d.rectangle((x, y, x + 14, y + 36), fill=0)
    d.rectangle((60, 440, 452, 462), fill=255)
    return icon_from_mask(m)


def icon_mail():
    m, d = canvas()
    d.rounded_rectangle((60, 130, 452, 400), 22, fill=255)
    d.line((60, 140, 256, 290), fill=0, width=16)
    d.line((452, 140, 256, 290), fill=0, width=16)
    d.line((60, 392, 200, 270), fill=0, width=10)
    d.line((452, 392, 312, 270), fill=0, width=10)
    icon = icon_from_mask(m)
    seal = Image.new("L", (512, 512), 0)
    ImageDraw.Draw(seal).ellipse((206, 250, 306, 350), fill=255)
    wax = ramp(np.linspace(0.2, 1, 512, dtype=np.float32)[:, None] * np.ones((1, 512), np.float32), [(0, (232, 70, 52)), (1, (110, 16, 14))])
    sealimg = to_img(wax, np.asarray(seal.filter(ImageFilter.GaussianBlur(1)), np.float32) / 255).resize(icon.size, Image.LANCZOS)
    icon.alpha_composite(sealimg)
    return icon


def icon_spyglass():
    m = Image.new("L", (512, 512), 0)
    layer = Image.new("L", (512, 512), 0)
    d = ImageDraw.Draw(layer)
    d.rounded_rectangle((56, 214, 200, 300), 14, fill=255)
    d.rounded_rectangle((190, 224, 330, 290), 10, fill=255)
    d.rounded_rectangle((320, 232, 420, 282), 8, fill=255)
    d.rounded_rectangle((410, 238, 456, 276), 8, fill=255)
    for x in (200, 330):
        d.rectangle((x - 3, 220, x + 3, 294), fill=0)
    d.ellipse((60, 224, 90, 290), fill=0)
    layer = layer.rotate(32, resample=Image.BICUBIC, center=(256, 256))
    return icon_from_mask(layer)


def icon_quill():
    m, d = canvas()
    d.polygon([(420, 70), (300, 120), (190, 250), (150, 360), (250, 330), (360, 220)], fill=255)
    d.line((420, 70, 110, 440), fill=0, width=10)
    for t in (0.25, 0.4, 0.55, 0.7):
        x, y = 420 - 310 * t, 70 + 370 * t
        d.line((x, y, x - 70, y + 6), fill=0, width=6)
        d.line((x, y, x + 60, y - 30), fill=0, width=6)
    d.polygon([(110, 440), (90, 480), (140, 452)], fill=255)
    return icon_from_mask(m)


def icon_book():
    m, d = canvas()
    d.polygon([(256, 130), (90, 100), (70, 380), (256, 420)], fill=255)
    d.polygon([(256, 130), (422, 100), (442, 380), (256, 420)], fill=255)
    d.line((256, 130, 256, 420), fill=0, width=12)
    for y in (190, 240, 290, 340):
        d.line((120, y - 12, 232, y + 10), fill=0, width=8)
        d.line((392, y - 12, 280, y + 10), fill=0, width=8)
    d.rectangle((60, 392, 452, 430), fill=255)
    return icon_from_mask(m)


def icon_trophy():
    m, d = canvas()
    d.polygon([(130, 90), (382, 90), (362, 230), (310, 300), (202, 300), (150, 230)], fill=255)
    d.pieslice((246, 250, 520, 330), 0, 360, fill=0) if False else None
    d.arc((46, 100, 170, 230), 90, 270, fill=255, width=26)
    d.arc((342, 100, 466, 230), 270, 90, fill=255, width=26)
    d.rectangle((228, 300, 284, 380), fill=255)
    d.rounded_rectangle((160, 380, 352, 430), 12, fill=255)
    d.line((256, 120, 256, 250), fill=0, width=10)
    return icon_from_mask(m)


def icon_hash():
    m, d = canvas()
    for x in (190, 322):
        d.polygon([(x - 22, 90), (x + 22, 90), (x + 8, 430), (x - 36, 430)], fill=255)
    for y in (190, 320):
        d.rectangle((84, y - 22, 428, y + 22), fill=255)
    return icon_from_mask(m)


# ---------------------------------------------------------------- compass
def compass(size=256):
    yy, xx = np.mgrid[0:size, 0:size].astype(np.float32)
    c = size / 2
    r = np.hypot(xx + 0.5 - c, yy + 0.5 - c)
    R, ring = size / 2 - 3, size * 0.085
    rgb = bevel(np.clip(R - r, 0, ring), ring)
    t = np.clip(r / (R - ring), 0, 1)
    disc = ramp(t, [(0, (86, 60, 36)), (0.7, (50, 33, 20)), (1, (22, 14, 8))]) * (0.9 + 0.2 * fbm(size, size, (3, 8), 9))[..., None]
    rgb = np.where((r < R - ring)[..., None], disc, rgb)
    img = to_img(rgb, np.clip(R - r + 0.5, 0, 1))
    # eight-point star, facets lit from the upper left
    layer = Image.new("RGBA", (size * 2, size * 2), (0, 0, 0, 0))
    d = ImageDraw.Draw(layer)
    cc = size
    for k in range(8):
        ang = math.radians(k * 45 - 90)
        length = size * (0.40 if k % 2 == 0 else 0.25)
        half = math.radians(11 if k % 2 == 0 else 13)
        tip = (cc + math.cos(ang) * length * 2 * 0.62 * 1.6, cc + math.sin(ang) * length * 2 * 0.62 * 1.6)
        l = (cc + math.cos(ang - half * 2.4) * size * 0.16, cc + math.sin(ang - half * 2.4) * size * 0.16)
        rr = (cc + math.cos(ang + half * 2.4) * size * 0.16, cc + math.sin(ang + half * 2.4) * size * 0.16)
        lit = math.cos(ang + math.radians(135))
        d.polygon([(cc, cc), l, tip], fill=(int(214 + 30 * lit), int(190 + 28 * lit), int(142 + 20 * lit), 255))
        d.polygon([(cc, cc), tip, rr], fill=(int(150 - 30 * lit), int(120 - 24 * lit), int(80 - 16 * lit), 255))
    layer = layer.resize((size, size), Image.LANCZOS)
    img.alpha_composite(layer)
    jewel = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    ImageDraw.Draw(jewel).ellipse((c - 15, c - 15, c + 15, c + 15), fill=(160, 26, 24, 255), outline=(236, 190, 90, 255), width=4)
    ImageDraw.Draw(jewel).ellipse((c - 8, c - 9, c - 1, c - 3), fill=(255, 150, 130, 230))
    img.alpha_composite(jewel)
    save(img, "compass.webp")


# ---------------------------------------------------------------- big pieces
def parchment(w=1590, h=860, roll=118):
    base = np.array([226, 202, 154], np.float32)
    n = fbm(w, h, (16, 36, 80, 160, 320), 3)
    fibre = fbm(w, h, (3, 7), 5, stretch=(8, 1))
    rgb = base[None, None, :] * (0.88 + 0.26 * n)[..., None] * (0.97 + 0.05 * fibre)[..., None]
    stain = fbm(w, h, (90, 200, 380), 11)
    rgb *= (1 - np.clip(stain - 0.6, 0, 1) * 0.55)[..., None] * np.array([1, 0.96, 0.88])
    yy, xx = np.mgrid[0:h, 0:w].astype(np.float32)
    edge = np.minimum.reduce([xx, w - xx, yy, h - yy])
    wob = (fbm(w, h, (14, 30, 70), 8) - 0.5) * 30
    burn = np.clip(1 - (edge + wob - 6) / 150, 0, 1) ** 1.6
    rgb *= (1 - 0.62 * burn)[..., None] * np.array([1.0, 0.92, 0.8])[None, None, :] ** burn[..., None]
    alpha = np.clip((edge + wob - 4) / 3, 0, 1)
    # rolled ends: a lit cylinder with spiral rings
    for side in (0, 1):
        x0 = 0 if side == 0 else w - roll
        u = (xx[:, x0:x0 + roll] - x0) / roll
        u = u if side == 0 else 1 - u
        cyl = np.sin(np.clip(u, 0, 1) * math.pi * 0.92 + 0.12)
        shade = 0.45 + 0.62 * cyl
        ring = 0.9 + 0.1 * np.sin(yy[:, :roll] * 0.9 + 4 * fbm(roll, h, (3, 6), 2))
        cs = rgb[:, x0:x0 + roll] * shade[..., None] * ring[..., None]
        rgb[:, x0:x0 + roll] = cs
        # cast shadow of the roll onto the sheet
        sx0 = roll if side == 0 else w - roll - 60
        g = np.linspace(0.55, 1, 60, dtype=np.float32) if side == 0 else np.linspace(1, 0.55, 60, dtype=np.float32)
        rgb[:, sx0:sx0 + 60] *= g[None, :, None]
    # slight curl at the corners
    img = to_img(rgb, alpha)
    save(img, "scroll.webp", 90)


def backdrop(w=2000, h=1080):
    n = fbm(w, h, (3, 6, 14, 40, 120), 21)
    rgb = ramp(n, [(0, (22, 14, 9)), (0.5, (40, 27, 18)), (1, (62, 43, 28))])
    yy, xx = np.mgrid[0:h, 0:w].astype(np.float32)
    vig = np.clip(1 - (np.hypot((xx - w / 2) / (w * 0.62), (yy - h / 2) / (h * 0.7))) ** 2.2, 0.25, 1)
    mask = Image.new("L", (w, h), 0)
    d = ImageDraw.Draw(mask)

    def spiral(cx, cy, scale, turns, flip, rot):
        pts = []
        for i in range(0, 220):
            t = i / 219 * turns * 2 * math.pi
            r = scale * math.exp(-0.17 * (turns * 2 * math.pi - t) * 0.5) * (0.12 + 0.88 * i / 219)
            a = t * flip + rot
            pts.append((cx + r * math.cos(a), cy + r * math.sin(a)))
        d.line(pts, fill=255, width=max(3, int(scale / 22)), joint="curve")

    import random
    r = random.Random(31)
    for side in (0, 1):
        x0 = 20 if side == 0 else w - 300
        for row in range(7):
            cy = 150 + row * 135
            cx = x0 + 150 + r.randint(-30, 30)
            spiral(cx - 55, cy, 60, 1.7, 1 if side == 0 else -1, r.random() * 6)
            spiral(cx + 55, cy + 25, 52, 1.6, -1 if side == 0 else 1, r.random() * 6)
            d.line([(cx - 55, cy + 62), (cx + 55, cy - 28)], fill=255, width=4)
        d.line([(x0 + 150, 40), (x0 + 150, h - 40)], fill=255, width=3)
    mask = mask.filter(ImageFilter.GaussianBlur(1.2))
    m = np.asarray(mask, np.float32) / 255
    hi = np.asarray(ImageChops.offset(mask, -2, -2).filter(ImageFilter.GaussianBlur(1)), np.float32) / 255
    lo = np.asarray(ImageChops.offset(mask, 3, 3).filter(ImageFilter.GaussianBlur(2)), np.float32) / 255
    rgb = rgb * (1 - 0.7 * np.clip(lo - m, 0, 1))[..., None] + np.clip(m, 0, 1)[..., None] * np.array([92, 64, 36], np.float32) * 0.9
    rgb = rgb + np.clip(hi - m, 0, 1)[..., None] * np.array([120, 88, 52], np.float32)
    rgb *= vig[..., None]
    save(to_img(rgb), "backdrop.webp", 88)


def topbar(w=2000, h=72):
    grain = fbm(w, h, (4, 10, 26, 60), 41, stretch=(7, 1))
    rgb = ramp(grain, [(0, (50, 32, 20)), (0.5, (82, 56, 34)), (1, (112, 80, 50))])
    yy = np.mgrid[0:h, 0:w][0].astype(np.float32)
    rgb *= (0.8 + 0.3 * (1 - yy / h))[..., None]
    trim = 11
    depth = np.clip(h - yy, 0, None)  # distance from the bottom edge
    band = np.clip(h - yy, 0, trim)
    g = bevel(np.where(yy > h - trim, trim - band + 0.0, 0.0), trim)
    sel = (yy > h - trim)[..., None]
    rgb = np.where(sel, g, rgb)
    rgb[:2] = rgb[:2] * 0.6 + np.array([210, 168, 96]) * 0.4
    save(to_img(rgb), "topbar.webp", 90)


def medal(w=300, h=104):
    img = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    wing = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    d = ImageDraw.Draw(wing)
    for k in range(7):
        ang = -28 + k * 9
        ln = 96 - k * 7
        ex, ey = 150 - math.cos(math.radians(ang)) * ln, 56 + math.sin(math.radians(ang)) * ln * 0.7
        d.ellipse((min(150, ex), ey - 11, max(150, ex), ey + 11), fill=(214, 168, 78, 255), outline=(98, 66, 22, 255), width=3)
    img.alpha_composite(wing)
    img.alpha_composite(wing.transpose(Image.FLIP_LEFT_RIGHT))
    sdf = sdf_round_rect(w, h, 70, 18, w - 70, h - 14, 34)
    depth = np.clip(-sdf, 0, None)
    rgb = bevel(np.clip(depth, 0, 9), 9)
    yy = np.mgrid[0:h, 0:w][0].astype(np.float32)
    fill = ramp((yy - 18) / (h - 32), [(0, (72, 50, 30)), (1, (28, 18, 10))])
    rgb = np.where((depth > 9)[..., None], fill, rgb)
    img.alpha_composite(to_img(rgb, aa(sdf)))
    save(img, "medal.webp")


# ---------------------------------------------------------------- bottom dock (T-043): the bar, the dragon-wing cluster, the centre ornament
def emboss(mask, stops=GOLD, outline=True, blur=10):
    """Embossed metal from a white-on-black mask of any size: dark outline, lit body, rim light."""
    w, h = mask.size
    ys = np.linspace(0, 1, h, dtype=np.float32)[:, None] * np.ones((1, w), np.float32)
    body = ramp(0.12 + 0.55 * ys, stops)
    soft = np.asarray(mask.filter(ImageFilter.GaussianBlur(blur)), np.float32) / 255
    body *= (0.7 + 0.3 * soft)[..., None]
    rim = np.asarray(ImageChops.subtract(mask, mask.filter(ImageFilter.MinFilter(5))).filter(ImageFilter.GaussianBlur(1.2)), np.float32) / 255
    body += rim[..., None] * 70
    img = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    if outline:
        out = Image.new("RGBA", (w, h), (34, 20, 6, 255))
        out.putalpha(mask.filter(ImageFilter.MaxFilter(7)))
        sh = out.filter(ImageFilter.GaussianBlur(4))
        img.alpha_composite(sh, (0, 5))
        img.alpha_composite(out)
    img.alpha_composite(to_img(body, np.asarray(mask, np.float32) / 255))
    return img


def wood(w, h, seed=2, dark=0.0):
    grain = fbm(w, h, (3, 8, 20, 50, 120), seed, stretch=(9, 1))
    rgb = ramp(grain, [(0, (44, 27, 16)), (0.5, (74, 48, 30)), (1, (108, 74, 46))])
    yy = np.mgrid[0:h, 0:w][0].astype(np.float32)
    rgb *= (1.05 - 0.35 * yy / h - dark)[..., None]
    return rgb


def dock_bar(w=640, h=156):
    """A seamless tile of the carved wooden bar. The top rim is a gold line over a light bevel."""
    half = wood(w // 2, h, 4)
    rgb = np.concatenate([half, half[:, ::-1]], axis=1)  # mirrored: seamless in x
    yy = np.mgrid[0:h, 0:w][0].astype(np.float32)
    rgb *= (0.85 + 0.15 * np.sin(yy * 0.9))[..., None] ** 0.15
    top = np.clip(1 - yy / 14, 0, 1)
    rgb = rgb * (1 - top[..., None]) + ramp(1 - yy / 14 * 0.9, GOLD) * top[..., None] * 0.9
    groove = np.exp(-((yy - 46) ** 2) / 6.0)
    rgb *= (1 - 0.45 * groove)[..., None]
    rgb[-3:] *= 0.5
    save(to_img(rgb), "dock-bar.webp", 90)


def carved(w, h, flip=False, seed=11):
    """The carved end of the bar: wood with spiral scrolls, lit from the upper left."""
    rgb = wood(w, h, seed, 0.05)
    mask = Image.new("L", (w, h), 0)
    d = ImageDraw.Draw(mask)
    import random as _r
    r = _r.Random(seed)
    for k in range(3):
        cx, cy = 50 + k * 46 + r.randint(-6, 6), 40 + (k % 2) * 56
        pts = []
        for i in range(170):
            t = i / 169 * 3.4 * math.pi
            rad = 34 * math.exp(-0.18 * (3.4 * math.pi - t) * 0.5) * (0.14 + 0.86 * i / 169)
            a = t * (1 if not (k % 2) else -1) + k
            pts.append((cx + rad * math.cos(a), cy + rad * math.sin(a)))
        d.line(pts, fill=255, width=4, joint="curve")
    d.line([(8, 78), (w - 8, 78)], fill=255, width=3)
    m = np.asarray(mask.filter(ImageFilter.GaussianBlur(0.9)), np.float32) / 255
    hi = np.asarray(ImageChops.offset(mask, -2, -2).filter(ImageFilter.GaussianBlur(1)), np.float32) / 255
    lo = np.asarray(ImageChops.offset(mask, 3, 3).filter(ImageFilter.GaussianBlur(1.6)), np.float32) / 255
    rgb = rgb * (1 - 0.6 * np.clip(lo - m, 0, 1))[..., None] + np.clip(m, 0, 1)[..., None] * np.array([96, 66, 38], np.float32) * 0.85 + np.clip(hi - m, 0, 1)[..., None] * 95
    yy = np.mgrid[0:h, 0:w][0].astype(np.float32)
    top = np.clip(1 - yy / 14, 0, 1)
    rgb = rgb * (1 - top[..., None]) + ramp(1 - yy / 14 * 0.9, GOLD) * top[..., None] * 0.9
    fade = np.clip(np.linspace(0, 1, w, dtype=np.float32) * 5, 0, 1) if flip else np.clip((1 - np.linspace(0, 1, w, dtype=np.float32)) * 5, 0, 1)
    img = to_img(rgb, fade[None, :] * np.ones((h, 1), np.float32))
    return img.transpose(Image.FLIP_LEFT_RIGHT) if flip else img


def dock_cluster(w=380, h=175):
    """The dragon-wing frame behind the five round buttons: a gold plate with a dark mesh and two wings."""
    S = 4
    W, H = w * S, h * S
    mask = Image.new("L", (W, H), 0)
    d = ImageDraw.Draw(mask)
    # the plate: a wide rounded body, the lower edge flat on the bar
    d.rounded_rectangle((20 * S, 40 * S, (w - 20) * S, (h - 4) * S), radius=46 * S, fill=255)
    d.rounded_rectangle((30 * S, 50 * S, (w - 30) * S, (h - 14) * S), radius=38 * S, fill=0)
    # wings: three tall feathers leaning out at the left, mirrored to the right
    for k in range(3):
        x0 = 8 + k * 10
        d.arc((x0 * S, (6 + k * 14) * S, (x0 + 78 - k * 12) * S, (h - 20 - k * 6) * S), 100, 270, fill=255, width=(9 - k * 2) * S)
    mask = ImageChops.lighter(mask, mask.transpose(Image.FLIP_LEFT_RIGHT))
    body = emboss(mask.resize((w * 2, h * 2), Image.LANCZOS), blur=6).resize((w, h), Image.LANCZOS)
    # the dark mesh inside the plate
    yy, xx = np.mgrid[0:h, 0:w].astype(np.float32)
    inner = aa(sdf_round_rect(w, h, 30, 50, w - 30, h - 14, 38), 1.5)
    diamond = (np.abs(((xx + yy) % 18) - 9) < 1.1) | (np.abs(((xx - yy) % 18) - 9) < 1.1)
    base = ramp(0.55 + 0.25 * (yy / h), [(0, (40, 44, 28)), (1, (22, 22, 14))]) * (0.9 + 0.2 * fbm(w, h, (4, 10), 7))[..., None]
    mesh = np.where(diamond[..., None], base * 1.55 + np.array([24, 20, 6]), base)
    plate = to_img(mesh, inner)
    out = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    sh = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    ImageDraw.Draw(sh).rounded_rectangle((26, 52, w - 22, h - 4), 40, fill=(0, 0, 0, 120))
    out.alpha_composite(sh.filter(ImageFilter.GaussianBlur(5)))
    out.alpha_composite(plate)
    out.alpha_composite(body)
    save(out, "dock-cluster.webp")


def socket(size=120):
    """The empty round socket beside the hero card: a dark bowl in an iron-gold ring."""
    yy, xx = np.mgrid[0:size, 0:size].astype(np.float32)
    c = size / 2
    r = np.hypot(xx + 0.5 - c, yy + 0.5 - c)
    R, ring = size / 2 - 2, size * 0.16
    rgb = bevel(np.clip(R - r, 0, ring), ring, [(0, (38, 36, 30)), (0.2, (120, 112, 92)), (0.5, (74, 68, 54)), (1, (24, 22, 18))])
    bowl = ramp(np.clip(r / (R - ring), 0, 1), [(0, (8, 8, 8)), (0.8, (18, 16, 14)), (1, (44, 40, 32))])
    glint = np.clip(1 - np.hypot((xx - c + size * 0.12) / (size * 0.3), (yy - c + size * 0.22) / (size * 0.12)), 0, 1)
    bowl += glint[..., None] * 26
    rgb = np.where((r < R - ring)[..., None], bowl, rgb)
    save(to_img(rgb, np.clip(R - r + 0.5, 0, 1)), "dock-socket.webp")


def crest(w=120, h=145):
    """The silver frame of the emblem card."""
    d = -sdf_round_rect(w, h, 0, 0, w, h, 6)
    band = 9
    rgb = bevel(np.clip(d, 0, band), band, [(0, (30, 30, 34)), (0.15, (150, 152, 160)), (0.35, (236, 238, 244)), (0.6, (150, 154, 164)), (1, (40, 42, 48))])
    yy = np.mgrid[0:h, 0:w][0].astype(np.float32)
    fill = ramp(yy / h, [(0, (96, 100, 108)), (1, (40, 42, 48))]) * (0.9 + 0.2 * fbm(w, h, (3, 8), 12))[..., None]
    rgb = np.where((d > band)[..., None], fill, rgb)
    save(to_img(rgb, np.clip(d + 0.5, 0, 1)), "dock-crest.webp")


# ---------------------------------------------------------------- grey pictograms of the science tree (T-044)
GREY = [(0.0, (26, 26, 26)), (0.10, (118, 118, 118)), (0.26, (236, 236, 236)), (0.5, (172, 172, 172)), (0.78, (98, 98, 98)), (1.0, (36, 36, 36))]


def sci(fn):
    """Run a drawing function that returns a mask and emboss it in grey."""
    m, d = canvas()
    fn(d)
    return icon_from_mask(m, tint=GREY)


def _rot(d, poly, cx, cy, deg):
    a = math.radians(deg)
    return [(cx + (x - cx) * math.cos(a) - (y - cy) * math.sin(a), cy + (x - cx) * math.sin(a) + (y - cy) * math.cos(a)) for x, y in poly]


def sci_hammers(d):
    for deg in (40, -40):
        d.polygon(_rot(d, [(238, 90), (274, 90), (274, 440), (238, 440)], 256, 256, deg), fill=255)
        d.polygon(_rot(d, [(170, 70), (342, 70), (342, 150), (170, 150)], 256, 256, deg), fill=255)


def sci_shovel(d):
    d.polygon(_rot(d, [(244, 40), (268, 40), (268, 330), (244, 330)], 256, 256, 35), fill=255)
    d.polygon(_rot(d, [(190, 300), (322, 300), (300, 460), (256, 480), (212, 460)], 256, 256, 35), fill=255)
    d.polygon(_rot(d, [(214, 30), (298, 30), (298, 70), (214, 70)], 256, 256, 35), fill=255)


def sci_mallet(d):
    d.polygon(_rot(d, [(240, 200), (272, 200), (272, 470), (240, 470)], 256, 256, 30), fill=255)
    d.polygon(_rot(d, [(150, 90), (362, 90), (362, 220), (150, 220)], 256, 256, 30), fill=255)


def sci_helmet(d):
    d.pieslice((110, 90, 402, 390), 180, 360, fill=255)
    d.rectangle((110, 240, 402, 400), fill=255)
    d.polygon([(110, 400), (402, 400), (370, 450), (142, 450)], fill=255)
    d.rectangle((236, 250, 276, 400), fill=0)
    d.line((150, 300, 362, 300), fill=0, width=10)


def sci_bow(d):
    d.arc((120, 60, 420, 460), 270, 90, fill=255, width=26)
    d.line((270, 80, 270, 440), fill=255, width=7)
    d.line((90, 440, 420, 90), fill=255, width=12)
    d.polygon([(420, 70), (450, 70), (440, 120), (390, 100)], fill=255)


def sci_key(d):
    d.ellipse((90, 90, 250, 250), outline=255, width=34)
    d.rectangle((226, 224, 440, 260), fill=255)
    d.rectangle((372, 250, 400, 320), fill=255)
    d.rectangle((412, 250, 440, 300), fill=255)


def sci_crown(d):
    d.polygon([(90, 400), (90, 160), (190, 270), (256, 110), (322, 270), (422, 160), (422, 400)], fill=255)
    d.rectangle((90, 400, 422, 450), fill=255)
    for x in (130, 256, 382):
        d.ellipse((x - 14, 340, x + 14, 368), fill=0)


def sci_horseshoe(d):
    d.arc((110, 90, 402, 430), 150, 390, fill=255, width=56)
    for deg in (150, 200, 340, 30):
        a = math.radians(deg)
        d.ellipse((256 + 118 * math.cos(a) - 9, 262 + 150 * math.sin(a) - 9, 256 + 118 * math.cos(a) + 9, 262 + 150 * math.sin(a) + 9), fill=0)


def sci_wing(d):
    for k in range(5):
        d.polygon(_rot(d, [(256, 400), (150 + k * 16, 120 + k * 36), (190 + k * 18, 110 + k * 36), (292, 390)], 256, 400, -10 + k * 4), fill=255)
    d.polygon([(256, 420), (430, 220), (452, 250), (300, 430)], fill=255)


def sci_tower(d):
    d.rectangle((170, 140, 342, 450), fill=255)
    for x in (160, 230, 300):
        d.rectangle((x, 90, x + 50, 150), fill=255)
    d.pieslice((220, 330, 292, 450), 180, 360, fill=0)
    d.rectangle((220, 390, 292, 450), fill=0)
    d.rectangle((244, 200, 268, 260), fill=0)


def sci_pickaxe(d):
    d.polygon(_rot(d, [(244, 120), (272, 120), (272, 460), (244, 460)], 256, 256, 35), fill=255)
    d.arc((90, 70, 420, 330), 200, 340, fill=255, width=40)


def sci_house(d):
    d.polygon([(70, 260), (256, 90), (442, 260)], fill=255)
    d.rectangle((120, 250, 392, 440), fill=255)
    d.rectangle((226, 330, 286, 440), fill=0)
    d.rectangle((140, 290, 190, 340), fill=0)


def sci_bishop(d):
    d.ellipse((216, 70, 296, 150), fill=255)
    d.polygon([(256, 140), (330, 300), (300, 380), (212, 380), (182, 300)], fill=255)
    d.rectangle((150, 380, 362, 430), fill=255)
    d.line((220, 150, 292, 220), fill=0, width=10)


def sci_coins(d):
    d.ellipse((90, 300, 330, 440), fill=255)
    d.ellipse((150, 220, 390, 360), fill=255)
    d.ellipse((190, 130, 430, 270), fill=255)
    for box in ((110, 320, 310, 420), (170, 240, 370, 340), (210, 150, 410, 250)):
        d.ellipse(box, outline=0, width=8)


def sci_eye(d):
    d.pieslice((70, 140, 442, 560), 200, 340, fill=255)
    d.pieslice((70, -50, 442, 372), 20, 160, fill=255)
    d.ellipse((196, 196, 316, 316), fill=0)
    d.ellipse((226, 226, 286, 286), fill=255)


def sci_cart(d):
    d.rectangle((110, 190, 400, 330), fill=255)
    d.arc((120, 90, 390, 330), 180, 360, fill=255, width=26)
    for cx in (170, 340):
        d.ellipse((cx - 56, 320, cx + 56, 432), fill=255)
        d.ellipse((cx - 22, 354, cx + 22, 398), fill=0)


def sci_cross(d):
    d.rectangle((216, 90, 296, 430), fill=255)
    d.rectangle((120, 190, 392, 270), fill=255)


def sci_people(d):
    for cx, top in ((150, 200), (256, 150), (362, 200)):
        d.ellipse((cx - 44, top - 10, cx + 44, top + 78), fill=255)
        d.pieslice((cx - 70, top + 90, cx + 70, top + 330), 180, 360, fill=255)


def sci_sword(d):
    d.polygon([(250, 60), (274, 60), (292, 340), (232, 340)], fill=255)
    d.rectangle((160, 340, 364, 372), fill=255)
    d.rectangle((244, 372, 280, 450), fill=255)
    d.ellipse((232, 440, 292, 490), fill=255)


def sci_trowel(d):
    d.polygon(_rot(d, [(140, 200), (370, 200), (256, 360)], 256, 256, 35), fill=255)
    d.rectangle((244, 340, 268, 470), fill=255)
    d.rectangle((120, 440, 400, 480), fill=255)


SCI_ICONS = [sci_hammers, sci_shovel, sci_mallet, sci_helmet, sci_bow, sci_key, sci_crown, sci_horseshoe, sci_wing, sci_tower, sci_pickaxe,
             sci_house, sci_bishop, sci_coins, sci_eye, sci_cart, sci_cross, sci_people, sci_sword, sci_trowel]


def science_icons():
    for fn in SCI_ICONS:
        save(sci(fn), "sci-" + fn.__name__[4:] + ".webp")


def science_frame(size=128):
    """The dark tile of a science node: a stone square with studs in the corners and a shaded face."""
    yy, xx = np.mgrid[0:size, 0:size].astype(np.float32)
    d = -sdf_round_rect(size, size, 0, 0, size, size, 6)
    band = 7
    rgb = bevel(np.clip(d, 0, band), band, [(0, (20, 20, 20)), (0.2, (150, 150, 150)), (0.4, (70, 70, 70)), (1, (22, 22, 22))])
    face = ramp(yy / size, [(0, (84, 84, 84)), (1, (44, 44, 44))]) * (0.9 + 0.2 * fbm(size, size, (3, 8), 21))[..., None]
    rgb = np.where((d > band)[..., None], face, rgb)
    img = to_img(rgb, np.clip(d + 0.5, 0, 1))
    for cx, cy in ((9, 9), (size - 9, 9), (9, size - 9), (size - 9, size - 9)):
        ImageDraw.Draw(img).ellipse((cx - 5, cy - 5, cx + 5, cy + 5), fill=(16, 16, 16, 255), outline=(170, 170, 170, 255))
    save(img, "sci-frame.webp")


def science_medal(size=256):
    """The round laurel medal of a specialisation: an iron ring with leaves and a dark bowl."""
    yy, xx = np.mgrid[0:size, 0:size].astype(np.float32)
    c = size / 2
    r = np.hypot(xx + 0.5 - c, yy + 0.5 - c)
    R, ring = size / 2 - 4, size * 0.13
    iron = [(0, (18, 18, 18)), (0.2, (150, 150, 150)), (0.45, (74, 74, 74)), (1, (22, 22, 22))]
    rgb = bevel(np.clip(R - r, 0, ring), ring, iron)
    bowl = ramp(np.clip(r / (R - ring), 0, 1), [(0, (52, 52, 52)), (0.7, (22, 22, 22)), (1, (8, 8, 8))])
    rgb = np.where((r < R - ring)[..., None], bowl, rgb)
    img = to_img(rgb, np.clip(R - r + 0.5, 0, 1))
    leaves = Image.new("L", (size * 2, size * 2), 0)
    d = ImageDraw.Draw(leaves)
    for side in (-1, 1):
        for k in range(9):
            a = math.radians(200 + k * 17) if side < 0 else math.radians(-20 - k * 17)
            cx, cy = size + side * 0 + math.cos(a) * size * 0.95, size + math.sin(a) * size * 0.95
            d.ellipse((cx - 26, cy - 14, cx + 26, cy + 14), fill=255)
    lf = emboss(leaves.resize((size, size), Image.LANCZOS), stops=GREY, blur=4)
    img.alpha_composite(lf)
    save(img, "sci-medal.webp")


def wheel(w=520, h=480):
    """The action wheel: a gold vine ring holding six round sockets, like the menu of a building or a field in the original."""
    ss = 2
    W, H = w * ss, h * ss
    m = Image.new("L", (W, H), 0)
    d = ImageDraw.Draw(m)
    cx, cy = 260 * ss, 235 * ss
    outer = [(260, 80), (110, 190), (410, 190), (165, 355), (355, 355)]
    for deg in range(0, 360, 2):
        a = np.radians(deg)
        x, y = cx + np.cos(a) * 160 * ss, cy + np.sin(a) * 150 * ss
        d.ellipse((x - 15 * ss, y - 15 * ss, x + 15 * ss, y + 15 * ss), fill=255)
    for deg in range(0, 360, 3):
        a = np.radians(deg)
        x, y = cx + np.cos(a) * 92 * ss, cy + np.sin(a) * 88 * ss
        d.ellipse((x - 7 * ss, y - 7 * ss, x + 7 * ss, y + 7 * ss), fill=255)
    for x, y in outer + [(260, 235)]:
        d.ellipse(((x - 76) * ss, (y - 76) * ss, (x + 76) * ss, (y + 76) * ss), fill=255)
    # curls on the outside of the ring
    for deg in range(20, 360, 72):
        a = np.radians(deg)
        x, y = cx + np.cos(a) * 205 * ss, cy + np.sin(a) * 195 * ss
        d.ellipse((x - 12 * ss, y - 12 * ss, x + 12 * ss, y + 12 * ss), fill=255)
    m = m.resize((w, h), Image.LANCZOS)
    img = emboss(m, blur=6)
    dark = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    dd = ImageDraw.Draw(dark)
    for x, y in outer + [(260, 235)]:
        dd.ellipse((x - 66, y - 66, x + 66, y + 66), fill=(20, 12, 6, 255))
    img.alpha_composite(dark)
    save(img, "wheel.webp")


def cell_hex(w=360):
    """Outline of one projected city cell: the board is drawn on the scene background, the cells only show their borders."""
    pts = [(np.cos(np.pi * k / 3), np.sin(np.pi * k / 3)) for k in range(6)]
    rot = np.pi / 6
    pr = [(x * np.cos(rot) - y * np.sin(rot), (x * np.sin(rot) + y * np.cos(rot)) * 0.72) for x, y in pts]
    minx, maxx = min(p[0] for p in pr), max(p[0] for p in pr)
    miny, maxy = min(p[1] for p in pr), max(p[1] for p in pr)
    h = round(w * (maxy - miny) / (maxx - minx))
    ss = 3
    poly = [((x - minx) / (maxx - minx) * w * ss, (y - miny) / (maxy - miny) * h * ss) for x, y in pr]
    m = Image.new("L", (w * ss, h * ss), 0)
    ImageDraw.Draw(m).polygon(poly, outline=255, width=3 * ss)
    m = m.resize((w, h), Image.LANCZOS)
    img = Image.new("RGBA", (w, h), (255, 244, 214, 0))
    img.putalpha(m.point(lambda v: int(v * 0.75)))
    save(img, "cell-hex.webp")


def main():
    import sys
    if sys.argv[1:] == ["cell-hex"]:
        cell_hex()
        return
    if sys.argv[1:] == ["wheel"]:
        round_button("wheel-slot.webp", (150, 40, 34), (24, 4, 4), 128)
        round_button("wheel-small.webp", (138, 98, 62), (40, 26, 14), 64)
        wheel()
        return
    gold = gold_frame()
    save(gold, "gold-frame.webp")
    round_button("btn-red.webp", (236, 78, 56), (78, 10, 8))
    round_button("btn-brown.webp", (138, 98, 62), (40, 26, 14))
    round_button("btn-green.webp", (96, 168, 84), (22, 62, 28))
    plate("plate.webp", 460, 118)
    medal()
    compass()
    parchment()
    backdrop()
    topbar()
    dock_bar()
    save(carved(190, 156), "dock-side-left.webp")
    save(carved(190, 156, flip=True), "dock-side-right.webp")
    dock_cluster()
    socket()
    crest()
    science_icons()
    science_frame()
    science_medal()
    round_button("wheel-slot.webp", (150, 40, 34), (24, 4, 4), 128)
    round_button("wheel-small.webp", (138, 98, 62), (40, 26, 14), 64)
    wheel()
    cell_hex()
    for name, fn in [("chest", icon_chest), ("flask", icon_flask), ("castle", icon_castle), ("mail", icon_mail), ("spyglass", icon_spyglass),
                     ("quill", icon_quill), ("book", icon_book), ("trophy", icon_trophy), ("hash", icon_hash)]:
        save(fn(), f"icon-{name}.webp")


if __name__ == "__main__":
    main()
