"""Generate synthetic EPUBs: make_epubs.py IMAGE_DIR OUT_DIR. All text is invented.

b-* files are benchmark inputs, e-* are valid edge cases and x-* are damaged or hostile.
"""
import io
import os
import random
import struct
import sys
import zipfile

IMAGES, OUT = sys.argv[1:3]
os.makedirs(OUT, exist_ok=True)
COVER = open(os.path.join(IMAGES, "b2-jpeg-1600x2400.jpg"), "rb").read()
SMALL = open(os.path.join(IMAGES, "b1-jpeg-600x900.jpg"), "rb").read()
WORDS = "harbor lantern meadow quiet river stone window orchard compass evening ferry garden hollow island journey kettle".split()
CONTAINER = ('<?xml version="1.0"?>\n<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">'
             '<rootfiles><rootfile full-path="%s" media-type="application/oebps-package+xml"/></rootfiles></container>')
DATE = (2026, 1, 1, 0, 0, 0)


def chapter(rng, size):
    out = ['<?xml version="1.0" encoding="utf-8"?><html xmlns="http://www.w3.org/1999/xhtml"><head><title>Chapter</title></head><body>']
    n = 0
    while n < size:
        p = "<p>" + " ".join(rng.choice(WORDS) + (str(rng.randrange(1000)) if rng.random() < 0.2 else "") for _ in range(60)) + ".</p>\n"
        out.append(p)
        n += len(p)
    return "".join(out) + "</body></html>"


META = """<dc:identifier id="uid">urn:isbn:9780000000019</dc:identifier><dc:identifier opf:scheme="UUID">urn:uuid:11111111-2222-3333-4444-555555555555</dc:identifier>
<dc:title>The Invented Harbor &amp; Other Tales</dc:title><dc:creator opf:role="aut">Ada Example</dc:creator><dc:creator>Ben Sample</dc:creator>
<dc:language>en</dc:language><dc:publisher>Placeholder Press</dc:publisher><dc:date>2024-05-01</dc:date>
<dc:subject>Fiction</dc:subject><dc:subject>fiction</dc:subject><dc:subject> Sea Stories </dc:subject>
<dc:description>&lt;p&gt;An invented description.&lt;/p&gt;</dc:description><meta name="cover" content="cover-img"/>"""


def opf(meta=META, items="", version="2.0", head='<?xml version="1.0" encoding="UTF-8"?>\n'):
    return (f'{head}<package xmlns="http://www.idpf.org/2007/opf" version="{version}" unique-identifier="uid">'
            f'<metadata xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:opf="http://www.idpf.org/2007/opf">{meta}</metadata>'
            f'<manifest>{items}</manifest><spine><itemref idref="c0"/></spine></package>')


COVER_ITEM = '<item id="cover-img" href="images/cover.jpg" media-type="image/jpeg"/>'


def write(name, entries):
    with zipfile.ZipFile(os.path.join(OUT, name), "w") as z:
        z.writestr(zipfile.ZipInfo("mimetype", DATE), "application/epub+zip")
        for path, data in entries:
            info = zipfile.ZipInfo(path, DATE)
            info.compress_type = zipfile.ZIP_STORED if path.endswith("/") else zipfile.ZIP_DEFLATED
            z.writestr(info, data)


def book(name, chapters, size, cover, pictures=0):
    rng = random.Random(name)
    items = [COVER_ITEM] + [f'<item id="c{i}" href="text/c{i}.xhtml" media-type="application/xhtml+xml"/>' for i in range(chapters)]
    items += [f'<item id="p{i}" href="images/p{i}.jpg" media-type="image/jpeg"/>' for i in range(pictures)]
    entries = [("META-INF/container.xml", CONTAINER % "OEBPS/content.opf"), ("OEBPS/content.opf", opf(items="".join(items)))]
    entries += [(f"OEBPS/text/c{i}.xhtml", chapter(rng, size)) for i in range(chapters)]
    entries += [(f"OEBPS/images/p{i}.jpg", cover) for i in range(pictures)]
    write(name, entries + [("OEBPS/images/cover.jpg", cover)])


