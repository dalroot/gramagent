#!/usr/bin/env python3
"""Build a brand comparison sheet: GramAgent vs official/famous Telegram clients."""
import io, os, sys, urllib.request
from PIL import Image, ImageDraw, ImageFont

BASE = os.path.expanduser("~/workspace/gramagent/brand")
REF = os.path.join(BASE, "refs")
os.makedirs(REF, exist_ok=True)

UA = {"User-Agent": "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36"}

SOURCES = {
    "telegram": "https://lh3.googleusercontent.com/jw1KRctYsyrZSwGu2cPUlFySfKDOok8KFDLir7CLYD7Gur_4guWpjXUIWuWTdaOo_Gs",
    "telegramx": "https://is4-ssl.mzstatic.com/image/thumb/Purple124/v4/5d/da/50/5dda50d8-3f15-4692-b806-0e86f6648f15/source/512x512bb.jpg",
    "nicegram": "https://is5-ssl.mzstatic.com/image/thumb/Purple126/v4/68/7d/4c/687d4ce6-32ee-958a-9f5e-f9fcc64e5142/AppIconLLC-1x_U007emarketing-0-7-0-0-85-220.png/1024x1024bb.png",
    "plus": "https://dl.memuplay.com/new_market/img/org.telegram.plus.icon.2024-12-13-00-14-06.png",
    "nekogram": "https://www.qxwa.com/wp-content/uploads/2026/04/Nekogram.webp",
    "tg_banner": "https://pbs.twimg.com/profile_banners/1689053928/1783971691/1500x500",
    "tgx_promo": "https://gagadget.com/media/post_big/Telegram_x.jpg",
}

def fetch(name, url):
    path = os.path.join(REF, name + ".bin")
    if os.path.exists(path) and os.path.getsize(path) > 1000:
        return path
    req = urllib.request.Request(url, headers=UA)
    with urllib.request.urlopen(req, timeout=30) as r:
        data = r.read()
    with open(path, "wb") as f:
        f.write(data)
    return path

def load(path):
    im = Image.open(path)
    im.load()
    return im.convert("RGBA")

def font(size, bold=False):
    candidates = [
        "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf" if bold else "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
        "/usr/share/fonts/truetype/liberation/LiberationSans-Bold.ttf" if bold else "/usr/share/fonts/truetype/liberation/LiberationSans-Regular.ttf",
    ]
    for c in candidates:
        if os.path.exists(c):
            return ImageFont.truetype(c, size)
    return ImageFont.load_default()

imgs = {}
for name, url in SOURCES.items():
    try:
        p = fetch(name, url)
        imgs[name] = load(p)
        print(f"OK {name}: {imgs[name].size}")
    except Exception as e:
        print(f"FAIL {name}: {e}", file=sys.stderr)

ours_avatar = load(os.path.join(BASE, "avatar.png"))
ours_banner = load(os.path.join(BASE, "banner.png"))

# ---------- layout ----------
W = 1600
BG = (18, 22, 30, 255)
FG = (235, 240, 248, 255)
MUT = (150, 160, 175, 255)
ACC = (64, 200, 235, 255)

icons = [
    ("GramAgent (ours)", ours_avatar, True),
    ("Telegram (official)", imgs.get("telegram"), False),
    ("Telegram X", imgs.get("telegramx"), False),
    ("Nicegram", imgs.get("nicegram"), False),
    ("Plus Messenger", imgs.get("plus"), False),
    ("Nekogram", imgs.get("nekogram"), False),
]
icons = [i for i in icons if i[1] is not None]

CELL = 240
ICON = 200
LABEL_H = 34
cols = len(icons)
icons_w = cols * CELL
x0 = (W - icons_w) // 2

banners = [
    ("GramAgent banner (ours)", ours_banner),
    ("Telegram official X banner", imgs.get("tg_banner")),
    ("Telegram X promo graphic", imgs.get("tgx_promo")),
]
banners = [b for b in banners if b[1] is not None]
BW = 1400
banner_rows = []
for label, im in banners:
    h = int(BW * im.height / im.width)
    banner_rows.append((label, im.resize((BW, h), Image.LANCZOS), h))

H = 70 + (ICON + LABEL_H + 20) + 30 + sum(h + 44 for _, _, h in banner_rows) + 30
sheet = Image.new("RGBA", (W, H), BG)
d = ImageDraw.Draw(sheet)
d.text((40, 22), "GramAgent brand vs Telegram ecosystem", font=font(30, True), fill=FG)

y = 70
for i, (label, im, ours) in enumerate(icons):
    cx = x0 + i * CELL
    thumb = im.resize((ICON, ICON), Image.LANCZOS)
    # white-ish tile behind icons that are circular/transparent
    tile = Image.new("RGBA", (ICON, ICON), (255, 255, 255, 255))
    tile.alpha_composite(thumb)
    sheet.alpha_composite(tile, (cx + (CELL - ICON) // 2, y))
    if ours:
        d.rectangle([cx + (CELL - ICON) // 2 - 3, y - 3, cx + (CELL - ICON) // 2 + ICON + 3, y + ICON + 3], outline=ACC, width=4)
    tw = d.textlength(label, font=font(19, ours))
    d.text((cx + (CELL - tw) / 2, y + ICON + 8), label, font=font(19, ours), fill=ACC if ours else FG)

y += ICON + LABEL_H + 30
for label, im, h in banner_rows:
    d.text((100, y), label, font=font(21, True), fill=FG)
    y += 30
    sheet.alpha_composite(im, ((W - BW) // 2, y))
    y += h + 14

out = os.path.join(BASE, "comparison.png")
sheet.convert("RGB").save(out, "PNG")
print("saved", out, sheet.size)
