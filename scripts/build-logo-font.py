#!/usr/bin/env python3
"""Build assets/fonts/CentreonSymbolsColor.ttf: the Centreon logo in color
over two terminal cells, at U+F8E2 U+F8E3 (Private Use Area, free on macOS).

Terminals find it through font fallback once it is installed: no need to
change the terminal font. The glyphs are PNG images (sbix strikes, like
Apple's emoji) and have no outlines, as CoreText then places the images
from the glyph origin. lazyobs shows the logo in its header when the font
is installed (see internal/cli/logo.go); install.sh installs it on macOS.

Needs fontTools and Pillow (pip install fonttools pillow).

usage: scripts/build-logo-font.py [LOGO.png] [OUT.ttf]
"""

import io
import sys

from fontTools.fontBuilder import FontBuilder
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools.ttLib.tables._s_b_i_x import table__s_b_i_x
from fontTools.ttLib.tables.sbixGlyph import Glyph as SbixGlyph
from fontTools.ttLib.tables.sbixStrike import Strike
from PIL import Image

FAMILY = "Centreon Symbols Color"
VERSION = "1.0"
CODE_POINTS = (0xF8E2, 0xF8E3)  # left and right cells

UPM = 1000
ADVANCE = 600  # a cell of a typical monospaced font: 0.6 em
ASCENT, DESCENT = 800, -200
CELLS = len(CODE_POINTS)
SIDE = ASCENT - DESCENT  # the logo is as high as the line
LEFT = (CELLS * ADVANCE - SIDE) // 2
STRIKES = (16, 32, 64, 128)  # pixels per em of the images


def cell_images(logo, ppem):
    """PNG of each cell at ppem pixels per em, from the descent to the ascent."""
    scale = ppem / UPM
    w, h = round(ADVANCE * scale), round(SIDE * scale)
    canvas = Image.new("RGBA", (w * CELLS, h), (0, 0, 0, 0))
    resized = logo.resize((h, h), Image.LANCZOS)
    canvas.paste(resized, (round(LEFT * scale), 0), resized)
    out = []
    for cell in range(CELLS):
        buf = io.BytesIO()
        canvas.crop((cell * w, 0, (cell + 1) * w, h)).save(buf, "PNG", optimize=True)
        out.append(buf.getvalue())
    return out


def main(src="internal/ui/splash/centreon.png", out="assets/fonts/CentreonSymbolsColor.ttf"):
    logo = Image.open(src).convert("RGBA")
    names = [f"logo.{i}" for i in range(CELLS)]
    order = [".notdef", "space"] + names
    empty = TTGlyphPen(None).glyph()

    fb = FontBuilder(UPM, isTTF=True)
    fb.setupGlyphOrder(order)
    cmap = {0x20: "space"}
    cmap.update(zip(CODE_POINTS, names))
    fb.setupCharacterMap(cmap)
    fb.setupGlyf({g: empty for g in order})
    fb.setupHorizontalMetrics({g: (ADVANCE, 0) for g in order})
    fb.setupHorizontalHeader(ascent=ASCENT, descent=DESCENT)
    ps = FAMILY.replace(" ", "") + "-Regular"
    fb.setupNameTable({
        "familyName": FAMILY, "styleName": "Regular", "fullName": FAMILY, "psName": ps,
        "uniqueFontIdentifier": f"{ps};{VERSION}", "version": f"Version {VERSION}",
    })
    fb.setupOS2(sTypoAscender=ASCENT, sTypoDescender=DESCENT, usWinAscent=ASCENT, usWinDescent=-DESCENT)
    fb.font["OS/2"].panose.bFamilyType = 2
    fb.font["OS/2"].panose.bProportion = 9  # monospaced
    fb.setupPost(isFixedPitch=1)

    sbix = table__s_b_i_x()
    sbix.flags = 1
    for ppem in STRIKES:
        strike = Strike(ppem=ppem, resolution=72)
        for name, png in zip(names, cell_images(logo, ppem)):
            strike.glyphs[name] = SbixGlyph(
                glyphName=name, graphicType="png ", imageData=png,
                originOffsetX=0, originOffsetY=round(DESCENT * ppem / UPM),
            )
        sbix.strikes[ppem] = strike
    fb.font["sbix"] = sbix
    fb.font.save(out)
    print("wrote", out)


if __name__ == "__main__":
    main(*sys.argv[1:])
