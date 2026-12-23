// Journey: a reader highlights text in an EPUB and in a PDF, writes a note,
// recolors, deletes and undoes, bookmarks pages, and finds everything again in
// the panel, after a reload, and on the book page. A second account sees none.
//
//   scripts/drive.sh <run-name> highlights.mjs
//
// Registers its own owner through the API, so it needs a fresh run.
import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { base, journey, worktree } from '../cdp.mjs';

const { pdfFixture } = await import(
  path.join(worktree, 'review/pdf-fixture.mjs')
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
const other = await signUp('Verify Other');
const epubId = await upload(
  owner.header,
  await readFile(path.join(worktree, 'review/demo/long.epub')),
  'long.epub',
  'application/epub+zip',
);
const pdfId = await upload(
  owner.header,
  pdfFixture(),
  'atlas.pdf',
  'application/pdf',
);

const FRAME = `[...document.querySelectorAll('.reader-host iframe')].find(f=>f.style.visibility!=='hidden')`;
const SELECTION = `document.querySelector('.reader-selection')`;
const CARD = `document.querySelector('[role=dialog][aria-label="Highlight"]')`;

/** The ends of the first run of words that matches, in window coordinates. */
const findText = (pattern, inFrame) =>
  `(()=>{const f=${inFrame ? FRAME : 'null'};const d=f?f.contentDocument:document;const o=f?f.getBoundingClientRect():{left:0,top:0};const w=d.createTreeWalker(f?d.body:d.querySelector('.pdf-area'),NodeFilter.SHOW_TEXT);let n;while((n=w.nextNode())){const m=n.data.match(${pattern});if(!m)continue;const r=d.createRange();r.setStart(n,m.index);r.setEnd(n,m.index+m[0].length);const b=[...r.getClientRects()].filter(r=>r.width);if(!b.length)continue;const a=b[0],z=b.at(-1);const p={text:m[0],x1:o.left+a.left+1,y1:o.top+a.top+a.height/2,x2:o.left+z.right-1,y2:o.top+z.top+z.height/2};if(p.x1>0&&p.x2<innerWidth&&p.y1>60&&p.y2<innerHeight-80)return p}return null})()`;
const marks = (color, inFrame) =>
  `[...((${inFrame ? `${FRAME}.contentWindow` : 'window'}).CSS.highlights.get('delb-mark-${color}')??[])].map(r=>r.toString())`;

await journey('highlights', { width: 1280, height: 860 }, async (ui) => {
  const { byLabel, byText } = ui;
  await ui.call('Network.setCookies', { cookies: owner.cookies });

  const mouse = (type, x, y, buttons = 0) =>
    ui.call('Input.dispatchMouseEvent', {
      type,
      x,
      y,
      buttons,
      button: 'left',
      clickCount: 1,
    });
  // The buttons of a card take a click one frame after it appears.
  const cardOpens = async (card, label) => {
    await ui.until(card, label);
    await delay(150);
  };
  const click = async (x, y) => {
    await mouse('mousePressed', x, y, 1);
    await mouse('mouseReleased', x, y);
  };
  const drag = async ({ x1, y1, x2, y2 }) => {
    await mouse('mousePressed', x1, y1, 1);
    await mouse('mouseMoved', (x1 + x2) / 2, (y1 + y2) / 2, 1);
    await mouse('mouseMoved', x2, y2, 1);
    await mouse('mouseReleased', x2, y2);
    await cardOpens(SELECTION, 'the card for the selection');
  };
  const quotes = async (id) =>
    (await ui.api(`/api/books/${id}/quotes`)).json.data;

  // EPUB: highlight a phrase.
  await ui.navigate(`/books/${epubId}/read`);
  const phrase = findText(
    '/Paragraph 1\\.2\\. \\w+ \\w+ \\w+ \\w+ \\w+/',
    true,
  );
  await ui.until(phrase, 'the text to highlight', 20000);
  const first = await ui.evaluate(phrase);
  await drag(first);
  assert.equal(
    await ui.evaluate(`Boolean(document.querySelector('.reader-definition'))`),
    false,
    'a long phrase is not looked up',
  );
  await ui.proof('01-selection');
  await ui.click(byLabel('Highlight in green'));
  await ui.until(`${marks('green', true)}.length === 1`, 'highlight drawn');
  let [saved] = await quotes(epubId);
  assert.equal(saved.text, first.text);
  assert.match(saved.location, /^Part A · \d+%$/);
  await ui.until(`!${SELECTION}`, 'the card closes');
  await ui.proof('02-highlighted');
  ui.pass('a selection becomes a highlight', saved);

  // Open it, recolor it, and write a note.
  await click(first.x1 + 20, first.y1);
  await cardOpens(CARD, 'a click opens the highlight');
  await ui.click(byLabel('Highlight in pink'));
  await ui.until(
    `${marks('pink', true)}.length === 1 && ${marks('green', true)}.length === 0`,
    'recolored',
  );
  await ui.fill(byLabel('Note'), 'A synthetic note, by hand.');
  await ui.proof('03-note');
  await ui.click(byText('button', 'Done'));
  await ui.until(`!${CARD}`, 'the card closes');
  await delay(400);
  [saved] = await quotes(epubId);
  assert.equal(saved.color, 'pink');
  assert.equal(saved.note, 'A synthetic note, by hand.');
  ui.pass('a click on a highlight changes its color and note');

  // A bookmark, with the key and with the button.
  await ui.press('ArrowRight');
  await delay(400);
  await ui.press('b');
  await ui.until(
    `${byLabel('Bookmark this page')}.getAttribute('aria-pressed') === 'true'`,
    'B bookmarks the page',
  );
  await ui.press('ArrowLeft');
  await ui.until(
    `${byLabel('Bookmark this page')}.getAttribute('aria-pressed') === 'false'`,
    'the page before has no bookmark',
  );

  // Everything is there after a reload, in reading order.
  await ui.navigate(`/books/${epubId}/read`);
  await ui.until(`${marks('pink', true)}.length === 1`, 'drawn again', 20000);
  await ui.click(byLabel('Highlights and bookmarks'));
  const LIST = `[...document.querySelectorAll('ol[aria-label="Highlights and bookmarks"] > li')]`;
  await ui.until(`${LIST}.length === 2`, 'both are listed');
  const list = await ui.evaluate(`${LIST}.map(li=>li.innerText)`);
  assert.ok(list[0].includes(first.text) && list[0].includes('by hand'), list);
  await ui.proof('04-panel');
  await ui.click(`${LIST}[1].querySelector('button')`);
  await ui.until(
    `${byLabel('Bookmark this page')}.getAttribute('aria-pressed') === 'true'`,
    'the bookmark opens its page',
  );
  await ui.click(`${LIST}[0].querySelector('button')`);
  await ui.until(phrase, 'the highlight opens its page');
  await ui.click(byLabel('Close highlights'));
  ui.pass('highlights and bookmarks are listed and open their pages', list);

  // Delete and undo.
  await delay(900); // The page grows into the space of the panel.
  const again = await ui.evaluate(phrase);
  await click(again.x1 + 20, again.y1);
  await cardOpens(CARD, 'the highlight opens');
  await ui.click(byText('button', 'Delete'));
  await ui.until(`${marks('pink', true)}.length === 0`, 'deleted');
  assert.equal((await quotes(epubId)).length, 0);
  await ui.click(byText('button', 'Undo'));
  await ui.until(`${marks('pink', true)}.length === 1`, 'restored');
  [saved] = await quotes(epubId);
  assert.equal(saved.note, 'A synthetic note, by hand.');
  ui.pass('a deleted highlight comes back with Undo, note included');

  // The words must still be there for a highlight to be drawn.
  const moved = await ui.api(`/api/books/${epubId}/quotes`, {
    method: 'POST',
    body: {
      text: 'Words from an older file',
      anchor: saved.anchor,
      color: 'blue',
      progress: 50,
    },
  });
  assert.equal(moved.status, 200, moved.text);
  await ui.navigate(`/books/${epubId}/read`);
  await ui.until(`${marks('pink', true)}.length === 1`, 'drawn', 20000);
  assert.deepEqual(await ui.evaluate(marks('blue', true)), []);
  ui.pass('a highlight whose words are gone is not drawn over other words');

  // The book page lists it and links back.
  await ui.navigate(`/books/${epubId}`);
  await ui.click(
    `[...document.querySelectorAll('button,[role=tab],a,label')].find(e=>e.offsetParent&&e.textContent.trim()==='My reading')`,
  );
  await ui.until(byText('a', 'Open in reader'), 'the quote on the book page');
  await ui.evaluate(
    `${byText('a', 'Open in reader')}.scrollIntoView({block:'center'})`,
  );
  await ui.proof('05-book-page');
  await ui.click(byText('a', 'Open in reader'));
  await ui.until(phrase, 'the link opens the passage', 20000);
  ui.pass('Open in reader returns to the passage');

  // PDF.
  await ui.navigate(`/books/${pdfId}/read`);
  const pdfWord = findText('/\\w+ \\w+/', false);
  await ui.until(pdfWord, 'the text layer', 20000);
  const words = await ui.evaluate(pdfWord);
  await drag(words);
  await ui.click(byText('button', 'Note'));
  await cardOpens(CARD, 'Note opens the new highlight');
  await ui.until(
    `document.activeElement === ${byLabel('Note')}`,
    'the note is ready to type in',
  );
  await ui.call('Input.insertText', { text: 'On a synthetic page.' });
  await ui.press('Escape');
  await ui.until(`${marks('yellow', false)}.length === 1`, 'drawn in the PDF');
  await delay(400);
  [saved] = await quotes(pdfId);
  assert.equal(saved.text, words.text);
  assert.equal(saved.note, 'On a synthetic page.');
  assert.match(saved.anchor, /^pdf:1:\d+-\d+$/);
  await ui.press('b');
  await ui.until(
    `${byLabel('Bookmark this page')}.getAttribute('aria-pressed') === 'true'`,
    'B bookmarks the PDF page',
  );
  await ui.click(byLabel('Highlights and bookmarks'));
  await ui.until(`${LIST}.length === 2`, 'both are listed');
  await ui.proof('06-pdf');
  await ui.navigate(`/books/${pdfId}/read`);
  await ui.until(`${marks('yellow', false)}.length === 1`, 'again', 20000);
  const target = await ui.evaluate(pdfWord);
  await click(target.x1 + 10, target.y1);
  await cardOpens(CARD, 'a click opens the highlight in the PDF');
  await ui.press('Escape');
  await ui.until(`!${CARD}`, 'Escape closes it');
  ui.pass('highlights, notes, and bookmarks work in a PDF', saved);

  // Another account sees none of it.
  await ui.call('Network.clearBrowserCookies');
  await ui.call('Network.setCookies', { cookies: other.cookies });
  await ui.navigate(`/books/${epubId}/read`);
  await ui.until(phrase, 'the book opens for the other account', 20000);
  assert.deepEqual(await quotes(epubId), []);
  assert.deepEqual(await ui.evaluate(marks('pink', true)), []);
  ui.pass('another account does not see the highlights');

  const exceptions = ui.consoleLines.filter((l) => l.startsWith('EXCEPTION'));
  assert.deepEqual(exceptions, [], ui.consoleLines.join('\n'));
});

// The toolbar and the panel on a phone.
await journey(
  'highlights-phone',
  { width: 390, height: 844, mobile: true },
  async (ui) => {
    const { byLabel, byText } = ui;
    await ui.call('Network.setCookies', { cookies: owner.cookies });
    await ui.navigate(`/books/${epubId}/read`);
    await ui.until(`${marks('pink', true)}.length === 1`, 'drawn', 20000);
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
    const at = await ui.evaluate(
      `(()=>{const f=${FRAME};const r=[...f.contentWindow.CSS.highlights.get('delb-mark-pink')][0].getClientRects()[0];const o=f.getBoundingClientRect();return {x:o.left+r.left+20,y:o.top+r.top+r.height/2}})()`,
    );
    await tap(at.x, at.y);
    await ui.until(CARD, 'a tap opens the highlight');
    await delay(150);
    // The keyboard of a phone takes half of the height while a note is typed.
    await ui.fill(byLabel('Note'), 'Typed on a phone.');
    const size = (height) =>
      ui.call('Emulation.setDeviceMetricsOverride', {
        width: 390,
        height,
        deviceScaleFactor: 1,
        mobile: true,
      });
    await size(430);
    await delay(800);
    assert.equal(
      await ui.evaluate(`${byLabel('Note')}?.value`),
      'Typed on a phone.',
      'the card stays open when the page gets smaller',
    );
    const inside = await ui.evaluate(
      `(()=>{const r=${CARD}.getBoundingClientRect();return r.top>=0&&r.bottom<=innerHeight})()`,
    );
    await ui.proof('07-phone-card');
    assert.ok(inside, 'the card fits above the keyboard');
    await size(844);
    await delay(800);
    await ui.click(byText('button', 'Done'));
    await ui.until(`!${CARD}`, 'Done closes it');
    await delay(400);
    const all = await ui.api(`/api/books/${epubId}/quotes`);
    assert.ok(
      all.json.data.some((q) => q.note === 'Typed on a phone.'),
      'the note is saved',
    );
    const fits = await ui.evaluate(
      `(()=>{const h=document.querySelector('header');return h.scrollWidth<=h.clientWidth&&h.querySelector('h1').clientWidth>60})()`,
    );
    await ui.proof('08-phone-toolbar');
    assert.ok(fits, 'the toolbar fits a phone and leaves room for the title');
    const button = await ui.evaluate(
      `(()=>{const r=${byLabel('Highlights and bookmarks')}.getBoundingClientRect();return {x:r.left+r.width/2,y:r.top+r.height/2}})()`,
    );
    await tap(button.x, button.y);
    await ui.until(
      `document.querySelector('ol[aria-label="Highlights and bookmarks"] > li')`,
      'the panel opens',
    );
    await delay(250);
    await ui.proof('09-phone-panel');
    ui.pass('a note survives the phone keyboard, and the toolbar fits a phone');
  },
);
