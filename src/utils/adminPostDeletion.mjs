// Confirm before deleting, and lock immediately rather than waiting for a render.
export async function deleteAdminPost({
  post,
  authToken,
  pendingRef,
  confirmDelete,
  fetchImpl = fetch,
  onPending,
  onError,
  onDeleted,
}) {
  if (pendingRef.current || !confirmDelete(`Delete "${post.title}"? This cannot be undone.`)) {
    return false;
  }

  pendingRef.current = true;
  onPending(true);
  try {
    const response = await fetchImpl(`/api/posts?id=${encodeURIComponent(post.id)}`, {
      method: 'DELETE',
      headers: { 'X-Admin-Auth': authToken },
    });
    if (!response.ok) {
      const data = await response.json().catch(() => null);
      onError(typeof data?.error === 'string' && data.error ? data.error : 'Delete failed');
      return false;
    }
    onDeleted(post.id);
    return true;
  } catch {
    onError('Delete failed');
    return false;
  } finally {
    pendingRef.current = false;
    onPending(false);
  }
}
