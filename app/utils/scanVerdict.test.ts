import assert from 'node:assert/strict';
import test from 'node:test';
import type { CheckResult, Ownership, Wish } from '~/types/wishlist';
import { statusText, type AddBookRow } from '~/utils/addBookRows';
import {
  canBuy,
  scanVerdict,
  seriesText,
  wantOptions,
} from '~/utils/scanVerdict';
import { ownershipOf, wishFulfilled, wishNote } from '~/utils/wishes';

const book = {
  id: 'b',
  title: 'B',
  coverImagePath: null,
  authorNames: ['Tess Arden'],
  hasPhysicalCopy: false,
};
const owned = (extra: Partial<Ownership>): Ownership => ({
  book,
  hasPrint: false,
  hasEbook: false,
  sameEdition: false,
  hasThisPrint: false,
  hasThisEbook: false,
  otherEdition: false,
  ...extra,
});
const wish = (extra: Partial<Wish> = {}): Wish => ({
  id: 'w',
  rank: 1,
  form: 'any',
  thisEdition: false,
  title: 'B',
  authors: ['Tess Arden'],
  isbn: '9780000000019',
  note: '',
  provider: null,
  item: null,
  bookId: null,
  owned: null,
  ...extra,
});
const checked = (own?: Ownership, extra: Partial<AddBookRow> = {}) =>
  ({
    id: 'r',
    title: 'B',
    status: 'checked',
    physical: true,
    checking: true,
    check: { outcome: own ? 'owned' : 'new', isbn: '1', owned: own },
    ...extra,
  }) satisfies AddBookRow;

test('each answer names what is owned and offers what is missing', () => {
  const cases: Array<[Ownership | undefined, string, string[], boolean]> = [
    [undefined, 'You don’t have this', ['Want it'], true],
    [owned({}), 'In the library', ['Want it'], true],
    [owned({ hasEbook: true }), 'You have the ebook', ['Want in print'], true],
    [
      owned({ hasPrint: true, sameEdition: true, hasThisPrint: true }),
      'You have this in print',
      ['Want the ebook'],
      false,
    ],
    [
      owned({ hasPrint: true }),
      'You have this in print',
      ['Want the ebook', 'Want this edition'],
      false,
    ],
    [
      owned({ hasPrint: true, otherEdition: true }),
      'You have another edition',
      ['Want this edition'],
      true,
    ],
    [
      owned({ hasPrint: true, hasEbook: true, sameEdition: true }),
      'You have this in print',
      [],
      false,
    ],
  ];
  for (const [own, title, wants, buyable] of cases) {
    const row = checked(own);
    assert.equal(scanVerdict(row).title, title);
    assert.deepEqual(
      wantOptions(row).map((option) => option.label),
      wants,
      title,
    );
    assert.equal(canBuy(row), buyable, title);
  }
});

test('a wish leads the answer until the library has the wanted form', () => {
  const ebook = owned({ hasEbook: true });
  const waiting = checked(ebook, { wish: wish({ form: 'print' }) });
  assert.equal(scanVerdict(waiting).title, 'On your wishlist');
  assert.equal(scanVerdict(waiting).detail, 'You have the ebook.');
  assert.deepEqual(wantOptions(waiting), []);
  assert.equal(canBuy(waiting), true);

  const done = checked(ebook, { wish: wish({ form: 'ebook' }) });
  assert.equal(scanVerdict(done).title, 'You have the ebook');
  assert.match(scanVerdict(done).detail!, /still on your wishlist/);
});

