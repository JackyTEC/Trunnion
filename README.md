# Trunnion

A blocky, pixel-art gun maker for Godot. You trace a weapon's side view in real millimetres and get
a flat-shaded model with a generated pixel-art texture. Export it as a `.glb` with the marker nodes
the game's soldiers use to hold and aim it (Grip, Support, Shoulder, SightRear, Muzzle).

## Run it

**`dist/Trunnion.exe`**: double-click it. It's portable: one file, no install. It opens Trunnion in its own
window using Microsoft Edge (or Chrome, or Brave), which Windows 10 and 11 already have. Your work
saves itself in a `TrunnionData` folder next to the exe, so you can move or copy the exe and the folder
together. If that folder can't be written, it uses `%APPDATA%\Trunnion` instead.

- **Export .glb for Godot** opens a normal Save As box. Pick `3d-test\tactics\models\` once and it opens
  there every time after that.
- Close the window and Trunnion quits.

**`dist/Trunnion.html`**: the same app as a single web page for any browser. It needs internet to load
three.js, and exports as a zip.

## Using a gun in 3d-test

Put the `.glb` in `tactics/models/`. To arm the soldiers with it, add this line after `soldier = Soldier.new()` in
`tactics/scripts/unit/unit_model.gd`:

```gdscript
soldier.weapon_scene = preload("res://tactics/models/NAME.glb")
```

Models face +Z with Y up, measure in metres, and have their origin at the Grip marker.

## How it's built

| Path | What |
|---|---|
| `app/index.html` | the whole app: editor, mesh builder, texture painter, glTF export |
| `app/vendor/three/` | three.js 0.170 (MIT), bundled so the exe works offline |
| `main.go`, `win.go` | the launcher: serves `app/` on 127.0.0.1, opens the window, and shows the Save As box |
| `other.go` | a test build for Linux/macOS (no window; saves go to `TrunnionData/exports`) |
| `rsrc_windows_amd64.syso` | exe icon and manifest, made by `tools/make_icon_res.py` |
| `tools/make_web.py` | builds `dist/Trunnion.html` |

To rebuild after changing `app/`, install Go 1.22+ (go.dev/dl), then run
`powershell -ExecutionPolicy Bypass -File build.ps1`, or `./build.sh` on Linux/macOS/WSL.
The exe embeds `app/`, so a rebuild picks up every change.

The launcher only answers requests from its own page on 127.0.0.1 and only writes where you choose in
the Save As box, plus its own `TrunnionData` folder.
