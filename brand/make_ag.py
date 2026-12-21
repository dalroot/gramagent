#!/usr/bin/env python3
"""AG monogram variants for AgentGram."""
from PIL import Image, ImageDraw, ImageFont, ImageFilter
import os, math

OUT = os.path.expanduser("~/workspace/gramagent/brand/final/ag")
os.makedirs(OUT, exist_ok=True)
NAVY = (7, 17, 32); NAVY2 = (11, 27, 48)
CYAN = (0, 209, 255); WHITE = (240, 248, 255); MUTED = (148, 180, 205)
BOLD = "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf"
REG = "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"

def lerp(a, b, t): return tuple(int(a[i] + (b[i] - a[i]) * t) for i in range(3))

def bg(S):
    img = Image.new("RGB", (S, S), NAVY); d = ImageDraw.Draw(img)
    for y in range(S): d.line([(0, y), (S, y)], fill=lerp(NAVY, NAVY2, y / max(S - 1, 1)))
    gl = Image.new("RGB", (S, S), (0, 0, 0)); gd = ImageDraw.Draw(gl)
    gd.ellipse([S * .16, S * .16, S * .84, S * .84], fill=(0, 55, 85))
    return Image.blend(img, Image.blend(img, gl.filter(ImageFilter.GaussianBlur(60)), .85), .55)

def ring(d, S):
    d.ellipse([56, 56, S - 56, S - 56], outline=(0, 120, 165), width=12)
    d.ellipse([80, 80, S - 80, S - 80], outline=(16, 52, 84), width=4)

def node(d, x, y, r):
    d.ellipse([x - r, y - r, x + r, y + r], fill=NAVY, outline=CYAN, width=max(4, int(r // 3)))
    d.ellipse([x - r * .4, y - r * .4, x + r * .4, y + r * .4], fill=WHITE)

S = 1024
# ---- Variant 1: bold AG letters, A crossbar replaced by plane tip node
img = bg(S); d = ImageDraw.Draw(img); ring(d, S)
f = ImageFont.truetype(BOLD, 430)
d.text((512, 500), "AG", font=f, fill=CYAN, anchor="mm")
# plane tip accent at A apex
node(d, 512, 268, 26)
img.save(f"{OUT}/ag-1-letters.png", optimize=True)

# ---- Variant 2: A as paper-plane triangle + G as open ring arc
img = bg(S); d = ImageDraw.Draw(img)
# G arc (open ring, gap at right)
d.arc([150, 150, 874, 874], start=48, end=352, fill=CYAN, width=64)
# G bar
d.line([(600, 512), (842, 512)], fill=CYAN, width=56)
# A triangle (plane-like) inside left-center
d.polygon([(300, 700), (470, 330), (640, 700)], outline=WHITE, width=52)
d.line([(372, 575), (568, 575)], fill=CYAN, width=40)
node(d, 470, 330, 24)
img.save(f"{OUT}/ag-2-arc.png", optimize=True)

# ---- Variant 3: plane mark + AG wordmark under (lockup)
img = bg(S); d = ImageDraw.Draw(img); ring(d, S)
cx, cy, s = 512, 420, 250
p1 = (cx - s * .95, cy + s * .10); p2 = (cx + s * 1.05, cy - s * .75)
p3 = (cx + s * .18, cy + s * .95); p4 = (cx - s * .08, cy + s * .28)
d.polygon([p1, p2, p4], fill=CYAN)
d.polygon([p4, p2, p3], fill=lerp(CYAN, (0, 60, 110), .35))
d.line([p4, p2], fill=lerp(CYAN, WHITE, .25), width=13)
node(d, 774, 232, 24); node(d, 274, 445, 20); node(d, 557, 657, 20)
f = ImageFont.truetype(BOLD, 210)
d.text((512, 800), "AG", font=f, fill=WHITE, anchor="mm")
img.save(f"{OUT}/ag-3-lockup.png", optimize=True)

# ---- Sheet
sheet = Image.new("RGB", (1600, 640), (13, 22, 38)); sd = ImageDraw.Draw(sheet)
sd.text((40, 26), "AG monogram - 3 variants", font=ImageFont.truetype(BOLD, 42), fill=WHITE)
x = 40
for name, label in [("ag-1-letters.png", "1 - AG letters"), ("ag-2-arc.png", "2 - A in G arc"), ("ag-3-lockup.png", "3 - plane + AG")]:
    im = Image.open(f"{OUT}/{name}").resize((400, 400), Image.LANCZOS)
    sheet.paste(im, (x, 110))
    sd.text((x, 528), label, font=ImageFont.truetype(REG, 28), fill=MUTED)
    # 48px mini
    mini = Image.open(f"{OUT}/{name}").resize((48, 48), Image.LANCZOS)
    sheet.paste(mini, (x + 300, 110))
    sd.text((x + 300, 166), "48px", font=ImageFont.truetype(REG, 20), fill=MUTED)
    x += 460
sheet.save(f"{OUT}/ag-sheet.png", optimize=True)
for fn in sorted(os.listdir(OUT)):
    im = Image.open(f"{OUT}/{fn}"); print(fn, im.size, os.path.getsize(f"{OUT}/{fn}"))
