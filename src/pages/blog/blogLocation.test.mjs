import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readBlogLocation, subscribeBlogLocation} from './blogLocation.mjs';

test('parses direct links to posts and sections, including encoded values', () => {
  assert.deepEqual(readBlogLocation('?slug=hello%20world'), {slug: 'hello world', section: null});
  assert.deepEqual(readBlogLocation('?section=backend'), {slug: null, section: 'backend'});
  assert.deepEqual(readBlogLocation('?slug=hello&section=systems'), {slug: 'hello', section: 'systems'});
  assert.deepEqual(readBlogLocation(''), {slug: null, section: null});
});

test('subscribes immediately and re-reads the URL on Back and Forward', () => {
  const browser = new EventTarget();
  browser.location = {search: '?section=backend'};
  const seen = [];
  const unsubscribe = subscribeBlogLocation(browser, value => seen.push(value));

  // pushState would not emit popstate; the component synchronizes that separately.
  browser.location.search = '?slug=first-post';
  assert.equal(seen.length, 1);

  // Simulate browser Back to the section, Forward to the post, then Back to the list.
  for (const search of ['?section=backend', '?slug=first-post', '']) {
    browser.location.search = search;
    browser.dispatchEvent(new Event('popstate'));
  }

  assert.deepEqual(seen, [
    {slug: null, section: 'backend'},
    {slug: null, section: 'backend'},
    {slug: 'first-post', section: null},
    {slug: null, section: null},
  ]);

  unsubscribe();
  browser.location.search = '?section=systems';
  browser.dispatchEvent(new Event('popstate'));
  assert.equal(seen.length, 4);
});
