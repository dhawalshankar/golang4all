import assert from 'node:assert/strict';
import { test } from 'node:test';
import { deleteAdminPost } from './adminPostDeletion.mjs';

function setup(overrides = {}) {
  const calls = [];
  const options = {
    post: { id: 'post/1', title: 'Sample post' },
    authToken: 'test-token',
    pendingRef: { current: false },
    confirmDelete: (message) => {
      calls.push(['confirm', message]);
      return true;
    },
    fetchImpl: async (...args) => {
      calls.push(['fetch', ...args]);
      return { ok: true };
    },
    onPending: (pending) => calls.push(['pending', pending]),
    onError: (message) => calls.push(['error', message]),
    onDeleted: (id) => calls.push(['deleted', id]),
    ...overrides,
  };
  return { calls, options };
}

test('cancel does not contact the API or change the post', async () => {
  const { calls, options } = setup({ confirmDelete: () => false });
  assert.equal(await deleteAdminPost(options), false);
  assert.deepEqual(calls, []);
  assert.equal(options.pendingRef.current, false);
});

test('confirm sends an authenticated DELETE and reports success', async () => {
  const { calls, options } = setup();
  assert.equal(await deleteAdminPost(options), true);
  assert.deepEqual(calls, [
    ['confirm', 'Delete "Sample post"? This cannot be undone.'],
    ['pending', true],
    ['fetch', '/api/posts?id=post%2F1', { method: 'DELETE', headers: { 'X-Admin-Auth': 'test-token' } }],
    ['deleted', 'post/1'],
    ['pending', false],
  ]);
  assert.equal(options.pendingRef.current, false);
});

test('while a request is pending, another deletion cannot send a duplicate request', async () => {
  let finish;
  let requests = 0;
  const { calls, options } = setup({
    fetchImpl: () => {
      requests += 1;
      return new Promise((resolve) => { finish = resolve; });
    },
  });
  const first = deleteAdminPost(options);
  assert.equal(options.pendingRef.current, true);
  assert.equal(await deleteAdminPost(options), false);
  assert.equal(await deleteAdminPost({ ...options, post: { id: 'post-2', title: 'Other post' } }), false);
  assert.equal(requests, 1);
  finish({ ok: true });
  assert.equal(await first, true);
  assert.equal(options.pendingRef.current, false);
  assert.deepEqual(calls.filter(([kind]) => kind === 'deleted'), [['deleted', 'post/1']]);
});

test('HTTP errors retain the post, report server feedback, and release the lock', async () => {
  const { calls, options } = setup({
    fetchImpl: async () => ({ ok: false, json: async () => ({ error: 'Post not found' }) }),
  });
  assert.equal(await deleteAdminPost(options), false);
  assert.deepEqual(calls.slice(1), [['pending', true], ['error', 'Post not found'], ['pending', false]]);
  assert.equal(options.pendingRef.current, false);
});

test('network and invalid JSON errors report a fallback and allow retry', async () => {
  for (const fetchImpl of [
    async () => { throw new Error('offline'); },
    async () => ({ ok: false, json: async () => { throw new Error('invalid response'); } }),
  ]) {
    const { calls, options } = setup({ fetchImpl });
    assert.equal(await deleteAdminPost(options), false);
    assert.deepEqual(calls.slice(1), [['pending', true], ['error', 'Delete failed'], ['pending', false]]);
    assert.equal(options.pendingRef.current, false);
  }
});
