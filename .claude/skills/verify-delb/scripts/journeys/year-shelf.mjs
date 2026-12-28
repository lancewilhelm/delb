// Journey: the dashboard's Year view shows the finished books as a shelf, with
// an optional goal, the days read, and earlier years.
//
//   scripts/drive.sh <run-name> year-shelf.mjs [folder-with-covers]
//
// The optional folder holds 0.png to 5.png, for screenshots with covers.
// Registers its own owner through the API, so it needs a fresh run.
import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { base, journey } from '../cdp.mjs';

const covers = process.argv[2];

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
      ...(body instanceof FormData
        ? {}
        : { 'Content-Type': 'application/json' }),
    },
    body: body instanceof FormData ? body : JSON.stringify(body),
  });
  const text = await res.text();
  assert.equal(res.status, 200, `${method} ${route}: ${text}`);
  return JSON.parse(text).data;
}

const now = new Date();
const year = now.getFullYear();
const ymd = (date) =>
  [date.getFullYear(), date.getMonth() + 1, date.getDate()]
    .map((part) => String(part).padStart(2, '0'))
    .join('-');
const daysAgo = (count) =>
  new Date(now.getFullYear(), now.getMonth(), now.getDate() - count, 12);

const library = [
  ['The Quiet Meridian', 'Ines Calloway', 320],
  ['Salt and Lanterns', 'Tomas Verrault', 412],
  ['A Map of Small Hours', 'Priya Ostrander', 268],
  ['The Glass Orchard', 'Maren Holt', 534],
  ['Low Tide at Fennimore', 'Tomas Verrault', 224],
  ['Nine Winters', 'Ines Calloway', 610],
  ['The Cartographer of Rooms', 'Jonah Abara', 356],
];
const books = [];
for (const [index, [title, author, pages]] of library.entries()) {
  const { book } = await request('POST', '/api/books', {
    title,
    authors: [author],
  });
  await request('PUT', `/api/books/${book.id}`, {
    title,
    authors: [author],
    pages,
  });
  if (covers && index < 6) {
    const form = new FormData();
    const bytes = await readFile(path.join(covers, `${index}.png`));
    form.append('file', new Blob([bytes], { type: 'image/png' }), 'cover.png');
    await request('POST', `/api/books/${book.id}/cover`, form);
  }
  books.push(book);
}
const finish = (index, startedAt, finishedAt) =>
  request('POST', `/api/books/${books[index].id}/status`, {
    status: 'finished',
    startedAt,
    finishedAt,
  });
// Six finishes this year, one of them also last year. Early in January, the
// dates bunch up on January 1.
const early = ymd(new Date(year, 0, 1));
const thisYear = (count) => {
  const date = daysAgo(count);
  return date.getFullYear() === year ? ymd(date) : early;
};
for (let index = 0; index < 6; index++)
  await finish(index, thisYear(190 - index * 30), thisYear(180 - index * 30));
await request('POST', `/api/books/${books[0].id}/reads`, {
  startedAt: `${year - 1}-05-01`,
  finishedAt: `${year - 1}-05-20`,
});
// A book in progress, logged on many days, today and yesterday included.
let percent = 0;
for (let count = 160; count >= 0; count--) {
  if (count > 4 && count % 7 > 3) continue;
  percent = (percent + 3 + (count % 5) * 4) % 96;
  await request('POST', `/api/books/${books[6].id}/progress-logs`, {
    progressPercent: percent,
    occurredAt: daysAgo(count).toISOString(),
  });
}

const COUNT = `document.querySelector('.year-count')?.textContent.replace(/\\s+/g,' ').trim()`;
const countIs = (text) =>
  `(${COUNT}||'').replace(/ /g,'')===${JSON.stringify(text.replace(/ /g, ''))}`;
const spines = `document.querySelectorAll('.year-spine').length`;
const open = `[...document.querySelectorAll('.year-open')].map(n=>n.textContent).join()`;

await journey('year-shelf', { width: 1280, height: 1000 }, async (ui) => {
  const { byLabel, byText } = ui;
  await ui.call('Network.setCookies', { cookies: owner.cookies });
  await ui.navigate('/');
  await ui.until(byText('button', 'Year'), 'the view toggle');
  await ui.click(byText('button', 'Year'));
  await ui.until(countIs(`6 books in ${year}`), 'the count without a goal');
  await ui.until(`${spines}===6`, 'six spines');
  assert.equal(await ui.evaluate(open), '', 'no open places without a goal');
  await delay(1200);
  await ui.proof('01-no-goal');
  ui.pass('the year stands on a shelf, with no target until one is set');

  await ui.click(byText('button', 'Set a goal'));
  await ui.until(`document.activeElement?.id==='year-goal'`, 'the goal field');
  await ui.call('Input.insertText', { text: '12' });
  await ui.click(byText('.year-goal button', 'Save'));
  await ui.until(countIs(`6 of 12 books in ${year}`), 'the goal');
  assert.equal(await ui.evaluate(open), '7,8,9,10,11,12');
  await delay(500);
  await ui.proof('02-goal');
  const data = (await ui.api('/api/dashboard/year')).json.data;
  assert.equal(data.finished, 6);
  assert.ok(data.streak >= 1);
  ui.pass('a goal adds numbered open places');

  await ui.navigate('/');
  await ui.until(
    countIs(`6 of 12 books in ${year}`),
    'the saved view and goal',
  );
  await ui.click(byLabel(`Show ${year - 1}`));
  await ui.until(countIs(`1 book in ${year - 1}`), 'last year');
  assert.ok(await ui.evaluate(`!${byText('button', 'Set a goal')}`));
  await delay(400);
  await ui.proof('03-last-year');
  await ui.click(byLabel(`Show ${year}`));
  await ui.until(countIs(`6 of 12 books in ${year}`), 'this year again');
  ui.pass('the view and goal are saved, and earlier years open');

  await ui.call('Emulation.setDeviceMetricsOverride', {
    width: 390,
    height: 1100,
    deviceScaleFactor: 2,
    mobile: true,
  });
  await ui.navigate('/');
  await ui.until(countIs(`6 of 12 books in ${year}`), 'the phone page');
  await delay(1000);
  // Early in January, every week fits.
  assert.ok(
    await ui.evaluate(
      `(()=>{const c=document.querySelector('.year-days');return c.scrollLeft+c.clientWidth>=c.scrollWidth-1})()`,
    ),
    'the calendar starts at the latest week',
  );
  assert.equal(
    await ui.evaluate(
      `document.documentElement.scrollWidth<=document.documentElement.clientWidth`,
    ),
    true,
    'the phone page does not scroll sideways',
  );
  await ui.proof('04-phone');

  await ui.click(byText('button', 'Change goal'));
  await ui.until(`document.querySelector('.year-goal')`, 'the goal form');
  await ui.click(byText('.year-goal button', 'Remove goal'));
  await ui.until(countIs(`6 books in ${year}`), 'no goal again');
  assert.equal(await ui.evaluate(open), '');
  ui.pass('the goal can be removed');
  await ui.evaluate(`document.querySelector('.year-spine').click()`);
  await ui.until(`location.pathname==='/books/${books[0].id}'`, 'the book');
  ui.pass('a spine opens its book');
});
