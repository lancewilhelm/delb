// Journey: a reader uploads two comics, reads one with spreads, a wide page,
// width fit, and scrolling, reads a manga from right to left, returns to the
// saved page, and finishes. Adds a CB7 in the Add book dialog. Repeats the main steps at phone size and through a
// temporary link.
//
//   scripts/drive.sh <run-name> read-comic.mjs
//
// Registers its own owner through the API, so it needs a fresh run.
import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import path from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { base, journey, worktree } from '../cdp.mjs';

const { comicFixture } = await import(
  path.join(worktree, 'review/comic-fixture.mjs')
);

async function signUp(name) {
  const res = await fetch(`${base}/api/auth/sign-up/email`, {
    method: 'POST',
    headers: { Origin: base, 'Content-Type': 'application/json' },
    body: JSON.stringify({
      name,
      email: `verify-${randomBytes(3).toString('hex')}@example.invalid`,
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

async function upload(cookie, bytes, name, type) {
  const form = new FormData();
  form.append('file', new Blob([bytes], { type }), name);
  const res = await fetch(`${base}/api/books/upload`, {
    method: 'POST',
    headers: { Origin: base, Cookie: cookie },
    body: form,
  });
  assert.equal(res.status, 200, await res.clone().text());
  const result = (await res.json()).data.results.find((r) => r.success);
  assert.ok(result, 'upload succeeded');
  return result.book.id;
}

const owner = await signUp('Verify Owner');
const type = 'application/vnd.comicbook+zip';
const comicId = await upload(
  owner.header,
  comicFixture({ title: 'The Paper Fleet' }),
  'fleet.cbz',
  type,
);
const mangaId = await upload(
  owner.header,
  comicFixture({ title: 'The Paper Moon', rightToLeft: true, rar: true }),
  'moon.cbr',
  type,
);

/** The pages on screen from left to right, once their images are drawn. */
const SHOWN = `(()=>{const area=document.querySelector('.comic-area')?.getBoundingClientRect();if(!area)return null;const all=[...document.querySelectorAll('[data-comic-page]')].filter(e=>{const r=e.getBoundingClientRect();return r.bottom>area.top+1&&r.top<area.bottom-1});if(!all.length||all.some(e=>{const i=e.querySelector('img');return !i?.complete||!i.naturalWidth}))return null;return all.sort((a,b)=>a.getBoundingClientRect().left-b.getBoundingClientRect().left).map(e=>Number(e.dataset.comicPage)).join()})()`;

async function steps(ui, label) {
  const { byLabel } = ui;
  const shows = (pages) =>
    ui.until(`${SHOWN}===${JSON.stringify(pages)}`, `pages ${pages} on screen`);
  const choose = async (text) => {
    await ui.click(byLabel('Reader settings'));
    await delay(300);
    await ui.click(
      `[...document.querySelectorAll('[role=dialog] label')].find(l=>l.textContent.trim()===${JSON.stringify(text)})`,
    );
    await delay(200);
    await ui.press('Escape');
  };
  const proof = async (name) => {
    await delay(300);
    await ui.proof(`${label}-${name}`);
  };
  return { shows, choose, proof };
}

await journey('read-comic', { width: 1280, height: 860 }, async (ui) => {
  const { byLabel, byText } = ui;
  await ui.call('Network.setCookies', { cookies: owner.cookies });
  const { shows, choose, proof } = await steps(ui, 'desktop');

  // The import read ComicInfo.xml and took the cover from the first page.
  const { book } = (await ui.api(`/api/books/${comicId}`)).json.data;
  assert.equal(book.title, 'The Paper Fleet');
  await ui.navigate(`/books/${comicId}`);
  await ui.until(byLabel('Read book'), 'the Read button');
  await ui.until(
    `document.body.innerText.includes('Harbor Lights')&&document.body.innerText.includes('Mira Example')`,
    'series and author',
  );
  await proof('01-book');
  ui.pass('a comic imports with its metadata and cover');

  await ui.click(byLabel('Read book'));
  await shows('1');
  await ui.press('ArrowRight');
  await shows('2,3');
  await proof('02-spread');
  await ui.press('ArrowRight');
  await shows('4');
  await ui.press('ArrowRight');
  await shows('5');
  await proof('03-wide');
  await ui.press('ArrowRight');
  await shows('6,7');
  await ui.press('ArrowLeft');
  await shows('5');
  ui.pass('spreads keep the cover and the wide page alone');

  await ui.click(byLabel('Table of contents'));
  await ui.click(
    `[...document.querySelectorAll('aside button')].find(b=>b.textContent.includes('The harbor'))`,
  );
  await shows('2,3');
  await ui.until(byText('button', 'Back to page 5'), 'the way back');
  ui.pass('contents open a bookmark and offer the way back');

  await choose('One page');
  await shows('2');
  await choose('Width');
  await ui.until(
    `(()=>{const a=document.querySelector('.comic-area');return a.scrollHeight>a.clientHeight+100&&a.scrollWidth<=a.clientWidth})()`,
    'the page fills the width',
  );
  await proof('04-width');
  await ui.press(' ');
  await delay(300);
  assert.equal(
    await ui.evaluate(`document.querySelector('.comic-area').scrollTop>200`),
    true,
    'Space moves down first',
  );
  ui.pass('a page can fill the width');
  await choose('Whole page');

  await choose('Scroll');
  await ui.until(
    `document.querySelectorAll('[data-comic-page]').length===8`,
    'every page is in the strip',
  );
  await ui.evaluate(
    `(()=>{const a=document.querySelector('.comic-area');a.scrollTop=document.querySelector('[data-comic-page="6"]').offsetTop})()`,
  );
  await ui.until(
    `document.querySelector('[aria-label="Page number"]').value==='6'`,
    'scrolling changes the page',
  );
  await proof('05-scroll');
  await delay(900);
  await ui.navigate(`/books/${comicId}/read`);
  await ui.until(
    `document.querySelector('[aria-label="Page number"]')?.value==='6'`,
    'the saved page',
  );
  ui.pass('scrolling saves the page, and a reload returns to it');
  await choose('Pages');
  await choose('Two pages');
  await shows('6,7');

  await ui.press('ArrowRight');
  await shows('8');
  await ui.press('ArrowRight');
  await ui.until(
    `document.body.innerText.includes('Mark as finished')||document.querySelector('[role=dialog]')`,
    'the end of the book',
  );
  await proof('06-end');
  ui.pass('turning past the last page offers to finish');

  // The manga came as a CBR, and Delb stored a CBZ.
  const { data } = (await ui.api(`/api/books/${mangaId}`)).json;
  const files = data.files ?? data.book.files;
  assert.deepEqual(
    files.map((file) => file.format),
    ['cbz'],
  );

  // Manga: the first page of a pair is on the right, and left goes forward.
  await ui.navigate(`/books/${mangaId}/read`);
  await shows('1');
  await ui.press('ArrowLeft');
  await shows('3,2');
  await proof('07-manga');
  await ui.press('ArrowLeft');
  await shows('4');
  await ui.press('ArrowRight');
  await shows('3,2');
  await choose('Left to right');
  await shows('2,3');
  await delay(900);
  await ui.navigate(`/books/${mangaId}/read`);
  await shows('2,3');
  await choose('Right to left');
  await shows('3,2');
  ui.pass('manga reads from right to left, and the choice is remembered');

  // Panels: a turn goes through the page before it goes to the next one.
  const panel = (value) =>
    ui.until(
      `document.querySelector('[data-comic-panel]')?.dataset.comicPanel===${JSON.stringify(value)}`,
      `panel ${value}`,
    );
  /** The panel on screen fills the reading area in one direction. */
  const fills = `(()=>{const a=document.querySelector('.comic-area').getBoundingClientRect();const i=document.querySelector('[data-comic-panel]');const m=new DOMMatrix(getComputedStyle(i).transform);const [t,r=t,b=t,l=r]=getComputedStyle(i).clipPath.match(/[\\d.]+%/g).map(v=>parseFloat(v)/100);const w=i.offsetWidth*m.a*(1-l-r),h=i.offsetHeight*m.d*(1-t-b);const x=m.e+i.offsetWidth*m.a*l,y=m.f+i.offsetHeight*m.d*t;return {wide:w/a.width,tall:h/a.height,inside:x>-1&&y>-1&&x+w<a.width+1&&y+h<a.height+1}})()`;
  await choose('Panels');
  await panel('2.1/6');
  await delay(500);
  let box = await ui.evaluate(fills);
  assert.ok(
    box.inside && Math.max(box.wide, box.tall) > 0.93,
    JSON.stringify(box),
  );
  await proof('08-panel');
  await ui.press('ArrowLeft');
  await panel('2.2/6');
  await ui.press('ArrowLeft');
  await panel('2.3/6');
  await delay(500);
  box = await ui.evaluate(fills);
  assert.ok(
    box.inside && Math.max(box.wide, box.tall) > 0.93,
    JSON.stringify(box),
  );
  await proof('09-wide-panel');
  for (let i = 0; i < 4; i++) await ui.press('ArrowLeft');
  await panel('3.1/6');
  await ui.press('ArrowRight');
  await panel('2.6/6');
  await ui.click(byLabel('Table of contents'));
  await ui.click(
    `[...document.querySelectorAll('aside button')].find(b=>b.textContent.includes('The storm'))`,
  );
  await panel('6.1/6');
  await ui.press('ArrowRight');
  await panel('5.1/1');
  ui.pass(
    'panels show one at a time, and a drawing across two pages stays whole',
  );
  await choose('Pages');
  await shows('5');

  await ui.click(byLabel('Reader settings'));
  await proof('10-settings');
  await ui.press('Escape');

  // A 7z archive, whose last page is a BMP image.
  await ui.navigate('/books');
  await ui.until(byLabel('Add book'), 'Add book');
  await ui.click(byLabel('Add book'));
  await ui.until(byText('span', 'Upload files'), 'the Add book dialog');
  await ui.click(byText('span', 'Upload files'));
  await ui.setFiles(`document.querySelector('input[type="file"]')`, [
    path.join(worktree, 'internal/comic/testdata/lzma2.cb7'),
  ]);
  await ui.until(
    `document.body.innerText.includes('lzma2.cb7')`,
    'the CB7 in the list',
  );
  await proof('11-add-cb7');
  await ui.click(
    `[...document.querySelectorAll('[role=dialog] button')].find(b=>b.textContent.trim()==='Upload')`,
  );
  const added = () => ui.api('/api/books?search=comet');
  let found;
  for (let i = 0; i < 50 && !found; i++) {
    await delay(200);
    found = JSON.stringify((await added()).json).match(
      /"id":"([^"]+)"[^{}]*"title":"The Paper Comet"/,
    )?.[1];
  }
  assert.ok(found, 'the CB7 is in the library');
  await ui.navigate(`/books/${found}/read`);
  await shows('1');
  await ui.press('End');
  await delay(300);
  for (let i = 0; i < 6; i++) {
    if ((await ui.evaluate(SHOWN))?.includes('7')) break;
    await ui.press('ArrowRight');
    await delay(300);
  }
  await ui.until(`${SHOWN}?.includes('7')`, 'the BMP page');
  await proof('12-cb7-bmp');
  ui.pass('a CB7 uploads in the app, and its BMP page shows');
});

await journey(
  'read-comic-phone',
  { width: 390, height: 844, mobile: true },
  async (ui) => {
    await ui.call('Network.setCookies', { cookies: owner.cookies });
    // Headless Chrome reports a mouse even with touch emulation.
    await ui.call('Page.addScriptToEvaluateOnNewDocument', {
      source: `const real=matchMedia.bind(window);window.matchMedia=(q)=>q==='(pointer: coarse)'?{matches:true,media:q,addEventListener(){},removeEventListener(){}}:real(q)`,
    });
    const { shows, proof } = await steps(ui, 'phone');
    const link = await ui.api(`/api/books/${mangaId}/share-links`, {
      method: 'POST',
      body: { expiresInMinutes: 60 },
    });
    await ui.navigate(`${link.json.data.url}/read`);
    await shows('1');
    const tap = async (x, y) => {
      await ui.call('Input.dispatchTouchEvent', {
        type: 'touchStart',
        touchPoints: [{ x, y }],
      });
      await ui.call('Input.dispatchTouchEvent', {
        type: 'touchEnd',
        touchPoints: [],
      });
    };
    await tap(30, 400);
    await shows('2');
    await proof('01-page');
    await tap(360, 400);
    await shows('1');
    assert.equal(
      await ui.evaluate(`document.querySelector('header.reader-bar').inert`),
      true,
      'a touch screen starts without the toolbars',
    );
    await tap(195, 400);
    await ui.until(
      `!document.querySelector('header.reader-bar').inert`,
      'the toolbars',
    );
    await proof('02-toolbars');
    await ui.click(ui.byLabel('Reader settings'));
    await proof('03-settings');
    ui.pass('a temporary link reads on a phone, and taps follow the direction');
  },
);
