import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { account, request, json, expectStatus } from './library-fixtures.mjs';

const owner = await account('File-editor');
const reader = await account('File-reader');
const { data } = await json(
  await request(owner, '/api/books', 'POST', {
    title: 'A different edition',
    authors: ['Second Writer', 'First Writer'],
    seriesName: 'The volumes',
    seriesIndex: 0,
    publisherName: 'A press',
    published: '1996',
    language: 'en',
    pages: 132,
    description: '<p>Original text.</p>',
    genres: ['Memoir'],
    tags: ['Signed'],
    identifiers: 'isbn:12345\ndoi:10.1000/an-example',
  }),
);
const path = '/api/books/' + data.book.id;
await json(
  await request(owner, path + '/status', 'POST', { status: 'reading' }),
);
const get = async () => (await json(await request(owner, path))).data;
await json(await request(owner, path + '/rating', 'POST', { rating: 7 }));
await json(
  await request(owner, path + '/review', 'PUT', {
    text: 'One reader’s review',
    containsSpoilers: true,
  }),
);
await json(
  await request(owner, path + '/notes', 'POST', {
    text: 'p. 24 — A synthetic note',
  }),
);
await json(
  await request(owner, path + '/progress-logs', 'POST', { pageNumber: 24 }),
);
const personalSnapshot = async () =>
  Promise.all(
    ['review', 'notes', 'progress'].map(
      async (key) => (await json(await request(owner, path + '/' + key))).data,
    ),
  );
const personal = await personalSnapshot();
const before = await get();
assert.ok(
  before.book.identifiers.some((item) => item.value === '10.1000/an-example'),
);
const upload = async (actor, bytes, filename, replace) => {
  const form = new FormData();
  form.set('file', new Blob([bytes]), filename);
  return request(
    actor,
    path + '/files' + (replace ? '/' + replace : ''),
    replace ? 'PUT' : 'POST',
    form,
  );
};
const epub = await readFile('review/demo/ordinary.epub');
await expectStatus(await upload(owner, epub, 'one.epub'));
await expectStatus(await upload(owner, '%PDF-1.5\nfirst', 'two.pdf'));
const added = await get();
const pdf = added.files.find((f) => f.format === 'pdf');
const other = added.files.find((f) => f.format === 'epub');
assert.ok(pdf && other);
assert.equal(other.sizeBytes, epub.length);
assert.equal(other.downloadName, 'A different edition.epub');
assert.ok(Number.isFinite(Date.parse(other.createdAt)));
await expectStatus(
  await upload(reader, '%PDF-1.5\nchanged', 'new.pdf', pdf.id),
  403,
);
await expectStatus(await upload(owner, epub, 'wrong.epub', pdf.id), 400);
await expectStatus(await upload(owner, epub, 'duplicate.epub'), 409);
await expectStatus(
  await upload(owner, '%PDF-1.5\nreplacement', 'new.pdf', pdf.id),
);
await expectStatus(
  await upload(owner, '%PDF-1.5\nstale', 'stale.pdf', pdf.id),
  409,
);
const updated = await get();
assert.deepEqual(updated.book, before.book);
assert.deepEqual(await personalSnapshot(), personal);
assert.deepEqual(updated.authors, before.authors);
assert.deepEqual(
  updated.files.find((f) => f.format === 'epub'),
  other,
);
assert.equal(updated.files.length, 2);
const current = updated.files.find((f) => f.format === 'pdf');
assert.notEqual(current.id, pdf.id);
const download = await expectStatus(
  await request(owner, path + '/download?fileId=' + current.id + '&format=pdf'),
);
assert.equal(await download.text(), '%PDF-1.5\nreplacement');
console.log(
  'File changes retain catalog, authors, reading status and other formats.',
);
