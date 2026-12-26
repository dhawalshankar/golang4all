// Keep the browser-side limit aligned with api/upload.go's multipart body limit.
export const MAX_UPLOAD_BYTES = 5 * 1024 * 1024;
const IMAGE_TYPES = ['image/jpeg', 'image/png', 'image/gif', 'image/webp'];
export const IMAGE_ACCEPT = IMAGE_TYPES.join(',');
export const IMAGE_UPLOAD_HINT = 'JPEG, PNG, GIF or WebP; up to 5 MiB including upload metadata.';

const SIZE_ERROR = 'Image upload exceeds the 5 MiB request limit. Choose a smaller image.';
const TYPE_ERROR = 'Choose a JPEG, PNG, GIF or WebP image.';

export async function uploadAdminImage(file, authToken, fetchImpl = fetch) {
  if (!IMAGE_TYPES.includes(file.type)) throw new Error(TYPE_ERROR);
  if (file.size === 0) throw new Error('Choose a non-empty image.');
  if (file.size >= MAX_UPLOAD_BYTES) throw new Error(SIZE_ERROR);

  const formData = new FormData();
  formData.append('image', file);

  // The backend caps the whole request, not just the file. Serialize once to
  // account for the boundary, filename, and headers, then send those exact bytes.
  const encoded = new Response(formData);
  // Preserve the original case-sensitive boundary; Blob.type may lowercase it.
  const contentType = encoded.headers.get('Content-Type');
  const body = await encoded.blob();
  if (body.size > MAX_UPLOAD_BYTES) throw new Error(SIZE_ERROR);

  let response;
  try {
    response = await fetchImpl('/api/upload', {
      method: 'POST',
      headers: { 'X-Admin-Auth': authToken, 'Content-Type': contentType },
      body,
    });
  } catch {
    throw new Error('Upload failed. Check your connection and try again.');
  }

  // Proxies may return HTML rather than the API's JSON for these statuses.
  if (response.status === 413) throw new Error(SIZE_ERROR);
  if (response.status === 415) throw new Error(TYPE_ERROR);
  const data = await response.json().catch(() => null);
  if (!response.ok) {
    throw new Error(typeof data?.error === 'string' && data.error ? data.error : 'Upload failed');
  }
  if (typeof data?.url !== 'string' || !data.url) {
    throw new Error('Upload did not return an image URL.');
  }
  return data.url;
}
