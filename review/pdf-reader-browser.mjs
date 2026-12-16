import assert from 'node:assert/strict';
import { assertSyntheticReview } from './isolation.mjs';
import {
  browserCookiesFromHeader,
  openBrowserSession,
  setBrowserCookies,
  waitFor,
} from './browser-session.mjs';
import { randomUUID } from 'node:crypto';
import { mkdir, mkdtemp, readFile, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { signUpBrowserAccount } from './fetch-auth.mjs';
import { createClient } from './sqlite-client.mjs';
import { pdfFixture } from './pdf-fixture.mjs';

const base = (
  process.env.DELB_REVIEW_URL ||
  process.env.BASE_URL ||
  'http://127.0.0.1:4317'
).replace(/\/$/, '');
assert.match(base, /^http:\/\/127\.0\.0\.1:\d+$/);
await assertSyntheticReview();
const evidence = await mkdtemp(path.join(tmpdir(), 'delb-pdf-evidence-'));
const exceptions = [];
const results = [];
let onRequestPaused;
function pass(label) {
  results.push(label);
  console.log('PASS', label);
}
const { call, evaluate, close } = await openBrowserSession(
  'delb-pdf-chrome-',
  ({ method, params }) => {
    if (method === 'Runtime.exceptionThrown') exceptions.push(params);
    if (method === 'Fetch.requestPaused') onRequestPaused?.(params);
  },
);
try {
  const until = (expression) => waitFor(() => evaluate(expression), expression);
  const control = (label) =>
    `document.querySelector('[aria-label="${label}"]')`;
  // At phone width the zoom controls live in the reader settings sheet.
  const click = async (label) => {
    if (
      ['Zoom in', 'Zoom out', 'Reset zoom'].includes(label) &&
      !(await evaluate(`Boolean(${control(label)})`))
    ) {
      await evaluate(`${control('Reader settings')}.click()`);
      await until(control(label));
    }
    return evaluate(`${control(label)}.click()`);
  };
  async function navigate(route) {
    await call('Page.navigate', { url: base + route });
    await until('document.readyState === "complete"');
  }
  const pageReady = (page) =>
    until(
      `document.querySelector('[data-pdf-page="${page}"] canvas')?.width > 100 && ${control('Page number')}.value === '${page}' && document.querySelector('[aria-busy]')?.getAttribute('aria-busy') === 'false'`,
    );
  async function screenshot(name) {
    const { data } = await call('Page.captureScreenshot', { format: 'png' });
    await writeFile(
      path.join(evidence, name + '.png'),
      Buffer.from(data, 'base64'),
    );
  }
  function positionSentOnPageHide() {
    return evaluate(`(() => {
      const fetch = window.fetch;
      let location = null;
      window.fetch = (url, options) => {
        if (typeof url === 'string' && url.endsWith('/reading-position') && options?.keepalive) {
          location = JSON.parse(options.body).location;
        }
        return fetch(url, options);
      };
      try {
        window.dispatchEvent(new PageTransitionEvent('pagehide'));
        return location;
      } finally {
        window.fetch = fetch;
      }
    })()`);
  }
  async function holdPositionSave(book) {
    await call('Fetch.enable', {
      patterns: [{ urlPattern: `*/${book.id}/reading-position` }],
    });
    let held;
    onRequestPaused = async (params) => {
      if (!held && params.request.method === 'PUT') held = params;
      else await call('Fetch.continueRequest', { requestId: params.requestId });
    };
    return {
      async position() {
        await waitFor(() => held, 'held position save');
        return JSON.parse(held.request.postData).location;
      },
      async fail() {
        await call('Fetch.fulfillRequest', {
          requestId: held.requestId,
          responseCode: 503,
        });
      },
      async release() {
        await call('Fetch.continueRequest', { requestId: held.requestId });
      },
      async close() {
        onRequestPaused = undefined;
        await call('Fetch.disable');
      },
    };
  }
  await call('Page.enable');
  await call('Runtime.enable');
  await call('Network.enable');
  await call('Emulation.setDeviceMetricsOverride', {
    width: 1280,
    height: 900,
    deviceScaleFactor: 1,
    mobile: false,
  });
  const cookie = await signUpBrowserAccount(base, {
    name: 'PDF Browser Review',
    emailPrefix: 'pdf-browser',
  });
  await setBrowserCookies(call, base, browserCookiesFromHeader(cookie));
  async function upload(bytes, filename, type) {
    const form = new FormData();
    form.append('files', new Blob([bytes], { type }), filename);
    const response = await fetch(base + '/api/books/upload', {
      method: 'POST',
      headers: { Origin: base, Cookie: cookie },
      body: form,
    });
    assert.equal(response.status, 200, await response.clone().text());
    assert.ok((await response.json()).success);
  }
  await upload(pdfFixture(), 'Browser PDF.pdf', 'application/pdf');
  await upload(
    await readFile('review/demo/ordinary.epub'),
    'ordinary.epub',
    'application/epub+zip',
  );
  await upload(
    Buffer.from('%PDF-1.4\nbroken'),
    'Broken PDF.pdf',
    'application/pdf',
  );
  const books = (
    await (
      await fetch(base + '/api/books', { headers: { Cookie: cookie } })
    ).json()
  ).data.books;
  const pdf = books.find((book) => book.title === 'Browser PDF');
  const epub = books.find((book) => book.title === 'Synthetic ordinary book');
  const broken = books.find((book) => book.title === 'Broken PDF');
  assert.ok(pdf && epub && broken, JSON.stringify(books));
  const position = async () =>
    (
      await (
        await fetch(base + `/api/books/${pdf.id}/reading-position`, {
          headers: { Cookie: cookie },
        })
      ).json()
    ).data;
  await navigate(`/books/${pdf.id}`);
  await until(control('Read book'));
  await click('Read book');
  await pageReady(1);
  assert.equal(await evaluate('globalThis.__delbPdfScriptExecuted'), undefined);
  assert.ok(
    await evaluate(
      "parseFloat(getComputedStyle(document.querySelector('h1')).fontSize) <= 24",
    ),
  );
  for (const asset of [
    'cmaps/Adobe-Japan1-UCS2.bcmap',
    'standard_fonts/LiberationSans-Regular.ttf',
    'wasm/openjpeg.wasm',
  ]) {
    assert.equal((await fetch(`${base}/pdfjs/${asset}`)).status, 200);
  }
  assert.equal(await evaluate(`${control('Previous page')}.disabled`), true);
  assert.ok(
    await evaluate(
      "(()=>{const c=document.querySelector('canvas');return c.width>100 && c.height>100 && c.getContext('2d').getImageData(Math.floor(c.width/2),Math.floor(c.height/2),1,1).data[0]<255})()",
    ),
  );
  await screenshot('desktop');
  await click('Next page');
  await pageReady(2);
  assert.ok(
    await evaluate(
      `document.querySelector('[data-pdf-page="2"] canvas').width > document.querySelector('[data-pdf-page="2"] canvas').height`,
    ),
  );
  await waitFor(
    async () => (await position()).location?.endsWith(':2'),
    'saved PDF page 2',
  );
  pass(
    'PDF upload, Read action, real portrait/landscape rendering, navigation, and server position save',
  );

  await call('Page.reload');
  await pageReady(2);
  await click('Zoom in');
  await until(`${control('Reset zoom')}.textContent.trim() === '125%'`);
  await until(
    'document.querySelector(\'[data-pdf-page="2"] canvas\').width > 100',
  );
  await click('Next page');
  await pageReady(3);
  assert.equal(await evaluate(`${control('Next page')}.disabled`), true);
  await call('Input.dispatchKeyEvent', { type: 'keyDown', key: 'ArrowLeft' });
  await pageReady(2);
  await evaluate(
    `${control('Page number')}.value='1'; ${control('Page number')}.dispatchEvent(new Event('change',{bubbles:true}))`,
  );
  await pageReady(1);
  await evaluate(
    `${control('Page number')}.value='1.5'; ${control('Page number')}.dispatchEvent(new Event('change',{bubbles:true}))`,
  );
  assert.equal(await evaluate(`${control('Page number')}.value`), '1');
  await call('Emulation.setDeviceMetricsOverride', {
    width: 390,
    height: 844,
    deviceScaleFactor: 2,
    mobile: true,
  });
  await click('Reset zoom');
  try {
    await pageReady(1);
  } catch (error) {
    const state = await evaluate(`({
      page: ${control('Page number')}?.value,
      zoom: ${control('Reset zoom')}?.textContent.trim(),
      busy: document.querySelector('[aria-busy]')?.getAttribute('aria-busy'),
      width: document.querySelector('[data-pdf-page="1"] canvas')?.width,
    })`);
    throw new Error(`Phone viewport state: ${JSON.stringify(state)}`, {
      cause: error,
    });
  }
  await until(
    "document.querySelector('canvas').getBoundingClientRect().width <= innerWidth",
  );
  assert.equal(
    await evaluate('document.documentElement.scrollWidth <= innerWidth'),
    true,
  );
  await until(
    `(()=>{const c=document.querySelector('[data-pdf-page="1"] canvas');return c.width > 0 && c.getContext('2d').getImageData(Math.floor(c.width/2),Math.floor(c.height/2),1,1).data[0]<255})()`,
  );
  await screenshot('mobile');
  await evaluate(
    "document.querySelector('[data-pdf-page=\"2\"]').scrollIntoView({block:'start'})",
  );
  await pageReady(2);
  await waitFor(
    async () => (await position()).location?.endsWith(':2'),
    'scroll position save',
  );
  await call('Page.reload');
  await pageReady(2);
  await click('Zoom out');
  await until(`${control('Reset zoom')}.textContent.trim() === '75%'`);
  await click('Reset zoom');
  await until(`${control('Reset zoom')}.textContent.trim() === '100%'`);
  await click('Previous page');
  await pageReady(1);
  pass(
    'scrolling and saved position, reload resume, zoom controls, page entry, keyboard arrows, and phone-width fit',
  );

  await call('Fetch.enable', {
    patterns: [{ urlPattern: '*reading-position', requestStage: 'Request' }],
  });
  let failSave = true;
  onRequestPaused = async ({ requestId, request }) => {
    if (failSave && request.method === 'PUT')
      await call('Fetch.failRequest', { requestId, errorReason: 'Failed' });
    else await call('Fetch.continueRequest', { requestId });
  };
  await click('Next page');
  await pageReady(2);
  await until(
    "document.body.textContent.includes('Could not save your position.')",
  );
  failSave = false;
  await evaluate(
    "[...document.querySelectorAll('button')].find(button=>button.textContent.trim()==='Retry save').click()",
  );
  await waitFor(
    async () => (await position()).location?.endsWith(':2'),
    'retry save',
  );
  await until(
    "!document.body.textContent.includes('Could not save your position.')",
  );
  onRequestPaused = undefined;
  await call('Fetch.disable');
  assert.match(await positionSentOnPageHide(), /:2$/);
  // Escape closes the open settings sheet first, then leaves the reader.
  const sheet = `document.querySelector('[role="dialog"][aria-label="Reader settings"]')`;
  if (await evaluate(`Boolean(${sheet})`)) {
    await call('Input.dispatchKeyEvent', { type: 'keyDown', key: 'Escape' });
    await until(`!${sheet} && location.pathname.endsWith('/read')`);
  }
  await call('Input.dispatchKeyEvent', { type: 'keyDown', key: 'Escape' });
  await until(`location.pathname==='/books/${pdf.id}'`);
  pass('failed-save feedback, retry, page-hide resend, and Escape return');

  await call('Emulation.setDeviceMetricsOverride', {
    width: 1280,
    height: 900,
    deviceScaleFactor: 1,
    mobile: false,
  });
  await until(control('Read book'));
  await click('Read book');
  await pageReady(2);
  const heldPdf = await holdPositionSave(pdf);
  await click('Previous page');
  assert.match(await heldPdf.position(), /:1$/);
  await click('Next page');
  await click('Next page');
  await pageReady(3);
  await click('Back to book');
  await heldPdf.fail();
  await until(`location.pathname==='/books/${pdf.id}'`);
  await waitFor(
    async () => (await position()).location?.endsWith(':3'),
    'newer PDF page saved on route exit',
  );
  await heldPdf.close();
  await until(control('Read book'));
  await click('Read book');
  await pageReady(3);
  pass(
    'PDF resumes the newer page after an older save fails during route exit',
  );

  await navigate(`/books/${broken.id}/read`);
  await until("document.body.textContent.includes('Could not open this PDF')");
  assert.ok(
    await evaluate(
      "document.querySelector('a').textContent.includes('Download PDF')",
    ),
  );
  pass('malformed PDF error retains download fallback');
  // Model the multi-format records already produced by Calibre imports.
  const db = createClient({ url: 'file:./review/demo/synthetic.db' });
  try {
    const file = (
      await db.execute({
        sql: 'SELECT relative_path FROM book_files WHERE book_id=?',
        args: [epub.id],
      })
    ).rows[0];
    const pdfPath = path.join(
      path.dirname(file.relative_path),
      'Additional PDF.pdf',
    );
    await writeFile(pdfPath, pdfFixture());
    await db.execute({
      sql: 'INSERT INTO book_files(id, book_id, format, relative_path, created_at) VALUES (?,?,?,?,0)',
      args: [randomUUID(), epub.id, 'pdf', pdfPath],
    });
  } finally {
    db.close();
  }
  await navigate(`/books/${epub.id}`);
  await until(
    "[...document.querySelectorAll('a')].some(link=>link.textContent.trim()==='Read PDF')",
  );
  await evaluate(
    "[...document.querySelectorAll('a')].find(link=>link.textContent.trim()==='Read PDF').click()",
  );
  await pageReady(1);
  await click('Back to book');
  await until(control('Read book'));
  await click('Read book');
  await until(
    "document.querySelector('iframe')?.contentDocument?.body?.textContent.includes('Ordinary synthetic reading paragraph')",
  );
  const epubPosition = async () =>
    (
      await (
        await fetch(base + `/api/books/${epub.id}/reading-position`, {
          headers: { Cookie: cookie },
        })
      ).json()
    ).data.location;
  const firstCfi = await waitFor(async () => {
    const location = await epubPosition();
    return location?.startsWith('epubcfi(') ? location : null;
  }, 'EPUB CFI after switching from PDF');
  await call('Input.dispatchKeyEvent', { type: 'keyDown', key: 'ArrowRight' });
  await waitFor(async () => {
    const location = await epubPosition();
    return location?.startsWith('epubcfi(') && location !== firstCfi;
  }, 'EPUB page navigation saves a different CFI');
  await click('Table of contents');
  await until("document.body.textContent.includes('Chapter 2')");
  await screenshot('epub');
  const savedCfi = await epubPosition();
  const heldEpub = await holdPositionSave(epub);
  const openChapter = (number) =>
    evaluate(
      `[...document.querySelectorAll('button')].find(button => button.textContent.trim() === 'Chapter ${number}').click()`,
    );
  const chapterReady = (number) =>
    until(
      `[...document.querySelectorAll('iframe')].some(frame => frame.contentDocument?.querySelector('h1')?.textContent === 'Chapter ${number}' && frame.getBoundingClientRect().top < innerHeight && frame.getBoundingClientRect().bottom > 0)`,
    );
  await openChapter(2);
  await chapterReady(2);
  const failedCfi = await heldEpub.position();
  assert.notEqual(failedCfi, savedCfi);
  await heldEpub.fail();
  await until(
    "document.body.textContent.includes('Could not save your position.')",
  );
  assert.equal(await epubPosition(), savedCfi);
  // A failed save stays pending, so page hide sends it again.
  assert.equal(await positionSentOnPageHide(), failedCfi);
  await heldEpub.close();
  const newerEpub = await holdPositionSave(epub);
  await openChapter(1);
  await chapterReady(1);
  const resumedCfi = await waitFor(
    positionSentOnPageHide,
    'pending EPUB position sent on page hide',
  );
  assert.equal(await newerEpub.position(), resumedCfi);
  assert.notEqual(resumedCfi, failedCfi);
  assert.notEqual(resumedCfi, savedCfi);
  await click('Back to book');
  await newerEpub.release();
  await until(`location.pathname==='/books/${epub.id}'`);
  await waitFor(
    async () => (await epubPosition()) === resumedCfi,
    'newer EPUB position saved on route exit',
  );
  await newerEpub.close();
  await until(control('Read book'));
  await click('Read book');
  await chapterReady(1);
  assert.equal(await epubPosition(), resumedCfi);
  await click('Table of contents');
  await call('Input.dispatchKeyEvent', { type: 'keyDown', key: 'Escape' });
  await call('Input.dispatchKeyEvent', { type: 'keyDown', key: 'Escape' });
  await until(`location.pathname==='/books/${epub.id}'`);
  pass(
    'EPUB page hide resends a failed or pending position, and reopening restores the newer location',
  );
  pass(
    'mixed-format books offer Read PDF, prefer EPUB, ignore PDF positions in EPUB, navigate, display the TOC, and return to details',
  );
  assert.deepEqual(exceptions, [], 'no unhandled browser exceptions');
  await mkdir(evidence, { recursive: true });
  await writeFile(
    path.join(evidence, 'results.json'),
    JSON.stringify(results, null, 2),
  );
  console.log('Evidence:', evidence);
} finally {
  await close();
}
