import assert from 'node:assert/strict';
import { assertSyntheticReview } from './isolation.mjs';
import { openBrowserSession, waitFor } from './browser-session.mjs';
import { writeFile } from 'node:fs/promises';
import sharp from './test-image.mjs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { account, base, json, request } from './library-fixtures.mjs';
await assertSyntheticReview();
const exceptions = [];
const hydrationWarnings = [];
let pageUrl = '';
const { call, evaluate, profile, close } = await openBrowserSession(
  'delb-personal-shelves-chrome-',
  (m) => {
    if (m.method === 'Runtime.exceptionThrown') exceptions.push(m.params);
    if (m.method === 'Page.frameNavigated' && !m.params.frame.parentId)
      pageUrl = m.params.frame.url;
    if (m.method === 'Runtime.consoleAPICalled') {
      const message = m.params.args.map((arg) => arg.value ?? '').join(' ');
      if (/hydration.*mismatch/i.test(message))
        hydrationWarnings.push(`${pageUrl}: ${message}`);
    }
  },
);
try {
  const until = (expression) => waitFor(() => evaluate(expression), expression);
  const clickText = (text) =>
    evaluate(
      `[...document.querySelectorAll('button')].find(b=>b.getClientRects().length && b.textContent.trim()===${JSON.stringify(text)})?.click()`,
    );
  const fill = (selector, value) =>
    evaluate(
      `(()=>{const el=document.querySelector(${JSON.stringify(selector)});const set=Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set;set.call(el,${JSON.stringify(value)});el.dispatchEvent(new Event('input',{bubbles:true}))})()`,
    );
  await call('Page.enable');
  await call('Runtime.enable');
  await call('Network.enable');
  await call('Emulation.setDeviceMetricsOverride', {
    width: 1280,
    height: 900,
    deviceScaleFactor: 1,
    mobile: false,
  });
  await call('Emulation.setEmulatedMedia', {
    features: [{ name: 'prefers-color-scheme', value: 'dark' }],
  });
  const actor = await account('Shelf tester', 'shelf-ui');
  const { cookie } = actor;
  const api = async (route, method, body) =>
    json(await request(actor, route, method, body));
  const first = (
    await api('/api/books', 'POST', {
      title: 'Shelf first book',
      authors: ['Example Writer'],
    })
  ).data.book.id;
  const second = (
    await api('/api/books', 'POST', {
      title: 'Shelf second book',
      authors: ['Other Writer'],
    })
  ).data.book.id;
  await call('Network.setCookies', {
    cookies: cookie.split('; ').map((c) => {
      const at = c.indexOf('=');
      return { name: c.slice(0, at), value: c.slice(at + 1), url: base };
    }),
  });
  await call('Page.navigate', { url: `${base}/books/${second}` });
  await until("!!document.querySelector('.mode-switch')");
  await clickText('My reading');
  await until("document.body.innerText.includes('No Shelves yet.')");
  await clickText('New shelf');
  await until("!!document.querySelector('#new-shelf-name')");
  await fill('#new-shelf-name', 'Quick shelf');
  await clickText('Add shelf');
  await until(
    "document.querySelector('.book-shelves button[aria-pressed=true]')?.textContent.trim() === 'Quick shelf'",
  );
  const quickShelf = (await api(`/api/books/${second}/shelves`)).find(
    (shelf) => shelf.name === 'Quick shelf',
  );
  assert.ok(quickShelf?.containsBook);
  await api(`/api/shelves/${quickShelf.id}`, 'DELETE');
  await call('Page.navigate', { url: `${base}/shelves` });
  await until(
    'document.body.textContent.includes("You haven\'t made any Shelves yet")',
  );
  await clickText('Create Shelf');
  await until('!!document.querySelector(\'input[maxlength="120"]\')');
  await fill('input[maxlength="120"]', 'My favorites');
  await evaluate("document.querySelector('form').requestSubmit()");
  await until("location.pathname.startsWith('/shelves/')");
  await until(
    "[...document.querySelectorAll('button')].some(b=>b.textContent.includes('Add books'))",
  );
  assert.ok(
    (await evaluate(
      "parseFloat(getComputedStyle(document.querySelector('h1')).fontSize)",
    )) <= 16,
    'Shelf title should be toolbar-sized',
  );
  const shelfId = await evaluate('location.pathname.split("/").pop()');
  await call('Page.navigate', { url: `${base}/books/${second}` });
  await until("!!document.querySelector('.mode-switch')");
  await clickText('My reading');
  await until("document.body.innerText.includes('Not on any Shelves.')");
  const chip = `[...document.querySelectorAll('.book-shelves button[aria-pressed]')].find(b => b.textContent.trim() === 'My favorites')`;
  await until(`!!(${chip})`);
  await evaluate(`(${chip}).click()`);
  await until(`(${chip})?.getAttribute('aria-pressed') === 'true'`);
  assert.ok(
    (await api(`/api/shelves/${shelfId}`)).books.some((b) => b.id === second),
  );
  await call('Page.reload');
  await until("!!document.querySelector('.mode-switch')");
  await clickText('My reading');
  await until(`(${chip})?.getAttribute('aria-pressed') === 'true'`);
  await evaluate(`(${chip}).click()`);
  await until(`(${chip})?.getAttribute('aria-pressed') === 'false'`);
  assert.ok(
    !(await api(`/api/shelves/${shelfId}`)).books.some((b) => b.id === second),
  );
  await call('Page.navigate', { url: `${base}/shelves/${shelfId}` });
  await until(
    "[...document.querySelectorAll('button')].some(b=>b.textContent.includes('Add books'))",
  );
  await evaluate(
    "window.dispatchEvent(new KeyboardEvent('keydown', {key:'k', metaKey:true, ctrlKey:true, bubbles:true}))",
  );
  await until(
    '!!document.querySelector(\'[role="dialog"][aria-label="Search library"] input\')',
  );
  const searchDialogClass = await evaluate(
    'document.querySelector(\'[role="dialog"][aria-label="Search library"]\').className',
  );
  await fill('[role="dialog"] input', 'Shelf first book');
  await until(
    'document.querySelector(\'[role="dialog"]\')?.textContent.includes("Shelf first book")',
  );
  await evaluate(
    "document.querySelector('[role=dialog] input').dispatchEvent(new KeyboardEvent('keydown', {key:'Escape', bubbles:true}))",
  );
  await until("!document.querySelector('[role=dialog]')");
  await clickText('Add books');
  await until("!!document.querySelector('[role=dialog] input[type=search]')");
  assert.equal(
    await evaluate("document.querySelector('[role=dialog]').className"),
    searchDialogClass,
  );
  await fill('[role=dialog] input[type=search]', 'Example Writer');
  await until(
    "document.querySelector('[role=dialog] [aria-label=\"Books to add\"]')?.getAttribute('aria-busy')==='false' && document.querySelectorAll('[role=dialog] input[type=checkbox]').length===1 && document.querySelector('[role=dialog]')?.textContent.includes('Shelf first book')",
  );
  await evaluate(
    "document.querySelector('[role=dialog] input[type=checkbox]').click()",
  );
  await clickText('Add 1 book');
  await until("!document.querySelector('[role=dialog]')");
  await until("document.body.textContent.includes('1 book')");
  assert.equal((await api(`/api/shelves/${shelfId}`)).books[0].id, first);
  await until('!!document.querySelector(\'[aria-label="Books view mode"]\')');
  await clickText('Filters');
  await until(
    '!!document.querySelector(\'input[placeholder="Filter by title"]\')',
  );
  await fill('input[placeholder="Filter by title"]', 'not on this shelf');
  await until("!document.body.textContent.includes('Shelf first book')");
  await fill('input[placeholder="Filter by title"]', '');
  await clickText('Filters');
  await evaluate(
    'document.querySelector(\'[aria-label="List View"]\').click()',
  );
  await until(
    "document.querySelector('[aria-label=\"List View\"]')?.getAttribute('aria-pressed')==='true'",
  );
  await evaluate(
    'document.querySelector(\'[aria-label="Bookshelf View"]\').click()',
  );
  await until("!!document.querySelector('.spine-button')");
  await call('Page.navigate', { url: `${base}/books` });
  await until("document.body.textContent.includes('Shelf first book')");
  await evaluate(
    'document.querySelector(\'[aria-label="Grid View"]\').click()',
  );
  await clickText('Select');
  await until('!!document.querySelector(\'[aria-label="Select book"]\')');
  await evaluate(
    '[...document.querySelectorAll(\'[aria-label="Select book"]\')].find(b=>b.closest(".relative")?.parentElement?.textContent.includes("Shelf second book")).click()',
  );
  await until(
    "[...document.querySelectorAll('button')].some(b=>b.textContent.trim()==='Actions')",
  );
  await clickText('Actions');
  await clickText('Add to Shelf');
  await until(
    "[...document.querySelectorAll('[role=dialog] button')].some(b=>b.textContent.trim()==='Add books' && !b.disabled)",
  );
  await clickText('Add books');
  await until("document.body.textContent.includes('to your Shelf')");
  const final = await api(`/api/shelves/${shelfId}`);
  assert.deepEqual(
    new Set(final.books.map((book) => book.id)),
    new Set([first, second]),
  );
  await call('Page.navigate', { url: `${base}/shelves/${shelfId}` });
  await until('!!document.querySelector(\'[aria-label="Bookshelf View"]\')');
  await evaluate(
    'document.querySelector(\'[aria-label="Bookshelf View"]\').click()',
  );
  await until('document.querySelectorAll(".spine-button").length === 2');
  await evaluate(
    'document.querySelector(\'[aria-label="Edit shelves"]\').click()',
  );
  await until('!!document.querySelector(".shelf-action")');
  assert.equal(
    await evaluate('document.querySelectorAll(".shelf-options").length'),
    0,
    'Shelves have no menu button',
  );
  const handlePlacement = await evaluate(
    `(() => { const handle = document.querySelector('.height-handle').getBoundingClientRect(); const row = document.querySelector('[data-shelf-canvas]').getBoundingClientRect(); return { handleTop: handle.top, rowTop: row.top, left: row.left, right: row.right }; })()`,
  );
  assert.ok(
    handlePlacement.handleTop - handlePlacement.rowTop < 12,
    'Shelf height handle is at the top of the shelf',
  );
  const shelfScreenshot = Buffer.from(
    (await call('Page.captureScreenshot', { format: 'png' })).data,
    'base64',
  );
  await writeFile(
    path.join(tmpdir(), 'delb-bookshelf-polish.png'),
    shelfScreenshot,
  );
  const { left, right, rowTop } = handlePlacement;
  const pixels = await evaluate(`(async () => {
    const image = new Image();
    image.src = 'data:image/png;base64,${shelfScreenshot.toString('base64')}';
    await image.decode();
    const canvas = document.createElement('canvas');
    canvas.width = image.naturalWidth;
    canvas.height = image.naturalHeight;
    const context = canvas.getContext('2d');
    context.drawImage(image, 0, 0);
    return ${JSON.stringify([
      [left - 3, rowTop - 3],
      [left - 3, rowTop + 8],
      [right + 2, rowTop - 3],
      [right + 2, rowTop + 8],
    ])}
      .map(([x, y]) => Array.from(context.getImageData(Math.floor(x), Math.floor(y), 1, 1).data));
  })()`);
  assert.deepEqual(pixels[0], pixels[1], 'Top left frame corner connects');
  assert.deepEqual(pixels[2], pixels[3], 'Top right frame corner connects');
  const mouse = (type, x, y, modifiers = 0) =>
    call('Input.dispatchMouseEvent', {
      type,
      x,
      y,
      button: 'left',
      buttons: type === 'mouseReleased' ? 0 : 1,
      modifiers,
      clickCount: 1,
    });
  const clickAt = async (selector) => {
    const point = await evaluate(
      `(() => { const r = document.querySelector(${JSON.stringify(selector)}).getBoundingClientRect(); return { x: r.x + r.width / 2, y: r.y + r.height / 2 }; })()`,
    );
    await mouse('mousePressed', point.x, point.y);
    await mouse('mouseReleased', point.x, point.y);
  };
  const dragSliderLive = async (selector, visualExpression, direction) => {
    const before = await evaluate(`(() => {
      const input = document.querySelector(${JSON.stringify(selector)});
      const rect = input.getBoundingClientRect();
      return { left: rect.left, width: rect.width, y: rect.top + rect.height / 2, min: Number(input.min), max: Number(input.max), value: Number(input.value), visual: ${visualExpression} };
    })()`);
    const target =
      direction === 'smaller'
        ? Math.max(
            before.min,
            before.value -
              Math.max(5, Math.round((before.max - before.min) / 5)),
          )
        : Math.min(
            before.max,
            before.value +
              Math.max(5, Math.round((before.max - before.min) / 5)),
          );
    assert.notEqual(target, before.value, `${selector} has room to move`);
    const x = (value) =>
      before.left +
      9 +
      ((value - before.min) / (before.max - before.min)) * (before.width - 18);
    await mouse('mousePressed', x(before.value), before.y);
    await mouse('mouseMoved', x((target + before.value) / 2), before.y);
    const midway = await evaluate(
      `(() => ({ value: Number(document.querySelector(${JSON.stringify(selector)}).value), visual: ${visualExpression} }))()`,
    );
    assert.notEqual(
      midway.visual,
      before.visual,
      `${selector} updates while moving`,
    );
    await mouse('mouseMoved', x(target), before.y);
    const during = await evaluate(
      `(() => ({ value: Number(document.querySelector(${JSON.stringify(selector)}).value), visual: ${visualExpression} }))()`,
    );
    assert.notEqual(
      during.value,
      before.value,
      `${selector} changes while held`,
    );
    assert.notEqual(
      during.visual,
      before.visual,
      `${selector} updates the artwork before release`,
    );
    assert.notEqual(
      during.visual,
      midway.visual,
      `${selector} keeps updating while moving`,
    );
    await mouse('mouseReleased', x(target), before.y);
    await until(
      'document.querySelector(".save-status")?.textContent.trim() === "Saved"',
    );
    return { before: before.value, after: during.value };
  };
  assert.equal(
    await evaluate(
      `document.querySelector('[aria-label="Remove shelf 1 from bookcase 1"]').disabled`,
    ),
    true,
  );
  const originalRows = await evaluate(
    '[...document.querySelectorAll("[data-shelf-canvas]")].map(row => row.dataset.shelfCanvas)',
  );
  await clickAt('[aria-label="Add shelf above shelf 2 in bookcase 1"]');
  await until('document.querySelectorAll("[data-shelf-canvas]").length === 4');
  await until(
    'document.querySelector(".save-status")?.textContent.trim() === "Saved"',
  );
  const middleRows = (
    await api(`/api/shelves/${shelfId}`)
  ).arrangement.bookcases[0].shelves.map((shelf) => shelf.id);
  assert.deepEqual(
    [middleRows[0], middleRows[2], middleRows[3]],
    originalRows,
    'The new shelf is directly above the chosen shelf',
  );
  await clickAt('[aria-label="Remove shelf 2 from bookcase 1"]');
  await until('document.querySelectorAll("[data-shelf-canvas]").length === 3');
  await until(
    'document.querySelector(".save-status")?.textContent.trim() === "Saved"',
  );
  await clickAt('[aria-label="Add shelf above shelf 1 in bookcase 1"]');
  await until('document.querySelectorAll("[data-shelf-canvas]").length === 4');
  await until(
    'document.querySelector(".save-status")?.textContent.trim() === "Saved"',
  );
  const topRows = (
    await api(`/api/shelves/${shelfId}`)
  ).arrangement.bookcases[0].shelves.map((shelf) => shelf.id);
  assert.deepEqual(
    topRows.slice(1),
    originalRows,
    'Adding above the first shelf creates a new top shelf',
  );
  await clickAt('[aria-label="Remove shelf 1 from bookcase 1"]');
  await until('document.querySelectorAll("[data-shelf-canvas]").length === 3');
  await until(
    'document.querySelector(".save-status")?.textContent.trim() === "Saved"',
  );
  await evaluate(
    'document.querySelector(\'[aria-label="Center bookshelf"]\')?.click()',
  );
  await evaluate('document.querySelector(".spine-button").click()');
  await until('!!document.querySelector(\'[aria-label="Book options"]\')');
  const key = async (name, modifiers = 0) => {
    for (const type of ['keyDown', 'keyUp'])
      await call('Input.dispatchKeyEvent', {
        type,
        key: name,
        code: name,
        modifiers,
      });
  };
  const saved = () =>
    until(
      'document.querySelector(".save-status")?.textContent.trim() === "Saved"',
    );
  // Drag a size handle and check that the spine follows before the release.
  const dragBookSize = async (kind, side, dx, dy, modifiers = 0) => {
    const size = () =>
      evaluate(
        `parseFloat(document.querySelector('.spine-button.selected').style.${side})`,
      );
    const point = await evaluate(
      `(() => { const r = document.querySelector('.size-handle[aria-label^="Change ${kind}"]').getBoundingClientRect(); return { x: r.x + r.width / 2, y: r.y + r.height / 2 }; })()`,
    );
    const before = await size();
    await mouse('mousePressed', point.x, point.y, modifiers);
    await mouse('mouseMoved', point.x + dx, point.y + dy, modifiers);
    const during = await size();
    assert.notEqual(during, before, `${kind} follows the pointer`);
    const label = await evaluate(
      "document.querySelector('.size-label')?.textContent",
    );
    assert.ok(label?.startsWith(`${during} mm`), 'The drag shows the size');
    await mouse('mouseReleased', point.x + dx, point.y + dy, modifiers);
    await saved();
    assert.equal(await size(), during);
    return { before, after: during, label };
  };
  const uprightHeight = await dragBookSize('height', 'height', 0, 24, 2);
  const uprightThickness = await dragBookSize('thickness', 'width', 9, 0, 2);
  const selectedBookId = await evaluate(
    'document.querySelector(".spine-button.selected").dataset.bookId',
  );
  const resizedUpright = (
    await api(`/api/shelves/${shelfId}`)
  ).arrangement.bookcases
    .flatMap((bookcase) =>
      bookcase.shelves.flatMap((shelf) =>
        shelf.items.flatMap((item) => item.books),
      ),
    )
    .find((book) => book.id === selectedBookId);
  assert.equal(resizedUpright.height, uprightHeight.after);
  assert.equal(resizedUpright.width, uprightThickness.after);
  const neighborHeight = await evaluate(
    'parseFloat(document.querySelector(".spine-button:not(.selected)").style.height)',
  );
  const near = uprightHeight.after - neighborHeight + 3;
  const free = await dragBookSize('height', 'height', 0, near, 2);
  assert.equal(free.after, neighborHeight - 3, 'Control turns snapping off');
  const snapped = await dragBookSize('height', 'height', 0, -1);
  assert.equal(snapped.after, neighborHeight, 'A size snaps to its neighbor');
  assert.match(snapped.label, /matches Shelf (first|second) book/);
  const heightNow = () =>
    evaluate(
      'parseFloat(document.querySelector(".spine-button.selected").style.height)',
    );
  await evaluate('document.querySelector(\'[aria-label="Undo"]\').click()');
  assert.equal(await heightNow(), free.after, 'Undo restores the size');
  await evaluate('document.querySelector(\'[aria-label="Redo"]\').click()');
  assert.equal(await heightNow(), neighborHeight, 'Redo applies it again');
  await evaluate('document.querySelector(".size-handle.top").focus()');
  await key('ArrowDown');
  assert.equal(await heightNow(), neighborHeight - 1);
  await key('ArrowUp');
  await saved();
  await evaluate(
    'document.querySelector(\'[aria-label="Close book options"]\').click()',
  );
  await evaluate(
    'document.querySelector(\'[aria-label="Set up bookcases"]\').click()',
  );
  await until('!!document.querySelector(".setup-panel")');
  await clickText('Add bookcase');
  await until('document.querySelectorAll(".bookcase").length === 2');
  await until(
    '!!document.querySelector(\'[aria-label="Remove empty bookcase 2"]\')',
  );
  await clickAt('[aria-label="Remove empty bookcase 2"]');
  await until('document.querySelectorAll(".bookcase").length === 1');
  await until(
    'document.querySelector(".save-status")?.textContent.trim() === "Saved"',
  );
  await evaluate(
    'document.querySelector(\'[aria-label="Center bookshelf"]\')?.click()',
  );
  const positions = await evaluate(`(() => {
    const books = [...document.querySelectorAll('.spine-button')].map(el => el.getBoundingClientRect());
    const row = document.querySelectorAll('[data-shelf-canvas]')[1].getBoundingClientRect();
    return { left: Math.min(...books.map(b => b.left)), right: Math.max(...books.map(b => b.right)), top: Math.min(...books.map(b => b.top)), bottom: Math.max(...books.map(b => b.bottom)), targetY: row.bottom - 70 };
  })()`);
  const wallTopBeforeSelection = await evaluate(
    'document.querySelector(".wall-viewport").getBoundingClientRect().top',
  );
  await mouse('mousePressed', positions.left - 3, positions.top - 3, 2);
  await mouse('mouseMoved', positions.right + 3, positions.bottom + 3, 2);
  await until(
    'document.querySelectorAll(".spine-button.selected").length === 2',
  );
  assert.equal(
    await evaluate('document.querySelector(".dock-title").textContent'),
    '2 books',
  );
  assert.equal(
    await evaluate(
      'document.querySelector(".wall-viewport").getBoundingClientRect().top',
    ),
    wallTopBeforeSelection,
  );
  await mouse('mouseReleased', positions.right + 3, positions.bottom + 3, 2);
  await until(
    'document.querySelectorAll(".spine-button.selected").length === 2',
  );
  await mouse('mousePressed', positions.left - 12, positions.top - 3, 2);
  await mouse('mouseMoved', positions.left - 8, positions.top + 1, 2);
  await until(
    'document.querySelectorAll(".spine-button.selected").length === 0',
  );
  await call('Input.dispatchKeyEvent', {
    type: 'keyDown',
    key: 'Escape',
    code: 'Escape',
    modifiers: 2,
  });
  await mouse('mouseReleased', positions.left - 8, positions.top + 1, 2);
  await until(
    'document.querySelectorAll(".spine-button.selected").length === 2',
  );
  await call('Input.dispatchKeyEvent', {
    type: 'keyDown',
    key: 'Escape',
    code: 'Escape',
  });
  await until(
    'document.querySelectorAll(".spine-button.selected").length === 0',
  );
  await mouse('mousePressed', positions.left - 3, positions.top - 3, 2);
  await mouse('mouseMoved', positions.right + 3, positions.bottom + 3, 2);
  await mouse('mouseReleased', positions.right + 3, positions.bottom + 3, 2);
  await until(
    'document.querySelectorAll(".spine-button.selected").length === 2',
  );
  await mouse('mousePressed', positions.left + 10, positions.targetY);
  await mouse('mouseReleased', positions.left + 10, positions.targetY);
  await until(
    'document.querySelectorAll(".spine-button.selected").length === 0',
  );
  await evaluate('document.querySelector(".wall-viewport").focus()');
  for (const key of ['Space', 'Escape']) {
    await call('Input.dispatchKeyEvent', {
      type: 'keyDown',
      key: key === 'Space' ? ' ' : key,
      code: key,
    });
    assert.equal(
      await evaluate(
        'getComputedStyle(document.querySelector(".wall-viewport")).outlineStyle',
      ),
      'none',
    );
    await call('Input.dispatchKeyEvent', {
      type: 'keyUp',
      key: key === 'Space' ? ' ' : key,
      code: key,
    });
  }
  assert.ok(
    await evaluate(
      'document.querySelector(\'[aria-label="Add picture"]\')?.children.length === 1',
    ),
  );
  await mouse('mousePressed', positions.left - 3, positions.top - 3, 2);
  await mouse('mouseMoved', positions.right + 3, positions.bottom + 3, 2);
  await until(
    'document.querySelectorAll(".spine-button.selected").length === 2',
  );
  await mouse('mouseReleased', positions.right + 3, positions.bottom + 3, 2);
  const from = await evaluate(
    `(() => { const r = document.querySelector('.spine-button.selected').getBoundingClientRect(); return { x: r.left + r.width / 2, y: r.top + r.height / 2 }; })()`,
  );
  const selectedRects = await evaluate(`Object.fromEntries(
    [...document.querySelectorAll('.spine-button.selected')].map((el) => {
      const r = el.getBoundingClientRect();
      return [el.dataset.bookId, { left: r.left, top: r.top, width: r.width, height: r.height }];
    }),
  )`);
  await mouse('mousePressed', from.x, from.y);
  await mouse('mouseMoved', from.x, positions.targetY);
  await until(
    'document.querySelectorAll(".group-ghost .ghost-book").length === 2',
  );
  const ghostRects = await evaluate(`Object.fromEntries(
    [...document.querySelectorAll('.group-ghost .ghost-book')].map((el) => {
      const r = el.getBoundingClientRect();
      return [el.dataset.ghostBookId, { left: r.left, top: r.top, width: r.width, height: r.height }];
    }),
  )`);
  for (const [id, original] of Object.entries(selectedRects)) {
    const preview = ghostRects[id];
    assert.ok(preview, 'Every selected book appears in the drag preview');
    assert.ok(Math.abs(preview.left - original.left) < 2);
    assert.ok(
      Math.abs(preview.top - original.top - (positions.targetY - from.y)) < 2,
    );
    assert.ok(Math.abs(preview.width - original.width) < 2);
    assert.ok(Math.abs(preview.height - original.height) < 2);
  }
  await mouse('mouseReleased', from.x, positions.targetY);
  await until('!document.querySelector(".group-ghost")');
  await until(
    'document.querySelector(".save-status")?.textContent.trim() === "Saved"',
  );
  const moved = await api(`/api/shelves/${shelfId}`);
  assert.equal(moved.arrangement.bookcases[0].shelves[1].items.length, 2);
  const resizeStart = await evaluate(`(() => {
    const handle = document.querySelector('.height-handle').getBoundingClientRect();
    const shelf = document.querySelector('[data-shelf-canvas]').getBoundingClientRect();
    return { x: handle.left + handle.width / 2, y: handle.top + handle.height / 2, top: shelf.top, bottom: shelf.bottom, height: shelf.height };
  })()`);
  await mouse('mousePressed', resizeStart.x, resizeStart.y);
  await mouse('mouseMoved', resizeStart.x, resizeStart.y - 20);
  await until(
    `document.querySelector('[data-shelf-canvas]').getBoundingClientRect().height > ${resizeStart.height}`,
  );
  const resizedShelf = await evaluate(
    `(() => { const rect = document.querySelector('[data-shelf-canvas]').getBoundingClientRect(); return { top: rect.top, bottom: rect.bottom }; })()`,
  );
  assert.ok(
    resizedShelf.top < resizeStart.top,
    'Dragging the top upward increases shelf height',
  );
  assert.ok(
    Math.abs(resizedShelf.bottom - resizeStart.bottom) < 1,
    'Shelf bottom remains fixed while resizing',
  );
  await mouse('mouseReleased', resizeStart.x, resizeStart.y - 20);
  await until(
    'document.querySelector(".save-status")?.textContent.trim() === "Saved"',
  );
  const cancelResizeStart = await evaluate(
    `(() => { const handle = document.querySelector('.height-handle').getBoundingClientRect(); const shelf = document.querySelector('[data-shelf-canvas]').getBoundingClientRect(); return { x: handle.left + handle.width / 2, y: handle.top + handle.height / 2, top: shelf.top, bottom: shelf.bottom, height: shelf.height }; })()`,
  );
  await mouse('mousePressed', cancelResizeStart.x, cancelResizeStart.y);
  await mouse('mouseMoved', cancelResizeStart.x, cancelResizeStart.y - 12);
  await until(
    `document.querySelector('[data-shelf-canvas]').getBoundingClientRect().height > ${cancelResizeStart.height}`,
  );
  await call('Input.dispatchKeyEvent', {
    type: 'keyDown',
    key: 'Escape',
    code: 'Escape',
  });
  await mouse('mouseReleased', cancelResizeStart.x, cancelResizeStart.y - 12);
  const afterCancelResize = await evaluate(
    `(() => { const rect = document.querySelector('[data-shelf-canvas]').getBoundingClientRect(); return { top: rect.top, bottom: rect.bottom }; })()`,
  );
  assert.ok(
    Math.abs(afterCancelResize.top - cancelResizeStart.top) < 1 &&
      Math.abs(afterCancelResize.bottom - cancelResizeStart.bottom) < 1,
    'Cancel restores shelf and camera position',
  );
  const beforeKeyboardResize = await evaluate(
    'document.querySelector(".height-handle").closest(".shelf-control-viewport").getBoundingClientRect().height',
  );
  await evaluate('document.querySelector(".height-handle").focus()');
  const bottomBeforeKeyboardResize = await evaluate(
    'document.querySelector("[data-shelf-canvas]").getBoundingClientRect().bottom',
  );
  await call('Input.dispatchKeyEvent', {
    type: 'keyDown',
    key: 'ArrowUp',
    code: 'ArrowUp',
  });
  await call('Input.dispatchKeyEvent', {
    type: 'keyUp',
    key: 'ArrowUp',
    code: 'ArrowUp',
  });
  await until(
    `document.querySelector(".height-handle").closest(".shelf-control-viewport").getBoundingClientRect().height > ${beforeKeyboardResize}`,
  );
  assert.ok(
    Math.abs(
      (await evaluate(
        'document.querySelector("[data-shelf-canvas]").getBoundingClientRect().bottom',
      )) - bottomBeforeKeyboardResize,
    ) < 1,
    'Keyboard resizing keeps the bottom fixed',
  );
  await call('Input.dispatchKeyEvent', {
    type: 'keyDown',
    key: 'ArrowDown',
    code: 'ArrowDown',
  });
  await call('Input.dispatchKeyEvent', {
    type: 'keyUp',
    key: 'ArrowDown',
    code: 'ArrowDown',
  });
  const beforeKeyboardWidth = await evaluate(
    'document.querySelector(".bookcase").getBoundingClientRect().width',
  );
  await evaluate('document.querySelector(".width-handle").focus()');
  await call('Input.dispatchKeyEvent', {
    type: 'keyDown',
    key: 'ArrowRight',
    code: 'ArrowRight',
  });
  await call('Input.dispatchKeyEvent', {
    type: 'keyUp',
    key: 'ArrowRight',
    code: 'ArrowRight',
  });
  await until(
    `document.querySelector(".bookcase").getBoundingClientRect().width > ${beforeKeyboardWidth}`,
  );
  await call('Input.dispatchKeyEvent', {
    type: 'keyDown',
    key: 'ArrowLeft',
    code: 'ArrowLeft',
  });
  await call('Input.dispatchKeyEvent', {
    type: 'keyUp',
    key: 'ArrowLeft',
    code: 'ArrowLeft',
  });
  await until(
    'document.querySelector(".save-status")?.textContent.trim() === "Saved"',
  );
  const afterResize = await api(`/api/shelves/${shelfId}`);
  const row = afterResize.arrangement.bookcases[0].shelves[1];
  row.items = [
    { x: 2, horizontal: true, books: row.items.flatMap((item) => item.books) },
  ];
  await api(`/api/shelves/${shelfId}`, 'PUT', {
    revision: afterResize.revision,
    token: afterResize.token,
    arrangement: afterResize.arrangement,
  });
  await evaluate('window.__beforeStackReload = true');
  await call('Page.reload');
  await until('window.__beforeStackReload !== true');
  await until('document.querySelectorAll(".spine-button").length === 2');
  await evaluate(
    'document.querySelector(\'[aria-label="Edit shelves"]\').click()',
  );
  await evaluate('document.querySelector(".spine-button").click()');
  await until('!!document.querySelector(\'[aria-label="Book options"]\')');
  const bookHeight = await dragBookSize('height', 'width', -20, 0, 2);
  const bookThickness = await dragBookSize('thickness', 'height', 0, 6, 2);
  assert.ok(
    bookHeight.after < bookHeight.before &&
      bookThickness.after < bookThickness.before,
  );
  await clickText('Right');
  await until(
    'document.querySelector(".save-status")?.textContent.trim() === "Saved"',
  );
  const staggered = await api(`/api/shelves/${shelfId}`);
  assert.deepEqual(
    staggered.arrangement.bookcases[0].shelves[1].items[0].books.map(
      (book) => book.offsetX,
    ),
    [5, 0],
  );
  await evaluate(
    'document.querySelector(\'[aria-label="Close book options"]\').click()',
  );
  await clickAt('[aria-label="Zoom out"]');
  const stackBounds = await evaluate(`(() => {
    const books = [...document.querySelectorAll('.spine-button')].map(el => el.getBoundingClientRect());
    return { left: Math.min(...books.map(r => r.left)), right: Math.max(...books.map(r => r.right)), top: Math.min(...books.map(r => r.top)), bottom: Math.max(...books.map(r => r.bottom)) };
  })()`);
  await mouse('mousePressed', stackBounds.left - 3, stackBounds.top - 3, 2);
  await mouse('mouseMoved', stackBounds.right + 3, stackBounds.bottom + 3, 2);
  await mouse(
    'mouseReleased',
    stackBounds.right + 3,
    stackBounds.bottom + 3,
    2,
  );
  await until(
    'document.querySelectorAll(".spine-button.selected").length === 2',
  );
  const stackRects = await evaluate(`Object.fromEntries(
    [...document.querySelectorAll('.spine-button.selected')].map(el => {
      const r = el.getBoundingClientRect();
      return [el.dataset.bookId, { left: r.left, top: r.top, width: r.width, height: r.height }];
    }),
  )`);
  const stackStart = await evaluate(`(() => {
    const r = document.querySelector('.spine-button.selected').getBoundingClientRect();
    return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
  })()`);
  await mouse('mousePressed', stackStart.x, stackStart.y);
  await mouse('mouseMoved', stackStart.x + 40, stackStart.y + 20);
  await until(
    'document.querySelectorAll(".group-ghost .ghost-book").length === 2',
  );
  const stackGhosts = await evaluate(`Object.fromEntries(
    [...document.querySelectorAll('.group-ghost .ghost-book')].map(el => {
      const r = el.getBoundingClientRect();
      return [el.dataset.ghostBookId, { left: r.left, top: r.top, width: r.width, height: r.height, horizontal: !!el.querySelector('.shelf-spine.horizontal') }];
    }),
  )`);
  for (const [id, original] of Object.entries(stackRects)) {
    const preview = stackGhosts[id];
    assert.ok(
      preview?.horizontal,
      'Stacked books stay horizontal in the preview',
    );
    assert.ok(Math.abs(preview.left - original.left - 40) < 2);
    assert.ok(Math.abs(preview.top - original.top - 20) < 2);
    assert.ok(Math.abs(preview.width - original.width) < 2);
    assert.ok(Math.abs(preview.height - original.height) < 2);
  }
  await call('Input.dispatchKeyEvent', {
    type: 'keyDown',
    key: 'Escape',
    code: 'Escape',
  });
  await mouse('mouseReleased', stackStart.x + 40, stackStart.y + 20);
  await until('!document.querySelector(".group-ghost")');
  assert.deepEqual(
    (await api(`/api/shelves/${shelfId}`)).arrangement,
    staggered.arrangement,
  );
  await clickAt('[aria-label="Reset zoom"]');
  await call('Input.dispatchKeyEvent', {
    type: 'keyDown',
    key: 'Escape',
    code: 'Escape',
  });
  async function dragStackTo(rowIndex) {
    const point = await evaluate(
      `(() => { const handle = document.querySelector('.stack-handle').getBoundingClientRect(); const row = document.querySelectorAll('[data-shelf-canvas]')[${rowIndex}].getBoundingClientRect(); return { x: handle.left + handle.width / 2, y: handle.top + handle.height / 2, targetY: row.bottom - 55 }; })()`,
    );
    await mouse('mousePressed', point.x, point.y);
    await mouse('mouseMoved', point.x, point.targetY);
    await mouse('mouseReleased', point.x, point.targetY);
    await until(
      'document.querySelector(".save-status")?.textContent.trim() === "Saved"',
    );
  }
  await dragStackTo(0);
  assert.equal(
    (await api(`/api/shelves/${shelfId}`)).arrangement.bookcases[0].shelves[0]
      .items[0].books.length,
    2,
  );
  await dragStackTo(1);
  assert.equal(
    (await api(`/api/shelves/${shelfId}`)).arrangement.bookcases[0].shelves[1]
      .items[0].books.length,
    2,
  );
  const emptyPoint = await evaluate(
    `(() => { const r = document.querySelector('[data-shelf-canvas]').getBoundingClientRect(); return { x: r.left + 40, y: r.bottom - 50 }; })()`,
  );
  await mouse('mousePressed', emptyPoint.x, emptyPoint.y);
  await mouse('mouseReleased', emptyPoint.x, emptyPoint.y);
  await until('!document.querySelector(\'[aria-label="Book options"]\')');
  await evaluate('document.querySelector(".spine-button").click()');
  await until('!!document.querySelector(\'[aria-label="Book options"]\')');
  await call('Input.dispatchKeyEvent', {
    type: 'keyDown',
    key: 'Escape',
    code: 'Escape',
  });
  await until('!document.querySelector(\'[aria-label="Book options"]\')');
  const pictureFile = path.join(profile, 'decoration.png');
  await writeFile(
    pictureFile,
    await sharp({
      create: { width: 60, height: 40, channels: 4, background: '#d37e41' },
    })
      .png()
      .toBuffer(),
  );
  const documentNode = await call('DOM.getDocument');
  const fileInput = await call('DOM.querySelector', {
    nodeId: documentNode.root.nodeId,
    selector: 'input[type=file]',
  });
  await call('DOM.setFileInputFiles', {
    nodeId: fileInput.nodeId,
    files: [pictureFile],
  });
  await until('!!document.querySelector(".shelf-picture img")');
  await until(
    'document.querySelector(".save-status")?.textContent.trim() === "Saved"',
  );
  const handlesAbovePicture = await evaluate(`(() => {
    const picture = document.querySelector('.shelf-picture');
    const previous = picture.getAttribute('style');
    const viewport = document.querySelector('.wall-viewport').getBoundingClientRect();
    Object.assign(picture.style, { left: '0px', top: '0px', width: viewport.width + 'px', height: viewport.height + 'px', transform: 'none' });
    const result = ['.bookcase-move-handle', '.height-handle', '.width-handle', '.stack-handle', '.shelf-action'].map(selector => {
      const button = document.querySelector(selector); const rect = button.getBoundingClientRect();
      return { selector, accessible: document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2)?.closest('button') === button };
    });
    picture.setAttribute('style', previous);
    return result;
  })()`);
  assert.deepEqual(
    handlesAbovePicture.filter((item) => !item.accessible),
    [],
    'Shelf controls remain above pictures',
  );
  const emptyPicturePoint = await evaluate(
    `(() => { const r = document.querySelector('[data-shelf-canvas]').getBoundingClientRect(); return { x: r.left + 15, y: r.top + 60 }; })()`,
  );
  await mouse('mousePressed', emptyPicturePoint.x, emptyPicturePoint.y);
  await mouse('mouseReleased', emptyPicturePoint.x, emptyPicturePoint.y);
  await until('!document.querySelector(\'[aria-label="Picture options"]\')');
  const pictureHit = () =>
    evaluate(
      `(() => { const picture = document.querySelector('.shelf-picture'); const r = picture.getBoundingClientRect(); for (const dx of [.25, .5, .75]) for (const dy of [.25, .5, .75]) { const x = r.left + r.width * dx, y = r.top + r.height * dy; if (document.elementFromPoint(x, y)?.closest('.shelf-picture') === picture) return { x, y }; } return null; })()`,
    );
  const selectPicturePoint = await pictureHit();
  assert.ok(
    selectPicturePoint,
    'Picture has an accessible area around the controls',
  );
  await mouse('mousePressed', selectPicturePoint.x, selectPicturePoint.y);
  await mouse('mouseReleased', selectPicturePoint.x, selectPicturePoint.y);
  await until('!!document.querySelector(\'[aria-label="Picture options"]\')');
  await call('Input.dispatchKeyEvent', {
    type: 'keyDown',
    key: 'Escape',
    code: 'Escape',
  });
  await until('!document.querySelector(\'[aria-label="Picture options"]\')');
  await mouse('mousePressed', selectPicturePoint.x, selectPicturePoint.y);
  await mouse('mouseReleased', selectPicturePoint.x, selectPicturePoint.y);
  await until('!!document.querySelector(\'[aria-label="Picture options"]\')');
  const pictureSize = await dragSliderLive(
    '[aria-label="Picture options"] label:nth-of-type(1) input[type=range]',
    'document.querySelector(".shelf-picture").style.width',
    'larger',
  );
  const pictureRotation = await dragSliderLive(
    '[aria-label="Picture options"] label:nth-of-type(2) input[type=range]',
    'document.querySelector(".shelf-picture").style.transform',
    'larger',
  );
  assert.ok(
    pictureSize.after > pictureSize.before &&
      pictureRotation.after > pictureRotation.before,
  );
  const beforeDrag = await api(`/api/shelves/${shelfId}`);
  const picturePoint = await pictureHit();
  await mouse('mousePressed', picturePoint.x, picturePoint.y);
  await mouse('mouseMoved', picturePoint.x + 40, picturePoint.y - 30);
  await mouse('mouseReleased', picturePoint.x + 40, picturePoint.y - 30);
  await until(
    'document.querySelector(".save-status")?.textContent.trim() === "Saved"',
  );
  const afterDrag = await api(`/api/shelves/${shelfId}`);
  assert.ok(
    afterDrag.arrangement.pictures[0].x > beforeDrag.arrangement.pictures[0].x,
  );
  assert.ok(
    afterDrag.arrangement.pictures[0].y > beforeDrag.arrangement.pictures[0].y,
  );
  const canceledPoint = await pictureHit();
  await mouse('mousePressed', canceledPoint.x, canceledPoint.y);
  await mouse('mouseMoved', canceledPoint.x + 25, canceledPoint.y);
  await call('Input.dispatchKeyEvent', {
    type: 'keyDown',
    key: 'Escape',
    code: 'Escape',
  });
  await mouse('mouseReleased', canceledPoint.x + 25, canceledPoint.y);
  const afterCancel = await api(`/api/shelves/${shelfId}`);
  assert.equal(
    afterCancel.arrangement.pictures[0].x,
    afterDrag.arrangement.pictures[0].x,
  );
  await evaluate(
    `(() => { const input = document.querySelector('[aria-label="Picture options"] input[type=range]'); input.value = '300'; input.dispatchEvent(new Event('input', { bubbles: true })); })()`,
  );
  await until(
    'document.querySelector(".shelf-picture").style.width === "300px"',
  );
  await evaluate(
    'document.querySelector(\'[aria-label="Picture options"] input[type=range]\').dispatchEvent(new Event("change", { bubbles: true }))',
  );
  await evaluate(
    `(() => { const input = document.querySelectorAll('[aria-label="Picture options"] input[type=range]')[1]; input.value = '45'; input.dispatchEvent(new Event('change', { bubbles: true })); })()`,
  );
  await until(
    'document.querySelector(".save-status")?.textContent.trim() === "Saved"',
  );
  let decorated = await api(`/api/shelves/${shelfId}`);
  assert.equal(decorated.arrangement.pictures[0].width, 300);
  assert.equal(decorated.arrangement.pictures[0].rotation, 45);
  const retainedPictureId = decorated.arrangement.pictures[0].id;
  const differentPicture = path.join(profile, 'other-decoration.png');
  await writeFile(
    differentPicture,
    await sharp({
      create: { width: 40, height: 30, channels: 4, background: '#527c97' },
    })
      .png()
      .toBuffer(),
  );
  for (const file of [pictureFile, differentPicture]) {
    await call('DOM.setFileInputFiles', {
      nodeId: fileInput.nodeId,
      files: [file],
    });
    await until('document.querySelectorAll(".shelf-picture").length === 2');
    await until(
      'document.querySelector(".save-status")?.textContent.trim() === "Saved"',
    );
    await clickText('Remove picture');
    await until(
      '/Saved|Could not save/.test(document.querySelector(".save-status")?.textContent ?? "")',
    );
    assert.equal(
      await evaluate(
        'document.querySelector(".save-status").textContent.trim()',
      ),
      'Saved',
      'Removing one of multiple pictures saves successfully',
    );
    decorated = await api(`/api/shelves/${shelfId}`);
    assert.deepEqual(
      decorated.arrangement.pictures.map((picture) => picture.id),
      [retainedPictureId],
    );
  }
  await call('Page.reload');
  await until('document.querySelectorAll(".shelf-picture").length === 1');
  const edgeCase = decorated.arrangement.bookcases[0];
  const edgeBooks = edgeCase.shelves.flatMap((shelf) =>
    shelf.items.flatMap((item) => item.books),
  );
  for (const shelf of edgeCase.shelves) shelf.items = [];
  edgeCase.shelves[0].height = edgeBooks[0].height + 14;
  edgeCase.shelves[0].items = [
    {
      x: edgeCase.width - edgeBooks[0].width - 2,
      horizontal: false,
      books: [{ ...edgeBooks[0], offsetX: 0 }],
    },
  ];
  decorated.arrangement.bookcases.push({
    id: 'edge-case',
    width: edgeCase.width,
    shelves: [
      {
        id: 'edge-row',
        height: edgeBooks[1].height + 14,
        items: [
          { x: 2, horizontal: false, books: [{ ...edgeBooks[1], offsetX: 0 }] },
        ],
      },
    ],
  });
  decorated.arrangement.bookcases.push({
    id: 'narrow-case',
    width: 120,
    shelves: [{ id: 'narrow-row', height: 245, items: [] }],
  });
  await api(`/api/shelves/${shelfId}`, 'PUT', {
    revision: decorated.revision,
    token: decorated.token,
    arrangement: decorated.arrangement,
  });
  await evaluate('window.__shelfBeforeReload = true');
  await call('Page.reload');
  await until('window.__shelfBeforeReload !== true');
  await until('document.querySelector(".shelf-picture img")?.naturalWidth > 0');
  assert.equal(
    await evaluate('document.querySelector(".shelf-picture").style.width'),
    '300px',
  );
  assert.ok(
    await evaluate(
      'document.querySelector(".shelf-picture").style.transform.includes("rotate(45deg)")',
    ),
  );
  const edges = await evaluate(`(() => {
    const rows = [document.querySelector('[data-shelf-canvas]'), document.querySelector('[data-shelf-canvas="edge-row"]')];
    return rows.map(row => { const frame = row.getBoundingClientRect(); const book = row.querySelector('.spine-button').getBoundingClientRect(); return { left: frame.left, right: frame.right, top: frame.top, bottom: frame.bottom, bookLeft: book.left, bookRight: book.right, bookTop: book.top, bookBottom: book.bottom }; });
  })()`);
  for (const edge of edges) {
    assert.ok(
      edge.bookLeft >= edge.left && edge.bookRight <= edge.right,
      'A book stays inside both side borders',
    );
    assert.ok(
      edge.bookTop >= edge.top && edge.bookBottom <= edge.bottom - 14,
      'A book stays between the top border and the shelf',
    );
  }
  assert.ok(
    edges[1].left - edges[0].right >= 9.9,
    'Neighboring bookcases leave room for their outside borders',
  );
  await evaluate(
    'document.querySelector(\'[aria-label="Edit shelves"]\').click()',
  );
  const compactControls = await evaluate(`(() => {
    const root = document.querySelector('[data-control-case-id="narrow-case"]');
    const grip = root.querySelector('.height-handle').getBoundingClientRect();
    const plus = root.querySelector('.shelf-action').getBoundingClientRect();
    return { overlaps: grip.left < plus.right && plus.left < grip.right && grip.top < plus.bottom && plus.top < grip.bottom, hitsPlus: document.elementFromPoint(plus.x + plus.width / 2, plus.y + plus.height / 2)?.closest('button') === root.querySelector('.shelf-action') };
  })()`);
  assert.equal(
    compactControls.overlaps,
    false,
    'Narrow bookcase controls do not overlap',
  );
  assert.equal(
    compactControls.hitsPlus,
    true,
    'Narrow bookcase add control is clickable',
  );
  await call('Page.navigate', { url: `${base}/settings/appearance` });
  await until('!!document.querySelector(\'[aria-label="Bookshelf color"]\')');
  await until(
    'document.querySelector(\'[aria-label^="Use guage_dark as fixed theme"]\')?.getAttribute("aria-pressed") === "true"',
  );
  await call('Emulation.setEmulatedMedia', {
    features: [{ name: 'prefers-color-scheme', value: 'light' }],
  });
  await until(
    'document.querySelector(\'[aria-label^="Use guage_light as fixed theme"]\')?.getAttribute("aria-pressed") === "true"',
  );
  await call('Emulation.setEmulatedMedia', {
    features: [{ name: 'prefers-color-scheme', value: 'dark' }],
  });
  await until(
    'document.querySelector(\'[aria-label^="Use guage_dark as fixed theme"]\')?.getAttribute("aria-pressed") === "true"',
  );
  await evaluate(
    'document.querySelector(\'[aria-label="Bookcase design"] button:last-child\').click()',
  );
  await evaluate(
    'document.querySelector(\'[aria-label="Bookshelf texture"] button:last-child\').click()',
  );
  await until(
    'document.querySelector(\'[aria-label="Bookshelf texture"] button:last-child\').getAttribute("aria-pressed") === "true"',
  );
  await evaluate(
    `(() => { const input = document.querySelector('[aria-label="Bookshelf color"]'); input.value = '#305a72'; input.dispatchEvent(new Event('input', { bubbles: true })); input.dispatchEvent(new Event('change', { bubbles: true })); })()`,
  );
  await waitFor(async () => {
    const response = await api('/api/settings');
    const style = response.data.userSettings?.settings?.bookshelfStyle;
    return (
      style?.design === 'floating' &&
      style.color === '#305a72' &&
      style.texture === 'smooth'
    );
  }, 'bookshelf appearance to save');
  await writeFile(
    path.join(tmpdir(), 'delb-bookshelf-settings.png'),
    Buffer.from(
      (await call('Page.captureScreenshot', { format: 'png' })).data,
      'base64',
    ),
  );
  await call('Page.navigate', { url: `${base}/shelves/${shelfId}` });
  await until('!!document.querySelector(".shelf-picture img")');
  assert.equal(
    await evaluate(
      'document.querySelector(".bookshelf-view").dataset.shelfDesign',
    ),
    'floating',
  );
  assert.equal(
    await evaluate(
      'document.querySelector(".bookshelf-view").style.getPropertyValue("--shelf-color")',
    ),
    '#305a72',
  );
  assert.equal(
    await evaluate(
      'document.querySelector(".bookshelf-view").style.getPropertyValue("--shelf-grain")',
    ),
    'none',
  );
  await evaluate(
    'document.querySelector(\'[aria-label="Edit shelves"]\').click()',
  );
  const finalPicturePoint = await pictureHit();
  assert.ok(finalPicturePoint);
  await mouse('mousePressed', finalPicturePoint.x, finalPicturePoint.y);
  await mouse('mouseReleased', finalPicturePoint.x, finalPicturePoint.y);
  await until('!!document.querySelector(\'[aria-label="Picture options"]\')');
  await clickText('Remove picture');
  await until(
    'document.querySelector(".save-status")?.textContent.trim() === "Saved"',
  );
  assert.deepEqual(
    (await api(`/api/shelves/${shelfId}`)).arrangement.pictures,
    [],
  );
  await call('Page.reload');
  await until('!!document.querySelector(".wall-viewport")');
  assert.equal(
    await evaluate('document.querySelectorAll(".shelf-picture").length'),
    0,
  );
  assert.equal(exceptions.length, 0, JSON.stringify(exceptions));
  assert.deepEqual(hydrationWarnings, []);
  console.log(
    'PASS personal Shelves, selection, group move, stack offset, and picture editing',
  );
} finally {
  await close();
}
