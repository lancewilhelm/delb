// Journey: the search window, driven with the keyboard, the pointer, and a
// phone. It checks what Enter opens, the book preview, settings that change in
// place, the scroll bar colors, and what each role and a guest can find.
//
//   scripts/drive.sh <run-name> search-window.mjs
//
// Needs a fresh run: registration must be the installation's first account.
import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { setTimeout as delay } from 'node:timers/promises';
import { journey } from '../cdp.mjs';

const library = [
  ['The Dark Grid', 'Ines Halloran'],
  ['Star Atlas for Beginners', 'Ines Halloran'],
  ['Mara Finch', 'Odile Marsh'],
  ['The Lantern Keepers', 'Mara Finch'],
  ['Sidebar Conversations', 'Mara Finch'],
  ['Cover Story', 'Wendell Oake'],
  ['Darker Rivers', 'Jun Abara'],
  ['The Random Garden', 'Priya Kestrel'],
];
const password = randomBytes(12).toString('hex');
const isbn = '9781402894626';

await journey('search-window', {}, async (ui) => {
  const { q, byText, byLabel } = ui;
  const mac = await ui.evaluate(`/Mac/.test(navigator.platform)`);
  const input = q('.search-window input[role=combobox]');
  const opened = `!!${input}`;
  const dialog = q('.search-window');

  async function shortcut(key, shift = false) {
    const code = `Key${key.toUpperCase()}`;
    const modifiers = (mac ? 4 : 2) + (shift ? 8 : 0);
    for (const type of ['rawKeyDown', 'keyUp'])
      await ui.call('Input.dispatchKeyEvent', {
        type,
        key: shift ? key.toUpperCase() : key,
        code,
        modifiers,
        windowsVirtualKeyCode: key.toUpperCase().charCodeAt(0),
      });
  }
  const keyCodes = {
    Enter: 13,
    Escape: 27,
    ArrowUp: 38,
    ArrowDown: 40,
    ArrowRight: 39,
    ArrowLeft: 37,
    Backspace: 8,
    Tab: 9,
    Delete: 46,
  };
  const press = (key) => ui.press(key, key, keyCodes[key]);
  const type = (text) => ui.call('Input.insertText', { text });
  const currentName = () =>
    ui.evaluate(
      `document.querySelector('.search-row.is-current .search-row-name')?.textContent`,
    );
  const settled = `document.querySelector('#search-window-options')?.getAttribute('aria-busy') === 'false'`;
  // The button shows only once the pointer reaches its row, and the row moves
  // while the window changes width.
  async function clickEye(title) {
    const eye = q(`.search-row [aria-label="Preview ${title}"]`);
    await delay(300);
    const at = await ui.evaluate(
      `(() => { const r = ${eye}.getBoundingClientRect(); return { x: r.x + 9, y: r.y + 9 }; })()`,
    );
    await ui.call('Input.dispatchMouseEvent', { type: 'mouseMoved', ...at });
    await ui.until(`getComputedStyle(${eye}).visibility === 'visible'`);
    await ui.click(eye);
  }
  async function reopen(text) {
    if (await ui.evaluate(opened)) {
      await shortcut('k');
      await ui.until(`!${dialog}`, 'closed');
    }
    await shortcut('k');
    await ui.until(
      `document.activeElement === ${input} && ${opened}`,
      'open and focused',
    );
    if (text) {
      await type(text);
      await ui.until(settled, `results for ${text}`);
    }
  }
  const background = (selector) =>
    ui.evaluate(`getComputedStyle(${q(selector)}).backgroundColor`);

  // --- Setup
  await ui.navigate('/');
  await ui.until(`location.pathname === '/register'`, 'register');
  const owner = 'search-owner@example.invalid';
  await ui.fill(q('input[placeholder="name"]'), 'Search Owner');
  await ui.fill(q('input[placeholder="email"]'), owner);
  await ui.fill(q('input[placeholder="password"]'), password);
  await ui.fill(q('input[placeholder="retype password"]'), password);
  await ui.click(byText('button', 'Register'));
  await ui.until(`location.pathname === '/'`, 'dashboard');
  const ids = {};
  for (const [title, author] of library) {
    const created = await ui.api('/api/books', {
      method: 'POST',
      body: {
        title,
        authors: [author],
        ...(title === 'The Dark Grid'
          ? {
              description:
                '<p>A line engineer keeps the last power station alive.</p>',
              pages: 342,
              seriesName: 'Halloran Charts',
              identifiers: `isbn_13:${isbn}`,
            }
          : {}),
      },
    });
    assert.equal(created.status, 200, created.text);
    ids[title] = created.json.data.book.id;
  }
  const status = await ui.api(`/api/books/${ids['The Dark Grid']}/status`, {
    method: 'POST',
    body: { status: 'reading' },
  });
  assert.equal(status.status, 200, status.text);
  const shelf = await ui.api('/api/shelves', {
    method: 'POST',
    body: { name: 'Dark winter reads' },
  });
  assert.equal(shelf.status, 200, shelf.text);

  const link = await ui.api(`/api/books/${ids['The Dark Grid']}/share-links`, {
    method: 'POST',
    body: { expiresInMinutes: 60 },
  });
  assert.ok(link.status < 300, link.text);

  // --- The empty window
  await ui.navigate('/books');
  await ui.until(byLabel('Search and commands'), 'header button');
  assert.equal(
    await ui.evaluate(
      `document.querySelectorAll('.app-header-right button').length`,
    ),
    1,
  );
  await ui.click(byLabel('Search and commands'));
  await ui.until(
    `${dialog}?.innerText.includes('Continue reading') && ${dialog}.innerText.includes('The Dark Grid')`,
    'Continue reading',
  );
  await ui.proof('01-empty');
  ui.pass('one header button opens the window with the book in progress');

  // --- What Enter opens
  for (const [text, name] of [
    ['ines', 'Ines Halloran'],
    ['mara finch', 'Mara Finch'],
    ['read', 'Dark winter reads'],
    ['backup', 'Backups'],
    ['cover gl', 'Cover gloss'],
    [isbn, 'The Dark Grid'],
  ]) {
    await reopen(text);
    assert.equal(await currentName(), name, text);
  }
  await reopen('mara finch');
  await ui.proof('02-author-first');
  await press('Enter');
  await ui.until(`location.pathname.startsWith('/authors/')`, 'author page');
  ui.pass('an exact author name beats a book with the same title');

  for (const text of ['The Lantern Keepers', isbn]) {
    await reopen();
    await type(text);
    await press('Enter');
    const title = text === isbn ? 'The Dark Grid' : text;
    await ui.until(
      `location.pathname === '/books/${ids[title]}'`,
      `fast Enter opens ${title}`,
    );
  }
  ui.pass('Enter right after typing or scanning waits, then opens the book');

  // --- Book preview
  await reopen('ines');
  await shortcut('i');
  assert.equal(await ui.evaluate(`!!${q('.search-preview')}`), false);
  await press('ArrowDown');
  await shortcut('i');
  await ui.until(
    `${q('.search-preview')}?.innerText.includes('line engineer') && ${q('.search-preview')}.innerText.includes('Halloran Charts')`,
    'preview details',
  );
  await delay(250);
  await ui.proof('03-preview');
  const focusedLink = () =>
    ui.evaluate(
      `document.activeElement.matches('.search-preview-link') ? document.activeElement.textContent.trim() : ''`,
    );
  assert.equal(await focusedLink(), '');
  for (const name of ['Ines Halloran', 'Reading', 'Halloran Charts']) {
    await press('ArrowDown');
    assert.ok(
      (await focusedLink()).startsWith(name),
      `${name}: ${await focusedLink()}`,
    );
  }
  await ui.proof('03-preview-link');
  await press('ArrowRight');
  await ui.until(
    `${q('.search-preview h2')}?.textContent === 'Star Atlas for Beginners' && document.activeElement === ${q('.search-preview')}`,
    'the next book',
  );
  await press('ArrowLeft');
  await ui.until(
    `${q('.search-preview h2')}?.textContent === 'The Dark Grid' && document.querySelectorAll('.search-preview-link').length >= 3`,
    'the previous book',
  );
  for (let i = 0; i < 3; i++) await press('ArrowDown');
  await press('Enter');
  await ui.until(
    `location.pathname.startsWith('/series/') && !${dialog}`,
    'the series opens',
  );
  await reopen('ines');
  await press('ArrowDown');
  await shortcut('i');
  await ui.until(`document.activeElement === ${q('.search-preview')}`);
  await ui.call('Input.dispatchKeyEvent', {
    type: 'keyDown',
    key: 'x',
    code: 'KeyX',
    text: 'x',
    windowsVirtualKeyCode: 88,
  });
  await ui.until(
    `${input}?.value === 'inesx' && !${q('.search-preview')} && document.activeElement === ${input}`,
    'typing returns to the search',
  );
  await reopen('ines');
  await press('ArrowDown');
  await shortcut('i');
  await ui.until(`document.activeElement === ${q('.search-preview')}`);
  await press('Escape');
  await ui.until(`!${q('.search-preview')} && ${opened}`, 'preview closed');
  await clickEye('The Dark Grid');
  await ui.until(
    `${q('.search-preview h2')}?.textContent === 'The Dark Grid'`,
    'preview from the button',
  );
  await ui.click(byText('.search-preview button', 'Open book'));
  await ui.until(
    `location.pathname === '/books/${ids['The Dark Grid']}'`,
    'Open book',
  );
  ui.pass('arrow keys work in the preview, and its details are links');

  // --- Settings in place
  await ui.navigate('/books');
  await reopen('cover size');
  await press('Enter');
  await ui.until(
    `document.activeElement?.type === 'range'`,
    'slider has focus',
  );
  await press('ArrowRight');
  await ui.proof('04-slider');
  const width = Number(await ui.evaluate(`document.activeElement.value`));
  await press('Escape');
  await ui.until(`document.activeElement === ${input}`, 'back in the input');
  await reopen('sidebar nav');
  await press('Enter');
  await ui.until(`!!${q('.app-sidebar')}`, 'sidebar appears');
  await ui.evaluate(`${dialog} && true`);
  await press('Enter');
  await ui.until(`!${q('.app-sidebar')}`, 'sidebar goes');
  await ui.until(
    `(async()=>JSON.stringify(await (await fetch('/api/settings')).json()).includes('"coverWidthPresetPx":${width}'))()`,
    'cover size saved',
  );
  ui.pass('sliders and switches work in place and save to the account');

  // --- Themes and scroll bars
  await reopen('theme');
  const before = await background('body');
  await press('Enter');
  await ui.until(
    `document.querySelectorAll('.search-row-swatches').length > 20`,
    'themes',
  );
  await type('serika dark');
  await ui.until(
    `getComputedStyle(document.body).backgroundColor !== '${before}'`,
    'live preview',
  );
  await ui.evaluate(`${input}.select()`);
  await press('Backspace');
  await ui.until(
    `document.querySelectorAll('.search-row-swatches').length > 20`,
    'all themes',
  );
  await delay(400);
  await ui.proof('05-themes');
  await press('Escape');
  await ui.until(
    `getComputedStyle(document.body).backgroundColor === '${before}'`,
    'theme restored',
  );
  const bars = () =>
    ui.evaluate(`(() => {
      const probe = document.createElement('i');
      probe.style.color = 'var(--main-color)';
      document.body.append(probe);
      const main = getComputedStyle(probe).color;
      probe.remove();
      const list = getComputedStyle(${q('.search-window-list')}).scrollbarColor;
      return { main, list };
    })()`);
  const first = await bars();
  assert.ok(first.list.startsWith(first.main), JSON.stringify(first));
  await reopen('theme');
  await press('Enter');
  await ui.until(`${q('.search-row-swatches')}`, 'themes again');
  await type('sage light');
  await press('Enter');
  await ui.until(
    `document.querySelector('.search-row.is-current')?.innerText.includes('Current')`,
    'sage light applied',
  );
  await ui.evaluate(`${input}.select()`);
  await press('Backspace');
  await ui.until(
    `document.querySelector('.search-row.is-current .search-row-name')?.textContent === 'sage light'`,
    'the list returns to the theme in use',
  );
  await delay(400);
  const second = await bars();
  assert.ok(second.list.startsWith(second.main), JSON.stringify(second));
  assert.notEqual(second.main, first.main);
  await delay(400);
  await ui.proof('06-light-theme');
  ui.pass('themes preview live, and scroll bars take the theme color', {
    first,
    second,
  });

  // --- The pointer leaves the keyboard working
  const focused = () => ui.evaluate(`document.activeElement === ${input}`);
  const star = q('.search-row [aria-label="Favorite sage light"]');
  await reopen('theme');
  await press('Enter');
  await ui.until(`${q('.search-row-swatches')}`, 'themes to favorite');
  await type('sage light');
  await ui.until(`!!${star}`, 'favorite button');
  await ui.click(star);
  await ui.until(`${star}.getAttribute('aria-pressed') === 'true'`);
  assert.ok(await focused());
  await reopen('favorite themes');
  await press('Enter');
  await ui.until(`!!${star}`, 'the favorite is listed');
  await press('Delete');
  await ui.until(`!${star}`, 'Delete removes the favorite');
  await reopen('ines');
  await clickEye('The Dark Grid');
  await ui.until(`${dialog}.innerText.includes('A line engineer')`);
  await press('Escape');
  await ui.until(`document.activeElement === ${input}`, 'back in the field');
  await press('ArrowDown');
  assert.equal(await currentName(), 'Star Atlas for Beginners');
  ui.pass('clicks keep the keyboard working, and Delete removes a favorite');

  // --- Commands, focus, and reload
  await ui.navigate('/books');
  await shortcut('p', true);
  await ui.until(
    `${q('.search-window-chip')}?.innerText.trim() === 'Commands'`,
  );
  await ui.proof('07-commands');
  for (let i = 0; i < 12; i++) {
    await press('Tab');
    assert.ok(
      await ui.evaluate(`${dialog}.contains(document.activeElement)`),
      `Tab ${i} stays in the window`,
    );
  }
  await ui.navigate('/books');
  await delay(400);
  assert.equal(await ui.evaluate(opened), false);
  ui.pass('focus stays in the window, and a reload does not reopen it');

  await reopen('dashboard set');
  await press('Enter');
  await ui.until(
    `location.hash === '#dashboard' && Math.abs(${q('#dashboard')}?.getBoundingClientRect().top - ${q('.settings-tab-content')}.getBoundingClientRect().top) < 40`,
    'Dashboard settings in view',
  );
  assert.equal(
    await ui.evaluate(`${q('.app-header')}.getBoundingClientRect().top`),
    0,
  );
  await ui.proof('08-settings-group');
  await ui.evaluate(`${q('.settings-tab-content')}.scrollTop = 0`);
  await reopen('dashboard set');
  await press('Enter');
  await ui.until(
    `!${dialog} && Math.abs(${q('#dashboard')}.getBoundingClientRect().top - ${q('.settings-tab-content')}.getBoundingClientRect().top) < 40`,
    'the same group opens again',
  );
  ui.pass('a settings page opens at its group');

  await reopen('zzzz');
  await ui.until(`${dialog}.innerText.includes('Nothing matches')`);
  await ui.call('Network.setBlockedURLs', { urls: ['*/api/search*'] });
  await reopen('backup');
  await ui.until(
    `${dialog}.innerText.includes('Could not search the library.')`,
    'search error',
  );
  assert.equal(await currentName(), 'Backups');
  await ui.proof('09-search-error');
  await ui.call('Network.setBlockedURLs', { urls: [] });
  ui.pass('commands still work when the library search fails');

  // --- Phone
  await ui.call('Emulation.setDeviceMetricsOverride', {
    width: 390,
    height: 844,
    deviceScaleFactor: 2,
    mobile: true,
  });
  await ui.navigate('/books');
  await ui.click(byLabel('Search and commands'));
  await ui.until(opened, 'open on a phone');
  await type('dark');
  await ui.until(
    `!!${byLabel('Preview Darker Rivers')} && ${settled}`,
    'phone results',
  );
  const box = await ui.evaluate(
    `(()=>{const r=${dialog}.getBoundingClientRect();return [r.x,r.y,r.width,r.height]})()`,
  );
  assert.deepEqual(box, [0, 0, 390, 844]);
  await ui.proof('10-phone');
  await ui.click(byLabel('Preview The Dark Grid'));
  await ui.until(byText('.search-preview button', 'Back to results'));
  await delay(400);
  await ui.proof('11-phone-preview');
  await ui.click(byText('.search-preview button', 'Back to results'));
  await ui.until(`!${q('.search-preview')}`, 'back to results');
  await ui.click(byText('.search-window button', 'Close'));
  await ui.until(`!${dialog}`, 'closed on a phone');
  ui.pass('the window and the preview fill a phone');
  await ui.call('Emulation.setDeviceMetricsOverride', {
    width: 1280,
    height: 800,
    deviceScaleFactor: 1,
    mobile: false,
  });

  // --- A Reader
  await ui.api('/api/auth/sign-out', { method: 'POST', body: {} });
  await ui.call('Network.clearBrowserCookies');
  await ui.navigate('/register');
  await ui.fill(q('input[placeholder="name"]'), 'Search Reader');
  await ui.fill(
    q('input[placeholder="email"]'),
    'search-reader@example.invalid',
  );
  await ui.fill(q('input[placeholder="password"]'), password);
  await ui.fill(q('input[placeholder="retype password"]'), password);
  await ui.click(byText('button', 'Register'));
  await ui.until(`location.pathname === '/'`, 'reader dashboard');
  await reopen('backup');
  assert.equal(await currentName(), undefined);
  await reopen('add book');
  assert.notEqual(await currentName(), 'Add book');
  await reopen('winter');
  assert.equal(await currentName(), undefined);
  await reopen('ines');
  assert.equal(await currentName(), 'Ines Halloran');
  await ui.proof('12-reader');
  ui.pass('a Reader finds books, but no admin pages or other shelves');

  // --- A guest on a temporary link
  await ui.call('Network.clearBrowserCookies');
  await ui.navigate(new URL(link.json.data.url, 'http://x').pathname);
  await ui.until(
    `document.body.innerText.includes('The Dark Grid')`,
    'temporary link',
  );
  await reopen('ines');
  assert.equal(await currentName(), undefined);
  await reopen('theme');
  assert.equal(await currentName(), 'Theme');
  assert.ok(
    !(await ui.evaluate(`${dialog}.innerText.includes('Go to')`)),
    'no pages for a guest',
  );
  await ui.proof('13-guest');
  ui.pass('a guest on a temporary link finds settings only');
});
