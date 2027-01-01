import assert from 'node:assert/strict';
import test, { type TestContext } from 'node:test';
import type { Publication } from './publication';
import {
  searchPublication,
  type SearchCursor,
  type SearchResult,
} from './search';

/** One paragraph for each section, in the parts of the DOM that search uses. */
function fakeBook(t: TestContext, texts: string[]) {
  const read: string[] = [];
  t.mock.method(globalThis, 'fetch', async (url: string) => {
    read.push(url);
    return new Response(texts[Number(url.split('/').at(-1))], {
      headers: { 'content-type': 'text/html' },
    });
  });
  const globals = globalThis as Record<string, unknown>;
  globals.NodeFilter = { SHOW_TEXT: 4, FILTER_ACCEPT: 1, FILTER_REJECT: 2 };
  globals.DOMParser = class {
    parseFromString(data: string) {
      const element = (localName: string, parent: unknown) => ({
        nodeType: 1,
        localName,
        parentElement: parent,
        parentNode: parent,
        childNodes: [] as unknown[],
      });
      const html = element('html', null);
      const body = element('body', html);
      html.childNodes.push(body);
      const p = element('p', body);
      body.childNodes.push(p);
      const text = {
        nodeType: 3,
        data,
        textContent: data,
        parentElement: p,
        parentNode: p,
        childNodes: [],
      };
      p.childNodes.push(text);
      const nodes = [text];
      return {
        documentElement: html,
        querySelector: () => body,
        createTreeWalker: () => ({ nextNode: () => nodes.shift() ?? null }),
      };
    }
  };
  t.after(() => {
    delete globals.NodeFilter;
    delete globals.DOMParser;
  });
  const publication = {
    spineStep: 6,
    sections: texts.map((_, i) => ({ path: `${i}`, idref: `s${i}` })),
  } as unknown as Publication;
  return {
    read,
    async search(limit?: number, from?: SearchCursor | null) {
      const search = searchPublication(
        publication,
        '/book/',
        'salt',
        new AbortController().signal,
        { limit, from },
      );
      const results: SearchResult[] = [];
      while (true) {
        const step = await search.next();
        if (step.done) return { results, next: step.value };
        results.push(...step.value);
      }
    },
  };
}

test('a search continues after its limit without gaps or repeats', async (t) => {
  const book = fakeBook(t, ['salt salt salt', 'none', 'salt salt']);
  const whole = await book.search();
  assert.equal(whole.results.length, 5);
  assert.equal(whole.next, null);

  const first = await book.search(2);
  assert.deepEqual(first.next, { section: 0, offset: 10 });
  const second = await book.search(2, first.next);
  assert.deepEqual(second.next, { section: 2, offset: 5 });
  book.read.length = 0;
  const last = await book.search(2, second.next);
  assert.equal(last.next, null);
  assert.deepEqual(book.read, ['/book/2'], 'earlier sections are not read');
  assert.deepEqual(
    [...first.results, ...second.results, ...last.results],
    whole.results,
  );
});

test('a search stops at 500 matches and says whether there are more', async (t) => {
  const book = fakeBook(t, ['salt '.repeat(500), 'salt']);
  const first = await book.search();
  assert.equal(first.results.length, 500);
  assert.deepEqual(first.next, { section: 1, offset: 0 });
  const rest = await book.search(500, first.next);
  assert.equal(rest.results.length, 1);
  assert.equal(rest.next, null);
});
