// Read the URL rather than history.state, which may be empty for direct links.
export function readBlogLocation(search) {
  const params = new URLSearchParams(search);
  return {slug: params.get('slug'), section: params.get('section')};
}

export function subscribeBlogLocation(browser, onChange) {
  const sync = () => onChange(readBlogLocation(browser.location.search));

  browser.addEventListener('popstate', sync);
  sync();

  return () => browser.removeEventListener('popstate', sync);
}
