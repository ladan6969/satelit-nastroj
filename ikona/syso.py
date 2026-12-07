# Vloží ikonu do Windows exe: z obrázků ikony vyrobí rsrc_windows_amd64.syso (COFF objekt se sekcí .rsrc:
# RT_ICON + RT_GROUP_ICON), Go linker ho při GOOS=windows sám přibalí. Bez cizích nástrojů (29. 11. 2026).
#   python3 kresli.py && python3 syso.py png ../rsrc_windows_amd64.syso
import struct, sys
from PIL import Image

VELIKOSTI = [16, 20, 24, 32, 40, 48, 64, 128, 256]

def dib(img):
    """32bit BMP bez hlavičky souboru (jak ho chce ikona): výška ×2, řádky odspodu, maska AND"""
    w, h = img.size
    px = img.convert('RGBA').load()
    xor = bytearray()
    for y in range(h - 1, -1, -1):
        for x in range(w):
            r, g, b, a = px[x, y]
            xor += bytes((b, g, r, a))
    rad = ((w + 31) // 32) * 4
    maska = bytearray()
    for y in range(h - 1, -1, -1):
        r = bytearray(rad)
        for x in range(w):
            if px[x, y][3] == 0:
                r[x // 8] |= 0x80 >> (x % 8)
        maska += r
    hl = struct.pack('<IiiHHIIiiII', 40, w, h * 2, 1, 32, 0, len(xor) + len(maska), 0, 0, 0, 0)
    return bytes(hl + xor + maska)

def png(img):
    import io
    b = io.BytesIO(); img.save(b, 'PNG'); return b.getvalue()

def obrazky(zdroj):
    """zdroj = složka s 16.png, 20.png… (kresli.py), nebo jeden velký obrázek, který se zmenší"""
    import os
    out = []
    for v in VELIKOSTI:
        if os.path.isdir(zdroj):
            i = Image.open(os.path.join(zdroj, '%d.png' % v)).convert('RGBA')
        else:
            z = Image.open(zdroj).convert('RGBA')
            i = z if z.size == (v, v) else z.resize((v, v), Image.LANCZOS)
        out.append((v, png(i) if v >= 256 else dib(i)))   # 256 jako PNG (Vista+), menší jako BMP – zvládne každý Windows
    return out

def syso(ikony):
    # strom: kořen → typ (3 RT_ICON, 14 RT_GROUP_ICON) → id → jazyk 0x409 → data
    skupina = struct.pack('<HHH', 0, 1, len(ikony))
    for n, (v, data) in enumerate(ikony, 1):
        skupina += struct.pack('<BBBBHHIH', v % 256, v % 256, 0, 0, 1, 32, len(data), n)
    typy = [(3, [(n, d) for n, (_, d) in enumerate(ikony, 1)]), (14, [(1, skupina)])]

    adr = lambda n: 16 + 8 * n
    # rozvržení: kořen, adresáře typů, adresáře jmen, adresáře jazyků, záznamy dat, data
    poz = adr(len(typy))
    typ_poz, jm_poz, data_zaznamy = [], [], []
    for _, pol in typy:
        typ_poz.append(poz); poz += adr(len(pol))
    for _, pol in typy:
        jm = []
        for _ in pol:
            jm.append(poz); poz += adr(1)
        jm_poz.append(jm)
    for _, pol in typy:
        dz = []
        for _ in pol:
            dz.append(poz); poz += 16
        data_zaznamy.append(dz)
    data_poz = []
    for _, pol in typy:
        dp = []
        for _, d in pol:
            poz = (poz + 7) & ~7
            dp.append(poz); poz += len(d)
        data_poz.append(dp)
    sek = bytearray(poz)
    rel = []
    hlav = lambda pocet: struct.pack('<IIHHHH', 0, 0, 0, 0, 0, pocet)
    sek[0:16] = hlav(len(typy))
    for i, (t, pol) in enumerate(typy):
        struct.pack_into('<II', sek, 16 + 8 * i, t, 0x80000000 | typ_poz[i])
        sek[typ_poz[i]:typ_poz[i] + 16] = hlav(len(pol))
        for j, (ident, d) in enumerate(pol):
            struct.pack_into('<II', sek, typ_poz[i] + 16 + 8 * j, ident, 0x80000000 | jm_poz[i][j])
            sek[jm_poz[i][j]:jm_poz[i][j] + 16] = hlav(1)
            struct.pack_into('<II', sek, jm_poz[i][j] + 16, 0x409, data_zaznamy[i][j])
            struct.pack_into('<IIII', sek, data_zaznamy[i][j], data_poz[i][j], len(d), 0, 0)
            rel.append(data_zaznamy[i][j])            # OffsetToData je RVA → relokace ADDR32NB na začátek sekce
            sek[data_poz[i][j]:data_poz[i][j] + len(d)] = d
    sek = bytes(sek)
    ukaz_dat = 20 + 40
    ukaz_rel = ukaz_dat + len(sek)
    ukaz_sym = ukaz_rel + 10 * len(rel)
    out = struct.pack('<HHIIIHH', 0x8664, 1, 0, ukaz_sym, 1, 0, 0)
    out += struct.pack('<8sIIIIIIHHI', b'.rsrc', 0, 0, len(sek), ukaz_dat, ukaz_rel, 0, len(rel), 0, 0x40000040)
    out += sek
    for r in rel:
        out += struct.pack('<IIH', r, 0, 3)               # IMAGE_REL_AMD64_ADDR32NB, symbol 0 = .rsrc
    out += struct.pack('<8sIhHBB', b'.rsrc', 0, 1, 0, 3, 0)
    out += struct.pack('<I', 4)                           # prázdná tabulka řetězců
    return out

if __name__ == '__main__':
    open(sys.argv[2], 'wb').write(syso(obrazky(sys.argv[1])))
    print('zapsáno', sys.argv[2])
