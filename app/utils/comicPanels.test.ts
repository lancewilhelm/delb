import assert from 'node:assert/strict';
import test from 'node:test';
import { findPanels, panelStyle, WHOLE_PAGE } from './comicPanels';

const WIDTH = 200;
const HEIGHT = 300;
type Rect = [x: number, y: number, width: number, height: number];

function draw(rects: Rect[], paper = 255, ink = 90) {
  const gray = new Uint8Array(WIDTH * HEIGHT).fill(paper);
  for (const [x, y, width, height] of rects) {
    for (let row = y; row < y + height; row++) {
      gray.fill(ink, row * WIDTH + x, row * WIDTH + x + width);
    }
  }
  return gray;
}
function panels(gray: Uint8Array, rightToLeft = false): Rect[] {
  return findPanels(gray, WIDTH, HEIGHT, rightToLeft).map((panel) => [
    Math.round(panel.x * WIDTH),
    Math.round(panel.y * HEIGHT),
    Math.round(panel.width * WIDTH),
    Math.round(panel.height * HEIGHT),
  ]);
}

const a: Rect = [10, 10, 85, 80];
const b: Rect = [105, 10, 85, 80];
const c: Rect = [10, 100, 180, 90];
const d: Rect = [10, 200, 85, 90];
const e: Rect = [105, 200, 85, 40];
const f: Rect = [105, 250, 85, 40];

test('panels come in reading order, in both directions', () => {
  const page = draw([a, b, c, d, e, f]);
  assert.deepEqual(panels(page), [a, b, c, d, e, f]);
  assert.deepEqual(panels(page, true), [b, a, c, e, f, d]);
  assert.deepEqual(panels(draw([a, b, c, d, e, f], 0, 200)), [
    a,
    b,
    c,
    d,
    e,
    f,
  ]);
});

test('page numbers and specks do not make panels', () => {
  const page = draw([a, b, c, d, e, f, [97, 293, 6, 5]]);
  page[95 * WIDTH + 60] = 0;
  page[50 * WIDTH + 100] = 0;
  assert.deepEqual(panels(page), [a, b, c, d, e, f]);
});

test('a page without clear panels stays whole', () => {
  const whole = [[0, 0, WIDTH, HEIGHT]];
  assert.deepEqual(panels(draw([])), whole);
  assert.deepEqual(panels(draw([c])), whole);
  assert.deepEqual(panels(draw([[0, 0, WIDTH, HEIGHT]])), whole);
  // A page of scattered drawings: zooming into each would lose the page.
  assert.deepEqual(
    panels(
      draw([
        [10, 10, 40, 40],
        [150, 130, 40, 40],
        [10, 250, 40, 40],
      ]),
    ),
    whole,
  );
});

test('a panel fills the area and hides the rest of the page', () => {
  const area = { width: 400, height: 600 };
  const page = { width: 200, height: 300 };
  const corner = { x: 0.5, y: 0, width: 0.5, height: 0.5 };
  const style = panelStyle(corner, page, area);
  assert.equal(style.clipPath, 'inset(0.00% 0.00% 49.40% 49.40%)');
  assert.equal(
    style.transform,
    'translate(-390.5px, 0.0px) scale(3.9526)',
    'the right edge of the page meets the right edge of the area',
  );
  assert.deepEqual(panelStyle(WHOLE_PAGE, page, area), {
    width: '200px',
    height: '300px',
    transform: 'translate(0.0px, 0.0px) scale(2.0000)',
    clipPath: 'inset(0.00% 0.00% 0.00% 0.00%)',
  });
});
