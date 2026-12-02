import { setTagRules, tagBook } from './library-fixtures.mjs';
import assert from 'node:assert/strict';

import {
  account,
  calendarDate,
  call,
  connect,
  fails,
  ok,
  request,
} from './mcp-fixtures.mjs';

const clients = [];
try {
  const owner = await account('owner');
  const reader = await account('reader');
  const outsider = await account('outsider');
  async function createBook(title, pages) {
    return (
      await ok(
        await request(owner, '/api/books', 'POST', {
          title,
          authors: ['Test author'],
          pages,
        }),
      )
    ).data.book.id;
  }
  const book = await createBook('Progress book', 120);
  const tag = await tagBook(owner, book, 'Restricted progress');
  await setTagRules(owner, outsider, { blockTagIds: [tag.id] });
  const noPages = await createBook('No page count', null);
  async function newToken(user, canWrite) {
    return ok(
      await request(user, '/api/mcp-connections', 'POST', {
        name: 'Progress',
        canWrite,
      }),
    );
  }
  const ownerToken = await newToken(owner, true);
  const readOnlyToken = await newToken(owner, false);
  const viewerToken = await newToken(reader, true);
  const outsiderToken = await newToken(outsider, true);
  const writer = await connect(ownerToken.token, 'progress-test');
  clients.push(writer);
  const readOnly = await connect(readOnlyToken.token, 'progress-test');
  clients.push(readOnly);
  const viewer = await connect(viewerToken.token, 'progress-test');
  clients.push(viewer);
  const stranger = await connect(outsiderToken.token, 'progress-test');
  clients.push(stranger);
  const tools = (await writer.listTools()).tools;
  assert.equal(
    tools.find((tool) => tool.name === 'log_reading_progress').annotations
      .idempotentHint,
    false,
  );
  assert.ok(tools.some((tool) => tool.name === 'get_reading_progress'));
  await ok(
    await request(owner, `/api/books/${book}/reading-position`, 'PUT', {
      location: 'epubcfi(/6/4)',
      progress: 11,
    }),
  );
  await call(writer, 'set_reading_status', {
    bookId: book,
    status: 'reading',
    startedAt: '2024-01-01',
  });
  let progress = await call(writer, 'get_reading_progress', { bookId: book });
  assert.equal(progress.pageCount, 120);
  assert.equal(progress.progressSyncEnabled, false);
  assert.equal(progress.readerPosition.progress, 11);
  assert.deepEqual(progress.history, []);
  assert.equal(progress.latest, null);
  assert.equal(
    (await ok(await request(owner, `/api/books/${book}/progress`))).data.latest,
    null,
  );
  const page = await call(writer, 'log_reading_progress', {
    bookId: book,
    pageNumber: 30,
    occurredAt: '2024-02-01',
  });
  assert.equal(page.progressPercent, 25);
  assert.equal(page.pageNumber, 30);
  assert.equal(page.source, 'manual');
  assert.equal(calendarDate(page.occurredAt), '2024-02-01');
  const percent = await call(writer, 'log_reading_progress', {
    bookId: book,
    progressPercent: 42.5,
    occurredAt: '2024-03-01',
  });
  assert.equal(percent.pageNumber, null);
  progress = await call(writer, 'get_reading_progress', {
    bookId: book,
    limit: 1,
  });
  assert.equal(progress.history.length, 1);
  assert.equal(progress.history[0].progressPercent, 42.5);
  assert.equal(progress.latest.progressPercent, 42.5);
  assert.equal(progress.readerPosition.progress, 11);
  const position = (
    await ok(await request(owner, `/api/books/${book}/reading-position`))
  ).data;
  assert.deepEqual(position, { location: 'epubcfi(/6/4)', progress: 11 });
  const uiLogs = (
    await ok(await request(owner, `/api/books/${book}/progress-logs`))
  ).data.logs;
  assert.deepEqual(
    uiLogs.map((log) => log.progressPercent),
    [42.5, 25],
  );
  assert.equal(
    (await call(writer, 'get_book', { bookId: book })).status,
    'reading',
  );
  await fails(readOnly, 'log_reading_progress', {
    bookId: book,
    progressPercent: 20,
  });
  await fails(stranger, 'get_reading_progress', { bookId: book });
  await fails(stranger, 'log_reading_progress', {
    bookId: book,
    progressPercent: 20,
  });
  assert.deepEqual(
    (await call(viewer, 'get_reading_progress', { bookId: book })).history,
    [],
  );
  await call(viewer, 'log_reading_progress', {
    bookId: book,
    progressPercent: 70,
  });
  assert.equal(
    (await call(writer, 'get_reading_progress', { bookId: book })).history
      .length,
    2,
  );
  await fails(writer, 'log_reading_progress', { bookId: book });
  await fails(writer, 'log_reading_progress', {
    bookId: book,
    progressPercent: 20,
    pageNumber: 30,
  });
  await fails(writer, 'log_reading_progress', {
    bookId: book,
    pageNumber: 121,
  });
  await fails(writer, 'log_reading_progress', {
    bookId: noPages,
    pageNumber: 1,
  });
  await fails(writer, 'log_reading_progress', {
    bookId: book,
    progressPercent: 101,
  });
  await fails(writer, 'log_reading_progress', {
    bookId: book,
    progressPercent: 20,
    occurredAt: '2024-02-31',
  });
  await ok(
    await request(owner, `/api/books/${book}/progress-sync`, 'PUT', {
      enabled: true,
    }),
  );
  const completed = await call(writer, 'log_reading_progress', {
    bookId: book,
    progressPercent: 100,
  });
  assert.equal(completed.progressPercent, 100);
  progress = await call(writer, 'get_reading_progress', { bookId: book });
  assert.equal(progress.progressSyncEnabled, true);
  assert.equal(progress.history[0].progressPercent, 100);
  const visibleProgress = (
    await ok(await request(owner, `/api/books/${book}/progress`))
  ).data;
  assert.equal(visibleProgress.latest.progressPercent, 100);
  assert.equal(visibleProgress.latest.source, 'manual');
  assert.equal(visibleProgress.history[0].progressPercent, 100);
  assert.equal(visibleProgress.hasMore, false);
  const dashboard = (
    await ok(await request(owner, '/api/dashboard?shelf=reading'))
  ).data;
  assert.equal(
    dashboard.shelf.books.find((item) => item.id === book).progress,
    100,
  );
  const readerProgress = (
    await ok(await request(reader, `/api/books/${book}/progress`))
  ).data;
  assert.equal(readerProgress.latest.progressPercent, 70);
  assert.equal(readerProgress.history.length, 1);
  assert.equal(
    (await request(outsider, `/api/books/${book}/progress`)).status,
    404,
  );
  assert.equal(
    (await request(null, `/api/books/${book}/progress`)).status,
    401,
  );

  assert.deepEqual(
    (await ok(await request(owner, `/api/books/${book}/reading-position`)))
      .data,
    position,
  );
  assert.equal(
    (await call(writer, 'get_book', { bookId: book })).status,
    'reading',
  );
  const manual = (
    await ok(
      await request(owner, `/api/books/${book}/progress-logs`, 'POST', {
        pageNumber: 60,
        occurredAt: '2024-02-05',
      }),
    )
  ).data.log;
  assert.equal(manual.progressPercent, 50);
  const entryPath = `/api/books/${book}/progress-logs/${manual.id}`;
  const correction = { pageNumber: 90, occurredAt: '2024-02-10' };
  for (const actor of [reader, outsider]) {
    assert.equal(
      (await request(actor, entryPath, 'PUT', correction)).status,
      404,
    );
    assert.equal((await request(actor, entryPath, 'DELETE')).status, 404);
  }
  assert.equal((await request(null, entryPath, 'PUT', correction)).status, 401);
  assert.equal((await request(null, entryPath, 'DELETE')).status, 401);
  assert.equal(
    (await request(owner, entryPath, 'PUT', { pageNumber: 121 })).status,
    400,
  );
  const revised = (await ok(await request(owner, entryPath, 'PUT', correction)))
    .data.log;
  assert.equal(revised.id, manual.id);
  assert.equal(revised.createdAt, manual.createdAt);
  assert.equal(revised.pageNumber, 90);
  assert.equal(revised.progressPercent, 75);
  assert.equal(calendarDate(revised.occurredAt), '2024-02-10');
  let updated = await call(writer, 'get_reading_progress', { bookId: book });
  assert.equal(
    updated.history.find((entry) => entry.id === manual.id).pageNumber,
    90,
  );
  assert.equal(updated.history.length, 4);
  await ok(await request(owner, entryPath, 'DELETE'));
  assert.equal((await request(owner, entryPath, 'DELETE')).status, 404);
  updated = await call(writer, 'get_reading_progress', { bookId: book });
  assert.equal(updated.history.length, 3);
  assert.ok(updated.history.every((entry) => entry.id !== manual.id));
  assert.deepEqual(
    (await ok(await request(owner, `/api/books/${book}/reading-position`)))
      .data,
    position,
  );
  assert.equal(
    (
      await request(owner, `/api/books/${book}/progress-logs`, 'POST', {
        pageNumber: 121,
      })
    ).status,
    400,
  );
  assert.equal(
    (
      await request(owner, `/api/books/${noPages}/progress-logs`, 'POST', {
        pageNumber: 1,
      })
    ).status,
    400,
  );
  await setTagRules(owner, reader, { blockTagIds: [tag.id] });
  assert.equal(
    (await request(reader, `/api/books/${book}/progress`)).status,
    404,
  );
  const clearPath = `/api/books/${book}/progress`;
  assert.equal((await request(reader, clearPath, 'DELETE')).status, 404);
  assert.equal((await request(null, clearPath, 'DELETE')).status, 401);
  await ok(await request(owner, clearPath, 'DELETE'));
  await ok(await request(owner, clearPath, 'DELETE'));
  const reset = (await ok(await request(owner, clearPath))).data;
  assert.equal(reset.latest, null);
  assert.deepEqual(reset.history, []);
  const resetSnapshot = await call(writer, 'get_reading_progress', {
    bookId: book,
  });
  assert.equal(resetSnapshot.progressSyncEnabled, true);
  assert.deepEqual(resetSnapshot.readerPosition, {
    progress: null,
    updatedAt: updated.readerPosition.updatedAt,
  });
  assert.equal(resetSnapshot.latest, null);
  assert.deepEqual(resetSnapshot.history, []);
  assert.deepEqual(
    (await ok(await request(owner, `/api/books/${book}/reading-position`)))
      .data,
    { location: position.location, progress: null },
  );
  assert.equal(
    (await call(writer, 'get_book', { bookId: book })).status,
    'reading',
  );
  const resetDashboard = (
    await ok(await request(owner, '/api/dashboard?shelf=reading'))
  ).data;
  assert.equal(
    resetDashboard.shelf.books.find((item) => item.id === book).progress,
    null,
  );
  await setTagRules(owner, reader, { blockTagIds: [] });
  assert.equal(
    (await call(viewer, 'get_reading_progress', { bookId: book })).latest
      .progressPercent,
    70,
  );
  await setTagRules(owner, reader, { blockTagIds: [tag.id] });
  await fails(viewer, 'get_reading_progress', { bookId: book });
  await fails(viewer, 'log_reading_progress', {
    bookId: book,
    progressPercent: 80,
  });

  const summaryBook = await createBook('Progress summary parity', 120);
  const bookPath = `/api/books/${summaryBook}`;
  const kindlePath = `/kindle/books/${summaryBook}`;
  const setSync = async (enabled) =>
    ok(await request(owner, `${bookPath}/progress-sync`, 'PUT', { enabled }));
  const readSnapshot = () =>
    call(writer, 'get_reading_progress', { bookId: summaryBook, limit: 50 });
  await setSync(true);
  const empty = await readSnapshot();
  assert.equal(empty.progressSyncEnabled, true);
  assert.equal(empty.readerPosition, null);
  assert.equal(empty.latest, null);

  await setSync(false);
  const savedPosition = { location: 'epubcfi(/6/8)', progress: 80 };
  await ok(
    await request(owner, `${bookPath}/reading-position`, 'PUT', savedPosition),
  );
  const occurredAt = '2024-03-01';
  for (let progressPercent = 1; progressPercent <= 51; progressPercent++) {
    await ok(
      await request(owner, `${bookPath}/progress-logs`, 'POST', {
        progressPercent,
        occurredAt,
      }),
    );
  }
  const expectedHistory = Array.from({ length: 50 }, (_, index) => 51 - index);
  for (const enabled of [false, true]) {
    await setSync(enabled);
    const latest = enabled ? 80 : 51;
    const source = enabled ? 'reader' : 'manual';
    const mcp = await readSnapshot();
    assert.equal(mcp.progressSyncEnabled, enabled);
    assert.equal(mcp.pageCount, 120);
    assert.equal(mcp.readerPosition.progress, 80);
    assert.equal(mcp.latest.progressPercent, latest);
    assert.equal(mcp.latest.source, source);
    assert.deepEqual(
      mcp.history.map((entry) => entry.progressPercent),
      expectedHistory,
    );

    const response = await request(owner, `${bookPath}/progress`);
    const { data: web } = await ok(response);
    assert.equal(response.headers.get('Cache-Control'), 'private, no-store');
    assert.match(response.headers.get('Vary'), /(?:^|,\s*)Cookie(?:,|$)/i);
    assert.deepEqual(web.latest, {
      progressPercent: latest,
      pageNumber: null,
      source,
      occurredDate: enabled
        ? calendarDate(mcp.readerPosition.updatedAt)
        : occurredAt,
    });
    assert.equal(web.hasMore, true);
    assert.deepEqual(
      web.history.map((entry) => entry.id),
      mcp.history.map((entry) => entry.id),
    );
    assert.ok(web.history.every((entry) => entry.occurredDate === occurredAt));

    const kindle = await request(owner, kindlePath);
    assert.equal(kindle.status, 200);
    const html = await kindle.text();
    assert.ok(html.includes(`Latest progress: </span>${latest}<small`));
    assert.match(html, /Show latest 50 entries/);
    assert.deepEqual(
      (await ok(await request(owner, `${bookPath}/reading-position`))).data,
      savedPosition,
    );
  }
  await tagBook(owner, summaryBook, tag.name);
  assert.equal((await request(outsider, `${bookPath}/progress`)).status, 404);
  assert.equal((await request(outsider, kindlePath)).status, 404);
  assert.equal(
    await fails(stranger, 'get_reading_progress', { bookId: summaryBook }),
    'Book or shelf not found.',
  );
  console.log('PASS web, Kindle, and MCP progress summary parity');

  await ok(
    await request(owner, '/api/mcp-connections', 'DELETE', {
      id: ownerToken.id,
    }),
  );
  await assert.rejects(() =>
    writer.callTool({
      name: 'log_reading_progress',
      arguments: { bookId: book, progressPercent: 80 },
    }),
  );
  console.log(
    'PASS MCP progress history, page conversion, reader position, authorization and visibility',
  );
} finally {
  await Promise.allSettled(clients.map((client) => client.close()));
}
