import assert from 'node:assert/strict';
import test from 'node:test';
import {
  cfiFromPoint,
  parseCfi,
  resolveCfi,
  sectionBase,
  type CfiNode,
} from './cfi';
import { buildSectionCss, computePageLayout } from './layout';
import {
  createProgressModel,
  entryUrl,
  flattenToc,
  lastTextSection,
  resolveBookLink,
  type PublicationSection,
} from './publication';
import { foldForSearch, snippetSide } from './search';
import { READER_THEMES, readerRootStyle } from './themes';

type FakeNode = CfiNode & {
  childNodes: FakeNode[];
  parentNode: FakeNode | null;
};

function el(id: string | undefined, ...children: FakeNode[]): FakeNode {
  const node: FakeNode = {
    nodeType: 1,
    parentNode: null,
    childNodes: children,
    ...(id ? { id } : {}),
  };
  for (const child of children) child.parentNode = node;
  return node;
}

function text(value: string): FakeNode {
  return { nodeType: 3, parentNode: null, childNodes: [], textContent: value };
}

/**
 * <html><head/><body><p>Hello <em>there</em> world</p>
 * <div id="d"><p>a</p><p><b>b</b> tail</p></div></body></html>
 */
function fixture() {
  const hello = text('Hello ');
  const world = text(' world');
  const tail = text(' tail');
  const p2 = el(undefined, el(undefined, text('b')), tail);
  const body = el(
    undefined,
    el(undefined, hello, el(undefined, text('there')), world),
    el('d', el(undefined, text('a')), p2),
  );
  const html = el(undefined, el(undefined), body);
  const document = { nodeType: 9, parentNode: null, childNodes: [html] };
  html.parentNode = document as FakeNode;
  const byId = new Map<string, FakeNode>();
  const index = (n: FakeNode) => {
    if (n.id) byId.set(n.id, n);
    n.childNodes.forEach(index);
  };
  index(html);
  return {
    doc: {
      documentElement: html,
      getElementById: (id: string) => byId.get(id) ?? null,
    },
    hello,
    world,
    tail,
  };
}

test('CFIs use the epub.js dialect for text steps', () => {
  const { doc, world, tail } = fixture();
  const base = sectionBase(6, 3, 'chap4');
  assert.equal(base, '/6/8[chap4]');
  // " world" is the second text node of the first <p>: 1 + 2 * 1.
  assert.equal(cfiFromPoint(base, world, 3), 'epubcfi(/6/8[chap4]!/4/2/3:3)');
  // " tail" is the first text node of its <p>, after one element. The
  // EPUB CFI specification would write /3; epub.js wrote /1.
  assert.equal(
    cfiFromPoint(base, tail, 0),
    'epubcfi(/6/8[chap4]!/4/4[d]/4/1:0)',
  );

  const point = parseCfi('epubcfi(/6/8[chap4]!/4/4[d]/4/1:2)');
  assert.deepEqual(point, {
    section: 3,
    idref: 'chap4',
    steps: [{ index: 4 }, { index: 4, id: 'd' }, { index: 4 }, { index: 1 }],
    offset: 2,
  });
  const resolved = resolveCfi(doc, point!);
  assert.equal(resolved?.node, tail);
  assert.equal(resolved?.offset, 2);
});

test('CFI round trips and tolerant parsing', () => {
  const { doc, hello, world } = fixture();
  const base = sectionBase(6, 0);
  for (const [node, offset] of [
    [hello, 0],
    [hello, 5],
    [world, 6],
  ] as const) {
    const cfi = cfiFromPoint(base, node, offset);
    const back = resolveCfi(doc, parseCfi(cfi)!);
    assert.equal(back?.node, node, cfi);
    assert.equal(back?.offset, offset, cfi);
  }
  // A range resolves to its start.
  const range = parseCfi('epubcfi(/6/2!/4/2,/1:1,/3:4)');
  assert.equal(resolveCfi(doc, range!)?.node, hello);
  assert.equal(resolveCfi(doc, range!)?.offset, 1);
  // Escaped assertions and spatial offsets are skipped.
  const escaped = parseCfi('epubcfi(/6/4[a^]b]!/4/2[x^,y]/1:2[;s=b]~3.5)');
  assert.equal(escaped?.idref, 'a]b');
  assert.equal(escaped?.steps[1]?.id, 'x,y');
  assert.equal(escaped?.offset, 2);
  // Out-of-range offsets clamp; missing steps stop at the deepest match.
  assert.equal(
    resolveCfi(doc, parseCfi('epubcfi(/6/2!/4/2/1:99)')!)?.offset,
    6,
  );
  const partial = resolveCfi(doc, parseCfi('epubcfi(/6/2!/4/2/40/1:0)')!);
  assert.equal(partial?.node, hello.parentNode);
  for (const bad of ['', 'epubcfi()', 'epubcfi(/6/3!/4)', 'nonsense', null]) {
    assert.equal(parseCfi(bad), null, String(bad));
  }
});

