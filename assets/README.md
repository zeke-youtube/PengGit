# PengGit artwork

The two 1774 × 887 RGB source sheets are exact copies from the preserved `originals.zip`. Both are flattened on white. The PNGs recover transparency by estimating the edge matte and retaining enclosed highlights, code marks and faces. The alpha channels are estimates because the archive contains no layered or vector originals.

Open [the proof](preview.html) locally to compare white, black, navy and transparency backgrounds. Click a filename to inspect the image at native size. The [manifest](manifest.json) records hand-selected search regions and actual pixel bounds in the original sheet, using left, top, right and bottom coordinates with exclusive upper limits. Each isolated PNG has one transparent pixel of padding. The horizontal logo preserves the original lettering and spacing. The navy lettering works best on a light surface. Use the separate symbol on dark backgrounds.

The 373 × 354 main symbol is the largest one supplied. Favicons use a transparent square canvas and downsampling. The ICO contains 16, 24, 32, 48, 64, 128 and 256 px entries. No artificial enlargement has been applied. The sheets have no separate Antarctic landscape. Interface chrome, button labels, swatches, shadows, separators and button backgrounds stay in the source sheets. Use HTML and CSS for controls. The extracted phone and shield are illustrations only.

To reproduce all exports, install the optional image dependencies in a Python virtual environment and run from the project root.

```sh
python -m pip install -r scripts/requirements-assets.txt
python scripts/extract_assets.py
```

The proof uses DejaVu Sans when available. It is also saved at [reports/asset-preview.png](../reports/asset-preview.png).
