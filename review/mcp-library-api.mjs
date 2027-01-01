import assert from 'node:assert/strict';
import { pdfFixture } from './pdf-fixture.mjs';

import {
  account,
  base,
  calendarDate,
  call,
  createMcpTestClients,
  createMcpTestConnection,
  fails,
  ok,
  request,
} from './mcp-fixtures.mjs';

const clients = createMcpTestClients();
try {
  const owner = await account('owner');
  const reader = await account('reader');
  async function createBook(title) {
    return (
      await ok(
        await request(owner, '/api/books', 'POST', {
          title,
          authors: ['Author'],
        }),
      )
    ).data.book.id;
  }
  const first = await createBook('First TBR');
  const second = await createBook('Second TBR');
  const reading = await createBook('Reading book');
  const ownerToken = await createMcpTestConnection(owner, {
    name: 'Hermes',
    canWrite: true,
  });
  const readOnlyToken = await createMcpTestConnection(owner, {
    name: 'Read only',
    canWrite: false,
  });
  const readerToken = await createMcpTestConnection(reader, {
    name: 'Viewer',
    canWrite: true,
    canEditMetadata: true,
  });
  const writer = await clients.connect(ownerToken.token);
  const readOnly = await clients.connect(readOnlyToken.token);
  const viewer = await clients.connect(readerToken.token);
  const toolNames = (await writer.listTools()).tools.map((t) => t.name);
  for (const name of ['list_my_tbr', 'set_tbr_note', 'update_book_metadata'])
    assert.ok(toolNames.includes(name));

  assert.ok(
    (await call(writer, 'search_books', { statuses: ['none'] })).items.some(
      (book) => book.id === first,
    ),
  );
  await call(writer, 'set_reading_status', {
    bookId: first,
    status: 'to_be_read',
  });
  await call(writer, 'set_reading_status', {
    bookId: second,
    status: 'to_be_read',
  });
  await call(writer, 'set_reading_status', {
    bookId: reading,
    status: 'reading',
    startedAt: '2024-03-05',
  });
  await call(writer, 'set_tbr_note', {
    bookId: second,
    note: '  From a friend  ',
  });
  assert.equal(
    (await ok(await request(owner, `/api/books/${second}/rationale`))).data
      .rationale,
    'From a friend',
  );
  assert.equal((await call(viewer, 'get_book', { bookId: second })).note, null);
  await fails(readOnly, 'set_tbr_note', { bookId: second, note: 'No' });
  const list = await call(writer, 'list_my_tbr', { limit: 1 });
  assert.equal(list.items[0].id, first);
  assert.equal(
    (await call(writer, 'list_my_tbr', { after: list.nextCursor })).items[0]
      .note,
    'From a friend',
  );
  await call(writer, 'set_reading_status', { bookId: second, tbrRank: 1 });
  assert.deepEqual(
    (await call(writer, 'list_my_tbr')).items.map((b) => b.id),
    [second, first],
  );
  const readingBooks = await call(writer, 'search_books', {
    statuses: ['reading'],
  });
  assert.deepEqual(
    readingBooks.items.map((b) => b.id),
    [reading],
  );
  assert.equal(calendarDate(readingBooks.items[0].startedAt), '2024-03-05');
  assert.ok(
    (
      await call(writer, 'search_books', { statuses: ['to_be_read'] })
    ).items.some(
      (b) => b.id === second && b.note === 'From a friend' && b.tbrRank === 1,
    ),
  );
  const finished = await call(writer, 'set_reading_status', {
    bookId: reading,
    status: 'finished',
    finishedAt: '2024-03-20',
  });
  assert.equal(calendarDate(finished.startedAt), '2024-03-05');
  assert.equal(calendarDate(finished.finishedAt), '2024-03-20');
  await call(writer, 'set_reading_status', {
    bookId: reading,
    finishedAt: '2024-03-21',
  });
  assert.equal(
    calendarDate(
      (await call(writer, 'get_book', { bookId: reading })).finishedAt,
    ),
    '2024-03-21',
  );
  await fails(writer, 'set_reading_status', {
    bookId: reading,
    finishedAt: '2024-03-01',
  });
  await fails(writer, 'set_reading_status', {
    bookId: reading,
    startedAt: '2024-02-31',
  });
  await fails(writer, 'set_reading_status', { bookId: reading, tbrRank: 1 });
  const dnf = await call(writer, 'set_reading_status', {
    bookId: reading,
    status: 'dnf',
    dnfAt: '2024-04-01',
  });
  assert.equal(dnf.status, 'dnf');
  assert.equal(calendarDate(dnf.dnfAt), '2024-04-01');
  assert.equal(dnf.finishedAt, null);
  await call(writer, 'set_reading_status', {
    bookId: reading,
    dnfAt: '2024-04-02',
  });
  assert.equal(
    calendarDate((await call(writer, 'get_book', { bookId: reading })).dnfAt),
    '2024-04-02',
  );

  const before = await call(writer, 'get_book', { bookId: first });
  await fails(writer, 'update_book_metadata', {
    bookId: first,
    expectedVersion: before.metadataVersion,
    changes: { title: 'Denied' },
  });
  assert.equal(
    (
      await request(reader, '/api/mcp-connections', 'PATCH', {
        id: ownerToken.id,
        canEditMetadata: true,
      })
    ).status,
    404,
  );
  await ok(
    await request(owner, '/api/mcp-connections', 'PATCH', {
      id: ownerToken.id,
      canEditMetadata: true,
    }),
  );
  assert.equal(
    (await ok(await request(owner, '/api/mcp-connections'))).find(
      (c) => c.id === ownerToken.id,
    ).canEditMetadata,
    true,
  );
  // Reading book text is off unless the connection asks for it.
  assert.equal(
    (await ok(await request(owner, '/api/mcp-connections'))).find(
      (c) => c.id === ownerToken.id,
    ).canReadText,
    false,
  );
  assert.ok(!toolNames.includes('read_book_section'));
  assert.match(
    await fails(viewer, 'update_book_metadata', {
      bookId: first,
      expectedVersion: before.metadataVersion,
      changes: { title: 'No editor rights' },
    }),
    /Editor or administrator/,
  );
  const updated = await call(writer, 'update_book_metadata', {
    bookId: first,
    expectedVersion: before.metadataVersion,
    changes: {
      title: 'Corrected title',
      authors: ['Correct Author'],
      published: '2005',
      tags: ['Fantasy'],
      identifiers: [{ type: 'isbn', value: '9781234567890' }],
    },
  });
  assert.equal(typeof updated.storageWarning, 'boolean');
  assert.equal(updated.book.title, 'Corrected title');
  assert.deepEqual(updated.book.authors, ['Correct Author']);
  assert.deepEqual(updated.book.tags, ['Fantasy']);
  assert.deepEqual(updated.book.identifiers, [
    { type: 'isbn', value: '9781234567890' },
  ]);
  assert.notEqual(updated.book.metadataVersion, before.metadataVersion);
  const pdfBytes = pdfFixture();
  const form = new FormData();
  form.append(
    'files',
    new Blob([pdfBytes], { type: 'application/pdf' }),
    'MCP Storage.pdf',
  );
  await ok(
    await fetch(`${base}/api/books/upload`, {
      method: 'POST',
      headers: { Origin: base, Cookie: owner.cookie },
      body: form,
    }),
  );
  const uploaded = (
    await call(writer, 'search_books', { query: 'MCP Storage' })
  ).items.find((book) => book.title === 'MCP Storage');
  assert.ok(uploaded);
  const file = (
    await ok(await request(owner, `/api/books/${uploaded.id}/files`))
  ).data.files[0];
  const downloadUrl = `/api/books/${uploaded.id}/download?format=pdf&fileId=${file.id}`;
  const original = await request(owner, downloadUrl);
  assert.equal(original.status, 200);
  assert.deepEqual(Buffer.from(await original.arrayBuffer()), pdfBytes);
  const uploadedBook = await call(writer, 'get_book', { bookId: uploaded.id });
  const renamed = await call(writer, 'update_book_metadata', {
    bookId: uploaded.id,
    expectedVersion: uploadedBook.metadataVersion,
    changes: { title: 'MCP Storage Renamed' },
  });
  assert.equal(renamed.storageWarning, false);
  // The rename queues a task that appends the new metadata to the PDF.
  let sync;
  for (let attempt = 0; attempt < 100; attempt++) {
    sync = (
      await ok(await request(owner, `/api/books/${uploaded.id}/metadata-sync`))
    ).data;
    if (['succeeded', 'failed'].includes(sync.latestTask?.status)) break;
    await new Promise((resolve) => setTimeout(resolve, 50));
  }
  assert.equal(sync.latestTask?.status, 'succeeded', JSON.stringify(sync));
  assert.equal(sync.overallStatus, 'in_sync', JSON.stringify(sync));
  const downloaded = await request(owner, downloadUrl);
  assert.equal(downloaded.status, 200);
  const withMetadata = Buffer.from(await downloaded.arrayBuffer());
  assert.ok(withMetadata.length > pdfBytes.length);
  assert.deepEqual(withMetadata.subarray(0, pdfBytes.length), pdfBytes);
  await fails(writer, 'update_book_metadata', {
    bookId: first,
    expectedVersion: before.metadataVersion,
    changes: { description: 'Stale edit' },
  });
  await ok(
    await request(owner, `/api/books/${first}`, 'PUT', {
      tags: ['Changed in Delb'],
    }),
  );
  await fails(writer, 'update_book_metadata', {
    bookId: first,
    expectedVersion: updated.book.metadataVersion,
    changes: { description: 'Stale tags' },
  });
  assert.deepEqual((await call(writer, 'get_book', { bookId: first })).tags, [
    'Changed in Delb',
  ]);
  const largeBook = await createBook('Large metadata');
  const manyTags = Array.from({ length: 1001 }, (_, index) => `tag-${index}`);
  const longDescription = 'a'.repeat(200001);
  await ok(
    await request(owner, `/api/books/${largeBook}`, 'PUT', {
      tags: manyTags,
      description: longDescription,
    }),
  );
  const truncated = await call(writer, 'get_book', {
    bookId: largeBook,
    full: true,
  });
  assert.equal(truncated.tags.length, 1000);
  assert.equal(truncated.description.length, 200000);
  assert.equal(truncated.tagsTruncated, true);
  assert.equal(truncated.descriptionTruncated, true);
  assert.match(
    await fails(writer, 'update_book_metadata', {
      bookId: largeBook,
      expectedVersion: truncated.metadataVersion,
      changes: { tags: ['only-one'] },
    }),
    /more tags/,
  );
  assert.match(
    await fails(writer, 'update_book_metadata', {
      bookId: largeBook,
      expectedVersion: truncated.metadataVersion,
      changes: { description: 'short' },
    }),
    /read limit/,
  );
  const unchanged = await ok(await request(owner, `/api/books/${largeBook}`));
  assert.equal(unchanged.data.book.description, longDescription);
  assert.equal(unchanged.data.tags.length, 1001);
  await ok(
    await request(owner, '/api/mcp-connections', 'PATCH', {
      id: ownerToken.id,
      canEditMetadata: false,
    }),
  );
  const current = await call(writer, 'get_book', { bookId: first });
  await fails(writer, 'update_book_metadata', {
    bookId: first,
    expectedVersion: current.metadataVersion,
    changes: { title: 'Permission removed' },
  });
  const metadataOnlyToken = await createMcpTestConnection(owner, {
    name: 'Metadata only',
    canWrite: false,
    canEditMetadata: true,
  });
  const metadataOnly = await clients.connect(metadataOnlyToken.token);
  const metadataOnlyBook = await call(metadataOnly, 'get_book', {
    bookId: first,
  });
  await fails(metadataOnly, 'set_reading_status', {
    bookId: first,
    status: 'reading',
  });
  const metadataOnlyUpdate = await call(metadataOnly, 'update_book_metadata', {
    bookId: first,
    expectedVersion: metadataOnlyBook.metadataVersion,
    changes: { description: 'Updated description' },
  });
  assert.equal(metadataOnlyUpdate.book.description, 'Updated description');
  await call(writer, 'set_reading_status', {
    bookId: second,
    status: 'reading',
  });
  assert.equal(
    (await call(writer, 'get_book', { bookId: second })).note,
    'From a friend',
  );
  await call(writer, 'set_reading_status', {
    bookId: second,
    status: 'to_be_read',
    tbrRank: 1,
  });
  await call(writer, 'set_tbr_note', { bookId: second, note: '' });
  assert.equal((await call(writer, 'list_my_tbr')).items[0].note, '');
  console.log(
    'PASS MCP status dates, TBR order and notes, and metadata permissions and conflicts',
  );
} finally {
  await clients.close();
}
