"""Rebuild PengGit artwork from the two approved sheets. Needs Pillow, numpy, scipy."""
import json
from pathlib import Path
from zipfile import ZipFile

import numpy as np
from PIL import Image, ImageDraw, ImageFont
from scipy import ndimage as ndi

BASE = Path(__file__).resolve().parents[1]
ROOT = BASE / "assets"
SHEETS = [
    "a_clean_high_resolution_brand_asset_sheet_on_a_wh.png",
    "a_clean_white_background_asset_sheet_style_image.png",
]
with ZipFile(BASE / "originals.zip") as z:
    for filename in SHEETS:
        z.extract(filename, ROOT / "originals")
sheets = [Image.open(ROOT / "originals" / name).convert("RGB") for name in SHEETS]
manifest = []


def export(path, image, **info):
    out = ROOT / path
    out.parent.mkdir(parents=True, exist_ok=True)
    image.save(out)
    manifest.append(dict(path=path, width=image.width, height=image.height, **info))
    return image


def cut(name, box, mode="solid", sheet=0, threshold=None):
    """Isolate a hand-picked region. Estimate coverage using local foreground color.

    'solid' preserves all enclosed white regions. 'glyph' opens counters.
    'outline' retains the face enclosed by the dark rim, opening the diamond.
    """
    rgb = np.asarray(sheets[sheet].crop(box), dtype=float)
    # The outer matte on the second sheet varies with tile shading.
    bg = np.full_like(rgb, 254.)
    strength = 254 - rgb.min(axis=-1)
    if threshold is None:
        threshold = 95 if sheet else (39 if name.endswith(("logo","logo-small")) else 110)
    core = strength >= threshold
    if name == "additional/logo-alt":
        # The lower drop shadow and the pale upper orbit have similar values.
        y, x = np.indices(core.shape)
        core[(x+box[0]<130) & (y+box[1]<233)] = strength[(x+box[0]<130) & (y+box[1]<233)] >= 32
    if mode == "solid":
        core = ndi.binary_fill_holes(core)
    elif mode == "outline":
        holes, n = ndi.label(~core)
        core |= holes == holes[610-box[1], 750-box[0]]
    labels, n = ndi.label(core)
    sizes = np.bincount(labels.ravel())
    core &= sizes[labels] > 10
    if mode == "solid":
        core = labels == (1+np.argmax(sizes[1:]))
    if sheet:
        _, outward = ndi.distance_transform_edt(ndi.binary_dilation(core, iterations=2),
                                                 return_indices=True)
        bg = ndi.gaussian_filter(rgb, (.8, .8, 0))[tuple(outward)]
    inside = ndi.binary_erosion(core)
    dist, indices = ndi.distance_transform_edt(~inside, return_indices=True)
    foreground = rgb[tuple(indices)]
    if name == "branding/mascot":
        # Its lower outline is only one pixel thick. Estimate the ink from either side.
        y, x = np.indices(core.shape)
        foreground[(y+box[1] >= 627) & (x+box[0] > 185) & (x+box[0] < 295)] = (16,23,41)
    span = bg - foreground
    # Project the antialiased pixel onto the local foreground–matte line.
    alpha = ((bg-rgb)*span).sum(axis=-1) / np.maximum((span*span).sum(axis=-1), 1.)
    alpha = np.clip(alpha, 0, 1)
    alpha[inside] = 1
    alpha[(~core) & ((dist > 2.9) | (strength < 6) | (alpha < .055))] = 0
    regions, _ = ndi.label(alpha > 0)
    counts = np.bincount(regions.ravel())
    alpha[counts[regions] < 10] = 0
    # Unmatte the boundary using foreground color at low coverage, avoiding halos.
    edge = alpha[..., None]
    recovered = bg + (rgb-bg) / np.maximum(edge, .01)
    rgb = np.where(edge < .65, foreground, recovered)
    rgb[alpha == 0] = 0
    rgba = np.dstack([rgb, 255*alpha]).round().clip(0, 255).astype('uint8')
    image = Image.fromarray(rgba)
    bounds = image.getbbox()
    assert bounds and all(v > 0 for v in bounds[:2])
    assert bounds[2] < image.width and bounds[3] < image.height, name
    image = image.crop((bounds[0]-1, bounds[1]-1, bounds[2]+1, bounds[3]+1))
    return export(name+".png", image, sheet=SHEETS[sheet], region=box, mask=mode,
                  bounds=[box[i % 2]+x for i, x in enumerate(bounds)])


logo = cut("branding/logo", (250, 12, 664, 398))
typeface = cut("branding/wordmark", (667, 98, 1511, 373), "glyph")
# Offset is the original spacing between bounds on sheet one.
dx, dy = (manifest[1]["bounds"][k]-manifest[0]["bounds"][k] for k in (0,1))
combined = Image.new("RGBA", (dx + typeface.width, logo.height))
combined.paste(logo)
combined.paste(typeface, (dx, dy))
export("branding/logo-horizontal.png", combined,
       from_assets=["branding/logo.png", "branding/wordmark.png"])
