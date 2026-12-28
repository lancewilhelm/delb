// Journey: an Owner merges similar names in Settings, takes one name out of a
// group, and dismisses a group for good.
//
//   scripts/drive.sh <run-name> similar-names.mjs
//
// Registers its own owner through the API, so it needs a fresh run.
import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { setTimeout as delay } from 'node:timers/promises';
import { base, journey } from '../cdp.mjs';

async function signUp() {
  const email = `verify-reader-${randomBytes(3).toString('hex')}@example.invalid`;
  const res = await fetch(`${base}/api/auth/sign-up/email`, {
    method: 'POST',
    headers: { Origin: base, 'Content-Type': 'application/json' },
    body: JSON.stringify({
      name: 'Verify Reader',
      email,
      password: randomBytes(12).toString('hex'),
    }),
  });
  assert.equal(res.status, 200, await res.clone().text());
  const pairs = res.headers.getSetCookie().map((c) => c.split(';')[0]);
  return {
    header: pairs.join('; '),
    cookies: pairs.map((pair) => {
      const i = pair.indexOf('=');
      return { name: pair.slice(0, i), value: pair.slice(i + 1), url: base };
    }),
  };
}

const owner = await signUp();

async function request(method, route, body) {
  const res = await fetch(base + route, {
    method,
    headers: {
      Origin: base,
      Cookie: owner.header,
      'Content-Type': 'application/json',
    },
    body: JSON.stringify(body),
  });
  const text = await res.text();
  assert.equal(res.status, 200, `${method} ${route}: ${text}`);
  return JSON.parse(text).data;
}

async function addBooks(count, author, seriesName, publisherName) {
  for (let i = 1; i <= count; i++) {
    const title = `${author} ${seriesName} ${i}`;
    const { book } = await request('POST', '/api/books', {
      title,
      authors: [author],
    });
    await request('PUT', `/api/books/${book.id}`, {
      title,
      authors: [author],
      seriesName,
      publisherName,
    });
  }
}
await addBooks(4, 'Maren Oldacre', 'Hollis & Wren', 'Tallow & Finch');
await addBooks(1, 'M. Oldacre', 'Hollis and Wren', 'Tallow and Finch Ltd');
await addBooks(1, 'Oldacre, Maren', 'Hollis and Wren', 'Tallow & Finch');
await addBooks(1, 'Teodor Vance', 'Orbital Kitchen', 'Lantern Books');

const GROUPS = `[...document.querySelectorAll('[data-similar-names]')].map(g=>[...g.querySelectorAll('label')].map(l=>l.innerText.replace(/\\s+/g,' ').trim()))`;
const inGroup = (index, text) =>
  `[...document.querySelectorAll('[data-similar-names]')[${index}].querySelectorAll('button')].find(b=>b.innerText.trim()===${JSON.stringify(text)})`;
const groupsAre = (groups) =>
  `JSON.stringify(${GROUPS})===${JSON.stringify(JSON.stringify(groups))}`;

const SERIES = ['Hollis & Wren 4 books', 'Hollis and Wren 2 books'];
const PUBLISHERS = ['Tallow & Finch 5 books', 'Tallow and Finch Ltd 1 book'];

await journey('similar-names', { width: 1280, height: 860 }, async (ui) => {
  const { byLabel } = ui;
  await ui.call('Network.setCookies', { cookies: owner.cookies });
  await ui.navigate('/settings/admin/names');
  await ui.until(
    groupsAre([
      ['Maren Oldacre 4 books', 'M. Oldacre 1 book', 'Oldacre, Maren 1 book'],
      SERIES,
      PUBLISHERS,
    ]),
    'three groups',
  );
  await delay(400);
  await ui.proof('01-groups');
  await ui.call('Emulation.setDeviceMetricsOverride', {
    width: 390,
    height: 844,
    deviceScaleFactor: 2,
    mobile: true,
  });
  await delay(400);
  await ui.proof('02-phone');
  await ui.call('Emulation.setDeviceMetricsOverride', {
    width: 1280,
    height: 860,
    deviceScaleFactor: 1,
    mobile: false,
  });
  ui.pass('similar authors, series, and publishers are listed');

  await ui.click(byLabel('M. Oldacre is not the same'));
  await ui.until(
    groupsAre([
      ['Maren Oldacre 4 books', 'Oldacre, Maren 1 book'],
      SERIES,
      PUBLISHERS,
    ]),
    'the group without the initial',
  );
  ui.pass('one name can leave a group');

  // Keep the name with fewer books.
  await ui.click(
    `[...document.querySelectorAll('[data-similar-names] label')].find(l=>l.innerText.startsWith('Hollis and Wren'))`,
  );
  await delay(200);
  await ui.proof('03-choice');
  await ui.click(inGroup(1, 'Merge'));
  await ui.until(
    groupsAre([['Maren Oldacre 4 books', 'Oldacre, Maren 1 book'], PUBLISHERS]),
    'the series group is gone',
  );
  const { series } = await request('GET', '/api/series');
  assert.deepEqual(
    series.map((s) => [s.name, s.bookCount]),
    [
      ['Hollis and Wren', 6],
      ['Orbital Kitchen', 1],
    ],
  );
  ui.pass('a merge keeps the chosen name');

  await ui.click(inGroup(1, 'Not the same'));
  await ui.until(
    groupsAre([['Maren Oldacre 4 books', 'Oldacre, Maren 1 book']]),
    'the publisher group is gone',
  );
  await ui.click(inGroup(0, 'Merge'));
  await ui.until(
    `document.body.innerText.includes('No similar names found.')`,
    'the empty page',
  );
  await delay(300);
  await ui.proof('04-empty');
  await ui.navigate('/settings/admin/names');
  await ui.until(
    `document.body.innerText.includes('No similar names found.')`,
    'the empty page after a reload',
  );
  const { authors } = await request('GET', '/api/authors');
  assert.deepEqual(
    authors.map((a) => [a.name, a.bookCount]),
    [
      ['M. Oldacre', 1],
      ['Maren Oldacre', 5],
      ['Teodor Vance', 1],
    ],
  );
  ui.pass('dismissed names stay dismissed');
});
