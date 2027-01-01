import assert from 'node:assert/strict';
import test, { type TestContext } from 'node:test';
import { EpubView, type NotePreview, type ViewTarget } from './view';

const ORIGIN = 'https://delb.example.invalid';
const BASE = '/api/books/b1/files/f1/publication/v1/';

/** The parts of the DOM that a card's content is built from. */
class FakeNode {
  nodeType: number;
  childNodes: FakeNode[] = [];
  attributes: Record<string, string> = {};
  constructor(
    public localName: string,
    public data = '',
  ) {
    this.nodeType = localName === '#text' ? 3 : 1;
  }
  get textContent(): string {
    return this.data + this.childNodes.map((n) => n.textContent).join('');
  }
  appendChild(node: FakeNode) {
    this.childNodes.push(node);
    return node;
  }
  setAttribute(name: string, value: string) {
    this.attributes[name] = value;
  }
  getAttribute(name: string) {
    return this.attributes[name] ?? null;
  }
  getAttributeNS() {
    return null;
  }
  querySelector(name: string): FakeNode | null {
    for (const child of this.childNodes) {
      if (child.localName === name) return child;
      const found = child.querySelector(name);
      if (found) return found;
    }
    return null;
  }
  querySelectorAll() {
    return [];
  }
  html(): string {
    const inner = this.data + this.childNodes.map((n) => n.html()).join('');
    if (this.localName.startsWith('#')) return inner;
    const attributes = Object.entries(this.attributes)
      .map(([name, value]) => ` ${name}="${value}"`)
      .join('');
    return `<${this.localName}${attributes}>${inner}</${this.localName}>`;
  }
}

function el(
  name: string,
  attributes: Record<string, string>,
  ...children: Array<FakeNode | string>
) {
  const node = new FakeNode(name);
  node.attributes = attributes;
  node.childNodes = children.map((child) =>
    typeof child === 'string' ? new FakeNode('#text', child) : child,
  );
  return node;
}

function setup(
  t: TestContext,
  files: Record<string, { type: string; body?: FakeNode }>,
) {
  const globals = globalThis as Record<string, unknown>;
  const saved = { ...globals };
  const fakes: Record<string, unknown> = {
    Node: { ELEMENT_NODE: 1, TEXT_NODE: 3 },
    window: { location: { href: `${ORIGIN}/books/b1/read` } },
    document: {
      createDocumentFragment: () => new FakeNode('#fragment'),
      createElement: (name: string) => new FakeNode(name),
      createTextNode: (data: string) => new FakeNode('#text', data),
    },
    DOMParser: class {
      parseFromString(path: string) {
        const root = el('html', {}, files[path]!.body!);
        return {
          documentElement: root,
          querySelector: (name: string) => root.querySelector(name),
          getElementsByTagName: () => [],
          getElementById: () => null,
        };
      }
    },
  };
  Object.assign(globals, fakes);
  t.after(() => {
    for (const name of Object.keys(fakes)) {
      if (name in saved) globals[name] = saved[name];
      else delete globals[name];
    }
  });
  const fetched: string[] = [];
  t.mock.method(globalThis, 'fetch', async (url: string) => {
    fetched.push(url);
    const path = url.slice(`${ORIGIN}${BASE}`.length);
    const file = files[path];
    return file
      ? new Response(path, { headers: { 'content-type': file.type } })
      : new Response('', { status: 404 });
  });

  const notes: NotePreview[] = [];
  const targets: ViewTarget[] = [];
  const rect = { left: 0, top: 0, right: 10, bottom: 10, width: 10 };
  // The constructor needs a browser. A click needs only these fields.
  const view = Object.create(EpubView.prototype);
  Object.assign(view, {
    opts: {
      baseUrl: BASE,
      publication: { sections: [{ path: 'text/one.xhtml' }] },
      onNote: (note: NotePreview) => notes.push(note),
      onBookLink: (target: ViewTarget) => targets.push(target),
    },
    host: { getBoundingClientRect: () => rect },
    frame: { getBoundingClientRect: () => rect, offsetWidth: 10 },
    doc: { baseURI: `${ORIGIN}${BASE}text/one.xhtml` },
    sectionIndex: 0,
    loadToken: 0,
    destroyed: false,
  });
  return {
    view,
    notes,
    targets,
    fetched,
    async click(href: string, text = 'See the appendix') {
      const link = el('a', { href }, text);
      Object.assign(link, {
        closest: () => link,
        getBoundingClientRect: () => rect,
      });
      view.handleClick({ target: link, preventDefault() {} });
      await new Promise((resolve) => setTimeout(resolve, 5));
    },
  };
}

const html = (note: NotePreview) =>
  (note.content as unknown as FakeNode).html();

test('a link to a page outside the spine shows a clean copy of it', async (t) => {
  const reader = setup(t, {
    'text/appendix.xhtml': {
      type: 'application/xhtml+xml',
      body: el(
        'body',
        { onload: 'run()' },
        el('h1', { class: 'big' }, 'Appendix'),
        el('script', {}, 'run()'),
        el('div', { style: 'position: fixed' }, 'Tides'),
        el('img', { src: '../images/map.png', alt: 'Map', onerror: 'run()' }),
        el('img', { src: 'https://tracker.example.invalid/x.png' }),
        el('img', { src: '..%2F..%2F..%2F..%2Fdownload' }),
      ),
    },
  });
  await reader.click('appendix.xhtml');
  assert.deepEqual(reader.targets, []);
  assert.equal(reader.notes.length, 1);
  const note = reader.notes[0]!;
  assert.equal(note.label, 'See the appendix');
  assert.equal(note.target, null);
  assert.equal(note.url, `${ORIGIN}${BASE}text/appendix.xhtml`);
  assert.equal(
    html(note),
    '<p><strong>Appendix</strong></p><div>Tides</div>' +
      `<img src="${ORIGIN}${BASE}images/map.png" alt="Map"></img>`,
  );
});

test('a link to a picture shows it', async (t) => {
  const reader = setup(t, { 'images/map.svg': { type: 'image/svg+xml' } });
  await reader.click('../images/map.svg', 'Map');
  assert.equal(
    html(reader.notes[0]!),
    `<img src="${ORIGIN}${BASE}images/map.svg" alt="Map"></img>`,
  );
});

test('a link to a missing or unknown file says so', async (t) => {
  const reader = setup(t, { 'data.zip': { type: 'application/zip' } });
  await reader.click('gone.xhtml');
  await reader.click('../data.zip');
  // An encoded path must not reach the rest of the server.
  await reader.click('..%2F..%2F..%2F..%2Fdownload');
  assert.deepEqual(
    reader.notes.map((note) => [html(note), Boolean(note.url)]),
    [
      ['<p>The book links to a file that could not be opened.</p>', false],
      ['<p>Delb cannot show this file here.</p>', true],
      ['<p>The book links to a file that could not be opened.</p>', false],
    ],
  );
  assert.equal(reader.fetched.length, 2);
});

test('a link to a section still opens it, and a late card is dropped', async (t) => {
  const reader = setup(t, { 'images/map.png': { type: 'image/png' } });
  await reader.click('one.xhtml#two');
  assert.deepEqual(reader.targets, [{ section: 0, fragment: 'two' }]);
  assert.deepEqual(reader.fetched, []);
  const late = reader.click('../images/map.png');
  reader.view.loadToken += 1;
  await late;
  assert.deepEqual(reader.notes, []);
});
