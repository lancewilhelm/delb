import assert from 'node:assert/strict';
import test from 'node:test';
import { effectScope, ref, shallowRef } from 'vue';
import {
  useDismissibleLayer,
  type DismissReason,
} from '~/composables/useDismissibleLayer';

test('useDismissibleLayer attaches listeners only while open and distinguishes inside vs outside clicks', () => {
  const docListeners = new Map<string, Set<(event: Event) => void>>();
  const prevDoc = globalThis.document;
  const prevNode = globalThis.Node;

  class FakeNode {
    children: FakeNode[] = [];
    contains(target: FakeNode | null): boolean {
      return (
        target === this || this.children.some((child) => child.contains(target))
      );
    }
  }

  const panelNode = new FakeNode();
  const childNode = new FakeNode();
  panelNode.children.push(childNode);
  const outsideNode = new FakeNode();

  globalThis.Node = FakeNode as unknown as typeof Node;
  globalThis.document = {
    addEventListener(type: string, fn: (event: Event) => void) {
      if (!docListeners.has(type)) docListeners.set(type, new Set());
      docListeners.get(type)?.add(fn);
    },
    removeEventListener(type: string, fn: (event: Event) => void) {
      docListeners.get(type)?.delete(fn);
    },
  } as unknown as Document;

  const scope = effectScope();
  try {
    const open = ref(false);
    const panel = shallowRef<HTMLElement | null>(
      panelNode as unknown as HTMLElement,
    );
    const reasons: DismissReason[] = [];

    scope.run(() => {
      useDismissibleLayer({
        open,
        containers: [panel],
        onDismiss: (reason) => {
          reasons.push(reason);
          open.value = false;
        },
      });
    });

    assert.equal(docListeners.get('pointerdown')?.size ?? 0, 0);
    assert.equal(docListeners.get('keydown')?.size ?? 0, 0);

    open.value = true;
    assert.equal(docListeners.get('pointerdown')?.size, 1);
    assert.equal(docListeners.get('keydown')?.size, 1);

    for (const fn of docListeners.get('pointerdown') ?? []) {
      fn({ target: childNode } as unknown as Event);
    }
    assert.deepEqual(reasons, []);
    assert.equal(open.value, true);

    for (const fn of docListeners.get('pointerdown') ?? []) {
      fn({ target: outsideNode } as unknown as Event);
    }
    assert.deepEqual(reasons, ['outside']);
    assert.equal(open.value, false);
    assert.equal(docListeners.get('pointerdown')?.size, 0);

    open.value = true;
    let prevented = false;
    let stopped = false;
    for (const fn of docListeners.get('keydown') ?? []) {
      fn({
        key: 'Escape',
        defaultPrevented: false,
        preventDefault() {
          prevented = true;
        },
        stopPropagation() {
          stopped = true;
        },
      } as unknown as Event);
    }
    assert.equal(prevented, true);
    assert.equal(stopped, true);
    assert.deepEqual(reasons, ['outside', 'escape']);
    assert.equal(open.value, false);
  } finally {
    scope.stop();
    globalThis.document = prevDoc;
    globalThis.Node = prevNode;
  }
});