test('a print wish and an ebook wish can stand side by side', () => {
  const labels = (row: AddBookRow) =>
    wantOptions(row).map((option) => option.label);
  const print = { wish: wish({ form: 'print' }) };
  const ebook = { wish: wish({ form: 'ebook' }) };
  assert.deepEqual(labels(checked(undefined, print)), ['Want the ebook too']);
  assert.deepEqual(labels(checked(undefined, ebook)), ['Want in print too']);
  assert.deepEqual(labels(checked(undefined, { wish: wish() })), []);
  assert.deepEqual(labels(checked(owned({ hasPrint: true }), ebook)), []);
  const both = checked(undefined, print);
  const check = { ...both.check, otherWishForms: ['ebook'] } as CheckResult;
  assert.deepEqual(labels({ ...both, check }), []);

  const edition = { wish: wish({ form: 'ebook', thisEdition: true }) };
  assert.equal(canBuy(checked(owned({ hasPrint: true }), edition)), false);
});

test('a wish for one edition needs that edition in the wanted form', () => {
  const done = (extra: Partial<Wish>, own: Partial<Ownership>) =>
    wishFulfilled(wish({ thisEdition: true, ...extra }), owned(own));
  const other = { hasPrint: true, hasEbook: true };
  const thisEbook = { ...other, sameEdition: true, hasThisEbook: true };
  for (const form of ['any', 'print', 'ebook'] as const)
    assert.equal(done({ form }, other), false, form);
  assert.equal(done({ form: 'ebook' }, thisEbook), true);
  assert.equal(done({ form: 'print' }, thisEbook), false);
  assert.equal(done({}, thisEbook), true);
  assert.equal(done({ bookId: 'another' }, thisEbook), true);
  assert.equal(done({ bookId: 'b' }, thisEbook), false, 'had this ebook');

  const pinned = wish({ form: 'ebook', thisEdition: true });
  assert.equal(
    wishNote({ ...pinned, owned: owned({ hasEbook: true }) }),
    'You have another edition',
  );
  assert.equal(
    wishNote({ ...pinned, owned: owned({ hasPrint: true }) }),
    'Print copy now in the library',
  );
});

test('a finished scan says when it took a book off the wishlist', () => {
  const row = checked(undefined, { status: 'added', takenWishes: [wish()] });
  assert.equal(
    scanVerdict(row).detail,
    'As a physical copy. Taken off your wishlist.',
  );
  assert.equal(
    statusText(row),
    'Added as a physical copy. Taken off your wishlist',
  );
});

test('series numbers read as ranges', () => {
  const text = (list: number[], number: number | null = 7) =>
    seriesText({ name: 'The Harbor Cycle', number, owned: list });
  assert.equal(
    text([1, 2, 3, 5]),
    'Book 7 of The Harbor Cycle. You have 1 to 3 and 5.',
  );
  assert.equal(text([1, 2]), 'Book 7 of The Harbor Cycle. You have 1 and 2.');
  assert.equal(
    text([1, 2.5, 4], null),
    'Part of The Harbor Cycle. You have 1, 2.5 and 4.',
  );
  assert.equal(text([]), 'Book 7 of The Harbor Cycle.');
});

test('a wishlist row tells what was there before from what is new', () => {
  const ebook = owned({ hasEbook: true });
  const note = (extra: Partial<Wish>) => wishNote(wish(extra));
  assert.equal(note({}), '');
  assert.equal(note({ owned: ebook }), 'Now in the library');
  assert.equal(note({ owned: ebook, bookId: 'b' }), 'You have the ebook');
  assert.equal(
    note({ owned: ebook, form: 'print' }),
    'Ebook now in the library',
  );
  const other = owned({ hasPrint: true, otherEdition: true });
  const edition = { form: 'print', thisEdition: true, owned: other } as const;
  assert.equal(note(edition), 'You have another edition');
  assert.equal(wishFulfilled(wish(edition), other), false);
});

test('the same book counts as another edition only by a recorded print ISBN', () => {
  const print = { ...book, hasPhysicalCopy: true };
  const identifiers = [{ type: 'isbn13', value: '9780000000019' }];
  assert.equal(ownershipOf(print).otherEdition, false);
  assert.equal(ownershipOf({ ...print, identifiers }).otherEdition, true);
  assert.equal(
    ownershipOf({ ...print, identifiers, hasEbook: true }).otherEdition,
    false,
  );
});