cut("branding/logo-outline", (644, 414, 893, 666), "outline")
cut("branding/logo-navy", (894, 409, 1154, 668))
cut("branding/mascot", (80, 423, 383, 660))
cut("branding/avatar-default", (1403, 409, 1674, 684))
cut("additional/logo-small", (387, 414, 644, 671))
cut("additional/code-tile", (1154, 400, 1401, 681))
cut("additional/penguin-tile", (208, 706, 388, 884))
cut("icons/repository", (450, 709, 660, 884), "glyph")
cut("icons/branch", (715, 705, 900, 885), "glyph")
cut("icons/folder", (28, 535, 232, 726), sheet=1)
cut("icons/file", (247, 530, 420, 730), sheet=1)
cut("additional/avatar", (1492, 57, 1717, 268), sheet=1)
cut("additional/phone", (1121, 502, 1378, 752), sheet=1, threshold=83)
cut("additional/shield", (1446, 496, 1693, 751), sheet=1)
for name, box in {
    "search": (1074, 102, 1194, 225),
    "bell": (1310, 94, 1445, 223),
    "book": (61, 340, 181, 450),
    "code": (241, 345, 360, 445),
    "issue": (419, 341, 532, 449),
    "pull": (597, 344, 696, 447),
    "settings": (762, 342, 878, 455),
    "readme": (503, 576, 607, 690),
    "branch-alt": (1002, 346, 1087, 438),
    "down": (1231, 365, 1306, 416),
}.items():
    cut("icons/"+name, box, "glyph", sheet=1)
cut("additional/logo-alt", (54, 21, 351, 299), sheet=1, threshold=55)
cut("additional/wordmark-alt", (352, 52, 925, 283), "glyph", sheet=1)
for name, box, level in [
    ("success", (122,782,206,855), 130),
    ("pending", (366,780,441,853), 130),
    ("warning", (611,781,690,855), 150),
    ("failure", (852,780,935,855), 120),
    ("skipped", (1100,780,1175,850), 93),
    ("dot-green", (1333,783,1400,846), 110),
    ("dot-amber", (1434,781,1500,850), 110),
    ("dot-red", (1536,780,1606,850), 110),
    ("dot-grey", (1638,780,1713,850), 50),
]:
    cut("icons/"+name, box, "glyph" if name == "pending" else "solid", sheet=1, threshold=level)
source = "branding/logo.png"
square = Image.new("RGBA", (logo.width, logo.width))
square.paste(logo, (0, (logo.width-logo.height)//2))
for side in (16, 32, 48, 64, 128, 180):
    target = "apple-touch-icon" if side == 180 else f"favicon-{side}"
    export(f"favicon/{target}.png", square.resize((side, side), Image.Resampling.LANCZOS),
           from_asset=source)
sizes = [(s, s) for s in [16, 24, 32, 48, 64, 128, 256]]
ico = ROOT / "favicon/favicon.ico"
square.save(ico, sizes=sizes)
assert sorted(Image.open(ico).ico.sizes()) == sizes
manifest.append(dict(path="favicon/favicon.ico", sizes=sizes, from_asset=source))
(ROOT / "manifest.json").write_text(json.dumps(manifest, indent=2)+"\n")

# Static browser proof also works directly from disk, with no local web server.
html = """<!DOCTYPE html>
<html lang="en"><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>PengGit · Artwork proof</title>
<style>
body { font: 1rem system-ui; color: #0b1b3b; margin: 2rem; background:#edf2fa }
table { border-spacing: 3px; width: 100%; table-layout:fixed }
th { overflow-wrap:anywhere; text-align:left; padding:.5rem; font-weight:500 }
thead { position: sticky; top:0; background:#edf2fa }
td { padding:1rem; text-align:center; background:white }
td:nth-child(3) { background:black }
td:nth-child(4) { background:#0b1b3b }
td:nth-child(5) { background:repeating-conic-gradient(#ccd3de 0 25%,white 0 50%) 0/22px 22px }
img { max-width:100%; max-height:180px; vertical-align:middle }
a { color:#1554ca }
@media (max-width:800px){body{margin:.25rem; font-size:.75rem}td,th{padding:.2rem}}
</style>
<h1>PengGit artwork proof</h1>
<p>Open an asset to inspect its native pixels. Original crop coordinates and derivations are in the
<a href="manifest.json">manifest</a>.</p>
<table><thead><tr><th>Asset</th><th>White</th><th>Black</th><th>Navy</th>
<th>Transparency</th></tr></thead><tbody>
"""
width, row, top = 1240, 136, 96
proof = Image.new("RGB", (width, top + row * len(manifest)), "#edf2fa")
draw = ImageDraw.Draw(proof)
try:
    font = ImageFont.truetype("DejaVuSans.ttf", 15)
except OSError:
    font = ImageFont.load_default()
draw.text((16, 16), "PengGit    /    Artwork proof", "#0b1b3b", font=font)
for i, name in enumerate(["Asset", "White", "Black", "Navy", "Transparency"]):
    draw.text((16+i*248, 64), name, "#0b1b3b", font=font)
for n, item in enumerate(manifest):
    path = item["path"]
    art = Image.open(ROOT/path).convert("RGBA")
    dims = f"{art.width} × {art.height}" if path.endswith(".png") else "7 sizes"
    html += f'<tr><th><a href="{path}">{path}</a><br>{dims}</th>'
    html += f'<td><img alt="" src="{path}"></td>' * 4 + "</tr>\n"
    art.thumbnail((228, 119), Image.Resampling.LANCZOS)
    y = top + row*n
    draw.text((16, y+41), path, "#0b1b3b", font=font)
    draw.text((16, y+69), dims, "#3c648e", font=font)
    for k, color in enumerate(["white", "black", "#0b1b3b", "white"]):
        x = (k+1)*248
        draw.rectangle((x, y, x+242, y+130), fill=color)
        if k == 3:
            for i in range(22):
                for j in range(12):
                    if (i+j)%2:
                        draw.rectangle((x+i*11, y+j*11, x+i*11+10, y+j*11+10),
                                       fill="#ccd3de")
        proof.paste(art, (x+(242-art.width)//2, y+(130-art.height)//2), art)
(ROOT / "preview.html").write_text(html + "</tbody></table></html>\n")
(BASE / "reports").mkdir(exist_ok=True)
proof.save(BASE / "reports/asset-preview.png")
