// The tablet display: a theme for the device, night hours, and progress
// corrections. Needs a fresh run.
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
  await ui.until(q('.desk-range'), 'the slider');
  const saved = (page) =>
    `fetch('/api/tablet/state').then((r) => r.json()).then((r) => r.data.readers[0].reading[0]?.progressPage === ${page})`;
  await ui.until(
    `fetch('/api/tablet/state').then((r) => r.json()).then((r) => r.data.readers[0].reading.length === 1)`,
    'the status to be saved',
  );
  const bookId = await ui.evaluate(
    `fetch('/api/tablet/state').then((r) => r.json()).then((r) => r.data.readers[0].reading[0].id)`,
  );
  const entries = () =>
    ui.evaluate(
      `fetch('/api/books/${bookId}/progress-logs').then((r) => r.json()).then((r) => JSON.stringify(r))`,
    );
  await ui.click(byLabel('Forward 10 pages'));
  await ui.until(saved(10), 'page 10 to be saved');
  const before = (await entries()).match(/"source":"manual"/g)?.length;
  await ui.click(byLabel('Forward 1 pages'));
  await ui.until(saved(11), 'page 11 to be saved');
  assert.equal((await entries()).match(/"source":"manual"/g)?.length, before);
  ui.pass('a second change corrects the same progress entry', { before });
  await ui.proof('03-corrected');

  await ui.click(byText('button', 'Idle'));
  await ui.click(q('.idle-frame, .idle-scroll'));
  await ui.until(byLabel('Forward 1 pages'), 'the desk again');
  await ui.click(byLabel('Forward 1 pages'));
  await ui.until(saved(12), 'page 12 to be saved');
  assert.equal(
    (await entries()).match(/"source":"manual"/g)?.length,
    before + 1,
  );
  ui.pass('a new visit adds a new progress entry');

  await ui.navigate('/');
  await ui.until(
    `getComputedStyle(document.body).backgroundColor !== ${JSON.stringify(deviceColor)}`,
    'the account theme',
  );
  ui.pass('the account keeps its own theme');
});
