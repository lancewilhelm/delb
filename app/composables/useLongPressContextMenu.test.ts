import assert from 'node:assert/strict';
import test from 'node:test';
import { effectScope } from 'vue';
import { useLongPressContextMenu } from './useLongPressContextMenu';

function pointerEvent(
  overrides: Partial<{
    pointerType: string;
    button: number;
    clientX: number;
    clientY: number;
  }> = {},
) {
  return {
    pointerType: 'touch',
    button: 0,
    clientX: 100,
    clientY: 200,
    ...overrides,
  } as unknown as PointerEvent;
}

test('long press opens menu after delay, suppresses release click, and skips duplicate native contextmenu', (t) => {
  t.mock.timers.enable({ apis: ['setTimeout', 'Date'] });
  const opened: Array<{ x: number; y: number }> = [];
  const scope = effectScope();
  const handlers = scope.run(() =>
    useLongPressContextMenu({
      onOpen: (coords) => opened.push(coords),
    }),
  )!;

  handlers.onPointerDown(pointerEvent({ clientX: 80, clientY: 140 }));
  t.mock.timers.tick(499);
  assert.equal(opened.length, 0);

  t.mock.timers.tick(1);
  assert.deepEqual(opened, [{ x: 80, y: 140 }]);

  let prevented = false;
  let stopped = false;
  handlers.onClickCapture({
    preventDefault: () => {
      prevented = true;
    },
    stopPropagation: () => {
      stopped = true;
    },
  } as unknown as MouseEvent);
  assert.equal(prevented, true);
  assert.equal(stopped, true);

  let contextPrevented = false;
  handlers.onContextMenu({
    clientX: 82,
    clientY: 142,
    preventDefault: () => {
      contextPrevented = true;
    },
  } as unknown as MouseEvent);
  assert.equal(contextPrevented, true);
  assert.equal(opened.length, 1);

  scope.stop();
});

test('long press triggers haptic feedback when supported and ignores errors', (t) => {
  t.mock.timers.enable({ apis: ['setTimeout', 'Date'] });
  const vibrated: unknown[] = [];
  const originalDescriptor = Object.getOwnPropertyDescriptor(
    globalThis,
    'navigator',
  );
  Object.defineProperty(globalThis, 'navigator', {
    configurable: true,
    value: {
      vibrate: (pattern: unknown) => {
        vibrated.push(pattern);
        return true;
      },
    },
  });

  try {
    const scope = effectScope();
    const handlers = scope.run(() =>
      useLongPressContextMenu({
        onOpen: () => {},
      }),
    )!;

    handlers.onPointerDown(pointerEvent({ clientX: 40, clientY: 60 }));
    t.mock.timers.tick(500);
    assert.deepEqual(vibrated, [10]);

    scope.stop();
  } finally {
    if (originalDescriptor) {
      Object.defineProperty(globalThis, 'navigator', originalDescriptor);
    } else {
      delete (globalThis as Record<string, unknown>).navigator;
    }
  }
});

test('long press cancels on movement or early release, while mouse right-click opens immediately', (t) => {
  t.mock.timers.enable({ apis: ['setTimeout', 'Date'] });
  const opened: Array<{ x: number; y: number }> = [];
  const scope = effectScope();
  const handlers = scope.run(() =>
    useLongPressContextMenu({
      onOpen: (coords) => opened.push(coords),
    }),
  )!;

  handlers.onPointerDown(pointerEvent({ clientX: 50, clientY: 50 }));
  handlers.onPointerMove(pointerEvent({ clientX: 65, clientY: 50 }));
  t.mock.timers.tick(600);
  assert.equal(opened.length, 0);

  handlers.onPointerDown(pointerEvent({ clientX: 50, clientY: 50 }));
  t.mock.timers.tick(200);
  handlers.onPointerUp();
  t.mock.timers.tick(400);
  assert.equal(opened.length, 0);

  handlers.onPointerDown(pointerEvent({ pointerType: 'mouse' }));
  t.mock.timers.tick(600);
  assert.equal(opened.length, 0);

  let contextPrevented = false;
  handlers.onContextMenu({
    clientX: 300,
    clientY: 220,
    preventDefault: () => {
      contextPrevented = true;
    },
  } as unknown as MouseEvent);
  assert.equal(contextPrevented, true);
  assert.deepEqual(opened, [{ x: 300, y: 220 }]);

  scope.stop();
});