test('progress weighs linear sections by size', () => {
  const sections: PublicationSection[] = [
    { path: 'a', idref: 'a', linear: true, size: 100 },
    { path: 'notes', idref: 'n', linear: false, size: 900 },
    { path: 'b', idref: 'b', linear: true, size: 300 },
  ];
  const model = createProgressModel(sections);
  assert.equal(model.fractionOf(0, 0), 0);
  assert.equal(model.fractionOf(0, 1), 0.25);
  assert.equal(model.fractionOf(2, 0.5), 0.625);
  assert.equal(model.fractionOf(1, 0.5), 0.25);
  assert.deepEqual(model.locate(0.625), { section: 2, sectionFraction: 0.5 });
  assert.deepEqual(model.locate(1), { section: 2, sectionFraction: 1 });
  assert.equal(model.nextReadable(0, 1), 2);
  assert.equal(model.nextReadable(2, -1), 0);
  assert.equal(model.nextReadable(2, 1), null);
});

test('the text ends before notes, an index, and similar sections', () => {
  const book = (...parts: Array<[label: string | null, reference?: boolean]>) =>
    lastTextSection(
      parts.map(([, reference], i) => ({
        path: `${i}`,
        idref: `${i}`,
        linear: true,
        size: 10,
        ...(reference ? { reference } : {}),
      })),
      flattenToc(
        parts.flatMap(([label], section) =>
          label ? [{ label, path: `${section}`, section }] : [],
        ),
      ),
    );
  // Marked by the book, whatever the contents call it.
  assert.equal(book(['One'], ['Two'], ['Anmerkungen', true]), 1);
  // Named in the contents, with an index that spans two files.
  assert.equal(
    book(['One'], ['Epilogue'], ['Acknowledgments'], ['Index'], [null]),
    1,
  );
  assert.equal(book(['One'], ['Also by Synthetic Author']), 0);
  // An epilogue or an afterword is part of the reading, and a chapter's name
  // can start with a word from the list.
  assert.equal(book(['One'], ['Afterword']), 1);
  assert.equal(book(['One'], ['Index Cards and Other Loves']), 1);
  // The same names before the text do not matter.
  assert.equal(book(['Copyright'], ['One'], ['Two']), 2);
  // A book of nothing but notes ends at its last section.
  assert.equal(book(['Notes'], ['Index']), 1);
});

test('table of contents flattens with depth', () => {
  const flat = flattenToc([
    {
      label: 'One',
      path: 'a',
      section: 0,
      children: [{ label: 'One A', path: 'a', fragment: 'x', section: 0 }],
    },
    { label: '', path: 'b', section: 1 },
  ]);
  assert.deepEqual(
    flat.map((e) => [e.key, e.label, e.depth, e.fragment ?? null]),
    [
      ['0', 'One', 0, null],
      ['0.0', 'One A', 1, 'x'],
      ['1', 'b', 0, null],
    ],
  );
});

test('book links map back to archive paths', () => {
  const base =
    'https://delb.example.invalid/api/books/b1/files/f1/publication/v1/';
  assert.equal(
    entryUrl(base, 'OEBPS/text/two part.html'),
    `${base}OEBPS/text/two%20part.html`,
  );
  assert.deepEqual(
    resolveBookLink(base, `${base}OEBPS/text/two%20part.html#note%201`),
    { path: 'OEBPS/text/two part.html', fragment: 'note 1' },
  );
  assert.equal(resolveBookLink(base, 'https://example.invalid/page'), null);
  assert.equal(
    resolveBookLink(base, 'https://delb.example.invalid/api/books/b1/download'),
    null,
  );
});

test('page layout keeps an exact page stride', () => {
  const single = computePageLayout({
    flow: 'paginated',
    width: 900,
    height: 700,
    fontSize: 100,
    pageWidth: 'medium',
    columns: 'double',
    minSpreadWidth: 1100,
  });
  assert.equal(single.columns, 1);
  assert.equal(single.columnWidth, 684);
  assert.equal(single.columnWidth + single.gap, single.width);

  const spread = computePageLayout({
    flow: 'paginated',
    width: 1501,
    height: 800,
    fontSize: 100,
    pageWidth: 'full',
    columns: 'double',
    minSpreadWidth: 1100,
  });
  assert.equal(spread.columns, 2);
  assert.equal(spread.width, 1500);
  assert.equal((spread.columnWidth + spread.gap) * 2, spread.width);

  const chosenSingle = computePageLayout({
    flow: 'paginated',
    width: 1501,
    height: 800,
    fontSize: 100,
    pageWidth: 'medium',
    columns: 'single',
    minSpreadWidth: 1100,
  });
  assert.equal(chosenSingle.columns, 1);
  assert.equal(chosenSingle.columnWidth, 684);

  const phone = computePageLayout({
    flow: 'scrolled',
    width: 390,
    height: 700,
    fontSize: 120,
    pageWidth: 'narrow',
    columns: 'double',
    minSpreadWidth: 300,
  });
  assert.equal(phone.columns, 1);
  assert.equal(phone.columnWidth, 390 - 44);
});

