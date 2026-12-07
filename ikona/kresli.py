# Ikona E2 Studia (29. 11. 2026) – stejná jako logo v okně: modrý zaoblený čtverec (#2f8cff → #1450a8), bílé „E2“.
# python3 kresli.py → ikona.ico (16–256 px), ikona-256.png, favicon.png
from PIL import Image, ImageDraw, ImageFont, ImageFilter
PISMO = '/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf'

def ikona(px):
    S = 1024
    img = Image.new('RGBA', (S, S), (0, 0, 0, 0))
    # přechod po úhlopříčce
    grad = Image.new('RGBA', (S, S))
    a, b = (0x2f, 0x8c, 0xff), (0x14, 0x50, 0xa8)
    g = ImageDraw.Draw(grad)
    for i in range(2 * S):
        t = i / (2 * S - 1)
        c = tuple(round(a[k] + (b[k] - a[k]) * t) for k in range(3)) + (255,)
        g.line([(i, 0), (0, i)], fill=c, width=2)
    okraj = 0 if px <= 24 else round(S * 0.03)
    maska = Image.new('L', (S, S), 0)
    ImageDraw.Draw(maska).rounded_rectangle([okraj, okraj, S - 1 - okraj, S - 1 - okraj], radius=round(S * 0.22), fill=255)
    img.paste(grad, (0, 0), maska)
    # text – u malých velikostí větší, ať je čitelný
    vel = round(S * (0.60 if px <= 24 else 0.50))
    f = ImageFont.truetype(PISMO, vel)
    d = ImageDraw.Draw(img)
    x0, y0, x1, y1 = d.textbbox((0, 0), 'E2', font=f)
    x, y = (S - (x1 - x0)) / 2 - x0, (S - (y1 - y0)) / 2 - y0
    if px > 32:  # jemný stín pod písmem
        st = Image.new('RGBA', (S, S), (0, 0, 0, 0))
        ImageDraw.Draw(st).text((x, y + S * 0.015), 'E2', font=f, fill=(5, 30, 80, 110))
        img = Image.alpha_composite(img, st.filter(ImageFilter.GaussianBlur(S * 0.012)))
        d = ImageDraw.Draw(img)
    d.text((x, y), 'E2', font=f, fill=(255, 255, 255, 255))
    return img.resize((px, px), Image.LANCZOS)

vel = [16, 20, 24, 32, 40, 48, 64, 128, 256]
obr = {p: ikona(p) for p in vel}
obr[256].save('ikona.ico', sizes=[(p, p) for p in vel], append_images=[obr[p] for p in vel[:-1]])
obr[256].save('ikona-256.png')
obr[64].save('favicon.png')
import os
os.makedirs('png', exist_ok=True)
for p in vel:
    obr[p].save('png/%d.png' % p)   # pro syso.py (každá velikost kreslená zvlášť)
# náhled všech velikostí na bílém i tmavém podkladu
nah = Image.new('RGBA', (sum(vel) + 10 * len(vel) + 10, 2 * 266 + 10), (255, 255, 255, 255))
ImageDraw.Draw(nah).rectangle([0, 276, nah.width, nah.height], fill=(16, 26, 41, 255))
x = 10
for p in vel:
    nah.alpha_composite(obr[p], (x, 10)); nah.alpha_composite(obr[p], (x, 286)); x += p + 10
nah.save('nahled.png')
