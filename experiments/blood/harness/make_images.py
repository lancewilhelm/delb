"""Generate the synthetic cover images. Usage: make_images.py OUT_DIR

Needs ImageMagick 7 (magick), cjpeg and cwebp. Every image is procedural; no real covers are used.
"""
import os
import struct
import subprocess
import sys

OUT = sys.argv[1]
os.makedirs(OUT, exist_ok=True)


def sh(*args):
    subprocess.run([str(a) for a in args], check=True)


def p(name):
    return os.path.join(OUT, name)


def cover(seed, w, h):
    """A cover-like picture: smooth colour, film grain, blocks and large type."""
    path = p(f"src-{seed}-{w}x{h}.ppm")
    if not os.path.exists(path):
        sh("magick", "-seed", seed, "-size", f"{w//4}x{h//4}", "plasma:fractal", "-resize", f"{w}x{h}!",
           "-attenuate", "0.25", "-seed", seed, "+noise", "Gaussian", "-fill", "#1d2b4a",
           "-draw", f"rectangle {w//12},{h//10} {w-w//12},{h//3}", "-fill", "#f4e9d0", "-gravity", "north",
           "-font", "/System/Library/Fonts/Supplemental/Georgia.ttf", "-pointsize", w // 9,
           "-annotate", f"+0+{h//7}", f"Synthetic\nBook {seed}", "-gravity", "south", "-pointsize", w // 16,
           "-annotate", f"+0+{h//14}", "Invented Author", "-depth", "8", path)
    return path


def flat(seed, w, h):
    path = p(f"flat-{seed}-{w}x{h}.ppm")
    sh("magick", "-size", f"{w}x{h}", "gradient:#e8d8b0-#203040", "-fill", "#a03020", "-draw",
       f"circle {w//2},{h//2} {w//2},{h//4}", "-depth", "8", path)
    return path


def exif(src, dst, orientation):
    data = open(src, "rb").read()
    tiff = b"MM\x00\x2a\x00\x00\x00\x08\x00\x01" + struct.pack(">HHIHH", 0x0112, 3, 1, orientation, 0) + b"\0" * 4
    body = b"Exif\0\0" + tiff
    open(dst, "wb").write(data[:2] + b"\xff\xe1" + struct.pack(">H", len(body) + 2) + body + data[2:])


# Benchmark inputs: what a book file or a metadata provider usually supplies.
sh("cjpeg", "-quality", "90", "-sample", "2x2", "-outfile", p("b1-jpeg-600x900.jpg"), cover(1, 600, 900))
sh("cjpeg", "-quality", "90", "-sample", "2x2", "-outfile", p("b2-jpeg-1600x2400.jpg"), cover(2, 1600, 2400))
sh("cjpeg", "-quality", "90", "-sample", "2x2", "-progressive", "-outfile", p("b3-progressive-1600x2400.jpg"), cover(2, 1600, 2400))
sh("magick", cover(4, 1000, 1500), "-define", "png:compression-level=6", p("b4-png-1000x1500.png"))
sh("cwebp", "-quiet", "-q", "85", cover(5, 1000, 1500), "-o", p("b5-webp-1000x1500.webp"))
sh("cjpeg", "-quality", "90", "-sample", "2x2", "-outfile", p("b6-flat-1600x2400.jpg"), flat(6, 1600, 2400))

# Edge cases for parity only.
small = cover(7, 480, 700)
sh("cjpeg", "-quality", "92", "-sample", "1x1", "-outfile", p("e-444.jpg"), small)
sh("cjpeg", "-quality", "92", "-sample", "2x1", "-outfile", p("e-422.jpg"), small)
sh("cjpeg", "-quality", "85", "-grayscale", "-outfile", p("e-gray.jpg"), small)
sh("cjpeg", "-quality", "85", "-restart", "4", "-outfile", p("e-restart.jpg"), small)
sh("magick", small, "-colorspace", "CMYK", "-quality", "90", p("e-cmyk.jpg"))
for o in range(1, 9):
    exif(p("e-444.jpg"), p(f"e-exif{o}.jpg"), o)
sh("magick", small, "-alpha", "set", "-channel", "A", "-evaluate", "set", "50%", "+channel", p("e-alpha.png"))
sh("magick", small, "-depth", "16", "-define", "png:bit-depth=16", p("e-16bit.png"))
sh("magick", small, "-colors", "64", "PNG8:" + p("e-palette.png"))
sh("magick", small, "-interlace", "PNG", p("e-interlaced.png"))
sh("magick", small, "-colorspace", "Gray", p("e-gray.png"))
sh("cwebp", "-quiet", "-lossless", small, "-o", p("e-lossless.webp"))
sh("cwebp", "-quiet", "-q", "80", p("e-alpha.png"), "-o", p("e-alpha.webp"))
sh("magick", small, "-colors", "128", p("e-still.gif"))
sh("magick", small, p("e-rgb.tiff"))
sh("magick", small, "BMP3:" + p("e-rgb.bmp"))
sh("magick", small, "-resize", "200x300!", "-quality", "90", p("e-small-no-resize.jpg"))
sh("magick", small, "-resize", "321x1!", p("e-tiny-321x1.png"))
sh("magick", small, "-resize", "1x700!", p("e-tiny-1x700.png"))

good = open(p("e-444.jpg"), "rb").read()
png = open(p("e-gray.png"), "rb").read()
bad = {
    "x-empty.jpg": b"",
    "x-text.jpg": b"this is not an image",
    "x-truncated.jpg": good[: len(good) // 2],
    "x-truncated-header.jpg": good[:60],
    "x-truncated.png": png[: len(png) // 2],
    "x-badcrc-text.png": png[:200] + bytes([png[200] ^ 0xFF]) + png[201:],
    "x-badidat.png": png[:5000] + bytes([png[5000] ^ 0xFF]) + png[5001:],
    "x-corrupt-scan.jpg": good[:20000] + bytes(b ^ 0x5A for b in good[20000:20400]) + good[20400:],
    "x-trailing.jpg": good + b"trailing bytes",
    "x-svg.png": b"<svg xmlns='http://www.w3.org/2000/svg'/>",
    "x-huge-header.png": png[:16] + struct.pack(">II", 60000, 60000) + png[24:],
}
for name, data in bad.items():
    open(p(name), "wb").write(data)
for f in os.listdir(OUT):
    if f.endswith(".ppm"):
        os.remove(p(f))
