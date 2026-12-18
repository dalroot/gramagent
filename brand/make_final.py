#!/usr/bin/env python3
"""AgentGram final brand: geometric logo set + banner."""
from PIL import Image, ImageDraw, ImageFont, ImageFilter
import os

OUT = os.path.expanduser("~/workspace/gramagent/brand/final")
os.makedirs(OUT, exist_ok=True)
NAVY = (7, 17, 32); NAVY2 = (11, 27, 48)
CYAN = (0, 209, 255); WHITE = (240, 248, 255); MUTED = (148, 180, 205)

def lerp(a, b, t): return tuple(int(a[i] + (b[i] - a[i]) * t) for i in range(3))

def gradient_bg(w, h, top=NAVY, bottom=NAVY2):
    img = Image.new("RGB", (w, h), top); d = ImageDraw.Draw(img)
    for y in range(h): d.line([(0, y), (w, y)], fill=lerp(top, bottom, y / max(h - 1, 1)))
    return img

def draw_plane(d, cx, cy, s, fill=CYAN):
    p1 = (cx - s * 0.95, cy + s * 0.10); p2 = (cx + s * 1.05, cy - s * 0.75)
    p3 = (cx + s * 0.18, cy + s * 0.95); p4 = (cx - s * 0.08, cy + s * 0.28)
    d.polygon([p1, p2, p4], fill=fill)
    d.polygon([p4, p2, p3], fill=lerp(fill, (0, 60, 110), 0.35))
    d.line([p4, p2], fill=lerp(fill, WHITE, 0.25), width=max(3, int(s * 0.05)))
    return p1, p2, p3, p4

