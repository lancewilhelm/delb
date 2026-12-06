import assert from 'node:assert/strict';
import test from 'node:test';
import { effectScope, nextTick, ref } from 'vue';
import { useDialogFocus } from '~/composables/useDialogFocus';
import {
  isTopDialog,
  pushDialog,
  removeDialog,
  trapTabFocus,
  type FocusableContainer,
} from '~/utils/focusable';

function makeControl(name: string, visible = true) {
  let focused = false;
  const control = {
    name,
    isConnected: true,
    focus() {
      focused = true;
      currentActive = control;
    },
    getClientRects: () => (visible ? [{}] : []),
    get focused() {
      return focused;
    },
    reset() {
      focused = false;
    },
  };
  return control;
}

let currentActive: unknown = null;

test('trapTabFocus wraps forward and backward across visible focusable controls', () => {
  const first = makeControl('first');
  const hidden = makeControl('hidden', false);
  const last = makeControl('last');
  const container: FocusableContainer = {
    querySelectorAll: () => [first, hidden, last] as unknown as HTMLElement[],
  };

  let prevented = false;
  assert.equal(
    trapTabFocus(
      container,
      {
        key: 'Tab',
        shiftKey: false,
        preventDefault: () => {
          prevented = true;
        },
      },
      last as unknown as Element,
    ),
    true,
  );
  assert.equal(prevented, true);
  assert.equal(first.focused, true);

  first.reset();
  prevented = false;
  assert.equal(
    trapTabFocus(
      container,
      {
        key: 'Tab',
        shiftKey: true,
        preventDefault: () => {
          prevented = true;
        },
      },
      first as unknown as Element,
    ),
    true,
  );
  assert.equal(prevented, true);
  assert.equal(last.focused, true);

  prevented = false;
  assert.equal(
    trapTabFocus(
      container,
      {
        key: 'Tab',
        shiftKey: false,
        preventDefault: () => {
          prevented = true;
        },
      },
      first as unknown as Element,
    ),
    false,
  );
  assert.equal(prevented, false);
});

test('dialog stack routes Escape only to the topmost open dialog and ignores closed dialogs', async () => {
  const listeners = new Set<(event: KeyboardEvent) => void>();
  const prevWindow = globalThis.window;
  const prevDocument = globalThis.document;
  const prevHTMLElement = globalThis.HTMLElement;

  const setActive = (element: unknown) => {
    currentActive = element;
  };

  class FakeElement {
    isConnected = true;
    focused = false;
    focus() {
      this.focused = true;
      setActive(this);
    }
    getClientRects() {
      return [{}];
    }
    contains() {
      return false;
    }
    querySelectorAll() {
      return [];
    }
  }

  const trigger = new FakeElement();
  currentActive = trigger;

  globalThis.HTMLElement = FakeElement as unknown as typeof HTMLElement;
  globalThis.window = {
    addEventListener: (_type: string, fn: (event: KeyboardEvent) => void) =>
      listeners.add(fn),
    removeEventListener: (_type: string, fn: (event: KeyboardEvent) => void) =>
      listeners.delete(fn),
  } as unknown as Window & typeof globalThis;
  globalThis.document = {
    get activeElement() {
      return currentActive;
    },
  } as unknown as Document;

  const scope = effectScope();
  try {
    const outerOpen = ref(false);
    const innerOpen = ref(false);
    const outerEl = ref<HTMLElement | null>(
      new FakeElement() as unknown as HTMLElement,
    );
    const innerEl = ref<HTMLElement | null>(
      new FakeElement() as unknown as HTMLElement,
    );
    let outerEscapes = 0;
    let innerEscapes = 0;

    scope.run(() => {
      useDialogFocus({
        open: outerOpen,
        container: outerEl,
        onEscape: () => {
          outerEscapes++;
          outerOpen.value = false;
        },
      });
      useDialogFocus({
        open: innerOpen,
        container: innerEl,
        onEscape: () => {
          innerEscapes++;
          innerOpen.value = false;
        },
      });
    });

    const fireEscape = () => {
      const event = {
        key: 'Escape',
        defaultPrevented: false,
        preventDefault() {
          this.defaultPrevented = true;
        },
        stopPropagation() {},
      } as unknown as KeyboardEvent;
      for (const fn of Array.from(listeners)) fn(event);
    };

    fireEscape();
    assert.equal(outerEscapes, 0);
    assert.equal(innerEscapes, 0);
    assert.equal(listeners.size, 0);

    outerOpen.value = true;
    await nextTick();
    assert.equal(listeners.size, 1);

    innerOpen.value = true;
    await nextTick();
    assert.equal(listeners.size, 2);

    fireEscape();
    assert.equal(innerEscapes, 1);
    assert.equal(outerEscapes, 0);
    assert.equal(innerOpen.value, false);
    assert.equal(outerOpen.value, true);

    fireEscape();
    assert.equal(outerEscapes, 1);
    assert.equal(outerOpen.value, false);
    assert.equal(listeners.size, 0);
    assert.equal(currentActive, trigger);
  } finally {
    scope.stop();
    globalThis.window = prevWindow;
    globalThis.document = prevDocument;
    globalThis.HTMLElement = prevHTMLElement;
  }
});

test('dialog stack helpers push, track top, and remove ids cleanly', () => {
  const first = Symbol('first');
  const second = Symbol('second');
  pushDialog(first);
  assert.equal(isTopDialog(first), true);
  pushDialog(second);
  assert.equal(isTopDialog(first), false);
  assert.equal(isTopDialog(second), true);
  removeDialog(second);
  assert.equal(isTopDialog(first), true);
  removeDialog(first);
  assert.equal(isTopDialog(first), false);
});
