// The tablet display: a theme for the device, night hours and screens, the page
// slider and tape, and progress corrections. Needs a fresh run.
import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { journey } from '../cdp.mjs';

const base = process.env.DELB_VERIFY_URL;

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
  email: `tablet-${randomBytes(3).toString('hex')}@example.invalid`,
  password: randomBytes(12).toString('hex'),
});
const pairs = signUp.headers.getSetCookie().map((line) => line.split(';')[0]);
const Cookie = pairs.join('; ');
await post(
  '/api/books',
  { title: 'The Salt Road', authors: ['Mira Vale'], pages: 412 },
  { Cookie },
);

for (let i = 1; i <= 14; i++)
  await post(
    '/api/books',
    { title: `Harbor Tale ${i}`, authors: ['Jonah Reed'], pages: 200 },
    { Cookie },
  );

await journey('tablet-display', { width: 1280, height: 800 }, async (ui) => {
  const { byText, byLabel, q } = ui;
  await ui.call('Network.setCookies', {
    cookies: pairs.map((pair) => {
      const i = pair.indexOf('=');
      return { name: pair.slice(0, i), value: pair.slice(i + 1), url: base };
    }),
  });
  const background = `getComputedStyle(document.querySelector('.desk')).backgroundColor`;

  await ui.navigate('/tablet?view=desk');
  await ui.until(byText('button', 'Books'), 'the desk');
  const accountColor = await ui.evaluate(background);
  await ui.click(byText('button', 'Display'));
  await ui.click(byText('button', 'Nord'));
  await ui.until(`${background} !== ${JSON.stringify(accountColor)}`, 'Nord');
  await ui.proof('01-theme');
  await ui.click(
    `document.querySelector('[aria-label="Night starts"] [aria-label="One hour earlier"]')`,
  );
  await ui.until(
    `document.querySelector('[aria-label="Night starts"] b').innerText === '9 PM'`,
    'the night to start at 9 PM',
  );
  await ui.proof('02-night-hours');
  await ui.click(byText('button', 'Done'));
  const deviceColor = await ui.evaluate(background);

  await ui.navigate('/tablet?view=desk');
  await ui.until(`${background} === ${JSON.stringify(deviceColor)}`, 'Nord');
  ui.pass('the theme and the night hours survive a reload');

  await ui.click(byText('button', 'Books'));
  await ui.until(byLabel('The Salt Road, Mira Vale'), 'the book');
  await ui.click(byLabel('The Salt Road, Mira Vale'));
  await ui.click(
    `[...document.querySelectorAll('[aria-label="Reading status"] button')].find((b) => b.innerText.trim() === 'Reading')`,
  );
  await ui.until(q('.slider-range'), 'the slider');
  const saved = (page) =>
    `fetch('/api/tablet/state').then((r) => r.json()).then((r) => r.data.readers[0].reading[0]?.progressPage === ${page})`;
  await ui.until(
    `fetch('/api/tablet/state').then((r) => r.json()).then((r) => r.data.readers[0].reading.length === 1)`,
    'the status to be saved',
  );
  const bookId = await ui.evaluate(
    `fetch('/api/tablet/state').then((r) => r.json()).then((r) => r.data.readers[0].reading[0].id)`,
  );
  // A real drag: down on the element, moves, and up.
  const mouse = (type, x, y) =>
    ui.call('Input.dispatchMouseEvent', {
      type,
      x,
      y,
      button: 'left',
      buttons: type === 'mouseReleased' ? 0 : 1,
      clickCount: 1,
    });
  const box = async (selector) =>
    JSON.parse(
      await ui.evaluate(
        `JSON.stringify(document.querySelector(${JSON.stringify(selector)}).getBoundingClientRect())`,
      ),
    );
  const page = `Number(document.querySelector('.tape-now').innerText)`;
  async function tapTape(pages) {
    const tape = await box('.tape');
    const x = tape.left + tape.width / 2 + pages * 16;
    await mouse('mousePressed', x, tape.top + 20);
    await mouse('mouseReleased', x, tape.top + 20);
  }
  const entries = () =>
    ui.evaluate(
      `fetch('/api/books/${bookId}/progress-logs').then((r) => r.json()).then((r) => JSON.stringify(r))`,
    );
  await tapTape(10);
  await ui.until(saved(10), 'page 10 to be saved');
  const before = (await entries()).match(/"source":"manual"/g)?.length;
  await tapTape(1);
  await ui.until(saved(11), 'page 11 to be saved');
  assert.equal((await entries()).match(/"source":"manual"/g)?.length, before);
  ui.pass('a second change corrects the same progress entry', { before });
  await ui.proof('03-corrected');

  await ui.click(byText('button', 'Idle'));
  await ui.click(q('.idle-frame, .idle-scroll'));
  await ui.until(q('.tape'), 'the desk again');
  await tapTape(1);
  await ui.until(saved(12), 'page 12 to be saved');
  assert.equal(
    (await entries()).match(/"source":"manual"/g)?.length,
    before + 1,
  );
  ui.pass('a new visit adds a new progress entry');

  // The same sideways drag moves many pages on the slider, and few below it.
  async function dragKnob(below) {
    const track = await box('.slider-track');
    const from = await ui.evaluate(page);
    const x = track.left + 22 + (from / 412) * (track.width - 44);
    const y = track.top + track.height / 2;
    await mouse('mousePressed', x, y);
    await mouse('mouseMoved', x, y + below);
    await mouse('mouseMoved', x + 80, y + below);
    if (below) await ui.proof('04-pulled-down');
    await mouse('mouseReleased', x + 80, y + below);
    return (await ui.evaluate(page)) - from;
  }
  const fast = await dragKnob(0);
  const fine = await dragKnob(150);
  assert.ok(fast > 20 && fine === 5, `moved ${fast} and then ${fine} pages`);
  ui.pass('pulling down slows the slider to single pages', { fast, fine });
  await ui.until(saved(12 + fast + fine), 'the dragged page to be saved');

  await ui.click(byText('button', 'Display'));
  await ui.click(byText('button', 'Always on'));
  for (const [label, selector] of [
    ['Night tide (scrolling)', '.idle-scroll.is-night .clock'],
    ['Bedside cover', '.is-bedside .night-cover'],
    ['Lamplight', '.is-lamplight .is-lit'],
  ]) {
    await ui.click(byText('button', label));
    await ui.click(byText('button', 'Done'));
    await ui.click(byText('button', 'Idle'));
    await ui.until(q(selector), label);
    await new Promise((resolve) => setTimeout(resolve, 3800));
    await ui.proof(`night-${label.split(' ')[0].toLowerCase()}`);
    if (label === 'Lamplight') {
      const lit = `[...document.querySelectorAll('.night-row .night-cover')].findIndex((c) => c.matches('.is-lit'))`;
      const first = await ui.evaluate(lit);
      await ui.until(`${lit} !== ${first}`, 'the light to move', 12000);
    }
    await ui.click(q('.idle-scroll, .night'));
    await ui.click(byText('button', 'Display'));
  }
  await ui.click(byText('button', 'Done'));
  ui.pass('every night screen with covers opens and wakes');

  await ui.navigate('/');
  await ui.until(
    `getComputedStyle(document.body).backgroundColor !== ${JSON.stringify(deviceColor)}`,
    'the account theme',
  );
  ui.pass('the account keeps its own theme');
});
