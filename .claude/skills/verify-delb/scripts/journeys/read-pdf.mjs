// Journey: a reader opens a synthetic PDF with an outline and uses the PDF
// reader the way a person does: the contents panel, search with a text layer,
// Pages and Double layouts, themes, focus mode, and reopening at the saved
// page. Then an owner converts a MOBI-only book from the reader, and a second
// account (a Reader) sees that only an editor can convert.
//
//   scripts/drive.sh <run-name> read-pdf.mjs
//
// Registers its own owner through the API, so it needs a fresh run. It builds
// the MOBI fixture with `go run` inside the run's worktree.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { mkdir, readFile, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { base, journey, worktree } from '../cdp.mjs';

const OUTLINE = [
  { title: 'Chapter One', page: 1 },
  {
    title: 'Chapter Two',
    page: 4,
    children: [{ title: 'A Quiet Harbor', page: 5 }],
  },
  { title: 'Chapter Three', page: 7 },
];
const PAGE_COUNT = 8;

/** An 8-page PDF with an outline. Pages 3 and 6 mention a lighthouse. */
function outlinePdf() {
  const objects = [];
  const add = (body) => objects.push(body) && objects.length;
  const catalog = add('');
  const pages = add('');
  const outlines = add('');
  const font = add('<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>');
  const pageRefs = [];
  for (let n = 1; n <= PAGE_COUNT; n++) {
    const body =
      n === 3 || n === 6
        ? `The lighthouse keeper wrote page ${n} by hand.`
        : `Synthetic body text for page ${n}.`;
    const stream = `BT /F1 28 Tf 72 700 Td (Delb synthetic PDF page ${n}) Tj 0 -48 Td /F1 16 Tf (${body}) Tj ET`;
    const content = add(
      `<< /Length ${Buffer.byteLength(stream)} >>\nstream\n${stream}\nendstream`,
    );
    pageRefs.push(
      add(
        `<< /Type /Page /Parent ${pages} 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 ${font} 0 R >> >> /Contents ${content} 0 R >>`,
      ),
    );
  }
  function addItems(items, parent) {
    const ids = items.map(() => add(''));
    items.forEach((item, i) => {
      const kids = item.children ? addItems(item.children, ids[i]) : null;
      const parts = [
        `/Title (${item.title})`,
        `/Parent ${parent} 0 R`,
        `/Dest [${pageRefs[item.page - 1]} 0 R /Fit]`,
        i > 0 ? `/Prev ${ids[i - 1]} 0 R` : '',
        i < ids.length - 1 ? `/Next ${ids[i + 1]} 0 R` : '',
        kids
          ? `/First ${kids[0]} 0 R /Last ${kids.at(-1)} 0 R /Count ${kids.length}`
          : '',
      ];
      objects[ids[i] - 1] = `<< ${parts.filter(Boolean).join(' ')} >>`;
    });
    return ids;
  }
  const top = addItems(OUTLINE, outlines);
  objects[catalog - 1] =
    `<< /Type /Catalog /Pages ${pages} 0 R /Outlines ${outlines} 0 R >>`;
  objects[pages - 1] =
    `<< /Type /Pages /Kids [${pageRefs.map((r) => `${r} 0 R`).join(' ')}] /Count ${PAGE_COUNT} >>`;
  objects[outlines - 1] =
    `<< /Type /Outlines /First ${top[0]} 0 R /Last ${top.at(-1)} 0 R /Count ${top.length} >>`;
  let pdf = '%PDF-1.4\n';
  const offsets = [];
  objects.forEach((object, i) => {
    offsets.push(Buffer.byteLength(pdf));
    pdf += `${i + 1} 0 obj\n${object}\nendobj\n`;
  });
  const start = Buffer.byteLength(pdf);
  pdf += `xref\n0 ${objects.length + 1}\n0000000000 65535 f \n`;
  pdf += offsets
    .map((o) => `${String(o).padStart(10, '0')} 00000 n \n`)
    .join('');
  pdf += `trailer\n<< /Size ${objects.length + 1} /Root ${catalog} 0 R >>\nstartxref\n${start}\n%%EOF\n`;
  return Buffer.from(pdf);
}

