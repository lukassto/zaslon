#!/usr/bin/env python3
"""Build internal/popup/notifier/zaslon.icns from assets/10-stack-black.svg.

macOS only (qlmanage and iconutil) and needs Pillow. The result is committed, so
nobody needs this at build time. Run it again only when the Stack mark changes:
    python3 scripts/notifier_icon.py
"""
import pathlib
import subprocess
import tempfile

from PIL import Image, ImageDraw

ROOT = pathlib.Path(__file__).resolve().parent.parent
SVG = ROOT / "assets" / "10-stack-black.svg"
OUT = ROOT / "internal" / "popup" / "notifier" / "zaslon.icns"
SIZE = 1024
VOID = (13, 17, 23, 255)  # "void" in internal/popup/assets/tokens.toml
GLYPH = 600
SIZES = [16, 32, 64, 128, 256, 512, 1024]


def render(tmp: pathlib.Path) -> Image.Image:
    subprocess.run(["/usr/bin/qlmanage", "-t", "-s", str(SIZE), "-o", str(tmp), str(SVG)], check=True, capture_output=True)
    gray = Image.open(tmp / (SVG.name + ".png")).convert("L")
    # The mark is black on white with stacked opacity: the darkness is the alpha of a white glyph.
    glyph = Image.new("RGBA", (SIZE, SIZE), (255, 255, 255, 0))
    glyph.putalpha(gray.point(lambda v: 255 - v))
    glyph = glyph.resize((GLYPH, GLYPH), Image.LANCZOS)
    mask = Image.new("L", (SIZE * 2, SIZE * 2), 0)
    ImageDraw.Draw(mask).rounded_rectangle((200, 200, SIZE * 2 - 200, SIZE * 2 - 200), radius=370, fill=255)
    mask = mask.resize((SIZE, SIZE), Image.LANCZOS)
    icon = Image.new("RGBA", (SIZE, SIZE), (0, 0, 0, 0))
    icon.paste(Image.new("RGBA", (SIZE, SIZE), VOID), (0, 0), mask)
    icon.alpha_composite(glyph, ((SIZE - GLYPH) // 2, (SIZE - GLYPH) // 2))
    return icon


def main() -> None:
    with tempfile.TemporaryDirectory() as t:
        tmp = pathlib.Path(t)
        icon = render(tmp)
        iconset = tmp / "zaslon.iconset"
        iconset.mkdir()
        for s in SIZES:
            if s <= 512:
                icon.resize((s, s), Image.LANCZOS).save(iconset / f"icon_{s}x{s}.png")
            if s >= 32:
                half = s // 2
                icon.resize((s, s), Image.LANCZOS).save(iconset / f"icon_{half}x{half}@2x.png")
        subprocess.run(["/usr/bin/iconutil", "-c", "icns", "-o", str(OUT), str(iconset)], check=True)


if __name__ == "__main__":
    main()
