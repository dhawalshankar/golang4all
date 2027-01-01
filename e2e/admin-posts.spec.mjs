import { expect, test } from '@playwright/test';

const ADMIN_TOKEN = 'smoke-test-token';

const fixtures = [
  { id: 'post-1', title: 'Goroutines in practice', slug: 'goroutines-in-practice', content: 'Fixture one.', section: 'systems' },
  { id: 'post-2', title: 'Meet the community', slug: 'meet-the-community', content: 'Fixture two.', section: 'meetups' },
];

// An in-memory stand-in for api/posts.go, with the same status codes and error
// messages. Each test gets its own copy of the posts, and can inspect `writes`
// to see exactly which changes the page asked for.
async function mockPostsAPI(page) {
  const api = { posts: structuredClone(fixtures), writes: [], failNextLoad: false };

  await page.route((url) => url.pathname === '/api/posts', async (route) => {
    const request = route.request();
    const method = request.method();
    const reply = (status, json) => route.fulfill({ status, json });

    if (method === 'GET') {
      if (api.failNextLoad) {
        api.failNextLoad = false;
        return reply(500, { error: 'query failed' });
      }
      return reply(200, api.posts);
    }

    const id = new URL(request.url()).searchParams.get('id');
    const body = request.postDataJSON();
    api.writes.push(method === 'DELETE' ? { method, id } : { method, body });
    if (request.headers()['x-admin-auth'] !== ADMIN_TOKEN) {
      return reply(401, { error: 'Unauthorized access' });
    }

    if (method === 'POST') {
      const created = { ...body, id: 'post-new' };
      api.posts.unshift(created);
      return reply(201, created);
    }

    const index = api.posts.findIndex((post) => post.id === (method === 'PUT' ? body.id : id));
    if (index === -1) return reply(404, { error: 'post not found' });
    if (method === 'DELETE') {
      api.posts.splice(index, 1);
      return reply(200, { status: 'deleted', id });
    }
    if (api.posts.some((post) => post.slug === body.slug && post.id !== body.id)) {
      return reply(409, { error: 'slug is already in use' });
    }
    api.posts[index] = body;
    return reply(200, body);
  });

  return api;
}

async function signIn(page, token = ADMIN_TOKEN) {
  await page.goto('/admin');
  const input = page.getByLabel('Admin token');
  await input.fill(token);
  await input.press('Enter');
  await expect(page.getByRole('heading', { name: 'Content Console' })).toBeVisible();
}

const postItems = (page) => page.getByRole('main').getByRole('listitem');
const postItem = (page, title) => postItems(page).filter({ hasText: title });
const titleField = (page) => page.getByPlaceholder('Title');
const slugField = (page) => page.getByPlaceholder('Slug (unique, url-safe)');
const sectionField = (page) => page.getByRole('main').getByRole('combobox');
const contentField = (page) => page.getByPlaceholder('Content (markdown)');
const publishButton = (page) => page.getByRole('button', { name: 'Publish', exact: true });
const updateButton = (page) => page.getByRole('button', { name: 'Update', exact: true });

async function fillPost(page, { title, slug, section, content }) {
  await titleField(page).fill(title);
  await slugField(page).fill(slug);
  await sectionField(page).selectOption(section);
  await contentField(page).fill(content);
}

async function expectPost(page, { title, slug, section, content }) {
  await expect(titleField(page)).toHaveValue(title);
  await expect(slugField(page)).toHaveValue(slug);
  await expect(sectionField(page)).toHaveValue(section);
  await expect(contentField(page)).toHaveValue(content);
}

const emptyForm = { title: '', slug: '', section: 'fundamentals', content: '' };
const draft = { title: 'Ship a Go CLI', slug: 'ship-a-go-cli', section: 'projects', content: '# Draft\n\nFixture content.' };

