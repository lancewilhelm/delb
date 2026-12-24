// Journey: a reader opens and closes the contents and highlights sidebar on a
// wide window. The page must go straight to its new place in both readers,
// with one column and with two, without moving past it and back.
//
//   scripts/drive.sh <run-name> reader-sidebar.mjs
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

const signUp = await fetch(`${base}/api/auth/sign-up/email`, {
  method: 'POST',
  headers: { Origin: base, 'Content-Type': 'application/json' },
  body: JSON.stringify({
    name: 'Verify Sidebar',
    email: `verify-${randomBytes(3).toString('hex')}@example.invalid`,
    password: randomBytes(12).toString('hex'),
  }),
});
assert.equal(signUp.status, 200, await signUp.clone().text());
const pairs = signUp.headers.getSetCookie().map((c) => c.split(';')[0]);

async function upload(bytes, name, type) {
  const form = new FormData();
  form.append('file', new Blob([bytes], { type }), name);
  const res = await fetch(`${base}/api/books/upload`, {
    method: 'POST',
    headers: { Origin: base, Cookie: pairs.join('; ') },
    body: form,
  });
  assert.equal(res.status, 200, await res.clone().text());
  return (await res.json()).data.results.find((r) => r.success).book.id;
}
const epubId = await upload(
  await readFile(path.join(worktree, 'review/demo/long.epub')),
  'long.epub',
  'application/epub+zip',
);
const pdfId = await upload(pdfFixture(), 'atlas.pdf', 'application/pdf');

// The left and right edges of the text or pages on screen.
const EPUB_EDGES = `(()=>{const f=[...document.querySelectorAll('.reader-host iframe')].find(f=>f.style.visibility!=='hidden');if(!f)return null;const h=f.parentElement.getBoundingClientRect(),o=f.getBoundingClientRect();let l=Infinity,r=-Infinity;for(const p of f.contentDocument.querySelectorAll('p'))for(const b of p.getClientRects()){const x=o.left+b.left,y=o.left+b.right;if(b.width&&(x+y)/2>h.left&&(x+y)/2<h.right){l=Math.min(l,x);r=Math.max(r,y)}}return l<r?[Math.round(l),Math.round(r)]:null})()`;
const PDF_EDGES = `(()=>{const b=[...document.querySelectorAll('[data-pdf-page]')].map(p=>p.getBoundingClientRect()).filter(b=>b.width);return b.length?[Math.round(b[0].left),Math.round(b.at(-1).right)]:null})()`;

/** Record the edges after each painted frame, for most of a second. */
const record = (edges) =>
  `(()=>{const out=[],t0=performance.now();window.__edges=null;const c=new MessageChannel();c.port1.onmessage=()=>{const e=${edges};if(e)out.push([Math.round(performance.now()-t0),...e]);if(performance.now()-t0<900)requestAnimationFrame(()=>c.port2.postMessage(0));else window.__edges=out};requestAnimationFrame(()=>c.port2.postMessage(0))})()`;

/** How far an edge moves in total beyond the distance that it had to go. */
function extraTravel(samples, edge) {
  const at = samples.map((s) => s[edge]);
  let travel = 0;
  for (let i = 1; i < at.length; i++) travel += Math.abs(at[i] - at[i - 1]);
  return travel - Math.abs(at.at(-1) - at[0]);
}

await journey('reader-sidebar', { width: 1600, height: 900 }, async (ui) => {
  const { byLabel, byText } = ui;
  await ui.call('Network.setCookies', {
    cookies: pairs.map((pair) => {
      const i = pair.indexOf('=');
      return { name: pair.slice(0, i), value: pair.slice(i + 1), url: base };
    }),
  });
  const bounces = [];

  async function toggle(book, edges, control, action) {
    await ui.evaluate(record(edges));
    await delay(50);
    await ui.click(byLabel(control));
    await ui.until('window.__edges', 'frames recorded');
    const samples = await ui.evaluate('window.__edges');
    const moves = samples.filter(
      (s, i) => !i || s[1] !== samples[i - 1][1] || s[2] !== samples[i - 1][2],
    );
    const extra = [extraTravel(samples, 1), extraTravel(samples, 2)];
    console.log(`${book}: ${action}`, { extra, moves: JSON.stringify(moves) });
    if (moves.length < 2) bounces.push(`${book}: ${action} moved nothing`);
    if (Math.max(...extra) > 2) bounces.push(`${book}: ${action} ${extra}`);
  }

  async function check(book, edges) {
    await toggle(book, edges, 'Table of contents', 'open contents');
    await ui.proof(`${book}-open`.replaceAll(' ', '-'));
    await toggle(book, edges, 'Close table of contents', 'close contents');
    await toggle(book, edges, 'Highlights and bookmarks', 'open highlights');
    await toggle(book, edges, 'Close highlights', 'close highlights');
  }

  for (const [name, id, edges] of [
    ['EPUB', epubId, EPUB_EDGES],
    ['PDF', pdfId, PDF_EDGES],
  ]) {
    await ui.navigate(`/books/${id}/read`);
    await ui.until(edges, `${name} shown`, 20000);
    await delay(800);
    for (const columns of ['Single', 'Double']) {
      await ui.click(byLabel('Reader settings'));
      // The PDF reader offers columns only in its Pages layout.
      if (name === 'PDF') await ui.click(byText('span', 'Pages'));
      await ui.click(byText('span', columns));
      await ui.press('Escape');
      await delay(800);
      await check(`${name} ${columns}`, edges);
    }
  }
  assert.deepEqual(bounces, [], 'the page moves past its place and back');
  ui.pass('the sidebar moves the page once, in both readers');
});
