import {
  account,
  request,
  setRole,
  setTagRules,
  tagBook,
} from './library-fixtures.mjs';
import assert from 'node:assert/strict';
import sharp from './test-image.mjs';

function upload(bytes, revision, edits, file = true) {
  const form = new FormData();
  if (file)
    form.append('file', new Blob([bytes], { type: 'image/png' }), 'spine.png');
  form.append('revision', revision);
  form.append('edits', JSON.stringify(edits));
  return form;
}
const owner = await account('owner'),
  editor = await account('editor'),
  viewer = await account('viewer'),
  outsider = await account('outsider');
await setRole(owner, editor, 'editor');
const created = await request(owner, '/api/books', 'POST', {
  title: 'Spine fixture',
  authors: ['Sample Author'],
});
assert.equal(created.status, 200, await created.clone().text());
const id = (await created.json()).data.book.id,
  path = `/api/books/${id}/spine`;
const restrictedTag = await tagBook(owner, id, 'Restricted spine');
await setTagRules(owner, outsider, { blockTagIds: [restrictedTag.id] });
async function shelfRevision() {
  const response = await request(viewer, '/api/library/bookshelf');
  assert.equal(response.status, 200, await response.clone().text());
  const shelf = await response.json();
  return shelf.books.find((book) => book.id === id).spineRevision;
}
assert.equal(await shelfRevision(), null);
const edits = { left: 0, right: 0, top: 0, bottom: 0, stretch: false };
const original = await sharp({
  create: { width: 60, height: 240, channels: 3, background: '#247e5b' },
})
  .png()
  .toBuffer();
assert.equal((await request(null, path)).status, 401);
assert.equal((await request(outsider, path)).status, 404);
assert.equal(
  (await request(viewer, path, 'POST', upload(original, '', edits))).status,
  403,
);
let response = await request(editor, path, 'POST', upload(original, '', edits));
assert.equal(response.status, 200, await response.clone().text());
let revision = (await response.json()).revision;
assert.equal(await shelfRevision(), revision);
assert.equal((await request(viewer, `${path}?variant=source`)).status, 403);
response = await request(owner, `${path}?variant=source`);
assert.equal(response.status, 200);
assert.deepEqual(Buffer.from(await response.arrayBuffer()), original);
response = await request(viewer, path);
assert.equal(response.status, 200);
assert.equal(response.headers.get('content-type'), 'image/webp');
const detail = await (await request(viewer, `/api/books/${id}`)).json();
assert.equal(detail.data.book.spineRevision, revision);
const list = await (await request(viewer, '/api/books')).json();
assert.equal(list.data.books.find((b) => b.id === id).spineRevision, revision);
assert.equal(
  (
    await request(
      owner,
      path,
      'POST',
      upload(Buffer.from('not an image'), revision, edits),
    )
  ).status,
  400,
);
assert.equal(
  (await request(owner, path, 'POST', upload(original, 'stale', edits))).status,
  409,
);
assert.equal(
  (await (await request(viewer, `${path}?variant=metadata`)).json()).revision,
  revision,
);
const crop = { ...edits, top: 25, stretch: true };
response = await request(
  editor,
  path,
  'POST',
  upload(original, revision, crop, false),
);
assert.equal(response.status, 200, await response.clone().text());
const previous = revision;
revision = (await response.json()).revision;
assert.notEqual(revision, previous);
assert.equal(await shelfRevision(), revision);
response = await request(viewer, path);
const metadata = await sharp(
  Buffer.from(await response.arrayBuffer()),
).metadata();
assert.equal(metadata.width, 256);
assert.equal(metadata.height, 768);
response = await request(owner, `${path}?variant=source`);
assert.deepEqual(Buffer.from(await response.arrayBuffer()), original);
const concurrent = await Promise.all([
  request(
    owner,
    path,
    'POST',
    upload(original, revision, { ...crop, left: 5 }, false),
  ),
  request(
    editor,
    path,
    'POST',
    upload(original, revision, { ...crop, right: 5 }, false),
  ),
]);
assert.deepEqual(concurrent.map((item) => item.status).sort(), [200, 409]);
revision = (await concurrent.find((item) => item.status === 200).json())
  .revision;
assert.equal((await request(viewer, path, 'DELETE', { revision })).status, 403);
assert.equal(
  (await request(owner, path, 'DELETE', { revision: previous })).status,
  409,
);
assert.equal((await request(owner, path, 'DELETE', { revision })).status, 200);
assert.equal(await shelfRevision(), null);
assert.equal((await request(viewer, path)).status, 404);
assert.equal(
  (await (await request(viewer, `${path}?variant=metadata`)).json()).exists,
  false,
);
assert.equal(
  (await (await request(viewer, `/api/books/${id}`)).json()).data.book
    .spineRevision,
  null,
);
console.log(
  'Spine API passed: visibility, editor permissions, upload, original retention, crop, stretch, stale writes and removal.',
);