/** Two synthetic MOBI files, built with Delb's own test fixture. */
async function mobiFixtures() {
  const dir = path.join(worktree, 'review/demo/mkmobi');
  await mkdir(dir, { recursive: true });
  await writeFile(
    path.join(dir, 'main.go'),
    `package main

import (
	"os"

	"github.com/lancewilhelm/delb/internal/testfixture"
)

func main() {
	body := "<h1>Harbor Lights</h1><p>A synthetic paragraph about the harbor.</p>"
	os.WriteFile(os.Args[1], testfixture.BuildMOBI6("Harbor Lights", "Ada Example", body, 0, nil), 0o644)
	other := "<h1>Tide Tables</h1><p>Another synthetic paragraph.</p>"
	os.WriteFile(os.Args[2], testfixture.BuildMOBI6("Tide Tables", "Ada Example", other, 0, nil), 0o644)
}
`,
  );
  const first = path.join(dir, 'harbor.mobi');
  const second = path.join(dir, 'tides.mobi');
  execFileSync('go', ['run', './review/demo/mkmobi', first, second], {
    cwd: worktree,
    stdio: 'inherit',
  });
  return [await readFile(first), await readFile(second)];
}

async function signUp(name) {
  const email = `verify-${randomBytes(3).toString('hex')}@example.invalid`;
  const res = await fetch(`${base}/api/auth/sign-up/email`, {
    method: 'POST',
    headers: { Origin: base, 'Content-Type': 'application/json' },
    body: JSON.stringify({
      name,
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

async function upload(cookie, bytes, filename, type) {
  const form = new FormData();
  form.append('file', new Blob([bytes], { type }), filename);
  const res = await fetch(`${base}/api/books/upload`, {
    method: 'POST',
    headers: { Origin: base, Cookie: cookie },
    body: form,
  });
  assert.equal(res.status, 200, await res.clone().text());
  const result = (await res.json()).data.results.find((r) => r.success);
  assert.ok(result, `upload of ${filename} succeeded`);
  return result.book.id;
}

const owner = await signUp('Verify Owner');
const reader = await signUp('Verify Reader');
const [harbor, tides] = await mobiFixtures();
const pdfId = await upload(
  owner.header,
  outlinePdf(),
  'Outline Atlas.pdf',
  'application/pdf',
);
const harborId = await upload(
  owner.header,
  harbor,
  'harbor.mobi',
  'application/x-mobipocket-ebook',
);
const tidesId = await upload(
  owner.header,
  tides,
  'tides.mobi',
  'application/x-mobipocket-ebook',
);

const field = (label) => `document.querySelector('[aria-label="${label}"]')`;
const pageReady = (page) =>
  `document.querySelector('[data-pdf-page="${page}"] canvas')?.width > 100 && ${field('Page number')}?.value === '${page}' && document.querySelector('[aria-busy]')?.getAttribute('aria-busy') === 'false'`;
const SUBTITLE = `document.querySelector('header p')?.textContent.trim()`;
const SHOWN = `[...document.querySelectorAll('[data-pdf-page]')].map(p=>Number(p.dataset.pdfPage))`;

await journey('read-pdf', { width: 1440, height: 900 }, async (ui) => {
  const { byLabel, byText } = ui;
  await ui.call('Network.setCookies', { cookies: owner.cookies });

  // Open from the details page.
  await ui.navigate(`/books/${pdfId}`);
  await ui.click(byLabel('Read book'));
  await ui.until(
    `location.pathname === '/books/${pdfId}/read'`,
    'reader route',
  );
  await ui.until(pageReady(1), 'page 1 rendered', 20000);
  await ui.until(
    `${SUBTITLE} === 'Chapter One'`,
    'header shows the outline entry',
  );
  const segments = await ui.evaluate(
    `document.querySelectorAll('.reader-segment').length`,
  );
  assert.equal(segments, 3, 'one progress segment per top-level outline entry');
  await ui.until(
    `document.querySelector('[data-pdf-page="1"] .pdf-text-layer span')?.textContent.includes('Delb synthetic PDF page 1')`,
    'text layer on page 1',
  );
  await ui.proof('01-open');
  ui.pass(
    'Read book opens the PDF reader with the outline in the header and progress bar',
    {
      segments,
    },
  );

  // Contents panel from the PDF outline.
  await ui.click(byLabel('Table of contents'));
  await ui.until(
    byText('button span', 'A Quiet Harbor'),
    'nested outline entry',
  );
  await ui.proof('02-contents');
  await ui.click(byText('button span', 'A Quiet Harbor'));
  await ui.until(pageReady(5), 'outline entry opens page 5');
  await ui.until(`${SUBTITLE} === 'A Quiet Harbor'`, 'header follows the page');
  const docked = await ui.evaluate(
    `document.querySelector('aside[aria-label="Contents"]') && !document.querySelector('.reader-scrim')`,
  );
  assert.ok(docked, 'the panel stays docked on a wide screen');
  const previousHidden = await ui.evaluate(
    `document.querySelector('[data-pdf-page="4"]').getBoundingClientRect().bottom < document.querySelector('.pdf-area').getBoundingClientRect().top`,
  );
  assert.ok(previousHidden, 'no edge of page 4 shows above page 5');
  await ui.proof('03-contents-jump');
  ui.pass(
    'a nested outline entry opens its page, and the docked panel stays open',
  );

  // Back returns to the page that the jump left.
  await ui.click(
    `[...document.querySelectorAll('footer button')].find(b=>b.textContent.trim()==='Back to page 1')`,
  );
  await ui.until(pageReady(1), 'Back returns to page 1');
  await ui.click(byText('button span', 'A Quiet Harbor'));
  await ui.until(pageReady(5), 'page 5 again');
  await ui.press('Backspace');
  await ui.until(pageReady(1), 'Backspace returns to page 1');
  ui.pass('the Back button and Backspace return to the page before a jump');

  // Turning past the last page offers to finish the book.
  await ui.click(byText('button span', 'A Quiet Harbor'));
  await ui.until(pageReady(5), 'page 5 again');
  for (let page = 6; page <= 8; page++) {
    await ui.press('ArrowRight');
    await ui.until(pageReady(page), `page ${page}`);
  }
  await ui.press('ArrowRight');
  await ui.until(byText('button', 'Mark as finished'), 'the end panel');
  await ui.proof('03b-end-offered');
  await ui.press('Escape');
  await ui.until(
    `!${byText('button', 'Mark as finished')}`,
    'Escape closes the end panel',
  );
  ui.pass('turning past the last page offers to finish the book');

  // Double-click a word in the text layer to look it up.
  const findWord = `(()=>{const w=document.createTreeWalker(document.querySelector('.pdf-area'),NodeFilter.SHOW_TEXT);let n;while((n=w.nextNode())){const i=n.data.indexOf('synthetic');if(i<0)continue;const r=document.createRange();r.setStart(n,i);r.setEnd(n,i+9);const b=r.getBoundingClientRect();if(b.top>80&&b.bottom<innerHeight-90)return {x:b.left+b.width/2,y:b.top+b.height/2}}})()`;
  await ui.until(findWord, 'the text layer of page 8');
  const synthetic = await ui.evaluate(findWord);
  for (const clickCount of [1, 2]) {
    for (const type of ['mousePressed', 'mouseReleased']) {
      await ui.call('Input.dispatchMouseEvent', {
        type,
        button: 'left',
        buttons: type === 'mousePressed' ? 1 : 0,
        clickCount,
        ...synthetic,
      });
    }
  }
  await ui.until(
    `document.querySelector('.reader-definition h2')?.innerText.startsWith('synthetic')`,
    'the definition of the word',
  );
  await delay(100);
  await ui.proof('02b-definition');
  await ui.press('Escape');
  await ui.until(
    `!document.querySelector('.reader-definition')`,
    'Escape closes the card',
  );
  ui.pass('double-clicking a word in a PDF shows its definition');

  // Search with the text layer and a highlight.
  await ui.click(byLabel('Search in book'));
  await ui.fill(byLabel('Search in PDF'), 'lighthouse');
  await ui.until(
    `document.body.innerText.includes('2 matches')`,
    'two matches',
  );
  const snippets = await ui.evaluate(
    `[...document.querySelectorAll('.reader-result')].map(b=>b.innerText.replace(/\\s+/g,' ').trim())`,
  );
  assert.match(snippets[0], /^Page 3/);
  assert.match(snippets[1], /^Page 6 · A Quiet Harbor/);
  await ui.click(`document.querySelectorAll('.reader-result')[1]`);
  await ui.until(pageReady(6), 'search result opens page 6');
  await ui.until(
    `CSS.highlights.get('delb-pdf-search')?.size === 1 && [...CSS.highlights.get('delb-pdf-search')][0].toString().toLowerCase() === 'lighthouse'`,
    'the match is highlighted in the text layer',
  );
  await ui.proof('04-search');
  ui.pass(
    'search lists matches with page and chapter, opens the page, and highlights the match',
    {
      snippets,
    },
  );
  // The highlight clears after a page turn and when search closes.
  const HIGHLIGHTED = `CSS.highlights.has('delb-pdf-search')`;
  await ui.click(byLabel('Next page'));
  await ui.until(pageReady(7), 'next page');
  await ui.until(`!${HIGHLIGHTED}`, 'highlight cleared after a page turn');
  await ui.click(`document.querySelectorAll('.reader-result')[1]`);
  await ui.until(pageReady(6), 'back on page 6');
  await ui.until(HIGHLIGHTED, 'highlight back on the result');
  await ui.click(byLabel('Close search'));
  await ui.until(`!document.querySelector('aside')`, 'panel closed');
  await ui.until(`!${HIGHLIGHTED}`, 'highlight cleared when search closes');
  ui.pass('the highlight clears after a page turn and when search closes');

  // Saved position.
  let position;
  for (let i = 0; i < 20; i++) {
    position = (await ui.api(`/api/books/${pdfId}/reading-position`)).json
      ?.data;
    if (position?.location?.endsWith(':6')) break;
    await new Promise((r) => setTimeout(r, 250));
  }
  assert.match(position.location, /:6$/);
  ui.pass('the reading position saves the PDF page', position);

  // Pages layout, then Double.
  await ui.click(byLabel('Reader settings'));
  await ui.until(
    `document.querySelector('[role="dialog"][aria-label="Reader settings"]')`,
    'settings sheet',
  );
  await ui.click(
    `[...document.querySelectorAll('[role="dialog"] label')].find(l=>l.textContent.trim()==='Pages')`,
  );
  await ui.until(`${SHOWN}.join() === '6'`, 'Pages layout shows one page');
  await ui.until(
    byText('legend', 'Columns'),
    'Columns choice for a wide window',
  );
  await ui.click(
    `[...document.querySelectorAll('[role="dialog"] label')].find(l=>l.textContent.trim()==='Double')`,
  );
  await ui.until(`${SHOWN}.join() === '6,7'`, 'Double shows a spread');
  const sideBySide = await ui.evaluate(
    `(()=>{const [a,b]=[...document.querySelectorAll('[data-pdf-page]')].map(p=>p.getBoundingClientRect());return Math.abs(a.top-b.top)<2 && b.left>a.right})()`,
  );
  assert.ok(sideBySide, 'the spread pages sit side by side');
  await ui.proof('05-double');
  await ui.press('Escape');
  await ui.until(
    `!document.querySelector('[role="dialog"]')`,
    'settings closed',
  );
  await ui.press('ArrowRight');
  await ui.until(`${SHOWN}.join() === '8'`, 'the next spread is the last page');
  await ui.press('ArrowLeft');
  await ui.until(`${SHOWN}.join() === '6,7'`, 'ArrowLeft goes back a spread');
  await ui.press('ArrowLeft');
  await ui.until(`${SHOWN}.join() === '4,5'`, 'and again');
  ui.pass(
    'Pages and Double layouts show spreads, and arrow keys turn by spread',
  );

  // Theme applies to the area around the page.
  const bgBefore = await ui.evaluate(
    `getComputedStyle(document.querySelector('.reader-root')).backgroundColor`,
  );
  await ui.click(byLabel('Reader settings'));
  await ui.click(
    `[...document.querySelectorAll('.reader-theme')].find(t=>t.textContent.trim().endsWith('Sepia'))`,
  );
  await ui.until(
    `getComputedStyle(document.querySelector('.reader-root')).backgroundColor !== ${JSON.stringify(bgBefore)}`,
    'theme changes the reader background',
  );
  await ui.proof('06-sepia');
  await ui.press('Escape');
  ui.pass('the Sepia theme colors the area around the page');

  // Focus mode.
  await ui.press('f');
  await ui.until(
    `document.querySelector('header').getAttribute('aria-hidden') === 'true'`,
    'toolbars hidden',
  );
  await ui.proof('07-focus');
  await ui.press('Escape');
  await ui.until(
    `document.querySelector('header').getAttribute('aria-hidden') === 'false'`,
    'toolbars back',
  );
  ui.pass('F hides the toolbars and Escape brings them back');

  // Reopen: the layout setting and the page persist.
  await ui.navigate(`/books/${pdfId}/read`);
  await ui.until(
    `${SHOWN}.join() === '4,5'`,
    'reopens at the saved spread in Double layout',
    20000,
  );
  ui.pass('reopening restores the page and the Double layout');

  // Convert a MOBI-only book from the reader.
  await ui.navigate(`/books/${harborId}`);
  await ui.until(
    byLabel('Read book'),
    'Read book on a MOBI-only book for an owner',
  );
  await ui.click(byLabel('Read book'));
  await ui.until(byText('button', 'Convert to EPUB'), 'Convert to EPUB button');
  await ui.proof('08-convert-offer');
  await ui.click(byText('button', 'Convert to EPUB'));
  await ui.until(
    `document.querySelector('[aria-label="EPUB reader"]')`,
    'EPUB reader opens after conversion',
    60000,
  );
  await ui.until(
    `[...document.querySelectorAll('.reader-host iframe')].some(f=>f.contentDocument?.body?.textContent.includes('synthetic paragraph about the harbor'))`,
    'converted text shows',
    20000,
  );
  const book = await ui.api(`/api/books/${harborId}`);
  const formats = (
    book.json?.data?.files ??
    book.json?.data?.book?.files ??
    []
  ).map((f) => f.format);
  assert.ok(formats.includes('epub'), JSON.stringify(formats));
  await ui.proof('09-converted');
  ui.pass(
    'an owner converts a MOBI-only book from the reader and it opens as EPUB',
    { formats },
  );

  // A Reader cannot convert.
  await ui.call('Network.clearBrowserCookies');
  await ui.call('Network.setCookies', { cookies: reader.cookies });
  await ui.navigate(`/books/${tidesId}`);
  await ui.until(
    byLabel('Add to shelf') + ' || document.querySelector("h1")',
    'book page',
  );
  assert.equal(
    await ui.evaluate(`Boolean(${byLabel('Read book')})`),
    false,
    'a Reader gets no Read book on a MOBI-only book',
  );
  await ui.navigate(`/books/${tidesId}/read`);
  await ui.until(
    `document.body.innerText.includes('Ask an editor')`,
    'reader sees the editor message',
  );
  assert.equal(
    await ui.evaluate(`Boolean(${byText('button', 'Convert to EPUB')})`),
    false,
  );
  await ui.proof('10-reader-no-convert');
  ui.pass(
    'a Reader sees that an editor must convert the book, with no Convert button',
  );
});

// Back and Forward together are the widest that the bottom bar gets.
await journey(
  'read-pdf-phone',
  { width: 360, height: 740, mobile: true },
  async (ui) => {
    await ui.call('Network.setCookies', { cookies: owner.cookies });
    await ui.navigate(`/books/${pdfId}/read`);
    await ui.until(
      `[...document.querySelectorAll('[data-pdf-page] canvas')].some((c) => c.width > 100)`,
      'a page is rendered',
      20000,
    );
    const goTo = async (page) => {
      await ui.evaluate(`(() => {
        const input = ${field('Page number')};
        input.value = '${page}';
        input.dispatchEvent(new Event('change', { bubbles: true }));
      })()`);
      await ui.until(`${field('Page number')}.value === '${page}'`, 'jumped');
      await delay(500);
    };
    for (const page of [2, 7, 4]) await goTo(page);
    await ui.press('Backspace');
    await ui.until(
      `document.querySelector('footer [aria-label^="Forward to "]')`,
      'Forward offered beside Back',
    );
    await delay(300);
    await ui.proof('01-back-and-forward');
    const boxes = await ui.evaluate(
      `[...document.querySelectorAll('footer button, footer input, footer [aria-label="Progress"]')].map(el => { const r = el.getBoundingClientRect(); return { text: el.getAttribute('aria-label') ?? el.innerText, left: r.left, right: r.right }; }).filter(b => b.right > b.left && b.text !== 'Book progress').sort((a, b) => a.left - b.left)`,
    );
    for (const [i, box] of boxes.entries()) {
      assert.ok(box.left >= 0 && box.right <= 360, JSON.stringify(boxes));
      if (i)
        assert.ok(box.left >= boxes[i - 1].right - 1, JSON.stringify(boxes));
    }
    ui.pass('Back and Forward fit the bottom bar of a small phone');
  },
);
