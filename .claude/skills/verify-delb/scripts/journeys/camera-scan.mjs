// Journey: the Scan tab on a phone reads barcodes from the camera. A generated
// video shows two books and a shop barcode, with gaps between them. The books
// are in the library already, so no scan asks a metadata provider.
//
//   scripts/drive.sh <run-name> camera-scan.mjs
//
// Needs a fresh run.
import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { mkdtemp, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { base, journey } from '../cdp.mjs';

const BOOKS = [
  ['The Paper Orchard', '9780000000019'],
  ['Lanterns at Low Tide', '9780306406157'],
];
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

const folder = await mkdtemp(path.join(tmpdir(), 'delb-verify-camera-'));
const camera = path.join(folder, 'camera.y4m');
await writeFile(camera, video([BOOKS[0][1], null, SHOP, BOOKS[1][1], null]));

try {
  await journey(
    'camera-scan',
    { width: 390, height: 844, mobile: true, app: true, camera },
    async (ui) => {
      const { byText, byLabel } = ui;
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
      // Headless Chrome on a computer is a phone here only by its user agent.
      await ui.call('Emulation.setUserAgentOverride', {
        userAgent:
          'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148',
      });
      const shows = (text) =>
        `document.querySelector('[role=dialog]')?.innerText.includes(${JSON.stringify(text)})`;
      const stream = `document.querySelector('video')?.srcObject`;

      await ui.navigate('/books');
      await ui.until(byLabel('Add book'), 'Add book');
      await ui.click(byLabel('Add book'));
      await ui.click(byText('button', 'Scan'));
      await ui.until(byText('button', 'Start camera'), 'the camera panel');
      await ui.proof('01-camera-off');
      await ui.click(byText('button', 'Start camera'));
      await ui.until(shows('Not an ISBN'), 'the shop barcode', 20000);
      ui.pass('a shop barcode is refused with a hint');
      for (const [title] of BOOKS)
        await ui.until(byLabel(`Undo ${title}`), `${title} is marked`, 20000);
      await ui.proof('02-scanned');
      ui.pass('the camera reads one book after another');

      // The video plays again, so each book returns after it was out of view.
      await ui.until(shows('Already marked as physical'), 'a repeat', 20000);
      ui.pass('a book counts again only after it left the view');

      await ui.evaluate(`window.track = ${stream}.getTracks()[0]`);
      await ui.click(byText('button', 'Manual'));
      await ui.until(`window.track.readyState === 'ended'`, 'the camera off');
      await ui.click(byText('button', 'Scan'));
      await ui.until(`${stream}?.active`, 'the camera on again');
      ui.pass('the camera stops with the tab and returns with it');

      await ui.evaluate(`window.track = ${stream}.getTracks()[0]`);
      await ui.click(byText('button', 'Done'));
      await ui.until(`window.track.readyState === 'ended'`, 'the camera off');
      ui.pass('closing the window turns the camera off');
    },
  );
} finally {
  await rm(folder, { recursive: true, force: true });
}
