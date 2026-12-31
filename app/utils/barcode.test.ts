import assert from 'node:assert/strict';
import test from 'node:test';
import {
  cameraErrorText,
  createBarcodeGate,
  isBookBarcode,
  visibleFrame,
} from './barcode';

test('only ISBN barcodes count as books', () => {
  assert.ok(isBookBarcode('9780306406157'));
  assert.ok(isBookBarcode('9791234567896'));
  assert.ok(!isBookBarcode('0012345678905'));
  assert.ok(!isBookBarcode('978030640615'));
});

test('a barcode held in view is one scan until it leaves', () => {
  const see = createBarcodeGate();
  assert.equal(see('a', 1000), 'a');
  assert.equal(see('a', 1100), null);
  assert.equal(see(null, 2000), null);
  assert.equal(see('a', 2100), null, 'a blurred moment is not a new scan');
  assert.equal(see('b', 2200), 'b', 'the next book needs no pause');
  assert.equal(see(null, 3800), null);
  assert.equal(see('b', 3900), 'b', 'a second copy scans again');
});

test('only the part of the frame on screen is read', () => {
  assert.deepEqual(
    visibleFrame({ width: 1080, height: 1920 }, { width: 360, height: 180 }),
    { x: 0, y: 690, width: 1080, height: 540 },
  );
  assert.deepEqual(
    visibleFrame({ width: 1920, height: 1080 }, { width: 100, height: 100 }),
    { x: 420, y: 0, width: 1080, height: 1080 },
  );
});

test('a refused camera says what to change', () => {
  assert.match(cameraErrorText({ name: 'NotAllowedError' }), /settings/);
  assert.match(cameraErrorText(new Error('x')), /Try again/);
});