book("b1-small.epub", 8, 12_000, SMALL)
book("b2-novel.epub", 45, 22_000, COVER)
book("b3-long.epub", 400, 30_000, COVER)
book("b4-illustrated.epub", 30, 20_000, COVER, pictures=40)


def simple(name, package, extra=(), container=None, cover=True):
    write(name, [("META-INF/container.xml", container or CONTAINER % "OEBPS/content.opf"), ("OEBPS/content.opf", package)]
          + ([("OEBPS/images/cover.jpg", SMALL)] if cover else []) + list(extra))


ok = opf(items=COVER_ITEM)
simple("e-basic.epub", ok)
simple("e-epub3-cover.epub", opf(META.replace('<meta name="cover" content="cover-img"/>', ""), '<item id="i" href="images/cover.jpg" media-type="image/jpeg" properties="x cover-image"/>', "3.0"))
simple("e-cover-by-href.epub", opf(META.replace('"cover-img"', '"images/cover.jpg"'), '<item id="zz" href="images/cover.jpg" media-type="image/jpeg"/>'))
simple("e-cover-by-score.epub", opf(META.replace('<meta name="cover" content="cover-img"/>', ""), '<item id="thumb" href="images/thumbnail-cover.svg" media-type="image/svg+xml"/><item id="a" href="images/cover.jpg" media-type="IMAGE/JPEG"/>'), [("OEBPS/images/thumbnail-cover.svg", "<svg/>")])
simple("e-no-cover.epub", opf(items=COVER_ITEM), cover=False)
simple("e-no-metadata.epub", '<package><manifest>' + COVER_ITEM + '</manifest></package>')
simple("e-empty-title.epub", opf("<dc:title>  </dc:title><dc:creator/><dc:author>Fallback Author</dc:author>", COVER_ITEM))
simple("e-unicode.epub", opf("<dc:title>\u00a0\u3000Élan vital — 日本語 \u2003</dc:title><dc:creator>Zoë Ünreal</dc:creator><dc:subject>ÉTUDE</dc:subject><dc:subject>étude</dc:subject><dc:subject>ΣΑΣ</dc:subject><dc:subject>σασ</dc:subject>", COVER_ITEM))
simple("e-entities.epub", opf("<dc:title>A &#38; B &#x41;&quot;&apos;&lt;&#13;x</dc:title><dc:description><![CDATA[<b>raw</b> & more]]> tail</dc:description>", COVER_ITEM))
simple("e-crlf.epub", opf("<dc:title>Line one\r\nline two\rthree</dc:title>", COVER_ITEM).replace("\n", "\r\n"))
simple("e-mixed-text.epub", opf("<dc:title>Before<!-- note -->after<b>inner</b>later</dc:title><dc:creator><span>Hidden</span></dc:creator>", COVER_ITEM))
simple("e-nested-dc.epub", opf("<dc-metadata><dc:title>Nested title</dc:title><dc:creator>Nested Author</dc:creator></dc-metadata>", COVER_ITEM))
simple("e-percent-path.epub", opf(items='<item id="cover-img" href="my%20images/../images/%63over.jpg?x#y" media-type="image/jpeg"/>'))
simple("e-bad-percent.epub", opf(items='<item id="cover-img" href="images/%zz.jpg" media-type="image/jpeg"/>' + COVER_ITEM.replace("cover-img", "other")))
simple("e-escape-href.epub", opf(items='<item id="cover-img" href="../../images/cover.jpg" media-type="image/jpeg"/>'))
simple("e-doctype.epub", opf(items=COVER_ITEM, head='<?xml version="1.0"?>\n<!DOCTYPE package [<!ELEMENT a (b)>]>\n'))
simple("e-bom.epub", "\ufeff" + ok)
simple("e-duplicate-attr.epub", opf(items='<item id="x" id="cover-img" href="images/cover.jpg" media-type="image/jpeg"/>'))
simple("e-directories.epub", ok, [("OEBPS/", ""), ("OEBPS/images/", "")])
simple("e-rootfile-untyped.epub", ok, container='<container><rootfiles><rootfile full-path="OEBPS/content.opf"/></rootfiles></container>')
simple("e-latin1-declared.epub", opf(items=COVER_ITEM, head='<?xml version="1.0" encoding="ISO-8859-1"?>\n'))
simple("e-uppercase-urn.epub", opf('<dc:identifier>URN:ISBN:978-0-00</dc:identifier><dc:identifier scheme="ISBN">123</dc:identifier><dc:title>T</dc:title>', COVER_ITEM))

