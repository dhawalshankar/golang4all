import { expect, test } from '@playwright/test';

const post = {
  id: 'smoke-post',
  title: 'Smoke test post',
  slug: 'smoke-test-post',
  content: 'This is a fixture, not production data.',
  section: 'fundamentals',
  published: true,
  createdAt: '2025-01-01T00:00:00Z',
};

// Docusaurus serves the built pages, but Vercel's Go handlers aren't part of
// that server. Mock the API boundary instead of requiring database credentials.
test.beforeEach(async ({ page }) => {
  await page.route('**/api/posts', async (route) => {
    expect(route.request().method()).toBe('GET');
    await route.fulfill({ json: [post] });
  });
});

for (const [path, heading] of [
  ['/', /Go further,\s*together\./],
  ['/about', /Go is the language\.\s*People are the point\./],
  ['/admin', 'Admin Access'],
]) {
  test(`${path} renders the expected page`, async ({ page }) => {
    const response = await page.goto(path);
    expect(response?.status()).toBe(200);
    await expect(page.getByRole('heading', { level: 1, name: heading })).toBeVisible();
  });
}

test('/blog renders a post returned by the mocked API', async ({ page }) => {
  const posts = page.waitForResponse((response) => new URL(response.url()).pathname === '/api/posts');
  const response = await page.goto('/blog');
  expect(response?.status()).toBe(200);
  expect((await posts).status()).toBe(200);
  await expect(page.getByRole('heading', { name: post.title, exact: true })).toBeVisible();
});

test('an unknown blog route renders the application 404 page', async ({ page }) => {
  const response = await page.goto('/blog/non-existent-smoke-test-post');
  expect(response?.status()).toBe(404);
  await expect(page.getByRole('heading', { level: 1, name: 'This page took a wrong turn.' })).toBeVisible();
  await expect(page.getByText('404 / PAGE NOT FOUND', { exact: true })).toBeVisible();
  await expect(page.getByRole('link', { name: /Return to GolangForAll/ })).toHaveAttribute('href', '/');
  await expect(page.getByRole('heading', { name: post.title, exact: true })).toHaveCount(0);
});

test('/admin loads posts and inserts an uploaded image using mocked APIs', async ({ page }) => {
  const fakeToken = 'smoke-test-token';
  const imageURL = 'https://example.test/smoke.png';
  let uploadCount = 0;
  await page.route('**/api/upload', async (route) => {
    const request = route.request();
    expect(request.method()).toBe('POST');
    expect(request.headers()['x-admin-auth']).toBe(fakeToken);
    expect(request.headers()['content-type']).toMatch(/^multipart\/form-data;\s*boundary=/);
    expect(request.postDataBuffer()?.includes(Buffer.from('filename="smoke.png"'))).toBe(true);
    uploadCount++;
    await route.fulfill({ json: { url: imageURL } });
  });

  const response = await page.goto('/admin');
  expect(response?.status()).toBe(200);
  const token = page.getByLabel('Admin token');
  await token.fill(fakeToken);
  await token.press('Enter');
  await expect(page.getByRole('heading', { name: 'Content Console' })).toBeVisible();
  await expect(page.getByText(post.title, { exact: false })).toBeVisible();
  await page.locator('input[type=file]').setInputFiles({
    name: 'smoke.png',
    mimeType: 'image/png',
    buffer: Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/mZkAAAAASUVORK5CYII=', 'base64'),
  });
  await expect(page.getByPlaceholder('Content (markdown)')).toHaveValue(`\n\n![smoke](${imageURL})\n\n`);
  expect(uploadCount).toBe(1);
});

test('/opportunities renders mocked India listings and filters open-source repos', async ({ page }) => {
  await page.route('**/api/opportunities?*', async (route) => {
    expect(route.request().method()).toBe('GET');
    await route.fulfill({
      json: {
        configured: true,
        cached: false,
        fetchedAt: '2026-12-31T08:00:00Z',
        jobs: [
          {
            title: 'Go Backend Engineer',
            company: 'Acme India',
            location: 'Bengaluru, India',
            postedAt: '1 day ago',
            source: 'Company Site',
            url: 'https://example.test/job',
          },
        ],
        hackathons: [
          {
            title: 'India Go Hackathon',
            date: 'Jan 24',
            location: 'New Delhi, India',
            description: 'Build Go services.',
            url: 'https://example.test/hackathon',
          },
        ],
        conferences: [
          {
            title: 'GopherConf India',
            date: 'Mar 14',
            location: 'Bengaluru, India',
            description: 'Annual Go conference.',
            url: 'https://example.test/conf',
          },
        ],
      },
    });
  });

  const response = await page.goto('/opportunities');
  expect(response?.status()).toBe(200);
  await expect(page.getByRole('heading', { level: 1, name: /Go opportunities across India\./i })).toBeVisible();
  await expect(page.getByText('Go Backend Engineer')).toBeVisible();
  await expect(page.getByText('India Go Hackathon')).toBeVisible();
  await expect(page.getByText('GopherConf India')).toBeVisible();

  await page.getByRole('button', { name: 'GitLab', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'GitLab Runner' })).toBeVisible();
  await expect(page.getByRole('heading', { name: 'Kubernetes' })).toBeHidden();
});

test('/opportunities hides unavailable category tabs without showing warning banners', async ({ page }) => {
  await page.route('**/api/opportunities?*', async (route) => {
    await route.fulfill({
      json: {
        configured: true,
        cached: false,
        fetchedAt: '2026-12-31T08:00:00Z',
        jobs: [
          {
            title: 'Go Backend Engineer',
            company: 'Acme India',
            location: 'Bengaluru, India',
            url: 'https://example.test/job',
          },
        ],
        hackathons: [],
        conferences: [],
        warnings: ['Could not refresh conferences right now.', 'Could not refresh hackathons right now.'],
      },
    });
  });

  const response = await page.goto('/opportunities');
  expect(response?.status()).toBe(200);
  await expect(page.getByRole('tab', { name: 'Jobs' })).toBeVisible();
  await expect(page.getByRole('tab', { name: 'Open Source' })).toBeVisible();
  await expect(page.getByRole('tab', { name: 'Hackathons' })).toBeHidden();
  await expect(page.getByRole('tab', { name: 'Conferences' })).toBeHidden();
  await expect(page.getByText(/Could not refresh/i)).toBeHidden();
});
