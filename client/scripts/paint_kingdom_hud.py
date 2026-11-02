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


def dock_center(w=440, h=64):
    """The arch above the bar with the round medallion of the battle calculator."""
    S = 3
    mask = Image.new("L", (w * S, h * S), 0)
    d = ImageDraw.Draw(mask)
    d.pieslice((-60 * S, 18 * S, (w + 60) * S, (h * 2 + 40) * S), 180, 360, fill=255)
    d.pieslice((-40 * S, 30 * S, (w + 40) * S, (h * 2 + 52) * S), 180, 360, fill=0)
    d.line((6 * S, (h - 4) * S, (w - 6) * S, (h - 4) * S), fill=255, width=6 * S)
    d.ellipse(((w / 2 - 34) * S, 2 * S, (w / 2 + 34) * S, 66 * S), fill=255)
    arch = emboss(mask.resize((w, h), Image.LANCZOS), blur=5)
    img = arch
    medal = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    md = ImageDraw.Draw(medal)
    cx, cy = w / 2, 28
    md.ellipse((cx - 27, cy - 27, cx + 27, cy + 27), fill=(96, 22, 20, 255), outline=(232, 190, 96, 255), width=3)
    md.ellipse((cx - 20, cy - 24, cx - 4, cy - 12), fill=(255, 150, 120, 110))
    for sgn in (1, -1):
        md.line((cx - 15 * sgn, cy - 12, cx + 15 * sgn, cy + 12), fill=(224, 204, 150, 255), width=4)
    try:
        from PIL import ImageFont
        f = ImageFont.truetype("/System/Library/Fonts/Supplemental/Georgia Bold.ttf", 22)
        md.text((cx, cy + 1), "?", fill=(255, 238, 190, 255), font=f, anchor="mm")
    except OSError:
        pass
    img.alpha_composite(medal)
    save(img, "dock-center.webp")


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


def main():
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
    dock_center()
    socket()
    crest()
    for name, fn in [("chest", icon_chest), ("flask", icon_flask), ("castle", icon_castle), ("mail", icon_mail), ("spyglass", icon_spyglass),
                     ("quill", icon_quill), ("book", icon_book), ("trophy", icon_trophy), ("hash", icon_hash)]:
        save(fn(), f"icon-{name}.webp")


if __name__ == "__main__":
    main()