test('section CSS reflects reader settings', () => {
  const layout = computePageLayout({
    flow: 'paginated',
    width: 800,
    height: 600,
    fontSize: 110,
    pageWidth: 'medium',
    columns: 'single',
    minSpreadWidth: 1100,
  });
  const colors = { bg: '#000000', text: '#eeeeee', link: '#cccccc' };
  const css = buildSectionCss(
    {
      fontSize: 110,
      spacing: 'relaxed',
      fontFamily: 'charis',
      fontFaces: '@font-face { font-family: Test; }',
      textAlign: 'justify',
      colors,
      forceColors: true,
      highlight: 'yellow',
    },
    layout,
  );
  assert.match(css, /font-size: 123\.75% !important/);
  assert.match(css, /line-height: 1\.8 !important/);
  assert.match(css, /@font-face \{ font-family: Test; \}/);
  assert.match(css, new RegExp(`column-width: ${layout.columnWidth}px`));
  assert.match(css, /text-align: justify !important/);
  assert.match(css, /font-family: 'Charis SIL'/);
  assert.match(css, /color: inherit !important/);

  const plain = buildSectionCss(
    {
      fontSize: 100,
      spacing: 'normal',
      fontFamily: 'publisher',
      fontFaces: '@font-face { font-family: Test; }',
      textAlign: 'publisher',
      colors,
      forceColors: false,
      highlight: 'yellow',
    },
    { ...layout, flow: 'scrolled' },
  );
  assert.doesNotMatch(plain, /column-width/);
  assert.doesNotMatch(plain, /font-family/);
  assert.match(plain, /line-height: 1\.55 !important/);
  assert.doesNotMatch(plain, /text-align/);
  assert.doesNotMatch(plain, /color: inherit !important/);
});

test('search folding keeps offsets aligned', () => {
  const source = 'Ångström İstanbul 🙂 Café';
  const folded = foldForSearch(source);
  assert.equal(folded.length, source.length);
  assert.ok(folded.startsWith('angstrom'));
  assert.ok(folded.endsWith('cafe'));
});

test('search snippets stop at paragraph edges and whole words', () => {
  assert.equal(
    snippetSide('the end.\nHer mother had called it the ', 'before', false),
    'Her mother had called it the ',
  );
  assert.equal(snippetSide('ed it the ', 'before', false), '…it the ');
  assert.equal(
    snippetSide(' and told her never to fo', 'after', false),
    ' and told her never to…',
  );
  assert.equal(snippetSide(' waved.\nParagraph 4', 'after', false), ' waved.');
  assert.equal(snippetSide('Start of the ', 'before', true), 'Start of the ');
});

test('reader dimming fades the content and, when asked, the toolbars', () => {
  const palette = READER_THEMES.shadow.palette!;
  assert.deepEqual(readerRootStyle(palette), {
    '--reader-bg': '#000000',
    '--reader-text': '#e2e2e2',
    '--reader-link': '#c8c8c8',
    '--reader-content-opacity': '1',
  });

  const textOnly = readerRootStyle(palette, { textOpacity: 40 });
  assert.equal(textOnly['--reader-content-opacity'], '0.4');
  assert.equal(textOnly['--reader-text'], '#e2e2e2');

  const everything = readerRootStyle(palette, {
    textOpacity: 40,
    dimInterface: true,
  });
  assert.equal(everything['--reader-content-opacity'], '0.4');
  assert.equal(everything['--reader-bg'], '#000000');
  assert.equal(
    everything['--reader-text'],
    'color-mix(in srgb, #e2e2e2 40%, #000000)',
  );
  assert.equal(
    everything['--reader-link'],
    'color-mix(in srgb, #c8c8c8 40%, #000000)',
  );

  // At full opacity the toolbar colors stay plain.
  assert.equal(
    readerRootStyle(palette, { textOpacity: 100, dimInterface: true })[
      '--reader-text'
    ],
    '#e2e2e2',
  );
});
