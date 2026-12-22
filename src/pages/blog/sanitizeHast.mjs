const ALLOWED_TAGS = new Set([
  'h1',
  'h2',
  'h3',
  'h4',
  'h5',
  'h6',
  'p',
  'br',
  'hr',
  'blockquote',
  'pre',
  'code',
  'em',
  'strong',
  'b',
  'i',
  'del',
  's',
  'small',
  'sub',
  'sup',
  'kbd',
  'ul',
  'ol',
  'li',
  'table',
  'thead',
  'tbody',
  'tr',
  'th',
  'td',
  'a',
  'img',
  'div',
  'span',
  'details',
  'summary',
  'input',
]);

const DROP_WITH_CONTENT_TAGS = new Set([
  'script',
  'style',
  'iframe',
  'frame',
  'frameset',
  'object',
  'embed',
  'applet',
  'noscript',
  'template',
  'svg',
  'math',
  'form',
  'textarea',
  'select',
  'button',
  'link',
  'meta',
  'base',
]);

const ALLOWED_ATTRS_BY_TAG = {
  a: new Set(['href', 'title', 'rel', 'target']),
  img: new Set(['src', 'alt', 'title', 'width', 'height', 'loading']),
  code: new Set(['className']),
  pre: new Set(['className']),
  div: new Set(['className']),
  span: new Set(['className']),
  h1: new Set(['id']),
  h2: new Set(['id']),
  h3: new Set(['id']),
  h4: new Set(['id']),
  h5: new Set(['id']),
  h6: new Set(['id']),
  ol: new Set(['start']),
  th: new Set(['align', 'colSpan', 'rowSpan']),
  td: new Set(['align', 'colSpan', 'rowSpan']),
  details: new Set(['open']),
  input: new Set(['type', 'checked', 'disabled']),
};

const SAFE_PROTOCOLS = new Set(['http:', 'https:', 'mailto:']);

export function isSafeUrl(value) {
  if (typeof value !== 'string') {
    return false;
  }

  // Strip ASCII control characters and whitespace before inspecting scheme.
  const normalized = value.replace(/[\u0000-\u001F\u007F\s]+/g, '').trim();
  if (!normalized) {
    return false;
  }

  if (
    normalized.startsWith('/') ||
    normalized.startsWith('./') ||
    normalized.startsWith('../') ||
    normalized.startsWith('#') ||
    normalized.startsWith('?')
  ) {
    return !normalized.startsWith('//');
  }

  const schemeMatch = /^([a-zA-Z][a-zA-Z0-9+.-]*:)/.exec(normalized);
  if (!schemeMatch) {
    return true;
  }

  return SAFE_PROTOCOLS.has(schemeMatch[1].toLowerCase());
}

function sanitizeProperties(tagName, properties) {
  const allowed = ALLOWED_ATTRS_BY_TAG[tagName];
  if (!allowed || !properties || typeof properties !== 'object') {
    return {};
  }

  const clean = {};
  for (const [key, value] of Object.entries(properties)) {
    if (!allowed.has(key) || key.toLowerCase().startsWith('on')) {
      continue;
    }

    if ((key === 'href' || key === 'src') && !isSafeUrl(value)) {
      continue;
    }

    clean[key] = value;
  }

  if (tagName === 'input') {
    clean.disabled = true;
  }

  if (tagName === 'a' && clean.target === '_blank') {
    clean.rel = 'noopener noreferrer';
  }

  return clean;
}

function sanitizeChildren(children) {
  if (!Array.isArray(children)) {
    return [];
  }

  const result = [];
  for (const child of children) {
    const sanitized = sanitizeNode(child);
    if (Array.isArray(sanitized)) {
      result.push(...sanitized);
    } else if (sanitized) {
      result.push(sanitized);
    }
  }
  return result;
}

function sanitizeNode(node) {
  if (!node || typeof node !== 'object') {
    return null;
  }

  if (node.type === 'text') {
    return node;
  }

  if (node.type === 'raw' || node.type === 'comment') {
    return null;
  }

  if (node.type === 'root') {
    return {
      ...node,
      children: sanitizeChildren(node.children),
    };
  }

  if (node.type !== 'element') {
    return null;
  }

  const tagName = String(node.tagName || '').toLowerCase();

  if (DROP_WITH_CONTENT_TAGS.has(tagName)) {
    return null;
  }

  if (tagName === 'input' && node.properties?.type !== 'checkbox') {
    return null;
  }

  const children = sanitizeChildren(node.children);

  if (!ALLOWED_TAGS.has(tagName)) {
    return children;
  }

  return {
    ...node,
    tagName,
    properties: sanitizeProperties(tagName, node.properties),
    children,
  };
}

export function rehypeSanitizeBlogHtml() {
  return (tree) => {
    const sanitized = sanitizeNode(tree);
    if (tree && sanitized && Array.isArray(sanitized.children)) {
      tree.children = sanitized.children;
    }
  };
}
