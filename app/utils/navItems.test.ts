import assert from 'node:assert/strict';
import test from 'node:test';
import {
  CATALOG_NAV_ITEMS,
  HOME_NAV_ITEM,
  PRIMARY_NAV_ITEMS,
  isNavItemActive,
} from './navItems';

const books = PRIMARY_NAV_ITEMS[0]!;
const series = CATALOG_NAV_ITEMS[1]!;

test('Home is active only on the dashboard', () => {
  assert.equal(isNavItemActive('/', HOME_NAV_ITEM), true);
  assert.equal(isNavItemActive('/books', HOME_NAV_ITEM), false);
});

test('an item is active on its page and the pages beneath it', () => {
  assert.equal(isNavItemActive('/books', books), true);
  assert.equal(isNavItemActive('/books/abc', books), true);
  assert.equal(isNavItemActive('/series/7', series), true);
});

test('an item is not active on a page that only shares a prefix', () => {
  assert.equal(isNavItemActive('/bookshelf', books), false);
  assert.equal(isNavItemActive('/', books), false);
});
