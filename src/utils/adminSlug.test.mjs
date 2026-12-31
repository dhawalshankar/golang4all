import { test } from 'node:test';
import assert from 'node:assert/strict';
import { slugFromTitle, isValidSlug } from './adminSlug.mjs';

test('normalizes titles to URL-safe slugs', () => {
  assert.equal(slugFromTitle('  Café — Go & Types  '), 'cafe-go-types');
  assert.equal(slugFromTitle('✨'), '');
  assert.equal(slugFromTitle('Go___2027'), 'go-2027');
});
test('explicit slug format', () => {
  for (const slug of ['go', 'a-1-b', '2027']) assert.equal(isValidSlug(slug), true);
  for (const slug of ['', '-go', 'go-', 'go--lang', 'Go', 'a/b', 'a b', 'go\n', 'é']) assert.equal(isValidSlug(slug), false, slug);
});