test('admin can create, edit and delete a post', async ({ page }) => {
  const api = await mockPostsAPI(page);
  await signIn(page);
  await expect(postItems(page)).toContainText(['Goroutines in practice', 'Meet the community']);

  // Create: the new post goes to the top of the list and the form is cleared.
  await fillPost(page, draft);
  await publishButton(page).click();
  await expect(postItems(page)).toContainText([draft.title, 'Goroutines in practice', 'Meet the community']);
  await expect(postItem(page, draft.title)).toContainText('Build Logs');
  await expectPost(page, emptyForm);

  // Edit: the form loads the saved post, and saving replaces it in place.
  const edited = { title: 'Ship a better Go CLI', slug: 'ship-a-better-go-cli', section: 'backend', content: 'Edited content.' };
  await postItem(page, draft.title).getByRole('button', { name: 'Edit' }).click();
  await expect(page.getByText('Editing post')).toBeVisible();
  await expectPost(page, draft);
  await fillPost(page, edited);
  await updateButton(page).click();
  await expect(postItems(page)).toContainText([edited.title, 'Goroutines in practice', 'Meet the community']);
  await expect(postItem(page, edited.title)).toContainText('Backend Engineering');
  await expect(page.getByText('Editing post')).toBeHidden();
  await expectPost(page, emptyForm);

  // Delete: only after the browser's confirmation is accepted.
  let confirmation;
  page.once('dialog', async (dialog) => {
    confirmation = dialog.message();
    await dialog.accept();
  });
  await postItem(page, edited.title).getByRole('button', { name: 'Delete' }).click();
  await expect(page.getByText(`Deleted "${edited.title}".`, { exact: true })).toBeVisible();
  await expect(postItems(page)).toContainText(['Goroutines in practice', 'Meet the community']);
  await expect(postItems(page)).toHaveCount(2);
  expect(confirmation).toBe(`Delete "${edited.title}"? This cannot be undone.`);

  await expect(page.getByRole('alert')).toHaveCount(0);
  expect(api.writes).toEqual([
    { method: 'POST', body: draft },
    { method: 'PUT', body: { id: 'post-new', ...edited } },
    { method: 'DELETE', id: 'post-new' },
  ]);
});

test('admin form does not publish until every required field is filled', async ({ page }) => {
  const api = await mockPostsAPI(page);
  await signIn(page);

  for (const [name, field] of [['title', titleField], ['slug', slugField], ['content', contentField]]) {
    await test.step(`blank ${name}`, async () => {
      await fillPost(page, draft);
      await field(page).fill('');
      await publishButton(page).click();
      await expect(field(page)).toHaveValue('');
    });
  }

  // Waiting for a successful publish proves that no earlier click sent a request.
  await fillPost(page, draft);
  await publishButton(page).click();
  await expect(postItem(page, draft.title)).toBeVisible();
  expect(api.writes).toEqual([{ method: 'POST', body: draft }]);
});

test('admin sees an error and keeps the draft when the token is rejected', async ({ page }) => {
  const api = await mockPostsAPI(page);
  await signIn(page, 'wrong-token');

  await fillPost(page, draft);
  await publishButton(page).click();
  await expect(page.getByRole('alert')).toHaveText('Unauthorized access');
  await expectPost(page, draft);
  await expect(postItems(page)).toHaveCount(fixtures.length);
  expect(api.posts).toEqual(fixtures);
});

test('admin can fix a slug conflict while editing', async ({ page }) => {
  await mockPostsAPI(page);
  await signIn(page);

  await postItem(page, 'Goroutines in practice').getByRole('button', { name: 'Edit' }).click();
  await titleField(page).fill('Goroutines, revisited');
  await slugField(page).fill('meet-the-community');
  await updateButton(page).click();
  await expect(page.getByRole('alert')).toHaveText('slug is already in use');
  await expect(titleField(page)).toHaveValue('Goroutines, revisited');
  await expect(postItem(page, 'Goroutines in practice')).toBeVisible();

  await slugField(page).fill('goroutines-revisited');
  await updateButton(page).click();
  await expect(postItems(page)).toContainText(['Goroutines, revisited', 'Meet the community']);
  await expect(page.getByRole('alert')).toHaveCount(0);
});

test('admin keeps a post when deletion is cancelled or fails', async ({ page }) => {
  const api = await mockPostsAPI(page);
  await signIn(page);
  const deleteButton = postItem(page, 'Meet the community').getByRole('button', { name: 'Delete' });

  page.once('dialog', (dialog) => dialog.dismiss());
  await deleteButton.click();
  await expect(postItem(page, 'Meet the community')).toBeVisible();
  expect(api.writes).toEqual([]);

  // Another admin has already deleted the post.
  api.posts = api.posts.filter((post) => post.id !== 'post-2');
  page.once('dialog', (dialog) => dialog.accept());
  await deleteButton.click();
  await expect(page.getByRole('alert')).toHaveText('post not found');
  await expect(postItem(page, 'Meet the community')).toBeVisible();
  await expect(deleteButton).toBeEnabled();
  expect(api.writes).toEqual([{ method: 'DELETE', id: 'post-2' }]);
});

test('admin can retry after the post list fails to load', async ({ page }) => {
  const api = await mockPostsAPI(page);
  api.failNextLoad = true;
  await signIn(page);

  await expect(page.getByRole('alert')).toContainText('Failed to load posts (HTTP 500)');
  await expect(postItems(page)).toHaveCount(0);
  await page.getByRole('button', { name: 'Retry' }).click();
  await expect(postItems(page)).toContainText(['Goroutines in practice', 'Meet the community']);
  await expect(page.getByRole('alert')).toHaveCount(0);
});
