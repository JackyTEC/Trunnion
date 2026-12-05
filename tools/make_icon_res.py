"""Draws Trunnion's pixel-art icon and writes:
  app/icon.png          favicon for the app window
  dist/Trunnion.ico     (handy for shortcuts)
  rsrc_windows_amd64.syso  icon + manifest, linked into Trunnion.exe by `go build`
Run from the repo root: python tools/make_icon_res.py   (needs Pillow)
"""
import io, struct
from PIL import Image

BG, BG2 = (31, 34, 38, 255), (44, 48, 54, 255)
O1, O2, O3 = (255, 106, 43, 255), (255, 160, 108, 255), (186, 66, 20, 255)   # orange mid / light / dark
S1, S2, S3 = (138, 143, 152, 255), (196, 200, 206, 255), (74, 78, 87, 255)  # steel
HOLE = (16, 17, 20, 255)

def art32():
    im = Image.new("RGBA", (32, 32), (0, 0, 0, 0))
    px = im.load()
    for y in range(32):                      # rounded graphite tile
        for x in range(32):
            r = 5
            cx, cy = min(max(x, r), 31 - r), min(max(y, r), 31 - r)
            if (x - cx) ** 2 + (y - cy) ** 2 <= r * r:
                px[x, y] = BG if y > 3 else BG2
    for x in range(14, 30):                  # barrel
        for y in range(13, 18):
            px[x, y] = S2 if y == 13 else (S3 if y == 17 else S1)
    for x in range(26, 29):                  # muzzle collar
        for y in range(12, 19):
            px[x, y] = S2 if y == 12 else (S3 if y == 18 or x == 28 else S1)
    for x in range(21, 23):                  # front sight post
        for y in range(10, 13):
            px[x, y] = S2 if x == 21 else S1
    for x in range(3, 17):                   # the trunnion block
        for y in range(8, 24):
            c = O1
            if y == 8 or x == 3: c = O2
            if y == 23 or x == 16: c = O3
            px[x, y] = c
    for y in range(11, 20):                  # bore
        for x in range(6, 15):
            if (x - 10) ** 2 + (y - 15) ** 2 <= 9: px[x, y] = HOLE
    for x, y in ((5, 10), (14, 21), (5, 21), (14, 10)):  # rivets
        px[x, y] = O3
    return im

def png(im):
    b = io.BytesIO(); im.save(b, "PNG"); return b.getvalue()

def sizes():
    a = art32()
    out = {256: a.resize((256, 256), Image.NEAREST), 64: a.resize((64, 64), Image.NEAREST),
           48: a.resize((48, 48), Image.NEAREST), 32: a, 16: a.resize((16, 16), Image.BOX)}
    return out

def ico_bytes(imgs):
    data = [(s, png(im)) for s, im in sorted(imgs.items())]
    hdr = struct.pack("<HHH", 0, 1, len(data)); off = 6 + 16 * len(data); ent = b""; body = b""
    for s, d in data:
        ent += struct.pack("<BBBBHHII", s % 256, s % 256, 0, 0, 1, 32, len(d), off + len(body)); body += d
    return hdr + ent + body

MANIFEST = b"""<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity type="win32" name="Trunnion" version="1.0.0.0" processorArchitecture="amd64"/>
  <description>Trunnion - blocky pixel-art gun maker</description>
  <dependency><dependentAssembly>
    <assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/>
  </dependentAssembly></dependency>
  <application xmlns="urn:schemas-microsoft-com:asm.v3"><windowsSettings>
    <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware>
    <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2</dpiAwareness>
  </windowsSettings></application>
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3"><security><requestedPrivileges>
    <requestedExecutionLevel level="asInvoker" uiAccess="false"/>
  </requestedPrivileges></security></trustInfo>
</assembly>
"""

def coff_rsrc(res):
    """res: {type_id: {res_id: bytes}} -> COFF object with one .rsrc section (what Go links as a .syso)."""
    al = lambda v, a: (v + a - 1) // a * a
    dsz = lambda n: 16 + 8 * n
    types = sorted(res)
    off = dsz(len(types)); tdir, ldir, dent, doff = {}, {}, {}, {}
    for t in types: tdir[t] = off; off += dsz(len(res[t]))
    keys = [(t, i) for t in types for i in sorted(res[t])]
    for k in keys: ldir[k] = off; off += dsz(1)
    for k in keys: dent[k] = off; off += 16
    for k in keys: off = al(off, 8); doff[k] = off; off += len(res[k[0]][k[1]])
    raw = bytearray(al(off, 8))
    def put_dir(o, ents):
        struct.pack_into("<IIHHHH", raw, o, 0, 0, 0, 0, 0, len(ents))
        for n, (eid, tgt, sub) in enumerate(ents):
            struct.pack_into("<II", raw, o + 16 + 8 * n, eid, tgt | (0x80000000 if sub else 0))
    put_dir(0, [(t, tdir[t], True) for t in types])
    for t in types: put_dir(tdir[t], [(i, ldir[(t, i)], True) for i in sorted(res[t])])
    relocs = []
    for k in keys:
        put_dir(ldir[k], [(0x0409, dent[k], False)])
        d = res[k[0]][k[1]]
        struct.pack_into("<IIII", raw, dent[k], doff[k], len(d), 0, 0)   # OffsetToData fixed up by the linker
        raw[doff[k]:doff[k] + len(d)] = d
        relocs.append(dent[k])
    p_raw = 20 + 40; p_rel = p_raw + len(raw); p_sym = p_rel + 10 * len(relocs)
    hdr = struct.pack("<HHIIIHH", 0x8664, 1, 0, p_sym, 1, 0, 0)
    sec = struct.pack("<8sIIIIIIHHI", b".rsrc", 0, 0, len(raw), p_raw, p_rel, 0, len(relocs), 0, 0x40000040)
    rel = b"".join(struct.pack("<IIH", r, 0, 3) for r in relocs)       # IMAGE_REL_AMD64_ADDR32NB -> symbol 0
    sym = struct.pack("<8sIhHBB", b".rsrc", 0, 1, 0, 3, 0)
    return hdr + sec + bytes(raw) + rel + sym + struct.pack("<I", 4)

if __name__ == "__main__":
    imgs = sizes()
    imgs[64].save("app/icon.png")
    open("dist/Trunnion.ico", "wb").write(ico_bytes(imgs))
    order = sorted(imgs)
    icons = {n + 1: png(imgs[s]) for n, s in enumerate(order)}
    grp = struct.pack("<HHH", 0, 1, len(order)) + b"".join(
        struct.pack("<BBBBHHIH", s % 256, s % 256, 0, 0, 1, 32, len(icons[n + 1]), n + 1) for n, s in enumerate(order))
    open("rsrc_windows_amd64.syso", "wb").write(coff_rsrc({3: icons, 14: {1: grp}, 24: {1: MANIFEST}}))
    print("icon + resources written")
