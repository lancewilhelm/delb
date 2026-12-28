// Journey: a reader starts a finished book again, adds an older read, edits
// it, and deletes it. The dashboard counts both finishes of the year.
//
//   scripts/drive.sh <run-name> past-reads.mjs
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

const year = new Date().getFullYear();
const { book } = await request('POST', '/api/books', {
  title: 'The Quiet Meridian',
  authors: ['Ines Calloway'],
});
await request('PUT', `/api/books/${book.id}`, {
  title: 'The Quiet Meridian',
  authors: ['Ines Calloway'],
  pages: 320,
});
await request('POST', `/api/books/${book.id}/status`, {
  status: 'finished',
  startedAt: '2021-03-03',
  finishedAt: '2021-03-20',
});

const READS = `[...document.querySelectorAll('.past-read > span:first-child')].map(n=>n.innerText)`;
const readsAre = (reads) =>
  `document.querySelector('.past-reads button[aria-label="Add past read"]')&&JSON.stringify(${READS})===${JSON.stringify(JSON.stringify(reads))}`;
const setDate = (index, value) =>
  `(()=>{const i=document.querySelectorAll('.past-read-form input')[${index}];i.value=${JSON.stringify(value)};i.dispatchEvent(new Event('input',{bubbles:true}))})()`;
const scroll = `document.querySelector('.past-reads').scrollIntoView({block:'center'})`;

await journey('past-reads', { width: 1280, height: 900 }, async (ui) => {
  const { byLabel, byText } = ui;
  await ui.call('Network.setCookies', { cookies: owner.cookies });
  await ui.navigate(`/books/${book.id}`);
  await ui.until(byText('button', 'My reading'), 'the book page');
  await ui.click(byText('button', 'My reading'));
  await ui.until(readsAre([]), 'no past reads');
  await ui.evaluate(
    `(()=>{const s=document.querySelector('[aria-label="Your status"]');s.value='reading';s.dispatchEvent(new Event('change',{bubbles:true}))})()`,
  );
  await ui.until(readsAre(['Mar 3, 2021 – Mar 20, 2021']), 'the first read');
  const status = (await ui.api(`/api/books/${book.id}/status`)).json.data;
  assert.equal(new Date(status.startedAt).getFullYear(), year);
  assert.equal(status.finishedAt, null);
  await ui.until(
    `document.querySelector('.reading-progress').innerText.includes('Started again')`,
    'the restart in the progress history',
  );
  await ui.evaluate(scroll);
  await delay(300);
  await ui.proof('01-started-again');
  ui.pass('starting a finished book again keeps the past read');

  await ui.click(byLabel('Add past read'));
  await ui.until(`document.querySelector('.past-read-form')`, 'the form');
  await ui.evaluate(setDate(1, `${year}-01-01`));
  await ui.evaluate(scroll);
  await delay(200);
  await ui.proof('02-add');
  await ui.click(byText('.past-read-form button', 'Save'));
  await ui.until(
    readsAre([`Finished Jan 1, ${year}`, 'Mar 3, 2021 – Mar 20, 2021']),
    'the added read',
  );
  await request('POST', `/api/books/${book.id}/status`, { status: 'finished' });
  const overview = (await ui.api('/api/dashboard/overview')).json.data;
  assert.equal(overview.year.finished, 2);
  assert.equal(overview.year.pages, 640);
  ui.pass('both finishes count in the year');

  await ui.click(byLabel(`Edit past read, Finished Jan 1, ${year}`));
  await ui.until(`document.querySelector('.past-read-form')`, 'the form');
  await ui.evaluate(setDate(0, '2020-05-01'));
  await ui.evaluate(setDate(1, '2020-05-01'));
  await ui.click(byText('.past-read-form button', 'Save'));
  await ui.until(
    readsAre(['Mar 3, 2021 – Mar 20, 2021', 'May 1, 2020']),
    'the edited read in date order',
  );
  await ui.click(byLabel('Delete past read, May 1, 2020'));
  await ui.until(
    byText('[role=alertdialog] button', 'Delete past read'),
    'the question',
  );
  await delay(200);
  await ui.proof('03-delete');
  await ui.click(byText('[role=alertdialog] button', 'Delete past read'));
  await ui.until(readsAre(['Mar 3, 2021 – Mar 20, 2021']), 'one read left');
  ui.pass('a past read can be edited and deleted');

  await ui.call('Emulation.setDeviceMetricsOverride', {
    width: 390,
    height: 844,
    deviceScaleFactor: 2,
    mobile: true,
  });
  await delay(300);
  await ui.evaluate(scroll);
  await delay(300);
  await ui.proof('04-phone');
});
