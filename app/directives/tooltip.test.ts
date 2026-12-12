import assert from 'node:assert/strict';
import test from 'node:test';
import type { DirectiveBinding } from 'vue';
import tooltip, { type TooltipBindingValue } from '~/directives/tooltip';

type Listener = (event: Event) => void;

class FakeTarget {
  listeners = new Map<string, Set<Listener>>();
  addEventListener(type: string, fn: Listener) {
    if (!this.listeners.has(type)) this.listeners.set(type, new Set());
    this.listeners.get(type)!.add(fn);
  }
  removeEventListener(type: string, fn: Listener) {
    this.listeners.get(type)?.delete(fn);
  }
  dispatch(type: string, target: unknown = this) {
    for (const fn of [...(this.listeners.get(type) ?? [])])
      fn({ target } as unknown as Event);
  }
  listenerCount() {
    return [...this.listeners.values()].reduce((n, set) => n + set.size, 0);
  }
}

class FakeElement extends FakeTarget {
  attrs = new Map<string, string>();
  children: FakeElement[] = [];
  parentNode: FakeElement | null = null;
  parentElement: FakeElement | null = null;
  className = '';
  id = '';
  textContent = '';
  rect = { left: 0, top: 0, width: 0, height: 0, right: 0, bottom: 0 };
  style: Record<string, unknown> & {
    vars: Record<string, string>;
    setProperty(name: string, value: string): void;
    removeProperty(name: string): void;
  };
  constructor(public tag: string) {
    super();
    const vars: Record<string, string> = {};
    this.style = {
      display: '',
      opacity: '',
      vars,
      setProperty: (name: string, value: string) => {
        vars[name] = value;
      },
      removeProperty: (name: string) => {
        if (name === 'max-width') this.style.maxWidth = '';
      },
    };
  }
  getAttribute(name: string) {
    return this.attrs.get(name) ?? null;
  }
  setAttribute(name: string, value: string) {
    this.attrs.set(name, value);
  }
  hasAttribute(name: string) {
    return this.attrs.has(name);
  }
  removeAttribute(name: string) {
    this.attrs.delete(name);
  }
  appendChild(child: FakeElement) {
    child.parentNode = this;
    this.children.push(child);
    return child;
  }
  removeChild(child: FakeElement) {
    this.children = this.children.filter((entry) => entry !== child);
    child.parentNode = null;
    return child;
  }
  contains(node: unknown): boolean {
    return node === this || this.children.some((child) => child.contains(node));
  }
  querySelector(tag: string): FakeElement | null {
    for (const child of this.children) {
      if (child.tag === tag) return child;
      const found = child.querySelector(tag);
      if (found) return found;
    }
    return null;
  }
  getBoundingClientRect() {
    return this.rect;
  }
}

function setup() {
  const timers: { fn: () => void; ms: number; done: boolean }[] = [];
  const frames: (() => void)[] = [];
  const body = new FakeElement('body');
  const doc = Object.assign(new FakeTarget(), {
    body,
    createElement: (tag: string) => new FakeElement(tag),
  });
  const win = Object.assign(new FakeTarget(), {
    innerWidth: 1000,
    innerHeight: 800,
    setTimeout: (fn: () => void, ms: number) =>
      timers.push({ fn, ms, done: false }),
    clearTimeout: (id: number) => {
      const timer = timers[id - 1];
      if (timer) timer.done = true;
    },
    getComputedStyle: () => ({ overflow: '', overflowX: '', overflowY: '' }),
  });
  const g = globalThis as Record<string, unknown>;
  const saved = Object.fromEntries(
    [
      'window',
      'document',
      'requestAnimationFrame',
      'HTMLButtonElement',
      'HTMLAnchorElement',
    ].map((key) => [key, g[key]]),
  );
  g.window = win;
  g.document = doc;
  g.requestAnimationFrame = (fn: () => void) => frames.push(fn);
  g.HTMLButtonElement = class {};
  g.HTMLAnchorElement = class {};
  return {
    body,
    doc,
    win,
    /** Runs the timers queued so far and returns their delays. */
    flushTimers() {
      const due = timers.filter((timer) => !timer.done);
      for (const timer of due) timer.done = true;
      for (const timer of due) timer.fn();
      return due.map((timer) => timer.ms);
    },
    flushFrames() {
      for (const fn of frames.splice(0)) fn();
    },
    restore() {
      Object.assign(g, saved);
    },
  };
}

