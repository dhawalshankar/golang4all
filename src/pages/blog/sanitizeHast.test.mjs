import assert from 'node:assert/strict';
import {test} from 'node:test';
import {isSafeUrl, rehypeSanitizeBlogHtml} from './sanitizeHast.mjs';

function runPlugin(children) {
  const tree = {type: 'root', children};
  rehypeSanitizeBlogHtml()(tree);
  return tree.children;
}

test('drops active and dangerous elements together with their contents', () => {
  const result = runPlugin([
    {
      type: 'element',
      tagName: 'script',
      properties: {},
      children: [{type: 'text', value: 'alert(1)'}],
    },
    {
      type: 'element',
      tagName: 'iframe',
      properties: {src: 'https://evil.example'},
      children: [{type: 'text', value: 'fallback'}],
    },
    {
      type: 'element',
      tagName: 'svg',
      properties: {onload: 'alert(1)'},
      children: [],
    },
    {
      type: 'element',
      tagName: 'style',
      properties: {},
      children: [{type: 'text', value: 'body { display: none; }'}],
    },
    {
      type: 'element',
      tagName: 'p',
      properties: {},
      children: [{type: 'text', value: 'Safe content'}],
    },
  ]);

  assert.equal(result.length, 1);
  assert.equal(result[0].tagName, 'p');
  assert.equal(result[0].children[0].value, 'Safe content');
});

test('strips event handler attributes and unsafe URL schemes', () => {
  const result = runPlugin([
    {
      type: 'element',
      tagName: 'img',
      properties: {
        src: '  JaVaScRiPt:alert(1)',
        alt: 'pic',
        onerror: 'alert(1)',
      },
      children: [],
    },
    {
      type: 'element',
      tagName: 'a',
      properties: {
        href: 'data:text/html,<script>alert(1)</script>',
        onclick: 'steal()',
        title: 'link',
      },
      children: [{type: 'text', value: 'Click'}],
    },
    {
      type: 'element',
      tagName: 'a',
      properties: {
        href: 'https://golangforall.in/blog',
        target: '_blank',
      },
      children: [{type: 'text', value: 'Safe link'}],
    },
  ]);

  assert.deepEqual(result[0].properties, {alt: 'pic'});
  assert.deepEqual(result[1].properties, {title: 'link'});
  assert.deepEqual(result[2].properties, {
    href: 'https://golangforall.in/blog',
    target: '_blank',
    rel: 'noopener noreferrer',
  });
});

test('preserves safe Markdown structure and GFM checkboxes while dropping other inputs', () => {
  const result = runPlugin([
    {
      type: 'element',
      tagName: 'h2',
      properties: {id: 'intro'},
      children: [{type: 'text', value: 'Intro'}],
    },
    {
      type: 'element',
      tagName: 'pre',
      properties: {},
      children: [
        {
          type: 'element',
          tagName: 'code',
          properties: {className: ['language-go']},
          children: [{type: 'text', value: 'fmt.Println("hi")'}],
        },
      ],
    },
    {
      type: 'element',
      tagName: 'input',
      properties: {type: 'checkbox', checked: true},
      children: [],
    },
    {
      type: 'element',
      tagName: 'input',
      properties: {type: 'password', name: 'pw'},
      children: [],
    },
  ]);

  assert.equal(result.length, 3);
  assert.equal(result[0].tagName, 'h2');
  assert.equal(result[1].children[0].properties.className[0], 'language-go');
  assert.deepEqual(result[2].properties, {
    type: 'checkbox',
    checked: true,
    disabled: true,
  });
});

test('isSafeUrl allows expected schemes and rejects dangerous or protocol-relative URLs', () => {
  assert.equal(isSafeUrl('https://example.com'), true);
  assert.equal(isSafeUrl('http://example.com/a'), true);
  assert.equal(isSafeUrl('mailto:hi@example.com'), true);
  assert.equal(isSafeUrl('/blog?slug=test'), true);
  assert.equal(isSafeUrl('#heading'), true);
  assert.equal(isSafeUrl('javascript:alert(1)'), false);
  assert.equal(isSafeUrl('vbscript:msgbox(1)'), false);
  assert.equal(isSafeUrl('data:text/html,hi'), false);
  assert.equal(isSafeUrl('//evil.example/x.js'), false);
});