def circuit(d, points, w=10, color=CYAN, bg=NAVY):
    d.line(points, fill=color, width=w, joint="curve")
    for (x, y) in points:
        r = w * 1.5
        d.ellipse([x - r, y - r, x + r, y + r], fill=bg, outline=color, width=max(3, w // 2))
        d.ellipse([x - r * 0.38, y - r * 0.38, x + r * 0.38, y + r * 0.38], fill=color)

def node(d, x, y, r, bg=NAVY):
    d.ellipse([x - r, y - r, x + r, y + r], fill=bg, outline=CYAN, width=max(4, int(r // 3)))
    d.ellipse([x - r * 0.4, y - r * 0.4, x + r * 0.4, y + r * 0.4], fill=WHITE)

def make_logo(S=1024, transparent=False):
    if transparent:
        img = Image.new("RGBA", (S, S), (0, 0, 0, 0))
    else:
        img = gradient_bg(S, S).convert("RGBA")
        gl = Image.new("RGB", (S, S), (0, 0, 0)); gd = ImageDraw.Draw(gl)
        gd.ellipse([S * 0.16, S * 0.16, S * 0.84, S * 0.84], fill=(0, 55, 85))
        base = gradient_bg(S, S)
        img = Image.blend(base, Image.blend(base, gl.filter(ImageFilter.GaussianBlur(60)), 0.85), 0.55).convert("RGBA")
    d = ImageDraw.Draw(img)
    u = S / 1024.0
    # two bold circuit traces (fewer, bolder than v1)
    circuit(d, [(198 * u, 742 * u), (198 * u, 626 * u), (312 * u, 626 * u)], w=int(13 * u) or 3)
    circuit(d, [(844 * u, 262 * u), (722 * u, 262 * u), (722 * u, 388 * u)], w=int(13 * u) or 3)
    if not transparent:
        for gx in range(120, 920, 80):
            for gy in range(120, 920, 80):
                if (gx + gy) % 160 == 0:
                    r = 3 * u or 1
                    d.ellipse([gx * u - r, gy * u - r, gx * u + r, gy * u + r], fill=(28, 58, 88))
    # bigger plane
    draw_plane(d, 512 * u, 498 * u, 330 * u, fill=CYAN)
    # three bold agent nodes: nose, tail, lower tip
    node(d, 836 * u, 262 * u, 28 * u)
    node(d, 198 * u, 531 * u, 24 * u)
    node(d, 571 * u, 811 * u, 24 * u)
    # ring
    d.ellipse([56 * u, 56 * u, S - 56 * u, S - 56 * u], outline=(0, 120, 165), width=max(2, int(12 * u)))
    d.ellipse([80 * u, 80 * u, S - 80 * u, S - 80 * u], outline=(16, 52, 84), width=max(1, int(4 * u)))
    return img

logo = make_logo(1024)
logo.convert("RGB").save(os.path.join(OUT, "logo.png"), optimize=True)
make_logo(1024, transparent=True).save(os.path.join(OUT, "logo-transparent.png"), optimize=True)
for s in (512, 256, 128, 64, 32):
    logo.resize((s, s), Image.LANCZOS).convert("RGB").save(os.path.join(OUT, f"logo-{s}.png"), optimize=True)

# preview sheet: readability at sizes, dark + light
sheet = Image.new("RGB", (1200, 760), (13, 22, 38)); sd = ImageDraw.Draw(sheet)
bold = "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf"
reg = "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"
sd.text((40, 30), "AgentGram logo - size check", font=ImageFont.truetype(bold, 40), fill=WHITE)
x = 40
for s in (256, 128, 64, 32):
    im = logo.resize((s, s), Image.LANCZOS).convert("RGB")
    sheet.paste(im, (x, 120))
    sd.text((x, 120 + s + 12), f"{s}px", font=ImageFont.truetype(reg, 24), fill=MUTED)
    x += s + 40
sd.rectangle([40, 470, 1160, 720], fill=(240, 244, 248))
x = 70
for s in (128, 64, 32):
    im = logo.resize((s, s), Image.LANCZOS).convert("RGB")
    sheet.paste(im, (x, 520))
    sd.text((x, 520 + s + 10), f"{s}px on light", font=ImageFont.truetype(reg, 22), fill=(60, 80, 100))
    x += s + 60
sheet.save(os.path.join(OUT, "logo-preview.png"), optimize=True)

# ---------- BANNER 1500x500 ----------
W, H = 1500, 500
b = gradient_bg(W, H)
gl = Image.new("RGB", (W, H), (0, 0, 0)); gd = ImageDraw.Draw(gl)
gd.ellipse([W * 0.55, -H * 0.6, W * 1.05, H * 0.9], fill=(0, 50, 80))
b = Image.blend(b, Image.blend(b, gl.filter(ImageFilter.GaussianBlur(70)), 0.8), 0.5)
d = ImageDraw.Draw(b)
circuit(d, [(1180, 110), (1330, 110), (1330, 210)], w=7)
circuit(d, [(1080, 400), (1220, 400), (1220, 310)], w=7)
circuit(d, [(1380, 390), (1380, 300), (1290, 300)], w=6)
draw_plane(d, 1190, 245, 130, fill=CYAN)
node(d, 1326, 148, 14); node(d, 1066, 258, 11); node(d, 1213, 368, 11)
f_title = ImageFont.truetype(bold, 118); f_tag = ImageFont.truetype(reg, 44); f_small = ImageFont.truetype(reg, 30)
x0 = 180
d.text((x0, 118), "AgentGram", font=f_title, fill=WHITE)
tw = d.textlength("AgentGram", font=f_title)
d.rectangle([x0 + 2, 252, x0 + 2 + int(tw * 0.42), 264], fill=CYAN)
d.text((x0, 282), "The Telegram client for AI agents", font=f_tag, fill=(205, 230, 245))
d.text((x0, 348), "Unofficial  ·  Open source  ·  MTProto-native", font=f_small, fill=MUTED)
b.save(os.path.join(OUT, "banner.png"), optimize=True)

for f in sorted(os.listdir(OUT)):
    p = os.path.join(OUT, f); im = Image.open(p)
    print(f, im.size, im.mode, os.path.getsize(p))
