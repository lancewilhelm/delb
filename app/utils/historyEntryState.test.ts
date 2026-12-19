import assert from 'node:assert/strict';
import test from 'node:test';
import {
  clearHistoryEntryStates,
  historyEntryState,
} from './historyEntryState';

function fakeHistory() {
  const history = {
    state: null as Record<string, unknown> | null,
    replaceState(state: Record<string, unknown>) {
      history.state = state;
    },
  };
  Object.assign(globalThis, { window: { history } });
  return history;
}

test('each history entry keeps its own state', () => {
  const history = fakeHistory();
  history.state = { position: 3 };
  historyEntryState().titleFilter = 'lantern';
  const library = history.state;
  assert.equal(library?.position, 3);

  history.state = { position: 4 };
  assert.deepEqual(historyEntryState(), {});

  history.state = library;
  assert.equal(historyEntryState().titleFilter, 'lantern');
});

test('clearing forgets the state of every entry', () => {
  const history = fakeHistory();
  historyEntryState().titleFilter = 'lantern';
  const library = history.state;

  clearHistoryEntryStates();

  history.state = library;
  assert.deepEqual(historyEntryState(), {});
});

test('only the ten most recently used entries are kept', () => {
  const history = fakeHistory();
  const visited = Array.from({ length: 11 }, (_, index) => {
    history.state = null;
    historyEntryState().titleFilter = String(index);
    return history.state;
  });

  history.state = visited[1]!;
  assert.equal(historyEntryState().titleFilter, '1');
  history.state = visited[0]!;
  assert.deepEqual(historyEntryState(), {});
});