simple("e-attrs-without-space.epub", opf(items=COVER_ITEM.replace('" ', '"')))
simple("e-many-colons.epub", opf(META + "<a:b:c>x</a:b:c>", COVER_ITEM))
simple("e-old-xml-version.epub", opf(items=COVER_ITEM, head='<?xml version="1.1"?>\n'))

simple("x-latin1-bytes.epub", opf("<dc:title>\xe9</dc:title>", COVER_ITEM).encode("latin-1"))
simple("x-unknown-entity.epub", opf("<dc:title>A&nbsp;B</dc:title>", COVER_ITEM))
simple("x-bare-ampersand.epub", opf("<dc:title>A & B</dc:title>", COVER_ITEM))
simple("x-mismatched-tag.epub", opf("<dc:title>A</dc:creator>", COVER_ITEM))
simple("x-unclosed.epub", ok[:-12])
simple("x-control-char.epub", opf("<dc:title>A\x01B</dc:title>", COVER_ITEM))
simple("x-unquoted-attr.epub", opf(items="<item id=a href='x' media-type='y'/>"))
simple("x-missing-opf.epub", ok, container=CONTAINER % "OEBPS/other.opf")
simple("x-container-escape.epub", ok, container=CONTAINER % "../OEBPS/content.opf")
simple("x-no-rootfile.epub", ok, container="<container/>")
simple("x-empty-opf.epub", "")
simple("x-backslash-name.epub", ok, [("OEBPS\\evil.txt", "x")])
simple("x-dotdot-name.epub", ok, [("../evil.txt", "x")])
simple("x-absolute-name.epub", ok, [("/evil.txt", "x")])
simple("x-duplicate-path.epub", ok, [("OEBPS/./content.opf", "x")])
simple("x-zip-bomb.epub", ok, [("OEBPS/zeros.bin", b"\0" * (33 * 1024 * 1024))])
simple("x-many-entries.epub", ok, [(f"f/{i}", "") for i in range(10_001)])

good = open(os.path.join(OUT, "e-basic.epub"), "rb").read()


def raw(name, data):
    open(os.path.join(OUT, name), "wb").write(data)


raw("x-empty.epub", b"")
raw("x-text.epub", b"plain text")
raw("x-truncated.epub", good[: len(good) // 2])
raw("x-prefix-junk.epub", b"junk" * 8 + good)
raw("e-suffix-junk.epub", good + b"junk")
at = good.index(b"cover.jpg") + 5000
raw("x-corrupt-cover.epub", good[:at] + bytes([good[at] ^ 0xFF]) + good[at + 1:])
central = good.index(b"PK\x01\x02")
raw("x-wrong-crc.epub", good[:central + 16] + b"\0\0\0\0" + good[central + 20:])
raw("x-bad-method.epub", good[:central + 10] + struct.pack("<H", 12) + good[central + 12:])
# A name that is not UTF-8, as old Windows tools write it (code page 437).
buf = io.BytesIO(good)
with zipfile.ZipFile(buf, "a") as z:
    z.writestr(zipfile.ZipInfo("OEBPS/zzQzz.txt", DATE), "x")
raw("e-cp437-name.epub", buf.getvalue().replace(b"zzQzz", b"zz\x82zz"))
print(len(os.listdir(OUT)), "files")
