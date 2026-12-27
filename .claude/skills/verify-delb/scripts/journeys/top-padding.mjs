// Journey: a reader raises "Extra top padding" on a phone. In the installed
// app, the bars, search window, and reader move down. In a tab, nothing moves.
//
//   scripts/drive.sh <run-name> top-padding.mjs
//
// Registers its own owner through the API, so it needs a fresh run.
import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import { base, journey, worktree } from '../cdp.mjs';

const signUp = await fetch(`${base}/api/auth/sign-up/email`, {
  method: 'POST',
  headers: { Origin: base, 'Content-Type': 'application/json' },
  body: JSON.stringify({
    name: 'Verify Padding',
    email: `verify-${randomBytes(3).toString('hex')}@example.invalid`,
    password: randomBytes(12).toString('hex'),
  }),
});
assert.equal(signUp.status, 200, await signUp.clone().text());
const pairs = signUp.headers.getSetCookie().map((c) => c.split(';')[0]);
const form = new FormData();
form.append(
  'file',
  new Blob([await readFile(path.join(worktree, 'review/demo/long.epub'))], {
    type: 'application/epub+zip',
  }),
  'long.epub',
);
const uploaded = await fetch(`${base}/api/books/upload`, {
  method: 'POST',
  headers: { Origin: base, Cookie: pairs.join('; ') },
  body: form,
});
assert.equal(uploaded.status, 200, await uploaded.clone().text());
const bookId = (await uploaded.json()).data.results[0].book.id;

const phone = { width: 390, height: 844, mobile: true };
const signIn = (ui) =>
  ui.call('Network.setCookies', {
    cookies: pairs.map((pair) => {
      const i = pair.indexOf('=');
      return { name: pair.slice(0, i), value: pair.slice(i + 1), url: base };
    }),
  });
const STANDALONE = `matchMedia('(display-mode: standalone)').matches`;

await journey('top-padding', { ...phone, app: true }, async (ui) => {
  const { byLabel, q } = ui;
  await signIn(ui);
  const top = (el) => ui.evaluate(`${el}.getBoundingClientRect().top`);
  const height = (el) => ui.evaluate(`${el}.getBoundingClientRect().height`);
  const slider = byLabel('Extra top padding');

  await ui.navigate('/settings/appearance');
  await ui.until(slider, 'the slider');
  assert.ok(await ui.evaluate(STANDALONE), 'not the installed app');
  const bar = q('.app-header');
  assert.equal(await height(bar), 40);
  const buttonTop = await top(byLabel('Open Settings'));

  // WebKit looks for the fixed element 4px below the top edge.
  const strip = await ui.evaluate(
    `(()=>{const e=document.querySelector('.app-header > [aria-hidden]');e.style.pointerEvents='auto';const hit=document.elementFromPoint(195,4)===e;e.style.pointerEvents='';const r=e.getBoundingClientRect();return {hit,width:r.width,height:r.height}})()`,
  );
  assert.deepEqual(strip, { hit: true, width: 390, height: 40 });
  ui.pass('the fixed element fills the bar', strip);

  await ui.proof('before');
  const value = byLabel('Extra top padding value');
  await ui.fill(value, '40');
  await ui.press('Enter');
  await ui.until(`${bar}.getBoundingClientRect().height===80`, 'taller bar');
  // The driver's scrollIntoView moves the clipped page, which users cannot do.
  await ui.evaluate('window.scrollTo(0, 0)');
  assert.equal(await top(byLabel('Open Settings')), buttonTop + 40);
  await ui.proof('after');
  ui.pass('the installed app moves its top bar down by 40px');

  await ui.navigate('/');
  await ui.until(bar, 'the dashboard');
  assert.equal(await height(bar), 80);
  assert.equal(
    await ui.evaluate(`localStorage.getItem('delb.appTopPadding')`),
    '40',
  );
  const settings = await ui.api('/api/settings', {});
  assert.ok(!JSON.stringify(settings).includes('opPadding'));
  ui.pass('the value survives a reload and stays off the account');

  await ui.click(byLabel('Search and commands'));
  await ui.until(q('.search-window-top'), 'search window');
  assert.equal(await top(q('.search-window-top')), 40);
  await ui.proof('search');
  ui.pass('the search window starts below the padding');

  await ui.navigate(`/books/${bookId}/read`);
  await ui.until(
    `[...document.querySelectorAll('.reader-host iframe')].some(f=>f.contentDocument.querySelector('p'))`,
    'book text',
    20000,
  );
  assert.equal(await top(q('.reader-bar')), 40);
  // Without a touch screen, the text starts below the pinned 56px toolbar.
  assert.equal(await top(q('.reader-host')), 96);
  const root = await ui.evaluate(
    `(()=>{const r=document.querySelector('.reader-root').getBoundingClientRect();return [r.top,r.bottom]})()`,
  );
  assert.deepEqual(root, [0, 844]);
  await ui.proof('reader');
  ui.pass('the reader starts below the padding and still fills the screen');
});

await journey('top-padding-tab', phone, async (ui) => {
  await signIn(ui);
  await ui.navigate('/');
  await ui.evaluate(`localStorage.setItem('delb.appTopPadding', '40')`);
  await ui.navigate('/');
  const bar = ui.q('.app-header');
  await ui.until(bar, 'the dashboard');
  assert.ok(!(await ui.evaluate(STANDALONE)), 'not a browser tab');
  assert.equal(
    await ui.evaluate(
      `document.documentElement.style.getPropertyValue('--app-top-padding')`,
    ),
    '40px',
  );
  assert.equal(await ui.evaluate(`${bar}.getBoundingClientRect().height`), 40);
  await ui.proof('tab');
  ui.pass('a browser tab ignores the padding');
});
