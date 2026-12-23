// Journey: an owner creates an MCP connection in Settings, allows it to read
// book text, and an MCP client reads the book. Turning the permission off in
// Settings takes the tools away.
//
//   scripts/drive.sh <run-name> agent-text.mjs
//
// Registers its own owner through the API, so it needs a fresh run.
import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import { createRequire } from 'node:module';
import path from 'node:path';
import { base, journey, worktree } from '../cdp.mjs';

const { Client, StreamableHTTPClientTransport } = await import(
  createRequire(path.join(worktree, 'package.json')).resolve(
    '@modelcontextprotocol/client',
  )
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
const bookId = await upload(
  owner.header,
  await readFile(path.join(worktree, 'review/demo/long.epub')),
  'long.epub',
  'application/epub+zip',
);
const TEXT_TOOLS = [
  'list_book_sections',
  'search_book_text',
  'read_book_section',
];

await journey('agent-text', { width: 1280, height: 1100 }, async (ui) => {
  const { byText } = ui;
  await ui.call('Network.setCookies', { cookies: owner.cookies });
  await ui.navigate('/settings/connections');
  const box = (text) =>
    `[...document.querySelectorAll('label')].find(l=>l.textContent.includes(${JSON.stringify(text)}))`;
  const create = box('Allow reading the text of my EPUB books');
  await ui.until(create, 'the permission on a new connection');
  assert.equal(
    await ui.evaluate(`${create}.querySelector('input').checked`),
    false,
  );
  await ui.click(byText('button', 'Create connection'));
  const TOKEN = `document.querySelector('[aria-label="Connection token"]')`;
  await ui.until(TOKEN, 'the token');
  const client = new Client({ name: 'verify', version: '1.0' });
  await client.connect(
    new StreamableHTTPClientTransport(new URL(`${base}/api/mcp`), {
      requestInit: {
        headers: {
          Authorization: `Bearer ${await ui.evaluate(`${TOKEN}.value`)}`,
        },
      },
    }),
  );
  await ui.click(byText('button', 'Done'));
  const listed = async () =>
    (await client.listTools()).tools
      .map((tool) => tool.name)
      .filter((name) => TEXT_TOOLS.includes(name));
  const call = async (name, args) => {
    const result = await client.callTool({
      name,
      arguments: { bookId, ...args },
    });
    assert.ok(!result.isError, JSON.stringify(result));
    return JSON.parse(result.content[0].text);
  };
  assert.deepEqual(await listed(), []);
  ui.pass('a new connection has no text tools');

  const allow = box('Allow reading book text');
  await ui.click(allow);
  await ui.until(
    `${allow}.querySelector('input').checked && !${allow}.querySelector('input').disabled`,
    'the permission is saved',
  );
  await ui.proof('01-allowed');
  assert.deepEqual((await listed()).sort(), [...TEXT_TOOLS].sort());

  const outline = await call('list_book_sections');
  const search = await call('search_book_text', {
    query: 'PARAGRAPH 1.2.',
    limit: 3,
  });
  const [match] = search.matches;
  const read = await call('read_book_section', {
    section: match.section,
    offset: match.offset,
  });
  assert.match(read.text, /^Paragraph 1\.2\./);
  assert.equal(outline.readerPosition, null);
  ui.pass('the agent finds and reads a passage', {
    sections: outline.sections,
    match,
    text: read.text.slice(0, 80),
  });

  // Read some of the book in the web reader; the agent sees the place.
  await ui.navigate(`/books/${bookId}/read`);
  const FRAME = `[...document.querySelectorAll('.reader-host iframe')].find(f=>f.style.visibility!=='hidden')`;
  await ui.until(FRAME, 'the reader', 20000);
  await ui.evaluate(`document.activeElement?.blur()`);
  let at = null;
  for (let i = 0; i < 12; i++) {
    for (const type of ['keyDown', 'keyUp'])
      await ui.call('Input.dispatchKeyEvent', {
        type,
        key: 'ArrowRight',
        code: 'ArrowRight',
        windowsVirtualKeyCode: 39,
      });
    await new Promise((resolve) => setTimeout(resolve, 350));
  }
  const onPage = await ui.evaluate(
    `(()=>{const f=${FRAME};const w=f.contentDocument.createTreeWalker(f.contentDocument.body,NodeFilter.SHOW_TEXT);const o=f.getBoundingClientRect();let n;while((n=w.nextNode())){const m=n.data.match(/Paragraph [\\d.]+\\d/);if(!m)continue;const r=f.contentDocument.createRange();r.selectNodeContents(n);const b=r.getBoundingClientRect();if(b.left+o.left>=0&&b.left+o.left<innerWidth&&b.width)return m[0]}return null})()`,
  );
  await ui.proof('02-reading');
  for (let i = 0; i < 20 && !at; i++) {
    await new Promise((resolve) => setTimeout(resolve, 500));
    at = (await call('list_book_sections')).readerPosition;
  }
  assert.ok(at?.progressPercent > 0, 'the agent sees the place');
  const near = await call('read_book_section', {
    section: at.section,
    offset: Math.max(0, at.offset - 200),
  });
  ui.pass('the agent knows about where the reader is', {
    at,
    onPage,
    near: near.text.slice(0, 500),
  });
  const before = await call('search_book_text', {
    query: 'Paragraph',
    limit: 50,
    untilReaderPosition: true,
  });
  assert.ok(
    before.matches.every(
      (m) =>
        m.section < at.section ||
        (m.section === at.section && m.offset < at.offset),
    ),
  );
  assert.ok(before.matches.length > 0);
  ui.pass('a search can stop at the reader');

  await ui.navigate('/settings/connections');
  await ui.until(`${allow}?.querySelector('input').checked`, 'still allowed');
  await ui.click(allow);
  await ui.until(
    `!${allow}.querySelector('input').checked && !${allow}.querySelector('input').disabled`,
    'the permission is off',
  );
  assert.deepEqual(await listed(), []);
  await assert.rejects(
    client.callTool({
      name: 'read_book_section',
      arguments: { bookId, section: 1 },
    }),
  );
  ui.pass('turning it off takes the tools away');
  await client.close();
});
