import assert from 'node:assert/strict';
import { test } from 'node:test';
import { fetchAdminPosts } from './adminPosts.mjs';

test('loads a successful list from the posts endpoint', async () => {
  const posts = [{ id: '1', title: 'Test post' }];
  const result = await fetchAdminPosts(async (url) => {
    assert.equal(url, '/api/posts');
    return { ok: true, json: async () => posts };
  });
  assert.deepEqual(result, posts);
});

test('accepts the API null response for an empty database', async () => {
  assert.deepEqual(
    await fetchAdminPosts(async () => ({ ok: true, json: async () => null })),
    [],
  );
});

test('does not treat HTTP failures as successful empty lists', async () => {
  await assert.rejects(
    fetchAdminPosts(async () => ({
      ok: false,
      status: 503,
      json: async () => ({ error: 'query failed' }),
    })),
    /HTTP 503/,
  );
});

test('a later retry can succeed after a loading failure', async () => {
  let attempts = 0;
  const fetcher = async () => {
    attempts += 1;
    if (attempts === 1) return { ok: false, status: 500 };
    return { ok: true, json: async () => [{ id: '1' }] };
  };
  await assert.rejects(fetchAdminPosts(fetcher), /HTTP 500/);
  assert.deepEqual(await fetchAdminPosts(fetcher), [{ id: '1' }]);
});

test('rejects unexpected successful-response shapes', async () => {
  await assert.rejects(
    fetchAdminPosts(async () => ({ ok: true, json: async () => ({ error: 'unexpected' }) })),
    /Unexpected posts response/,
  );
});

test('propagates transport failures for the caller to display', async () => {
  await assert.rejects(
    fetchAdminPosts(async () => { throw new Error('network disconnected'); }),
    /network disconnected/,
  );
});
