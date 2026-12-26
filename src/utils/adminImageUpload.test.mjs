import { test } from 'node:test';
import assert from 'node:assert/strict';
import { MAX_UPLOAD_BYTES, IMAGE_ACCEPT, uploadAdminImage } from './adminImageUpload.mjs';

const image = (size = 3, type = 'image/png', name = 'example.png') =>
  new File([new Uint8Array(size)], name, { type });
const noUpload = () => assert.fail('Invalid files must not reach fetch');

test('rejects unsupported types, empty images, and files at the request limit', async () => {
  await assert.rejects(uploadAdminImage(image(3, 'text/plain'), 'test', noUpload), /JPEG, PNG, GIF or WebP/);
  await assert.rejects(uploadAdminImage(image(0), 'test', noUpload), /non-empty/);
  await assert.rejects(uploadAdminImage(image(MAX_UPLOAD_BYTES), 'test', noUpload), /5 MiB/);
});

test('rejects a file below the limit if multipart overhead exceeds it', async () => {
  await assert.rejects(uploadAdminImage(image(MAX_UPLOAD_BYTES - 1), 'test', noUpload), /5 MiB/);
});

test('sends a valid multipart image with its filename and admin token intact', async () => {
  for (const type of IMAGE_ACCEPT.split(',')) {
    const file = image(3, type, 'example-photo');
    let request;
    const url = await uploadAdminImage(file, 'test-token', async (path, options) => {
      request = { path, options };
      return Response.json({ url: 'https://example.test/image.png' });
    });
    const { path, options } = request;
    assert.equal(path, '/api/upload');
    assert.equal(options.method, 'POST');
    assert.equal(options.headers['X-Admin-Auth'], 'test-token');
    assert.match(options.headers['Content-Type'], /^multipart\/form-data;\s*boundary=/);
    const form = await new Response(options.body, {
      headers: { 'Content-Type': options.headers['Content-Type'] },
    }).formData();
    const selected = form.get('image');
    assert.equal(selected.name, file.name);
    assert.equal(selected.type, file.type);
    assert.deepEqual(new Uint8Array(await selected.arrayBuffer()), new Uint8Array(3));
    assert.equal(url, 'https://example.test/image.png');
  }
});

test('shows useful type and size errors for non-JSON HTTP responses', async () => {
  await assert.rejects(
    uploadAdminImage(image(), 'test', async () => new Response('too large', { status: 413 })),
    /5 MiB/
  );
  await assert.rejects(
    uploadAdminImage(image(), 'test', async () => new Response('unsupported', { status: 415 })),
    /JPEG, PNG, GIF or WebP/
  );
});

test('preserves API errors and handles missing URLs, malformed JSON, and network failures', async () => {
  await assert.rejects(
    uploadAdminImage(image(), 'test', async () => Response.json({ error: 'Unauthorized access' }, { status: 401 })),
    /Unauthorized access/
  );
  await assert.rejects(uploadAdminImage(image(), 'test', async () => Response.json({})), /did not return an image URL/);
  await assert.rejects(
    uploadAdminImage(image(), 'test', async () => new Response('bad gateway', { status: 502 })),
    /Upload failed/
  );
  await assert.rejects(uploadAdminImage(image(), 'test', async () => { throw new TypeError('offline'); }), /Check your connection/);
});
