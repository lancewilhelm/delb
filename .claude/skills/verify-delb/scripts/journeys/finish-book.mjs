// Journey: a reader turns past the last page of the text, before the endnotes,
// and Delb offers to finish and rate the book. A second open of the finished
// book, and a book left unfinished, check when the offer stays away.
//
//   scripts/drive.sh <run-name> finish-book.mjs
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
const SECTION_TEXT = `(${FRAME}?.contentDocument?.body?.innerText ?? '')`;

const PANEL = `document.querySelector('[role=dialog][aria-labelledby="reader-finish-title"]')`;
const session = await signUp();
const bookId = await upload(session.header);

async function openLastChapter(ui) {
  const { byLabel, byText } = ui;
  await ui.navigate(`/books/${bookId}/read`);
  await ui.until(`${SECTION_TEXT}.length > 10`, 'book opened', 20000);
  await ui.click(byLabel('Table of contents'));
  await ui.click(byText('button', 'Chapter 6'));
  await ui.until(`${SECTION_TEXT}.includes('Chapter 6')`, 'chapter 6 opened');
  await ui.click(byLabel('Close table of contents'));
}

/** Turn pages until the chapter ends, then once more. */
async function turnPastTheEnd(ui) {
  for (let i = 0; i < 80; i++) {
    const last = await ui.evaluate(
      `document.querySelector('footer').innerText.includes('Last page in chapter')`,
    );
    await ui.press('ArrowRight');
    await delay(60);
    if (last) return;
  }
  assert.fail('chapter 6 never ended');
}

await journey('finish-book', { width: 1280, height: 860 }, async (ui) => {
  const { byLabel, byText } = ui;
  await ui.call('Network.setCookies', { cookies: session.cookies });

  await openLastChapter(ui);
  await turnPastTheEnd(ui);
  await ui.until(PANEL, 'the end panel opens');
  await ui.proof('01-end-offered');
  assert.ok(
    await ui.evaluate(`${SECTION_TEXT}.includes('Chapter 6')`),
    'the page stays at the end of the text',
  );
  let status = await ui.api(`/api/books/${bookId}/status`);
  assert.notEqual(status.json.data.status, 'finished', status.text);
  ui.pass('turning past the text offers to finish and changes nothing yet');

  // Going on leaves the status alone, and the offer does not come back.
  await ui.click(byText('button', 'Continue to the notes'));
  await ui.until(`${SECTION_TEXT}.includes('Endnotes')`, 'endnotes opened');
  assert.ok(!(await ui.evaluate(`Boolean(${PANEL})`)), 'panel closed');
  status = await ui.api(`/api/books/${bookId}/status`);
  assert.notEqual(status.json.data.status, 'finished', status.text);
  ui.pass('continuing opens the notes and keeps the status');

  // Finish and rate.
  await openLastChapter(ui);
  await turnPastTheEnd(ui);
  await ui.until(PANEL, 'the end panel opens again after reopening');
  await ui.click(byText('button', 'Mark as finished'));
  await ui.until(byLabel('Rate 4 stars'), 'rating offered');
  status = await ui.api(`/api/books/${bookId}/status`);
  assert.equal(status.json.data.status, 'finished', status.text);
  const savedRating = async (want) => {
    let rating;
    for (let i = 0; i < 20 && rating !== want; i++) {
      await delay(150);
      const book = await ui.api(`/api/books/${bookId}`);
      rating = book.json?.data?.book?.userRating;
    }
    assert.equal(rating, want, 'rating saved in half stars');
    return rating;
  };
  // By keyboard, then with the mouse.
  await ui.evaluate(`${byLabel('Rate 2 stars')}.focus()`);
  for (const type of ['keyDown', 'keyUp']) {
    await ui.call('Input.dispatchKeyEvent', {
      type,
      key: 'Enter',
      code: 'Enter',
      windowsVirtualKeyCode: 13,
      ...(type === 'keyDown' ? { text: '\r' } : {}),
    });
  }
  await savedRating(4);
  await ui.click(byLabel('Rate 4 stars'));
  const rating = await savedRating(8);
  await delay(200);
  await ui.proof('02-rated');
  await ui.click(byText('button', 'Back to book'));
  await ui.until(
    `document.querySelector('[aria-label="Your status"]')?.value === 'finished'`,
    'the details page shows Finished',
  );
  await ui.proof('03-details');
  ui.pass('Mark as finished saves the status and the rating', { rating });

  // A finished book is not offered again.
  await openLastChapter(ui);
  await turnPastTheEnd(ui);
  await ui.until(`${SECTION_TEXT}.includes('Endnotes')`, 'endnotes opened');
  assert.ok(!(await ui.evaluate(`Boolean(${PANEL})`)), 'no panel');
  ui.pass('a finished book goes straight on to the notes');

  const exceptions = ui.consoleLines.filter((l) => l.startsWith('EXCEPTION'));
  assert.deepEqual(exceptions, [], ui.consoleLines.join('\n'));
});