const bind = (value: TooltipBindingValue) =>
  ({ value }) as DirectiveBinding<TooltipBindingValue>;
const call = (
  hook: 'mounted' | 'updated' | 'beforeUnmount',
  el: FakeElement,
  value: TooltipBindingValue = '',
) =>
  (tooltip[hook] as unknown as (...args: unknown[]) => void)(
    el,
    bind(value),
    null,
    null,
  );

test('v-tooltip shows on hover and focus, hides outside, and cleans up', () => {
  const env = setup();
  try {
    const el = new FakeElement('span');
    el.rect = {
      left: 100,
      top: 100,
      width: 20,
      height: 20,
      right: 120,
      bottom: 120,
    };
    call('mounted', el, 'Save changes');
    const tip = env.body.children[0]!;
    assert.equal(el.getAttribute('tabindex'), '0');
    assert.equal(tip.getAttribute('role'), 'tooltip');
    assert.equal(tip.className, 'tooltip');
    assert.equal(el.getAttribute('aria-describedby'), tip.id);
    assert.equal(tip.querySelector('span')?.textContent, 'Save changes');
    assert.equal(tip.style.pointerEvents, 'none');
    assert.equal(tip.getAttribute('data-state'), 'closed');

    tip.rect = {
      left: 0,
      top: 0,
      width: 40,
      height: 10,
      right: 40,
      bottom: 10,
    };
    el.dispatch('pointerenter');
    assert.deepEqual(env.flushTimers(), [500]);
    assert.equal(tip.getAttribute('data-state'), 'open');
    assert.equal(tip.style.display, '');
    assert.equal(tip.style.vars['--tooltip-x'], '90px');
    assert.equal(tip.style.vars['--tooltip-y'], '82px');
    env.flushFrames();
    assert.equal(tip.getAttribute('data-state'), 'open');

    env.doc.dispatch('pointerdown', el);
    assert.deepEqual(env.flushTimers(), []);
    env.doc.dispatch('pointerdown', new FakeElement('div'));
    assert.deepEqual(env.flushTimers(), [0]);
    assert.equal(tip.getAttribute('data-state'), 'closed');
    assert.equal(tip.style.display, 'none');

    el.dispatch('focus');
    env.flushTimers();
    assert.equal(tip.getAttribute('data-state'), 'open');
    call('updated', el, '');
    env.flushTimers();
    assert.equal(tip.getAttribute('data-state'), 'closed');
    assert.equal(el.getAttribute('aria-describedby'), null);

    call('beforeUnmount', el);
    assert.equal(env.body.children.length, 0);
    assert.equal(el.listenerCount(), 0);
    assert.equal(env.doc.listenerCount(), 0);
    assert.equal(env.win.listenerCount(), 0);
  } finally {
    env.restore();
  }
});

test('v-tooltip labels aria-hidden targets and applies object options', () => {
  const env = setup();
  try {
    const icon = new FakeElement('span');
    icon.setAttribute('aria-hidden', 'true');
    call('mounted', icon, {
      text: 'Delete',
      side: 'right',
      autoFlip: false,
      maxWidth: '12rem',
      interactive: true,
      showDelay: 20,
    });
    const tip = env.body.children[0]!;
    assert.equal(icon.getAttribute('tabindex'), null);
    assert.equal(icon.getAttribute('aria-describedby'), null);
    assert.equal(icon.getAttribute('aria-label'), 'Delete');
    assert.equal(tip.style.maxWidth, '12rem');
    assert.equal(tip.style.pointerEvents, 'auto');

    icon.rect = {
      left: 100,
      top: 100,
      width: 20,
      height: 20,
      right: 120,
      bottom: 120,
    };
    tip.rect = {
      left: 0,
      top: 0,
      width: 40,
      height: 10,
      right: 40,
      bottom: 10,
    };
    icon.dispatch('pointerenter');
    assert.deepEqual(env.flushTimers(), [20]);
    assert.equal(tip.style.vars['--tooltip-x'], '128px');
    assert.equal(tip.style.vars['--tooltip-y'], '105px');
    env.doc.dispatch('pointerdown', tip.children[0]);
    assert.deepEqual(env.flushTimers(), []);

    call('updated', icon, '');
    assert.equal(icon.getAttribute('aria-label'), null);
    call('beforeUnmount', icon);
    assert.equal(env.doc.listenerCount(), 0);
    assert.equal(env.win.listenerCount(), 0);
  } finally {
    env.restore();
  }
});
