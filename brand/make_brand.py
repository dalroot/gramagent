#!/usr/bin/env python3
from PIL import Image, ImageDraw, ImageFont, ImageFilter
import math, os

OUT = os.path.expanduser("~/workspace/gramagent/brand")
NAVY = (7, 17, 32)        # deep navy near-black
NAVY2 = (11, 27, 48)
CYAN = (0, 209, 255)      # electric cyan
BLUE = (42, 171, 238)     # telegram-ish blue
WHITE = (240, 248, 255)
MUTED = (148, 180, 205)

def lerp(a,b,t): return tuple(int(a[i]+(b[i]-a[i])*t) for i in range(3))

def gradient_bg(w,h, top=NAVY, bottom=NAVY2):
    img = Image.new("RGB",(w,h),top)
    d = ImageDraw.Draw(img)
    for y in range(h):
        d.line([(0,y),(w,y)], fill=lerp(top,bottom,y/max(h-1,1)))
    return img

def draw_plane(d, cx, cy, s, fill=CYAN, edge=None):
    """Paper-plane silhouette pointing right-up. s = half-size."""
    # classic send-plane polygon (two facets)
    # outer wing
    p1 = (cx - s*0.95, cy + s*0.10)
    p2 = (cx + s*1.05, cy - s*0.75)
    p3 = (cx + s*0.18, cy + s*0.95)
    p4 = (cx - s*0.08, cy + s*0.28)
    # main facet
    d.polygon([p1,p2,p4], fill=fill)
    # lower facet (darker)
    dark = lerp(fill,(0,60,110),0.35)
    d.polygon([p4,p2,p3], fill=dark)
    # inner fold line
    d.line([p4,p2], fill=lerp(fill,WHITE,0.25), width=max(3,int(s*0.05)))
    return (p1,p2,p3,p4)

def circuit(d, points, w=8, color=CYAN):
    d.line(points, fill=color, width=w, joint="curve")
    for (x,y) in points:
        r = w*1.35
        d.ellipse([x-r,y-r,x+r,y+r], fill=NAVY, outline=color, width=max(3,w//2))
        d.ellipse([x-r*0.38,y-r*0.38,x+r*0.38,y+r*0.38], fill=color)

def glow(img, radius=18):
    return img.filter(ImageFilter.GaussianBlur(radius))

# ---------- AVATAR 1024 ----------
S=1024
img = gradient_bg(S,S)
# subtle radial glow behind mark
glow_layer = Image.new("RGB",(S,S),(0,0,0))
gd = ImageDraw.Draw(glow_layer)
gd.ellipse([S*0.18,S*0.18,S*0.82,S*0.82], fill=(0,55,85))
img = Image.blend(img, Image.blend(img, glow(glow_layer,60),0.85), 0.55)
d = ImageDraw.Draw(img)

# circuit traces behind plane (agent nodes)
circuit(d, [(180,760),(180,640),(300,640)], w=10)
circuit(d, [(844,270),(730,270),(730,390)], w=10)
circuit(d, [(300,820),(470,820),(470,700)], w=9)
# small dots grid faint
for gx in range(120, 920, 80):
    for gy in range(120, 920, 80):
        if (gx+gy)%160==0:
            d.ellipse([gx-3,gy-3,gx+3,gy+3], fill=(28,58,88))

# plane mark centered, bold
draw_plane(d, 512, 500, 300, fill=CYAN)
# node at plane nose + tail node
for (x,y,r) in [(827,275,26),(227,530,20),(566,785,20)]:
    d.ellipse([x-r,y-r,x+r,y+r], fill=NAVY, outline=CYAN, width=8)
    d.ellipse([x-r*0.4,y-r*0.4,x+r*0.4,y+r*0.4], fill=WHITE)
# ring
d.ellipse([62,62,S-62,S-62], outline=(0,120,165), width=10)
d.ellipse([82,82,S-82,S-82], outline=(16,52,84), width=4)

img.save(os.path.join(OUT,"avatar.png"), optimize=True)

# ---------- BANNER 1500x500 ----------
W,H=1500,500
b = gradient_bg(W,H)
gl = Image.new("RGB",(W,H),(0,0,0)); gd=ImageDraw.Draw(gl)
gd.ellipse([W*0.55,-H*0.6,W*1.05,H*0.9], fill=(0,50,80))
b = Image.blend(b, Image.blend(b, glow(gl,70),0.8),0.5)
d = ImageDraw.Draw(b)
# circuit decoration right side
circuit(d, [(1180,110),(1330,110),(1330,210)], w=7)
circuit(d, [(1080,400),(1220,400),(1220,310)], w=7)
circuit(d, [(1380,390),(1380,300),(1290,300)], w=6)
# plane mark right-center (kept inside safe zone x<1350)
draw_plane(d, 1190, 245, 130, fill=CYAN)
for (x,y,r) in [(1326,148,14),(1066,258,11),(1213,368,11)]:
    d.ellipse([x-r,y-r,x+r,y+r], fill=NAVY, outline=CYAN, width=5)
    d.ellipse([x-r*0.4,y-r*0.4,x+r*0.4,y+r*0.4], fill=WHITE)

bold = "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf"
reg = "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"
f_title = ImageFont.truetype(bold, 118)
f_tag = ImageFont.truetype(reg, 44)
f_small = ImageFont.truetype(reg, 30)

# safe center: text block x 180..1020, vertically centered
x0=180
d.text((x0,118), "GramAgent", font=f_title, fill=WHITE)
# cyan underline accent
tw = d.textlength("GramAgent", font=f_title)
d.rectangle([x0+2, 252, x0+2+int(tw*0.42), 264], fill=CYAN)
d.text((x0,282), "The Telegram client for AI agents", font=f_tag, fill=(205,230,245))
d.text((x0,348), "Unofficial  ·  Open source  ·  MTProto-native", font=f_small, fill=MUTED)

b.save(os.path.join(OUT,"banner.png"), optimize=True)
print("done")
for f in ("avatar.png","banner.png"):
    p=os.path.join(OUT,f); im=Image.open(p)
    print(f, im.size, im.mode, os.path.getsize(p))
