import assert from 'node:assert/strict';
import { assertSyntheticReview } from './isolation.mjs';
import { spawn } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { mkdtemp, readFile, readdir, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { fetchAuth } from './fetch-auth.mjs';

// Run against the disposable demo started by review/start-demo.mjs.
const base = (
  process.env.DELB_REVIEW_URL ||
  process.env.BASE_URL ||
  'http://127.0.0.1:4317'
).replace(/\/$/, '');
assert.match(base, /^http:\/\/127\.0\.0\.1:\d+$/);
await assertSyntheticReview();
const chrome =
  process.env.CHROME_BIN ||
  '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome';
const profile = await mkdtemp(path.join(tmpdir(), 'delb-status-chrome-'));
const browser = spawn(
  chrome,
  [
    '--headless=new',
    '--remote-debugging-port=0',
    `--user-data-dir=${profile}`,
    '--no-first-run',
    '--disable-background-networking',
    '--proxy-server=http://127.0.0.1:1',
    '--no-default-browser-check',
    'about:blank',
  ],
  { stdio: 'ignore' },
);
const results = [];
let ws;
async function waitFor(check, label) {
  for (let i = 0; i < 100; i++) {
    const value = await check();
    if (value) return value;
    await delay(100);
  }
  throw Error('Timed out: ' + label);
}
function pass(label) {
  results.push(label);
  console.log('PASS', label);
}
async function api(route, cookie, body) {
  const response = await fetch(base + route, {
    method: body === undefined ? 'GET' : 'POST',
    headers: {
      Origin: base,
      Cookie: cookie,
      'Content-Type': 'application/json',
    },
    ...(body === undefined ? {} : { body: JSON.stringify(body) }),
  });
  assert.equal(response.status, 200, await response.clone().text());
  return response.json();
}
try {
  const port = await waitFor(async () => {
    try {
      return (
        await readFile(path.join(profile, 'DevToolsActivePort'), 'utf8')
      ).split('\n')[0];
    } catch {
      return null;
    }
  }, 'Chrome debugging endpoint');
  const targets = await (
    await fetch(`http://127.0.0.1:${port}/json/list`)
  ).json();
  ws = new WebSocket(
    targets.find((t) => t.type === 'page').webSocketDebuggerUrl,
  );
  await new Promise((resolve) =>
    ws.addEventListener('open', resolve, { once: true }),
  );
  let sequence = 0;
  const pending = new Map();
  const paused = [];
  ws.addEventListener('message', (event) => {
    const message = JSON.parse(event.data);
    if (message.method === 'Fetch.requestPaused') paused.push(message.params);
    if (!message.id) return;
    const request = pending.get(message.id);
    pending.delete(message.id);
    if (request)
      message.error
        ? request.reject(message.error)
        : request.resolve(message.result);
  });
  function call(method, params = {}) {
    return new Promise((resolve, reject) => {
      const id = ++sequence;
      pending.set(id, { resolve, reject });
      ws.send(JSON.stringify({ id, method, params }));
      setTimeout(() => {
        if (pending.delete(id)) reject(Error(method + ' timed out'));
      }, 20000).unref();
    });
  }
  async function evaluate(expression) {
    const result = await call('Runtime.evaluate', {
      expression,
      awaitPromise: true,
      returnByValue: true,
    });
    if (result.exceptionDetails)
      throw Error(JSON.stringify(result.exceptionDetails));
    return result.result.value;
  }
  const until = (expression) => waitFor(() => evaluate(expression), expression);
  async function click(expression, button = 'left') {
    const box = await evaluate(
      `(()=>{const el=${expression};if(!el)throw Error('Missing target');el.scrollIntoView({block:'nearest'});const r=el.getBoundingClientRect();return {x:r.x+r.width/2,y:r.y+r.height/2}})()`,
    );
    await call('Input.dispatchMouseEvent', { type: 'mouseMoved', ...box });
    await call('Input.dispatchMouseEvent', {
      type: 'mousePressed',
      button,
      buttons: button === 'right' ? 2 : 1,
      clickCount: 1,
      ...box,
    });
    await call('Input.dispatchMouseEvent', {
      type: 'mouseReleased',
      button,
      clickCount: 1,
      ...box,
    });
  }
  const item = (label) =>
    `[...document.querySelectorAll('[role=menuitem],[role=menuitemradio]')].find(el=>el.textContent.trim()===${JSON.stringify(label)})`;
  const cover = (title, selector = '.cover') =>
    `[...document.querySelectorAll(${JSON.stringify(selector)})].find(el=>!el.closest('[aria-hidden=true]')&&el.textContent.trim()===${JSON.stringify(title)})`;
  async function openStatus(title, selector) {
    await until(cover(title, selector));
    await click(cover(title, selector), 'right');
    await until(item('Reading status'));
    await click(item('Reading status'));
    await until("document.querySelectorAll('[role=menuitemradio]').length===5");
  }
  async function choose(title, label, expected, cookie, id) {
    await openStatus(title);
    await click(item(label));
    await until("!document.querySelector('[role=menu]')");
    assert.equal(
      (await api(`/api/books/${id}/status`, cookie)).data.status,
      expected,
    );
    await openStatus(title);
    assert.equal(
      await evaluate(`(${item(label)}).getAttribute('aria-checked')`),
      'true',
    );
    await call('Input.dispatchKeyEvent', { type: 'keyDown', key: 'Escape' });
  }
  await call('Page.enable');
  await call('Network.enable');
  await call('Emulation.setDeviceMetricsOverride', {
    width: 1280,
    height: 900,
    deviceScaleFactor: 1,
    mobile: false,
  });
  const signup = await fetchAuth(base + '/api/auth/sign-up/email', {
    method: 'POST',
    headers: { Origin: base, 'Content-Type': 'application/json' },
    body: JSON.stringify({
      email: `book-status-${randomBytes(5).toString('hex')}@example.invalid`,
      name: 'Status Review',
      password: randomBytes(20).toString('hex'),
    }),
  });
  assert.equal(signup.status, 200, await signup.clone().text());
  const cookie = signup.headers
    .getSetCookie()
    .map((v) => v.split(';')[0])
    .join('; ');
  await call('Network.setCookies', {
    cookies: cookie.split('; ').map((pair) => ({
      name: pair.slice(0, pair.indexOf('=')),
      value: pair.slice(pair.indexOf('=') + 1),
      url: base,
    })),
  });
  const title = `Status reference ${randomBytes(3).toString('hex')}`;
  const created = await api('/api/books', cookie, {
    title,
    authors: ['Status Author'],
    pages: 200,
  });
  const id = created.data.book.id;
  async function navigate(route) {
    await call('Page.navigate', { url: base + route });
    await until('document.readyState === "complete"');
  }
  if (!process.argv.includes('--scroll-only')) {
    await navigate('/books');
    await openStatus(title);
    assert.equal(
      await evaluate(`(${item('No status')}).getAttribute('aria-checked')`),
      'true',
    );
    assert.ok(await evaluate(item('View')));
    assert.equal(await evaluate(item('Download')), undefined);
    await writeFile(
      'review/demo/book-status-menu.png',
      Buffer.from(
        (await call('Page.captureScreenshot', { format: 'png' })).data,
        'base64',
      ),
    );
    await call('Input.dispatchKeyEvent', { type: 'keyDown', key: 'Escape' });
    pass(
      'reference-only grid cover offers all statuses, marks No status, and preserves View',
    );
    for (const [label, expected] of [
      ['To be read', 'to_be_read'],
      ['Reading', 'reading'],
      ['Finished', 'finished'],
      ['DNF', 'dnf'],
      ['No status', null],
    ]) {
      await choose(title, label, expected, cookie, id);
      const status = (await api(`/api/books/${id}/status`, cookie)).data;
      if (expected === 'reading') assert.ok(status.startedAt);
      if (expected === 'finished')
        assert.ok(status.startedAt && status.finishedAt);
      if (expected === 'dnf')
        assert.ok(status.startedAt && status.dnfAt && !status.finishedAt);
    }
    pass(
      'all five grid status choices persist and current-choice marks refresh',
    );
    await click('document.querySelector(\'[aria-label="List View"]\')');
    await until(
      "document.querySelector('[aria-label=\"List View\"]').getAttribute('aria-pressed')==='true'",
    );
    await choose(title, 'Reading', 'reading', cookie, id);
    pass('list cover changes status through the same API');
    await api(`/api/books/${id}/status`, cookie, { status: 'to_be_read' });
    await navigate('/books?status=to_be_read');
    await openStatus(title);
    await click(item('Finished'));
    await until(`!(${cover(title)})`);
    assert.equal(
      (await api(`/api/books/${id}/status`, cookie)).data.status,
      'finished',
    );
    pass('changing status removes the book from a mismatched filtered list');
    await navigate('/books?status=all');
    await openStatus(title);
    await call('Fetch.enable', {
      patterns: [
        { urlPattern: `*/api/books/${id}/status`, requestStage: 'Request' },
      ],
    });
    await click(item('Reading'));
    const request = await waitFor(() => paused.shift(), 'pending status save');
    assert.equal(request.request.method, 'POST');
    assert.ok(
      await evaluate(
        "[...document.querySelectorAll('[role=status]')].some(el=>el.textContent.includes('Saving'))",
      ),
    );
    assert.equal(
      await evaluate(`(${item('Reading')}).getAttribute('aria-disabled')`),
      'true',
    );
    await call('Fetch.fulfillRequest', {
      requestId: request.requestId,
      responseCode: 500,
      responseHeaders: [{ name: 'Content-Type', value: 'application/json' }],
      body: Buffer.from(
        '{"success":false,"message":"Synthetic failure"}',
      ).toString('base64'),
    });
    await until(
      "document.querySelector('[role=alert]')?.textContent.includes('Failed to save reading status')",
    );
    assert.equal(
      (await api(`/api/books/${id}/status`, cookie)).data.status,
      'finished',
    );
    await call('Fetch.disable');
    await click(item('Reading'));
    await until("!document.querySelector('[role=menu]')");
    assert.equal(
      (await api(`/api/books/${id}/status`, cookie)).data.status,
      'reading',
    );
    pass(
      'pending save disables duplicate choices; failed save stays visible and retry persists',
    );
    await navigate('/');
    const readingView = `[...document.querySelectorAll('[aria-label="Dashboard view"] button')].find(el=>el.textContent.trim()==='Reading')`;
    await until(readingView);
    await click(readingView);
    const readingCover = cover(title, '.hero-front .cover');
    await until(readingCover);
    await evaluate(`${readingCover}.scrollIntoView({block:'nearest'})`);
    await until(`(() => {
      const el = ${readingCover};
      const {x, y, width, height} = el.getBoundingClientRect();
      return el.contains(document.elementFromPoint(x + width / 2, y + height / 2));
    })()`);
    await openStatus(title, '.hero-front .cover');
    await click(item('Finished'));
    await until(`!(${cover(title, '.hero-front .cover')})`);
    pass('dashboard Reading view refreshes after status change');
    const epub = await readFile('review/demo/ordinary.epub');
    const form = new FormData();
    form.append(
      'file',
      new Blob([epub], { type: 'application/epub+zip' }),
      'ordinary.epub',
    );
    const upload = await fetch(base + '/api/books/upload', {
      method: 'POST',
      headers: { Origin: base, Cookie: cookie },
      body: form,
    });
    assert.equal(upload.status, 200);
    const uploaded = (await upload.json()).data.results.find(
      (result) => result.success,
    ).book;
    await navigate('/books');
    await openStatus(uploaded.title);
    assert.ok(await evaluate(item('Download')));
    await call('Browser.setDownloadBehavior', {
      behavior: 'allow',
      downloadPath: path.join(profile, 'downloads'),
    });
    await click(item('Download'));
    await until("!document.querySelector('[role=menu]')");
    const filename = await waitFor(async () => {
      try {
        return (await readdir(path.join(profile, 'downloads'))).find((name) =>
          name.endsWith('.epub'),
        );
      } catch {
        return null;
      }
    }, 'EPUB download');
    assert.deepEqual(
      await readFile(path.join(profile, 'downloads', filename)),
      epub,
    );
    pass('existing Download action still downloads unchanged EPUB bytes');
    await call('Fetch.enable', {
      patterns: [
        {
          urlPattern: `*/api/books/${uploaded.id}/status`,
          requestStage: 'Request',
        },
      ],
    });
    await click(cover(uploaded.title), 'right');
    const unavailable = await waitFor(() => paused.shift(), 'status read');
    await call('Fetch.fulfillRequest', {
      requestId: unavailable.requestId,
      responseCode: 401,
      responseHeaders: [{ name: 'Content-Type', value: 'application/json' }],
      body: Buffer.from(
        '{"success":false,"message":"Synthetic unauthorized response"}',
      ).toString('base64'),
    });
    await until(item('Reading status unavailable'));
    assert.equal(
      await evaluate(
        `(${item('Reading status unavailable')}).getAttribute('aria-disabled')`,
      ),
      'true',
    );
    assert.ok(await evaluate(item('View')));
    assert.ok(await evaluate(item('Download')));
    await call('Fetch.disable');
    await call('Input.dispatchKeyEvent', { type: 'keyDown', key: 'Escape' });
    pass(
      'failed status read disables that submenu while preserving View and Download',
    );
    await click(
      "[...document.querySelectorAll('button')].find(el=>el.textContent.trim()==='Select')",
    );
    await until(
      "document.querySelector('button[aria-label=\"Select book\"]') || document.body.textContent.includes('selected')",
    );
    await click(cover(uploaded.title), 'right');
    assert.equal(
      await evaluate("!!document.querySelector('[role=menu]')"),
      false,
    );
    pass('bulk selection mode keeps cover context menus disabled');
    await click(
      "[...document.querySelectorAll('button')].find(el=>el.textContent.trim()==='Done')",
    );
  }
  for (let index = 0; index < 180; index++) {
    await api('/api/books', cookie, {
      title: `Scroll fixture ${String(index).padStart(3, '0')}`,
      authors: ['Scroll Author'],
    });
  }
  const loadedRequests = new Set();
  const listRequests = [];
  ws.addEventListener('message', (event) => {
    const message = JSON.parse(event.data);
    if (message.method === 'Network.loadingFinished')
      loadedRequests.add(message.params.requestId);
    if (
      message.method === 'Network.requestWillBeSent' &&
      new URL(message.params.request.url).pathname === '/api/books'
    )
      listRequests.push(message.params.request.url);
  });
  async function filterBooks(title) {
    await evaluate(`(() => {
      const input = document.getElementById('books-title-filter');
      input.value = ${JSON.stringify(title)};
      input.dispatchEvent(new Event('input', { bubbles: true }));
    })()`);
    return waitFor(
      () =>
        paused.find(
          ({ request }) =>
            new URL(request.url).searchParams.get('title') === title,
        ),
      'pending filter request for ' + title,
    );
  }
  for (const mode of ['Grid', 'List']) {
    await navigate('/books?status=all');
    const view = `document.querySelector('[aria-label="${mode} View"]')`;
    await until(view);
    await click(view);
    await until(`(${view}).getAttribute('aria-pressed') === 'true'`);
    const filters =
      "[...document.querySelectorAll('button')].find(el=>el.textContent.trim()==='Filters')";
    await click(filters);
    await until("document.getElementById('books-title-filter')");
    for (const staleResponse of ['success', 'error']) {
      paused.length = 0;
      loadedRequests.clear();
      await call('Fetch.enable', {
        patterns: [
          { urlPattern: '*/api/books?*title=*', requestStage: 'Request' },
        ],
      });
      try {
        const oldTitle = 'Scroll fixture 000';
        const newTitle = 'Scroll fixture 001';
        const old = await filterBooks(oldTitle);
        const current = await filterBooks(newTitle);
        await call('Fetch.continueRequest', { requestId: current.requestId });
        await until(cover(newTitle));

        if (staleResponse === 'error') {
          await call('Fetch.fulfillRequest', {
            requestId: old.requestId,
            responseCode: 400,
            responseHeaders: [
              { name: 'Content-Type', value: 'application/json' },
            ],
            body: Buffer.from('{"message":"Old filter error"}').toString(
              'base64',
            ),
          });
        } else {
          await call('Fetch.continueRequest', { requestId: old.requestId });
        }
        await waitFor(
          () => loadedRequests.has(old.networkId),
          'old response completed in Chrome',
        );
        await evaluate(
          'new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))',
        );
        assert.ok(await evaluate(cover(newTitle)), 'current filtered title');
        assert.ok(
          !(await evaluate(cover(oldTitle))),
          'stale title was discarded',
        );
        assert.equal(
          await evaluate(
            "document.body.textContent.includes('Old filter error')",
          ),
          false,
        );
        pass(
          `${mode} ignores a late ${staleResponse} after a title filter change`,
        );
      } finally {
        await call('Fetch.disable');
      }
    }
    await click(filters);
    const selectedTitle = 'Scroll fixture 001';
    const toolbarButton = (label) =>
      `[...document.querySelectorAll('button')].find(el=>el.textContent.trim()===${JSON.stringify(label)})`;
    await click(toolbarButton('Select'));
    const bookTarget =
      mode === 'Grid'
        ? 'document.querySelector(\'button[aria-label="Select book"]\')'
        : cover(selectedTitle);
    await until(bookTarget);
    await click(bookTarget);
    const oneSelected = "document.body.innerText.includes('1 selected')";
    await until(oneSelected);
    listRequests.length = 0;
    await call('Emulation.setDeviceMetricsOverride', {
      width: 1280,
      height: 750,
      deviceScaleFactor: 1,
      mobile: false,
    });
    await waitFor(
      () =>
        listRequests.some(
          (url) => new URL(url).searchParams.get('title') === selectedTitle,
        ),
      'layout reloads the title filter',
    );
    await until(cover(selectedTitle));
    assert.equal(
      await evaluate(oneSelected),
      true,
      mode + ' kept the selected book',
    );
    pass(mode + ' keeps selection through a layout reload');
    await click(toolbarButton('Done'));
    await call('Emulation.setDeviceMetricsOverride', {
      width: 1280,
      height: 900,
      deviceScaleFactor: 1,
      mobile: false,
    });
  }
  const scroller = `[...document.querySelectorAll('div')].find(el=>getComputedStyle(el).overflowY==='auto'&&el.clientHeight>200&&el.querySelector('.cover'))`;
  for (const [mode, filter] of [
    ['Grid', null],
    ['List', null],
    ['Grid', 'none'],
    ['List', 'none'],
  ]) {
    await navigate('/books?status=' + (filter ?? 'all'));
    await until(`!!(${scroller})`);
    await click(`document.querySelector('[aria-label="${mode} View"]')`);
    await delay(250);
    for (let step = 0; step < 3; step++) {
      await evaluate(`(${scroller}).scrollTop=(${scroller}).scrollHeight`);
      await delay(300);
    }
    await evaluate(
      `(${scroller}).scrollTop=Math.min(2200,(${scroller}).scrollHeight-(${scroller}).clientHeight-150)`,
    );
    await delay(150);
    const target = await evaluate(
      `(()=>{const root=${scroller};const r=root.getBoundingClientRect();return [...root.querySelectorAll('.cover')].find(el=>!el.closest('[aria-hidden=true]')&&el.getBoundingClientRect().top>r.top+30&&el.getBoundingClientRect().bottom<r.bottom)?.textContent.trim()})()`,
    );
    assert.ok(target, mode + ' deep-scroll target');
    const before = await evaluate(`(${scroller}).scrollTop`);
    assert.ok(before > 1000, mode + ' starts deep in the books');
    listRequests.length = 0;
    await openStatus(target);
    await click(item('Finished'));
    await until("!document.querySelector('[role=menu]')");
    await delay(250);
    const after = await evaluate(`(${scroller}).scrollTop`);
    assert.ok(
      Math.abs(after - before) < 2,
      `${mode} status update moved scroll from ${before} to ${after}`,
    );
    assert.equal(
      listRequests.length,
      0,
      mode + ' status save must not reload book pages',
    );
    if (filter)
      assert.equal(
        await evaluate(cover(target)),
        undefined,
        'mismatched book removed locally',
      );
    pass(
      mode +
        (filter ? ' filtered' : '') +
        ' status update preserves deep scroll and loaded pages',
    );
    await evaluate(`(${scroller}).scrollTop=(${scroller}).scrollHeight`);
    await waitFor(
      () => listRequests.some((url) => new URL(url).searchParams.has('cursor')),
      'next page still loads from its cursor',
    );
  }
  await navigate('/settings/appearance');
  const badgeToggle = `document.querySelector('button[aria-label="Reading status badges"]')`;
  await until(badgeToggle);
  assert.equal(
    await evaluate(`(${badgeToggle}).getAttribute('aria-checked')`),
    'false',
  );
  await click(badgeToggle);
  await waitFor(
    async () =>
      (await api('/api/settings', cookie)).data.userSettings?.settings
        .coverStyle.showReadingStatus === true,
    'badge preference saved',
  );
  await navigate('/books?status=all');
  await until(`!!(${scroller})?.querySelector('.cover')`);
  const badgeTitle = await evaluate(
    `(${scroller}).querySelector('.cover').textContent.trim()`,
  );
  const badge = `(${cover(badgeTitle)}).parentElement.querySelector('[role=img]')`;
  for (const [label, value] of [
    ['To be read', 'to_be_read'],
    ['Reading', 'reading'],
    ['Finished', 'finished'],
    ['DNF', 'dnf'],
    ['No status', null],
  ]) {
    const entry = (await api('/api/books?limit=200', cookie)).data.books.find(
      (book) => book.title === badgeTitle,
    );
    await choose(badgeTitle, label, value, cookie, entry.id);
    if (value) {
      assert.equal(
        await evaluate(`(${badge}).getAttribute('aria-label')`),
        'Reading status: ' + label,
      );
      assert.equal(
        await evaluate(
          `(()=>{const badge=${badge};const probe=document.createElement('span');probe.style.color='var(--main-color)';document.body.appendChild(probe);const matches=getComputedStyle(badge).color===getComputedStyle(probe).color;probe.remove();return matches})()`,
        ),
        true,
      );
      if (value === 'finished')
        await writeFile(
          'review/demo/book-status-badges.png',
          Buffer.from(
            (await call('Page.captureScreenshot', { format: 'png' })).data,
            'base64',
          ),
        );
    } else assert.equal(await evaluate(badge), null);
  }
  pass(
    'badge preference defaults off, persists, and all status icons update in theme accent color',
  );
  await navigate('/settings/appearance');
  await until(badgeToggle);
  assert.equal(
    await evaluate(`(${badgeToggle}).getAttribute('aria-checked')`),
    'true',
  );
  await click(badgeToggle);
  await waitFor(
    async () =>
      (await api('/api/settings', cookie)).data.userSettings?.settings
        .coverStyle.showReadingStatus === false,
    'badge preference disabled',
  );
  await navigate('/books?status=all');
  await until(`!!(${scroller})?.querySelector('.cover')`);
  assert.equal(
    await evaluate(
      `document.querySelectorAll('[aria-label^="Reading status: "]').length`,
    ),
    0,
  );
  pass('badge toggle remains off after reload');
  await writeFile(
    'review/demo/book-status-results.json',
    JSON.stringify(results, null, 2) + '\n',
  );
} finally {
  ws?.close();
  browser.kill('SIGTERM');
  await new Promise((resolve) => browser.once('exit', resolve));
  await rm(profile, { recursive: true, force: true });
}
