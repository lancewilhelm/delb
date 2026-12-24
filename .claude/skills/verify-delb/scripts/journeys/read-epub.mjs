// Journey: a reader opens the synthetic long EPUB and uses the reader the way
// a person does: page buttons, arrow keys after clicking into the text, the
// table of contents, reader settings, themes, search, footnote links, focus
// mode, scroll mode, and reopening at the saved position. A second pass at
// phone size checks tap zones and swipes.
//
//   scripts/drive.sh <run-name> read-epub.mjs
//
// Registers its own owner through the API, so it needs a fresh run.
import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { base, journey, worktree } from '../cdp.mjs';

const epubPath = path.join(worktree, 'review/demo/long.epub');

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

async function upload(cookie) {
  const form = new FormData();
  form.append(
    'file',
    new Blob([await readFile(epubPath)], { type: 'application/epub+zip' }),
    'long.epub',
  );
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

// The visible book frame and the first paragraph on the visible page.
const FRAME = `[...document.querySelectorAll('.reader-host iframe')].find(f=>f.style.visibility!=='hidden')`;
const FIRST_VISIBLE = `(()=>{const f=${FRAME};if(!f)return null;const d=f.contentDocument;const host=f.parentElement.getBoundingClientRect();const fr=f.getBoundingClientRect();const scale=fr.width/(f.offsetWidth||1);for(const p of d.querySelectorAll('h1,h2,p')){for(const r of p.getClientRects()){const x=fr.left+r.left*scale,y=fr.top+r.top*scale;if(r.width&&x>=host.left-1&&x<host.right-8&&y>=host.top-1&&y<host.bottom-8)return p.textContent.trim().slice(0,18)}}return null})()`;
const SECTION_TEXT = `(${FRAME}?.contentDocument?.body?.innerText ?? '')`;

function paragraphNumber(label) {
  const m = /Paragraph (\d+)\.(\d+)/.exec(label ?? '');
  return m ? Number(m[1]) * 1000 + Number(m[2]) : null;
}

/** Click a point inside the book frame, relative to an element in it. */
async function clickInBook(ui, selector, { dx = 0.5, dy = 0.5 } = {}) {
  // Turn pages until the target is on screen, as a reader would.
  for (let i = 0; i < 8; i++) {
    const offscreen = await ui.evaluate(
      `(()=>{const f=${FRAME};const el=f.contentDocument.querySelector(${JSON.stringify(selector)});if(!el)return false;const r=[...el.getClientRects()].find(r=>r.width);const fr=f.getBoundingClientRect();const h=f.parentElement.getBoundingClientRect();return fr.left+r.left>=h.right})()`,
    );
    if (!offscreen) break;
    await ui.press('ArrowRight');
    await delay(300);
  }
  const at = await ui.evaluate(
    `(()=>{const f=${FRAME};const el=f.contentDocument.querySelector(${JSON.stringify(selector)});if(!el)return {missing:[...document.querySelectorAll('.reader-host iframe')].map(f=>f.src.split('/').pop()+':'+f.style.visibility)};const r=[...el.getClientRects()].find(r=>r.width)||el.getBoundingClientRect();const fr=f.getBoundingClientRect();const s=fr.width/(f.offsetWidth||1);return {x:fr.left+(r.left+r.width*${dx})*s,y:fr.top+(r.top+r.height*${dy})*s}})()`,
  );
  assert.ok(!at.missing, `${selector} not found; frames: ${at.missing}`);
  for (const type of ['mouseMoved', 'mousePressed', 'mouseReleased']) {
    await ui.call('Input.dispatchMouseEvent', {
      type,
      button: 'left',
      clickCount: 1,
      buttons: type === 'mousePressed' ? 1 : 0,
      ...at,
    });
  }
}

// One owner for both passes: later self-registrations become Readers, who
// cannot upload.
const session = await signUp();
const bookId = await upload(session.header);
let savedCfi;

await journey('read-epub', { width: 1280, height: 860 }, async (ui) => {
  const { byLabel, byText } = ui;
  await ui.call('Network.setCookies', { cookies: session.cookies });

  // Open from the details page.
  await ui.navigate(`/books/${bookId}`);
  await ui.click(byLabel('Read book'));
  await ui.until(
    `location.pathname === '/books/${bookId}/read'`,
    'reader route',
  );
  await ui.until(
    `${SECTION_TEXT}.includes('Chapter 1')`,
    'chapter 1 rendered',
    20000,
  );
  await ui.until(
    `document.body.innerText.includes('Part A')`,
    'current chapter label',
  );
  const first = await ui.evaluate(FIRST_VISIBLE);
  assert.equal(first, 'Chapter 1');
  await ui.proof('01-open');
  ui.pass('Read book opens the new reader at the start of chapter 1', {
    first,
  });

  // Page buttons.
  await ui.evaluate(`${byLabel('Next page')}.style.opacity = 1`);
  await ui.click(byLabel('Next page'));
  await ui.until(
    `${FIRST_VISIBLE} !== 'Chapter 1'`,
    'page turned by Next page',
  );
  const afterButton = await ui.evaluate(FIRST_VISIBLE);
  await ui.proof('02-next-button');
  ui.pass('Next page turns the page', { afterButton });

  // Arrow keys keep working after a click in the text (the epub.js reader
  // stopped listening once the iframe had focus).
  await clickInBook(ui, 'p:nth-of-type(20)');
  const beforeKey = paragraphNumber(await ui.evaluate(FIRST_VISIBLE));
  await ui.press('ArrowRight');
  await ui.until(
    `(${paragraphNumber.toString()})(${FIRST_VISIBLE}) > ${beforeKey}`,
    'ArrowRight turns the page after clicking the text',
  );
  await ui.press('ArrowLeft');
  await ui.until(
    `(${paragraphNumber.toString()})(${FIRST_VISIBLE}) === ${beforeKey}`,
    'ArrowLeft turns back',
  );
  await ui.press('ArrowRight');
  await ui.proof('03-arrow-keys-after-click');
  ui.pass('arrow keys turn pages after a click inside the book text');

  // The position is saved with a CFI and a percentage.
  await delay(2200);
  let position = await ui.api(`/api/books/${bookId}/reading-position`);
  assert.match(position.json?.data?.location ?? '', /^epubcfi\(\/6\/2\[c1\]!/);
  assert.ok(position.json.data.progress > 0, position.text);
  ui.pass('reading position saves a CFI and progress', position.json.data);

  // The bottom bar: time left, pages left, and a pace learned from page turns.
  const footerText = `document.querySelector('footer').innerText`;
  await ui.until(`/\\d+ min left in chapter/.test(${footerText})`, 'time left');
  await ui.proof('03b-time-left');
  const status = `document.querySelector('footer .reader-status')`;
  const minutes = async () => {
    const [, hours, rest] = (await ui.evaluate(footerText)).match(
      /(?:(\d+) h ?)?(?:(\d+) min )?left/,
    );
    return Number(hours ?? 0) * 60 + Number(rest ?? 0);
  };
  const inChapter = await minutes();
  await ui.click(status);
  await ui.until(
    `/\\d+ (min|h) left in book/.test(${footerText})`,
    'book time',
  );
  await ui.proof('03c-time-left-in-book');
  const inBook = await minutes();
  assert.ok(
    inBook > inChapter,
    `${inBook} min in book, ${inChapter} in chapter`,
  );
  await ui.click(status);
  await ui.until(`/\\d+ pages? left in chapter/.test(${footerText})`, 'pages');
  await ui.click(status);
  await ui.until(`/\\d+ min left/.test(${footerText})`, 'time again');
  // Move the clock on instead of waiting: 25 seconds for one page.
  await ui.evaluate(
    `(()=>{const now=performance.now.bind(performance);window.__skip=0;performance.now=()=>now()+window.__skip})()`,
  );
  await ui.press('ArrowLeft');
  await delay(400);
  await ui.evaluate(`void (window.__skip += 25000)`);
  await ui.press('ArrowRight');
  await delay(400);
  await ui.click(byLabel('Back to book'));
  await ui.until(`location.pathname === '/books/${bookId}'`, 'details page');
  let pace;
  for (let i = 0; i < 30 && (pace ?? 250) === 250; i++) {
    await delay(200);
    const saved = await ui.api('/api/settings');
    pace = saved.json?.data?.userSettings?.settings?.reader?.wordsPerMinute;
  }
  assert.ok(pace > 250 && pace < 320, `pace saved: ${pace}`);
  ui.pass('the bar shows time or pages left, and the pace is saved', { pace });
  await ui.click(byLabel('Read book'));
  await ui.until(`${SECTION_TEXT}.length > 10`, 'reader open again', 20000);

  // Double-click a word to look it up.
  const word = await ui.evaluate(
    `(()=>{const f=${FRAME};const d=f.contentDocument;const host=f.parentElement.getBoundingClientRect();const fr=f.getBoundingClientRect();const walk=d.createTreeWalker(d.body,NodeFilter.SHOW_TEXT);let n;while((n=walk.nextNode())){for(const m of n.data.matchAll(/\\b(lantern|harbor|kettle)\\b/gi)){const r=d.createRange();r.setStart(n,m.index);r.setEnd(n,m.index+m[0].length);const b=r.getBoundingClientRect();const x=fr.left+b.left+b.width/2,y=fr.top+b.top+b.height/2;if(x>host.left+20&&x<host.right-20&&y>host.top+60&&y<host.bottom-60)return {text:m[0].toLowerCase(),x,y}}}})()`,
  );
  const pageBefore = await ui.evaluate(FIRST_VISIBLE);
  const clickAt = async ({ x, y }, clicks = 1) => {
    for (let clickCount = 1; clickCount <= clicks; clickCount++) {
      for (const type of ['mousePressed', 'mouseReleased']) {
        await ui.call('Input.dispatchMouseEvent', {
          type,
          button: 'left',
          buttons: type === 'mousePressed' ? 1 : 0,
          clickCount,
          x,
          y,
        });
      }
    }
  };
  const DEFINITION = `document.querySelector('.reader-definition')`;
  await clickAt(word, 2);
  await ui.until(
    `${DEFINITION}?.querySelector('h2')?.innerText.toLowerCase().startsWith('${word.text}') && ${DEFINITION}.querySelector('li')`,
    'the definition of the word',
  );
  await delay(100);
  await ui.proof('03c-definition');
  await clickAt({ x: 640, y: 745 });
  await ui.until(`!${DEFINITION}`, 'a click on the page closes the card');
  await clickAt(word, 2);
  await ui.until(DEFINITION, 'the card opens again');
  await ui.press('Escape');
  await ui.until(`!${DEFINITION}`, 'Escape closes the card');
  assert.equal(await ui.evaluate(FIRST_VISIBLE), pageBefore, 'same page');
  ui.pass('double-clicking a word shows its definition', word);

  // Table of contents: nested entries with fragments.
  await ui.click(byLabel('Table of contents'));
  await ui.until(byText('button', 'Part B'), 'Part B entry');
  await ui.proof('04-contents-open');
  const beforeJump = await ui.evaluate(FIRST_VISIBLE);
  await ui.click(byText('button', 'Part B'));
  await ui.until(
    `(()=>{const f=${FRAME};const r=f.contentDocument.getElementById('part-b').getBoundingClientRect();const fr=f.getBoundingClientRect();const h=f.parentElement.getBoundingClientRect();const x=fr.left+r.left;return x>=h.left&&x<h.right})()`,
    'the Part B heading is on the visible page',
  );
  await ui.click(byLabel('Close table of contents'));
  await ui.until(
    `[...document.querySelectorAll('header p')].some(p=>p.textContent.trim()==='Part B')`,
    'header shows Part B',
  );
  await ui.proof('05-contents-jump');
  ui.pass(
    'a nested contents entry jumps to its heading and the header follows',
  );

  // Back returns to the page that the jump left, by button and by key.
  const BACK = `[...document.querySelectorAll('footer button')].find(b=>b.textContent.trim().startsWith('Back to '))`;
  await ui.proof('05b-back-offered');
  await ui.click(BACK);
  await ui.until(
    `!document.querySelector('footer').innerText.includes('Back to ')`,
    'nothing left to go back to',
  );
  const returned = await ui.evaluate(FIRST_VISIBLE);
  assert.equal(
    returned,
    beforeJump,
    'Back returns to the page before the jump',
  );
  await ui.click(byLabel('Table of contents'));
  await ui.click(byText('button', 'Part B'));
  await ui.click(byLabel('Close table of contents'));
  await ui.until(BACK, 'Back offered again');
  await ui.press('Backspace');
  await ui.until(
    `${FIRST_VISIBLE} === ${JSON.stringify(beforeJump)}`,
    'Backspace goes back',
  );
  // Forward undoes Back, by key and by button.
  const FORWARD = `document.querySelector('footer [aria-label^="Forward to "]')`;
  await ui.until(FORWARD, 'Forward offered');
  await ui.proof('05c-forward-offered');
  await ui.call('Input.dispatchKeyEvent', {
    type: 'keyDown',
    key: 'Backspace',
    code: 'Backspace',
    windowsVirtualKeyCode: 8,
    modifiers: 8,
  });
  await ui.call('Input.dispatchKeyEvent', {
    type: 'keyUp',
    key: 'Backspace',
    code: 'Backspace',
    windowsVirtualKeyCode: 8,
    modifiers: 8,
  });
  await ui.until(`${BACK} && !${FORWARD}`, 'Shift+Backspace goes forward');
  assert.notEqual(await ui.evaluate(FIRST_VISIBLE), beforeJump);
  await ui.click(BACK);
  await ui.until(FORWARD, 'Forward offered again');
  await ui.click(FORWARD);
  await ui.until(`${BACK} && !${FORWARD}`, 'the button goes forward');
  await ui.click(BACK);
  await ui.until(
    `${FIRST_VISIBLE} === ${JSON.stringify(beforeJump)}`,
    'back again',
  );
  ui.pass('Forward returns to the place that Back left');
  await ui.click(byLabel('Table of contents'));
  await ui.click(byText('button', 'Part B'));
  await ui.click(byLabel('Close table of contents'));
  await ui.until(BACK, 'at Part B again');
  ui.pass('the Back button and Backspace return to the page before a jump', {
    returned,
  });

  // Reader settings: font size reflows the text and keeps the position.
  const anchorBefore = await ui.evaluate(FIRST_VISIBLE);
  const pagesBefore = await ui.evaluate(`${FRAME}.offsetWidth`);
  await ui.click(byLabel('Reader settings'));
  await ui.until(byLabel('Font size'), 'Font size control');
  await ui.click(byLabel('Font size'));
  for (let i = 0; i < 30; i++) await ui.press('ArrowRight');
  await ui.until(
    `getComputedStyle(${FRAME}.contentDocument.documentElement).fontSize !== '16px'`,
    'book font size changes',
  );
  await delay(400);
  const pagesAfter = await ui.evaluate(`${FRAME}.offsetWidth`);
  assert.ok(pagesAfter > pagesBefore, 'larger text makes more pages');
  const anchorAfter = await ui.evaluate(FIRST_VISIBLE);
  const before = paragraphNumber(anchorBefore) ?? 1061;
  const after = paragraphNumber(anchorAfter) ?? 1061;
  assert.ok(
    // The jump anchored the Part B heading, which can sit below other text.
    Math.abs(after - before) <= 2,
    `position kept: ${anchorBefore} -> ${anchorAfter}`,
  );
  await ui.proof('06-font-size');
  ui.pass('Font size reflows the chapter and keeps the reading position', {
    anchorBefore,
    anchorAfter,
  });

  // Theme.
  await ui.click(byText('span', 'Sepia'));
  await ui.until(
    `getComputedStyle(${FRAME}.contentDocument.documentElement).backgroundColor === 'rgb(245, 236, 217)'`,
    'sepia background in the book',
  );
  await ui.proof('07-sepia');
  await ui.click(byText('span', 'Shadow'));
  await ui.until(
    `getComputedStyle(${FRAME}.contentDocument.querySelector('p')).color === 'rgb(226, 226, 226)'`,
    'dark theme overrides the book text color',
  );
  await ui.proof('08-shadow');
  ui.pass(
    'themes recolor the page, and dark themes override the book CSS colors',
  );
  await ui.press('Escape');

  // Search.
  await ui.click(byLabel('Search in book'));
  await ui.fill(
    `document.querySelector('input[type=search]')`,
    'lighthousekeeper',
  );
  await ui.until(
    `document.body.innerText.includes('1 match')`,
    'one search match',
    15000,
  );
  await ui.proof('09-search-results');
  await ui.click(`[...document.querySelectorAll('aside li button')][0]`);
  await ui.until(`${SECTION_TEXT}.includes('Chapter 4')`, 'chapter 4 opened');
  await ui.until(
    `${FRAME}.contentWindow.CSS.highlights?.has('delb-search')`,
    'match highlighted',
  );
  const highlighted = await ui.evaluate(
    `[...${FRAME}.contentWindow.CSS.highlights.get('delb-search')][0].toString()`,
  );
  assert.equal(highlighted, 'lighthousekeeper');
  const visibleMatch = await ui.evaluate(
    `(()=>{const f=${FRAME};const r=[...f.contentWindow.CSS.highlights.get('delb-search')][0].getBoundingClientRect();const fr=f.getBoundingClientRect();const h=f.parentElement.getBoundingClientRect();const x=fr.left+r.left;return x>=h.left&&x<h.right})()`,
  );
  assert.ok(visibleMatch, 'the match is on the visible page');
  await ui.proof('10-search-hit');
  ui.pass(
    'search finds a word in a later chapter, opens it, and highlights it',
  );

  // The highlight clears after a page turn and when search closes.
  const HIGHLIGHTED = `Boolean(${FRAME}?.contentWindow.CSS.highlights?.has('delb-search'))`;
  await ui.click(byLabel('Next page'));
  await ui.until(`!${HIGHLIGHTED}`, 'highlight cleared after a page turn');
  await ui.click(`[...document.querySelectorAll('aside li button')][0]`);
  await ui.until(HIGHLIGHTED, 'highlight back on the result');
  await ui.click(byLabel('Close search'));
  await ui.until(`!${HIGHLIGHTED}`, 'highlight cleared when search closes');
  ui.pass('the highlight clears after a page turn and when search closes');

  // Accent-insensitive search.
  await ui.click(byLabel('Search in book'));
  await ui.fill(`document.querySelector('input[type=search]')`, 'angstrom');
  await ui.until(
    `document.body.innerText.includes('1 match')`,
    'accent-insensitive match',
    15000,
  );
  ui.pass('search ignores accents');
  await ui.press('Escape');

  // A footnote opens in a card over the page. From there, the reader can go
  // to the notes section and come back.
  await ui.click(byLabel('Table of contents'));
  await ui.click(byText('button', 'Chapter 1'));
  await ui.until(`${FIRST_VISIBLE} === 'Chapter 1'`, 'back at chapter 1');
  await ui.press('Escape');
  const CARD = `document.querySelector('.reader-card')`;
  await clickInBook(ui, 'a[href^="notes"]');
  await ui.until(CARD, 'note card opened');
  const noteText = await ui.evaluate(
    `document.querySelector('.reader-note').innerText.trim()`,
  );
  assert.equal(noteText, '1. A synthetic footnote.');
  assert.ok(
    await ui.evaluate(`${SECTION_TEXT}.includes('Chapter 1')`),
    'the page stays in chapter 1',
  );
  await ui.proof('11-footnote-card');
  await ui.press('Escape');
  await ui.until(`!${CARD}`, 'Escape closes the card');
  await clickInBook(ui, 'a[href^="endnotes"]');
  await ui.until(CARD, 'card for a note that the book does not mark');
  const unmarked = await ui.evaluate(
    `document.querySelector('.reader-note').innerText.trim()`,
  );
  assert.equal(unmarked, '2. An unmarked endnote.');
  await ui.press('ArrowRight');
  await ui.until(`!${CARD}`, 'turning the page closes the card');
  await ui.press('ArrowLeft');
  ui.pass('marked and unmarked notes open in a card over the page', {
    noteText,
    unmarked,
  });
  await clickInBook(ui, 'a[href^="endnotes"]');
  await ui.until(CARD, 'endnote card again');
  await ui.click(byText('button', 'Go to note'));
  await ui.until(
    `${SECTION_TEXT}.includes('An unmarked endnote')`,
    'endnotes section opened',
  );
  await clickInBook(ui, '#to-chapter');
  await ui.until(
    `${SECTION_TEXT}.includes('Chapter 2')`,
    'a numbered link to a chapter is followed',
  );
  await ui.press('Backspace');
  await ui.until(`${SECTION_TEXT}.includes('Endnotes')`, 'back to endnotes');
  await clickInBook(ui, '#en2');
  await ui.until(
    `${SECTION_TEXT}.includes('Chapter 1')`,
    "the note's own number leads back to the text",
  );
  ui.pass('links to a chapter and back from a note are followed');
  await ui.click(byLabel('Table of contents'));
  await ui.click(byText('button', 'Chapter 1'));
  await ui.until(`${FIRST_VISIBLE} === 'Chapter 1'`, 'start of chapter 1');
  await ui.press('Escape');
  await clickInBook(ui, 'a[href^="notes"]');
  await ui.until(CARD, 'note card again');
  await ui.click(byText('button', 'Go to note'));
  await ui.until(
    `${SECTION_TEXT}.includes('A synthetic footnote')`,
    'notes section opened',
  );
  await clickInBook(ui, 'a[href*="#ref1"]');
  await ui.until(`${SECTION_TEXT}.includes('Chapter 1')`, 'back to chapter 1');
  ui.pass('Go to note opens the notes section and its back link returns');

  // External links open in a new tab.
  await ui.evaluate(
    `window.__opened=null; window.open=(u)=>{window.__opened=u; return null;}`,
  );
  await clickInBook(ui, 'a[href^="https://"]');
  await ui.until(
    `window.__opened === 'https://example.invalid/synthetic'`,
    'external link opened',
  );
  ui.pass(
    'external links are handed to a new tab instead of loading in the frame',
  );

  // Focus mode.
  await ui.press('f');
  await ui.until(
    `document.querySelector('header').getAttribute('aria-hidden') === 'true'`,
    'toolbar hidden',
  );
  await delay(300);
  await ui.proof('12-focus-mode');
  await ui.press('Escape');
  await ui.until(
    `document.querySelector('header').getAttribute('aria-hidden') === 'false'`,
    'toolbar back',
  );
  // Wait for the toolbars to finish sliding in before clicking them.
  await delay(250);
  ui.pass('F hides the toolbars and Escape brings them back');

  // Scroll mode keeps the position and offers the next chapter at the end.
  // The reading area animates back to its pinned size, then lays out again.
  await delay(400);
  const pagedAnchor = await ui.evaluate(FIRST_VISIBLE);
  await ui.click(byLabel('Reader settings'));
  await ui.click(byText('span', 'Scroll'));
  await ui.until(
    `getComputedStyle(${FRAME}.contentDocument.documentElement).overflowY === 'auto'`,
    'scroll layout',
  );
  await delay(300);
  const scrolledAnchor = await ui.evaluate(FIRST_VISIBLE);
  assert.ok(
    Math.abs(
      (paragraphNumber(scrolledAnchor) ?? 1000) -
        (paragraphNumber(pagedAnchor) ?? 1000),
    ) <= 2,
    `scroll mode keeps the position: ${pagedAnchor} -> ${scrolledAnchor}`,
  );
  await ui.press('Escape');
  await ui.proof('13-scroll-mode');
  await ui.evaluate(`${FRAME}.contentWindow.scrollTo(0, 1e7)`);
  await ui.until(
    byText('button', 'Next chapter'),
    'Next chapter button at the end',
  );
  await ui.proof('14-scroll-end');
  await ui.click(byText('button', 'Next chapter'));
  await ui.until(`${SECTION_TEXT}.includes('Chapter 2')`, 'chapter 2 opened');
  ui.pass(
    'scroll mode keeps the position and moves to the next chapter at the end',
    {
      pagedAnchor,
      scrolledAnchor,
    },
  );
  await ui.evaluate(`${FRAME}.contentWindow.scrollTo(0, 2400)`);
  await delay(2200);

  // Reopen at the saved position.
  position = await ui.api(`/api/books/${bookId}/reading-position`);
  savedCfi = position.json?.data?.location;
  assert.match(savedCfi ?? '', /^epubcfi\(\/6\/4\[c2\]!/);
  const beforeReload = await ui.evaluate(FIRST_VISIBLE);
  await ui.navigate(`/books/${bookId}/read`);
  await ui.until(
    `${SECTION_TEXT}.includes('Chapter 2')`,
    'chapter 2 after reload',
    20000,
  );
  await delay(300);
  const afterReload = await ui.evaluate(FIRST_VISIBLE);
  // The saved position can be a line that was partly visible at the top, so
  // the first whole paragraph may be one earlier after reopening.
  assert.ok(
    Math.abs(paragraphNumber(afterReload) - paragraphNumber(beforeReload)) <= 1,
    `reopened at ${afterReload}, left at ${beforeReload}`,
  );
  await ui.proof('15-reopened');
  ui.pass('reopening the reader restores the saved position', {
    savedCfi,
    afterReload,
  });

  // Escape leaves the reader.
  await ui.click(byLabel('Reader settings'));
  await ui.click(byText('span', 'Pages'));
  // The layout choice is saved to the account, which the phone pass reads.
  let savedLayout;
  for (let i = 0; i < 20 && savedLayout !== 'pages'; i++) {
    await delay(150);
    const settings = await ui.api('/api/settings');
    savedLayout =
      settings.json?.data?.userSettings?.settings?.reader?.displayMode;
  }
  assert.equal(savedLayout, 'pages', 'layout choice saved to the account');
  await ui.press('Escape');
  await ui.press('Escape');
  await ui.until(
    `location.pathname === '/books/${bookId}'`,
    'back on the details page',
  );
  ui.pass('Escape closes the panel, then returns to the details page');

  const exceptions = ui.consoleLines.filter((l) => l.startsWith('EXCEPTION'));
  assert.deepEqual(exceptions, [], ui.consoleLines.join('\n'));
  ui.pass('no uncaught page exceptions');
});

await journey(
  'read-epub-phone',
  { width: 390, height: 844, mobile: true },
  async (ui) => {
    const { byLabel } = ui;
    await ui.call('Network.setCookies', { cookies: session.cookies });
    const id = bookId;
    // Start from the beginning: clear the position that the desktop pass saved.
    const cleared = await ui.api(`/api/books/${id}/reading-position`, {
      method: 'PUT',
      body: { location: null },
    });
    assert.equal(cleared.status, 200, cleared.text);
    await ui.call('Emulation.setTouchEmulationEnabled', {
      enabled: true,
      maxTouchPoints: 5,
    });
    await ui.navigate(`/books/${id}/read`);
    await ui.until(
      `${SECTION_TEXT}.includes('Chapter 1')`,
      'chapter 1 rendered',
      20000,
    );
    await ui.until(
      `document.querySelector('header').getAttribute('aria-hidden') === 'true'`,
      'toolbars start hidden on touch screens',
    );
    await ui.proof('01-phone-open');

    const tap = async (xRatio, yRatio = 0.5) => {
      const r = await ui.evaluate(
        `(()=>{const r=document.querySelector('.reader-host').getBoundingClientRect();return {x:r.left+r.width*${xRatio},y:r.top+r.height*${yRatio}}})()`,
      );
      await ui.call('Input.dispatchTouchEvent', {
        type: 'touchStart',
        touchPoints: [r],
      });
      await ui.call('Input.dispatchTouchEvent', {
        type: 'touchEnd',
        touchPoints: [],
      });
    };
    const swipe = async (fromRatio, toRatio) => {
      const r = await ui.evaluate(
        `(()=>{const r=document.querySelector('.reader-host').getBoundingClientRect();return {l:r.left,w:r.width,y:r.top+r.height*0.5}})()`,
      );
      const point = (ratio) => ({ x: r.l + r.w * ratio, y: r.y });
      await ui.call('Input.dispatchTouchEvent', {
        type: 'touchStart',
        touchPoints: [point(fromRatio)],
      });
      for (let i = 1; i <= 6; i++) {
        await ui.call('Input.dispatchTouchEvent', {
          type: 'touchMove',
          touchPoints: [point(fromRatio + ((toRatio - fromRatio) * i) / 6)],
        });
      }
      await ui.call('Input.dispatchTouchEvent', {
        type: 'touchEnd',
        touchPoints: [],
      });
    };

    await tap(0.5);
    await ui.until(
      `document.querySelector('header').getAttribute('aria-hidden') === 'false'`,
      'center tap shows the toolbars',
    );
    await delay(250);
    await ui.proof('02-phone-chrome');
    await tap(0.5);
    await ui.until(
      `document.querySelector('header').getAttribute('aria-hidden') === 'true'`,
      'second tap hides them',
    );
    ui.pass(
      'a tap in the middle shows and hides the toolbars without moving the text',
    );

    await tap(0.9);
    await ui.until(
      `${FIRST_VISIBLE} !== 'Chapter 1'`,
      'right tap turns the page',
    );
    const afterTap = paragraphNumber(await ui.evaluate(FIRST_VISIBLE));
    await swipe(0.8, 0.2);
    await ui.until(
      `(${paragraphNumber.toString()})(${FIRST_VISIBLE}) > ${afterTap}`,
      'swipe left turns forward',
    );
    await ui.proof('03-phone-swipe');
    await swipe(0.2, 0.8);
    await ui.until(
      `(${paragraphNumber.toString()})(${FIRST_VISIBLE}) === ${afterTap}`,
      'swipe right turns back',
    );
    await tap(0.1);
    await ui.until(`${FIRST_VISIBLE} === 'Chapter 1'`, 'left tap turns back');
    ui.pass('edge taps and swipes turn pages on a phone');

    // A note card fits the screen and does not turn the page.
    const FIND_NOTE = `(()=>{const f=${FRAME};const r=f.contentDocument.querySelector('a[href^="notes"]').getBoundingClientRect();const fr=f.getBoundingClientRect();return {x:(fr.left+r.left+r.width/2)/innerWidth,y:fr.top+r.top+r.height/2}})()`;
    for (let i = 0; i < 20 && (await ui.evaluate(FIND_NOTE)).x > 1; i++) {
      await tap(0.9);
      await delay(400);
    }
    const noteAt = await ui.evaluate(FIND_NOTE);
    for (const [type, touchPoints] of [
      ['touchStart', [{ x: noteAt.x * 390, y: noteAt.y }]],
      ['touchEnd', []],
    ]) {
      await ui.call('Input.dispatchTouchEvent', { type, touchPoints });
    }
    await ui.until(
      `document.querySelector('.reader-note')?.innerText.includes('A synthetic footnote')`,
      'note card on a phone',
    );
    await delay(100);
    const cardBox = await ui.evaluate(
      `(()=>{const r=document.querySelector('.reader-card').getBoundingClientRect();return {left:r.left,right:r.right,top:r.top,bottom:r.bottom}})()`,
    );
    assert.ok(
      cardBox.left >= 0 &&
        cardBox.right <= 390 &&
        cardBox.top >= 0 &&
        cardBox.bottom <= 844,
      JSON.stringify(cardBox),
    );
    await ui.proof('05-phone-note');
    ui.pass('a note card fits a phone screen', cardBox);
    await tap(0.5, cardBox.top > 422 ? 0.05 : 0.95);
    await ui.until(
      `!document.querySelector('.reader-card')`,
      'a tap outside closes the card',
    );

    await tap(0.5);
    await ui.until(
      `document.querySelector('header').getAttribute('aria-hidden') === 'false'`,
      'toolbars shown',
    );
    await delay(250);
    const at = await ui.evaluate(
      `(()=>{const r=${byLabel('Reader settings')}.getBoundingClientRect();return {x:r.left+r.width/2,y:r.top+r.height/2}})()`,
    );
    await ui.call('Input.dispatchTouchEvent', {
      type: 'touchStart',
      touchPoints: [at],
    });
    await ui.call('Input.dispatchTouchEvent', {
      type: 'touchEnd',
      touchPoints: [],
    });
    await ui.until(
      `document.querySelector('[role=dialog][aria-label="Reader settings"]')`,
      'settings sheet',
    );
    await ui.proof('04-phone-settings');
    ui.pass('reader settings open as a bottom sheet on a phone');
    const exceptions = ui.consoleLines.filter((l) => l.startsWith('EXCEPTION'));
    assert.deepEqual(exceptions, [], ui.consoleLines.join('\n'));
  },
);
