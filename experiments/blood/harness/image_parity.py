"""Compare cover thumbnails: image_parity.py GO_BIN BLOOD_BIN IMAGE_DIR OUT_DIR

For every file: do both accept or refuse it, do the sizes match, and how far apart are the pixels?
It also decodes both WebP files with libwebp (dwebp) to prove that each encoder was lossless.
"""
import math
import os
import struct
import subprocess
import sys
from collections import Counter
from operator import sub

go, blood, src, out = sys.argv[1:5]
os.makedirs(out, exist_ok=True)


def run(bin_, tag, op, path):
    dst = os.path.join(out, f"{os.path.basename(path)}.{tag}.{op}")
    p = subprocess.run([bin_, "out", op, path, dst], capture_output=True, text=True)
    if p.returncode:
        return b"error: CRASH " + p.stderr.encode()[:120]
    return open(dst, "rb").read()


def webp_pixels(tag, path):
    f = os.path.join(out, f"{os.path.basename(path)}.{tag}.thumb")
    pam = subprocess.run(["dwebp", "-quiet", "-pam", f, "-o", "-"], capture_output=True).stdout
    return pam[pam.index(b"ENDHDR\n") + 7:] if b"ENDHDR\n" in pam else None


rows = Counter()
print("file\tresult\tsize\tmean abs diff\tmax diff\tPSNR dB\tdecode max diff\tGo bytes\tBlood bytes\tlossless")
for name in sorted(os.listdir(src)):
    path = os.path.join(src, name)
    a, b = run(go, "go", "thumb-pixels", path), run(blood, "blood", "thumb-pixels", path)
    ea, eb = a.startswith(b"error: "), b.startswith(b"error: ")
    if ea or eb:
        kind = "both refuse" if ea and eb else ("ONLY GO REFUSES" if ea else "ONLY BLOOD REFUSES")
        rows[kind] += 1
        print(f"{name}\t{kind}\t\t\t\t\t\t{a[7:80].decode(errors='replace') if ea else ''}\t{b[7:80].decode(errors='replace') if eb else ''}\t")
        continue
    size = struct.unpack("<II", a[:8])
    if a[:8] != b[:8]:
        rows["SIZE DIFFERS"] += 1
        print(name, "SIZE DIFFERS", size, struct.unpack("<II", b[:8]))
        continue
    hist = Counter(map(abs, map(sub, a[8:], b[8:])))
    n = len(a) - 8
    mse = sum(k * k * v for k, v in hist.items()) / n
    psnr = "identical" if mse == 0 else f"{10 * math.log10(255 * 255 / mse):.1f}"
    da, db = run(go, "go", "decode-pixels", path), run(blood, "blood", "decode-pixels", path)
    dmax = max(map(abs, map(sub, da[8:], db[8:])))
    wa, wb = run(go, "go", "thumb", path), run(blood, "blood", "thumb", path)
    lossless = webp_pixels("go", path) == a[8:], webp_pixels("blood", path) == b[8:]
    rows["both accept"] += 1
    print(f"{name}\tboth accept\t{size[0]}x{size[1]}\t{sum(k*v for k, v in hist.items())/n:.3f}\t{max(hist)}\t{psnr}\t{dmax}\t{len(wa)}\t{len(wb)}\t{lossless}")
print(dict(rows))
