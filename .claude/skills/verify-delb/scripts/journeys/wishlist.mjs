// Journey: "Do we have it?" on the Scan tab, the wishlist, and a Reader's
// scanner. Every ISBN is in the library already or is invalid, so no scan asks
// a metadata provider.
//
//   scripts/drive.sh <run-name> wishlist.mjs
//
// Needs a fresh run: the first account it creates becomes the owner.
import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { base, journey } from '../cdp.mjs';

async function post(route, body, cookie) {
  const res = await fetch(base + route, {
    method: 'POST',
    headers: {
      Origin: base,
      'Content-Type': 'application/json',
      ...(cookie ? { Cookie: cookie } : {}),
    },
    body: JSON.stringify(body),
  });
  assert.equal(res.status, 200, await res.clone().text());
  return res;
}
async function signUp(name) {
  const res = await post('/api/auth/sign-up/email', {
    name,
    email: `wish-${randomBytes(3).toString('hex')}@example.invalid`,
    password: randomBytes(12).toString('hex'),
  });
  return res.headers.getSetCookie().map((line) => line.split(';')[0]);
}
const owner = await signUp('Verify Owner');
const reader = await signUp('Verify Reader');
const EBOOKLESS = '9780000000019';
const PRINT = '9780306406157';
for (const [title, isbn, hasPhysicalCopy] of [
  ['The Paper Orchard', EBOOKLESS, false],
  ['Lanterns at Low Tide', PRINT, true],
])
  await post(
    '/api/books',
    {
      title,
      authors: ['Mira Vale'],
      identifiers: `isbn:${isbn}`,
      hasPhysicalCopy,
    },
    owner.join('; '),
  );

function helpers(ui) {
  const visible = (selector, test) =>
    `[...document.querySelectorAll(${JSON.stringify(selector)})].find((e) => ${test} && e.checkVisibility())`;
  const button = (text) =>
    visible('button', `e.textContent.trim() === ${JSON.stringify(text)}`);
  const label = (text) =>
    visible('[aria-label]', `e.ariaLabel === ${JSON.stringify(text)}`);
  const shows = (text) =>
    `document.body.innerText.includes(${JSON.stringify(text)})`;
  return {
    button,
    label,
    shows,
    async signIn(pairs) {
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
    },
    async scan(isbn) {
      await ui.fill(ui.q('input[aria-label="ISBN"]'), isbn);
      await ui.call('Input.dispatchKeyEvent', {
        type: 'keyDown',
        key: 'Enter',
        text: '\r',
      });
    },
    async wishes() {
      return (await ui.api('/api/wishlist')).json.data.wishes;
    },
  };
}

async function offline(ui, value) {
  await ui.call('Network.emulateNetworkConditions', {
    offline: value,
    latency: 0,
    downloadThroughput: -1,
    uploadThroughput: -1,
  });
}

await journey(
  'wishlist-owner',
  { width: 390, height: 844, mobile: true, app: true },
  async (ui) => {
    const { button, label, shows, signIn, scan, wishes } = helpers(ui);
    await signIn(owner);
    await ui.navigate('/wishlist');
    await ui.until(shows('Your wishlist is empty'), 'the empty wishlist');
    await ui.click(button('Scan'));
    await scan(PRINT);
    await ui.until(shows('You have this in print'), 'the print answer');
    await ui.click(button('Want the ebook'));
    await ui.until(shows('On your wishlist'), 'the ebook wish');
    await ui.proof('01-print');
    assert.equal((await wishes())[0].form, 'ebook');
    ui.pass('a book owned in print can be wanted as an ebook');

    await offline(ui, true);
    await scan(EBOOKLESS);
    await ui.until(shows('1 waiting for signal'), 'the saved scan');
    await ui.proof('02-no-signal');
    await offline(ui, false);
    await ui.until(button('Buying it now'), 'the late answer', 20000);
    ui.pass('a scan without signal is answered when it returns');
    await ui.click(button('Want it'));
    await ui.until(shows('Only this edition'), 'the wish');
    await ui.click(button('Add to library'));
    await scan(EBOOKLESS);
    await ui.until(shows('Taken off your wishlist'), 'the bought book');
    await ui.proof('03-taken-off');
    assert.equal((await wishes()).length, 1);
    await ui.click(label('Undo The Paper Orchard'));
    await ui.until(`!${shows('Taken off your wishlist')}`, 'the undo');
    await ui.click(button('Done'));
    await ui.until(label('Got The Paper Orchard'), 'the restored wish');
    await ui.proof('04-wishlist');
    ui.pass('adding a book takes its wish off, and Undo puts it back');

    await ui.click(label('Got The Paper Orchard'));
    await ui.until(label('Undo The Paper Orchard'), 'the book in the library');
    assert.equal((await wishes()).length, 1);
    ui.pass('Got it adds the print copy');
  },
);

await journey(
  'wishlist-reader',
  { width: 390, height: 844, mobile: true, app: true },
  async (ui) => {
    const { button, shows, signIn, scan, wishes } = helpers(ui);
    await signIn(reader);
    await ui.navigate('/wishlist');
    await ui.until(shows('Your wishlist is empty'), 'their own wishlist');
    ui.pass('one reader never sees the wishes of another');
    await ui.click(button('Scan'));
    await ui.until(shows('Scan books'), 'the scanner');
    await scan(PRINT);
    await ui.until(shows('You have this in print'), 'the answer');
    for (const text of ['Add to library', 'Buying it now', 'Upload'])
      assert.ok(!(await ui.evaluate(button(text))), `${text} is offered`);
    await ui.click(button('Want the ebook'));
    await ui.until(shows('On your wishlist'), 'the wish');
    assert.equal((await wishes()).length, 1);
    await ui.proof('01-reader');
    ui.pass('a Reader can check and wish, but not add');
  },
);
