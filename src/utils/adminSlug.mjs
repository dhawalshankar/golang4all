export const INVALID_SLUG_MESSAGE = 'slug must contain lowercase letters or digits separated by single hyphens';

export function slugFromTitle(title) {
  return title.normalize('NFKD').replace(/\p{Mark}/gu, '').toLowerCase()
    .replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '');
}

export function isValidSlug(slug) {
  // Unlike $, the negative lookahead cannot accept a trailing newline.
  return /^[a-z0-9]+(?:-[a-z0-9]+)*(?![\s\S])/.test(slug);
}
