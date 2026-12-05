"""Builds dist/Trunnion.html: the single-file browser version (three.js from a CDN, icon inlined).
Run from the repo root: python tools/make_web.py"""
import base64, re
s = open("app/index.html", encoding="utf-8").read()
cdn = '<script type="importmap">{"imports":{"three":"https://cdn.jsdelivr.net/npm/three@0.170.0/build/three.module.min.js","three/addons/":"https://cdn.jsdelivr.net/npm/three@0.170.0/examples/jsm/"}}</script>'
s = re.sub(r"<!--IMPORTMAP-->.*?<!--/IMPORTMAP-->", lambda m: cdn, s, flags=re.S)
icon = base64.b64encode(open("app/icon.png", "rb").read()).decode()
s = s.replace('<link rel="icon" href="icon.png">', f'<link rel="icon" href="data:image/png;base64,{icon}">')
open("dist/Trunnion.html", "w", encoding="utf-8").write(s)
print("dist/Trunnion.html written")
