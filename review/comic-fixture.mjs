// Synthetic CBZ: drawn panels with numbers, a wide page, and ComicInfo.xml.
import { crc32, deflateSync } from 'node:zlib';

const GLYPHS = [
  '111101101101111',
  '010110010010111',
  '111001111100111',
  '111001111001111',
  '101101111001001',
  '111100111001111',
  '111100111101111',
  '111001001001001',
  '111101111101111',
  '111101111001111',
];
const COLORS = [
  [214, 138, 92],
  [92, 142, 176],
  [122, 160, 104],
  [190, 160, 84],
  [156, 110, 160],
  [96, 164, 158],
];

function chunk(type, data) {
  const body = Buffer.concat([Buffer.from(type), data]);
  const out = Buffer.alloc(body.length + 8);
  out.writeUInt32BE(data.length, 0);
  body.copy(out, 4);
  out.writeUInt32BE(crc32(body), body.length + 4);
  return out;
}

function canvas(width, height) {
  const stride = width * 3 + 1;
  const pixels = Buffer.alloc(stride * height, 255);
  for (let y = 0; y < height; y++) pixels[y * stride] = 0;
  const fill = (x0, y0, w, h, [r, g, b]) => {
    for (let y = y0; y < y0 + h; y++) {
      for (let x = x0; x < x0 + w; x++) {
        const at = y * stride + 1 + x * 3;
        pixels[at] = r;
        pixels[at + 1] = g;
        pixels[at + 2] = b;
      }
    }
  };
  const number = (value, x, y, size, color) => {
    [...String(value)].forEach((digit, i) => {
      [...GLYPHS[Number(digit)]].forEach((on, at) => {
        if (on === '1') {
          fill(
            x + (i * 4 + (at % 3)) * size,
            y + Math.floor(at / 3) * size,
            size,
            size,
            color,
          );
        }
      });
    });
  };
  const png = () => {
    const head = Buffer.alloc(13);
    head.writeUInt32BE(width, 0);
    head.writeUInt32BE(height, 4);
    head.set([8, 2, 0, 0, 0], 8);
    return Buffer.concat([
      Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]),
      chunk('IHDR', head),
      chunk('IDAT', deflateSync(pixels)),
      chunk('IEND', Buffer.alloc(0)),
    ]);
  };
  return { fill, number, png };
}

/** Panels as [x, y, width, height] in a page of 600 by 900. */
const COMIC_PANELS = [
  [30, 30, 260, 260],
  [310, 30, 260, 260],
  [30, 310, 540, 270],
  [30, 600, 170, 270],
  [215, 600, 170, 270],
  [400, 600, 170, 270],
];

function drawPage(number) {
  const page = canvas(600, 900);
  COMIC_PANELS.forEach(([x, y, w, h], i) => {
    page.fill(x, y, w, h, [30, 30, 34]);
    page.fill(x + 4, y + 4, w - 8, h - 8, COLORS[(i + number) % COLORS.length]);
    page.number(i + 1, x + 16, y + 16, 6, [30, 30, 34]);
  });
  page.number(number, 230, 370, 26, [255, 255, 255]);
  return page.png();
}

function drawWidePage(number) {
  const page = canvas(1200, 900);
  page.fill(0, 0, 1200, 900, COLORS[number % COLORS.length]);
  page.number(number, 520, 330, 40, [255, 255, 255]);
  return page.png();
}

function zipFixture(files) {
  const parts = [];
  const central = [];
  let offset = 0;
  for (const [name, content] of files) {
    const data = Buffer.from(content);
    const base = Buffer.alloc(26);
    base.writeUInt16LE(20, 0);
    base.writeUInt32LE(crc32(data), 10);
    base.writeUInt32LE(data.length, 14);
    base.writeUInt32LE(data.length, 18);
    base.writeUInt16LE(Buffer.byteLength(name), 22);
    const local = Buffer.concat([
      Buffer.from('PK\x03\x04', 'latin1'),
      base,
      Buffer.from(name),
      data,
    ]);
    const tail = Buffer.alloc(14);
    tail.writeUInt32LE(offset, 10);
    central.push(
      Buffer.concat([
        Buffer.from('PK\x01\x02\x14\x00', 'latin1'),
        base,
        tail,
        Buffer.from(name),
      ]),
    );
    parts.push(local);
    offset += local.length;
  }
  const directory = Buffer.concat(central);
  const end = Buffer.alloc(22);
  end.write('PK\x05\x06', 0, 'latin1');
  end.writeUInt16LE(files.length, 8);
  end.writeUInt16LE(files.length, 10);
  end.writeUInt32LE(directory.length, 12);
  end.writeUInt32LE(offset, 16);
  return Buffer.concat([...parts, directory, end]);
}

/** A RAR 4 archive whose files are stored, not compressed. */
function rarFixture(files) {
  const block = (kind, flags, body, data = Buffer.alloc(0)) => {
    const head = Buffer.alloc(7);
    head[2] = kind;
    head.writeUInt16LE(flags, 3);
    head.writeUInt16LE(body.length + 7, 5);
    const all = Buffer.concat([head, body]);
    all.writeUInt16LE(crc32(all.subarray(2)) & 0xffff, 0);
    return Buffer.concat([all, data]);
  };
  return Buffer.concat([
    Buffer.from('Rar!\x1a\x07\x00', 'latin1'),
    block(0x73, 0, Buffer.alloc(6)),
    ...files.map(([name, content]) => {
      const data = Buffer.from(content);
      const body = Buffer.alloc(25);
      body.writeUInt32LE(data.length, 0);
      body.writeUInt32LE(data.length, 4);
      body.writeUInt32LE(crc32(data), 9);
      body.writeUInt32LE(0x5a210000, 13);
      body[17] = 29;
      body[18] = 0x30;
      body.writeUInt16LE(Buffer.byteLength(name), 19);
      body.writeUInt32LE(0x20, 21);
      return block(
        0x74,
        0x8000,
        Buffer.concat([body, Buffer.from(name)]),
        data,
      );
    }),
    block(0x7b, 0, Buffer.alloc(0)),
  ]);
}

/** Eight pages. Page 5 is one drawing across two pages. */
export function comicFixture({ title, rightToLeft = false, rar = false }) {
  const pages = Array.from({ length: 8 }, (_, i) => [
    `page ${i + 1}.png`,
    i === 4 ? drawWidePage(i + 1) : drawPage(i + 1),
  ]);
  const info = `<?xml version="1.0"?><ComicInfo><Title>${title}</Title><Series>Harbor Lights</Series><Number>2</Number><Writer>Mira Example</Writer><Genre>Adventure</Genre><Year>2021</Year><Manga>${rightToLeft ? 'YesAndRightToLeft' : 'No'}</Manga><Pages><Page Image="0" Type="FrontCover"/><Page Image="1" Bookmark="The harbor"/><Page Image="5" Bookmark="The storm"/></Pages></ComicInfo>`;
  // The archive lists its pages out of order, as some tools do.
  return (rar ? rarFixture : zipFixture)([
    ...pages.reverse(),
    ['ComicInfo.xml', info],
  ]);
}
