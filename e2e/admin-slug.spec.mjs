import { expect, test } from '@playwright/test';

const post = { id: 'fixture-id', title: 'Existing title', slug: 'legacy_slug', content: 'Fixture', section: 'fundamentals' };

test('admin generates, preserves and validates slugs', async ({ page }) => {
  const mutations = [];
  await page.route('**/api/posts', async route => {
    const request = route.request();
    if (request.method() === 'GET') return route.fulfill({json: [post]});
    const data = request.postDataJSON();
    mutations.push(data);
    if (data.slug === 'already-used') return route.fulfill({status: 409, json: {error: 'slug is already in use'}});
    return route.fulfill({json: {...post, ...data, slug: data.slug || post.slug}});
  });
  await page.goto('/admin');
  const token = page.getByLabel('Admin token');
  await token.fill('fixture-token');
  await token.press('Enter');
  const title = page.getByPlaceholder('Title');
  const slug = page.getByLabel('Slug (unique, url-safe)');
  await title.fill('Café & Go!');
  await expect(slug).toHaveValue('cafe-go');
  await slug.fill('custom-slug');
  await title.fill('New title');
  await expect(slug).toHaveValue('custom-slug');
  await page.getByPlaceholder('Content (markdown)').fill('Fixture content');
  await slug.fill('bad/path');
  await page.getByRole('button', {name: 'Publish'}).click();
  await expect(page.getByRole('alert')).toContainText('slug must contain lowercase');
  expect(mutations).toHaveLength(0);
  await slug.fill('already-used');
  await page.getByRole('button', {name: 'Publish'}).click();
  await expect(page.getByRole('alert')).toContainText('slug is already in use');
  expect(mutations).toHaveLength(1);
  await page.getByRole('button', {name: 'Edit', exact: true}).click();
  await title.fill('Changed title');
  await expect(slug).toHaveValue('legacy_slug');
  await page.getByRole('button', {name: 'Update'}).click();
  await expect(page.getByRole('button', {name: 'Publish'})).toBeVisible();
  expect(mutations[1].slug).toBe('');
});

for (const theme of ['light', 'dark']) {
  test(`slug field supports keyboard access on narrow ${theme} layout`, async ({ page }, testInfo) => {
    await page.setViewportSize({width: 375, height: 800});
    await page.emulateMedia({colorScheme: theme});
    await page.addInitScript(value => localStorage.setItem('theme', value), theme);
    await page.route('**/api/posts', route => route.fulfill({json: []}));
    await page.goto('/admin');
    await page.getByLabel('Admin token').fill('fixture-token');
    await page.getByLabel('Admin token').press('Enter');
    const title = page.getByPlaceholder('Title');
    await title.fill('Go & café');
    await title.press('Tab');
    const slug = page.getByLabel('Slug (unique, url-safe)');
    await expect(slug).toBeFocused();
    await expect(slug).toHaveValue('go-cafe');
    const bounds = await slug.boundingBox();
    expect(bounds.x).toBeGreaterThanOrEqual(0);
    expect(bounds.x + bounds.width).toBeLessThanOrEqual(375);
    await testInfo.attach(`slug-${theme}`, {body: await page.screenshot(), contentType: 'image/png'});
  });
}
