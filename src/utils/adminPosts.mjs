// GET /api/posts is public. A successful response can be null when the database
// contains no published posts (Go encodes a nil slice as null).
export async function fetchAdminPosts(fetcher = globalThis.fetch) {
  const response = await fetcher('/api/posts');
  if (!response.ok) {
    throw new Error(`Failed to load posts (HTTP ${response.status})`);
  }
  const posts = await response.json();
  if (posts === null) {
    return [];
  }
  if (!Array.isArray(posts)) {
    throw new Error('Unexpected posts response');
  }
  return posts;
}
