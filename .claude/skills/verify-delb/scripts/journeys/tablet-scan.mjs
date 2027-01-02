// Journey: the tablet display finds a book by its barcode with the front camera.
// The book is in the library already, so no scan asks a metadata provider.
//
//   scripts/drive.sh <run-name> tablet-scan.mjs
//
// Needs a fresh run.
import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { mkdtemp, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { base, journey } from '../cdp.mjs';

const BOOKS = [['The Paper Orchard', '9780000000019']];
const SHOP = '0012345678905';

const LEFT =
  '0001101 0011001 0010011 0111101 0100011 0110001 0101111 0111011 0110111 0001011'.split(
    ' ',
  );
const PARITY =
  'LLLLLL LLGLGG LLGGLG LLGGGL LGLLGG LGGLLG LGGGLL LGLGLG LGLGGL LGGLGL'.split(
    ' ',
  );
const right = (digit) =>
  [...LEFT[digit]].map((bit) => (bit === '1' ? '0' : '1')).join('');
const reversed = (bits) => [...bits].reverse().join('');

function ean13(code) {
  const [first, ...rest] = [...code].map(Number);
  const left = rest
    .slice(0, 6)
    .map((d, i) => (PARITY[first][i] === 'L' ? LEFT[d] : reversed(right(d))));
  return `101${left.join('')}01010${rest.slice(6).map(right).join('')}101`;
}

/** Two seconds of each code, at five frames a second. Null is an empty view. */
function video(codes, width = 640, height = 480) {
  const parts = [Buffer.from(`YUV4MPEG2 W${width} H${height} F5:1 Ip A1:1\n`)];
  const colors = Buffer.alloc((width * height) / 2, 128);
  for (const code of codes) {
    const luma = Buffer.alloc(width * height, 235);
    if (code)
      [...ean13(code)].forEach((bit, i) => {
        if (bit === '1')
          for (let y = 180; y < 300; y++)
            luma.fill(16, y * width + 177 + i * 3, y * width + 180 + i * 3);
      });
    for (let i = 0; i < 10; i++)
      parts.push(Buffer.from('FRAME\n'), luma, colors);
  }
  return Buffer.concat(parts);
}

async function post(route, body, headers = {}) {
  const res = await fetch(base + route, {
    method: 'POST',
    headers: { Origin: base, 'Content-Type': 'application/json', ...headers },
    body: JSON.stringify(body),
  });
  assert.equal(res.status, 200, await res.clone().text());
  return res;
}
const signUp = await post('/api/auth/sign-up/email', {
  name: 'Verify Owner',
  email: `camera-${randomBytes(3).toString('hex')}@example.invalid`,
  password: randomBytes(12).toString('hex'),
});
const pairs = signUp.headers.getSetCookie().map((line) => line.split(';')[0]);
for (const [title, isbn] of BOOKS)
  await post(
    '/api/books',
    { title, authors: ['Mira Vale'], identifiers: `isbn:${isbn}` },
    { Cookie: pairs.join('; ') },
  );

const folder = await mkdtemp(path.join(tmpdir(), 'delb-verify-tablet-'));
const camera = path.join(folder, 'camera.y4m');
await writeFile(camera, video([null, SHOP, null, BOOKS[0][1]]));

try {
  await journey(
    'tablet-scan',
    { width: 1280, height: 800, camera },
    async (ui) => {
      const { byText, q } = ui;
      await ui.call('Network.setCookies', {
        cookies: pairs.map((pair) => {
          const i = pair.indexOf('=');
          return {
            name: pair.slice(0, i),
            value: pair.slice(i + 1),
            url: base,
          };
        }),
      });
      await ui.navigate('/tablet?view=desk');
      await ui.click(byText('button', 'Find'));
      await ui.until(byText('button', 'Scan barcode'), 'the scan button');
      await ui.evaluate(`(() => {
      const media = navigator.mediaDevices;
      const open = media.getUserMedia.bind(media);
      media.getUserMedia = async (options) => {
        window.facing = options.video.facingMode.ideal;
        const stream = await open(options);
        window.track = stream.getTracks()[0];
        return stream;
      };
    })()`);
      await ui.click(byText('button', 'Scan barcode'));
      await ui.until(
        `document.querySelector('.scanner')?.innerText.includes('Not an ISBN')`,
        'the shop barcode to be refused',
        20000,
      );
      await ui.proof('01-scanning');
      assert.equal(await ui.evaluate('window.facing'), 'user');
      ui.pass('the front camera opens and refuses a shop barcode');
      await ui.until(
        `document.querySelector('.desk-title--hero')?.innerText === ${JSON.stringify(BOOKS[0][0])}`,
        'the scanned book on the desk',
        20000,
      );
      await ui.until(`window.track.readyState === 'ended'`, 'the camera off');
      await ui.proof('02-opened');
      ui.pass('the scanned book opens and the camera turns off');

      await ui.click(byText('button', 'Display'));
      await ui.click(byText('button', 'Back camera'));
      await ui.click(byText('button', 'Done'));
      await ui.click(byText('button', 'Find'));
      await ui.click(byText('button', 'Scan barcode'));
      await ui.until(`window.facing === 'environment'`, 'the back camera');
      await ui.click(byText('button', 'Stop scanning'));
      await ui.until(q('.desk-find'), 'the search field');
      await ui.until(`window.track.readyState === 'ended'`, 'the camera off');
      ui.pass('the back camera can be chosen');
    },
  );
} finally {
  await rm(folder, { recursive: true, force: true });
}
