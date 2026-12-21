import React, {useCallback, useEffect, useMemo, useState} from 'react';
import Layout from '@theme/Layout';
import clsx from 'clsx';
import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import rehypeRaw from 'rehype-raw';
import {rehypeSanitizeBlogHtml} from './sanitizeHast.mjs';
import CodeBlock from '@theme/CodeBlock';
import Mermaid from '@theme/Mermaid';
import styles from './styles.module.css';

const SECTIONS = [
  {key: 'fundamentals', label: 'Fundamentals'},
  {key: 'backend', label: 'Backend Engineering'},
  {key: 'systems', label: 'Systems & Concurrency'},
  {key: 'projects', label: 'Build Logs'},
  {key: 'now', label: 'Now'},
  {key: 'meetups', label: 'Meetups'},
  {key: 'announcements', label: 'Announcements'},
];

function getSectionLabel(section) {
  const normalized = String(section || '').trim().toLowerCase();
  const aliases = {
    projects: 'Build Logs',
    'build logs': 'Build Logs',
  };

  return SECTIONS.find((item) => item.key === normalized)?.label ||
    aliases[normalized] ||
    section ||
    'Community Blog';
}

function slugify(text) {
  return text
    .toLowerCase()
    .trim()
    .replace(/[^\w\s-]/g, '')
    .replace(/\s+/g, '-');
}

function extractHeadings(markdown) {
  return markdown
    .split('\n')
    .filter((line) => /^#{2,3}\s+/.test(line))
    .map((line) => {
      const match = line.match(/^(#{2,3})\s+(.+)$/);

      if (!match) {
        return null;
      }

      const level = match[1].length;
      const text = match[2].replace(/[*_`]/g, '');
      const id = slugify(text);

      return {
        level,
        text,
        id,
      };
    })
    .filter(Boolean);
}

function getNodeText(node) {
  if (node.type === 'text') {
    return node.value;
  }

  return (node.children || []).map(getNodeText).join('');
}

function rehypeCompactCreditBrandSections() {
  return (tree) => {
    const {children} = tree;

    for (let index = 0; index < children.length; index += 1) {
      const heading = children[index];
      const headingMatch =
        heading.type === 'element' && /^h[1-6]$/.exec(heading.tagName);

      if (
        !headingMatch ||
        !/\b(?:credits?|brand(?:ing)?|trademark|disclaimer|copyright)\b/i.test(
          getNodeText(heading),
        )
      ) {
        continue;
      }

      const headingLevel = Number(headingMatch[0].slice(1));
      let end = index + 1;

      while (end < children.length) {
        const nextHeading =
          children[end].type === 'element' &&
          /^h[1-6]$/.exec(children[end].tagName);

        if (nextHeading && Number(nextHeading[0].slice(1)) <= headingLevel) {
          break;
        }

        end += 1;
      }

      const section = children.slice(index, end);
      children.splice(index, end - index, {
        type: 'element',
        tagName: 'div',
        properties: {className: [styles.creditBrandSection]},
        children: section,
      });
    }
  };
}

function getPostExcerpt(markdown) {
  const text = String(markdown || '')
    .replace(/!\[([^\]]*)\]\([^)]+\)/g, '$1')
    .replace(/\[([^\]]+)\]\([^)]+\)/g, '$1')
    .replace(/^\s{0,3}#{1,6}\s+/gm, '')
    .replace(/^\s*>+\s?/gm, '')
    .replace(/<[^>]*>/g, '')
    .replace(/[`*_~]/g, '')
    .replace(/\s+/g, ' ')
    .trim();

  if (text.length <= 160) {
    return text;
  }

  return `${text.slice(0, 157).replace(/\s+\S*$/, '')}…`;
}

export default function Blog() {
  const [posts, setPosts] = useState([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState(null);

  const [activeSlug, setActiveSlug] = useState(null);
  const [activeSection, setActiveSection] = useState(null);

  const loadPosts = useCallback(() => {
    setLoading(true);
    setLoadError(null);

    fetch('/api/posts')
      .then((response) => {
        if (!response.ok) {
          throw new Error('Failed to fetch posts');
        }

        return response.json();
      })
      .then((data) => {
        setPosts(Array.isArray(data) ? data : []);
      })
      .catch((error) => {
        console.error('Failed to load blog posts:', error);
        setPosts([]);
        setLoadError('Unable to load blog posts. Please try again.');
      })
      .finally(() => {
        setLoading(false);
      });
  }, []);

  useEffect(() => {
    const params = new URLSearchParams(window.location.search);

    setActiveSlug(params.get('slug'));
    setActiveSection(params.get('section'));

    loadPosts();
  }, [loadPosts]);

  const activePost = useMemo(
    () => posts.find((post) => post.slug === activeSlug),
    [posts, activeSlug],
  );

  const filteredPosts = useMemo(() => {
    if (!activeSection) {
      return posts;
    }

    return posts.filter((post) => post.section === activeSection);
  }, [posts, activeSection]);

  const headings = useMemo(
    () => (activePost ? extractHeadings(activePost.content) : []),
    [activePost],
  );

  function navigate(url) {
    window.history.pushState({}, '', url);

    const params = new URLSearchParams(window.location.search);

    setActiveSlug(params.get('slug'));
    setActiveSection(params.get('section'));
  }

  function openPost(post) {
    navigate(`/blog?slug=${encodeURIComponent(post.slug)}`);
    window.scrollTo({top: 0, behavior: 'smooth'});
  }

  function selectSection(section) {
    if (section) {
      navigate(`/blog?section=${encodeURIComponent(section)}`);
    } else {
      navigate('/blog');
    }

    window.scrollTo({top: 0, behavior: 'smooth'});
  }

  function goBack() {
    if (activeSection) {
      selectSection(activeSection);
    } else {
      navigate('/blog');
    }

    window.scrollTo({top: 0, behavior: 'smooth'});
  }

  if (loading) {
    return (
      <Layout title="Blog">
        <main className="container padding-top--lg padding-bottom--lg">
          <div className={styles.loading}>Loading...</div>
        </main>
      </Layout>
    );
  }

  return (
    <Layout title={activePost ? activePost.title : 'Blog'}>
      <div className={styles.blogPage}>
        {/* LEFT SIDEBAR */}
        <aside className={styles.sidebar}>
          <div className={styles.sidebarInner}>
            <div className={styles.sidebarTitle}>GolangForAll</div>

            <nav aria-label="Blog sections">
              <ul className={styles.sidebarList}>
                <li>
                  <button
                    className={clsx(
                      styles.sidebarItem,
                      !activeSection && !activePost && styles.active,
                    )}
                    onClick={() => selectSection(null)}>
                    Blog
                  </button>
                </li>

                {SECTIONS.map((section) => (
                  <li key={section.key}>
                    <button
                      className={clsx(
                        styles.sidebarItem,
                        activeSection === section.key && styles.active,
                      )}
                      onClick={() => selectSection(section.key)}>
                      {section.label}
                    </button>
                  </li>
                ))}
              </ul>
            </nav>
          </div>
        </aside>

        {/* MAIN CONTENT */}
        <main className={styles.main}>
          <div className={styles.contentWrapper}>
            {activePost ? (
              <article>
                <div className={styles.breadcrumbs}>
                  <button onClick={() => navigate('/blog')}>Blog</button>
                  <span>/</span>
                  <span>{getSectionLabel(activePost.section)}</span>
                  <span>/</span>
                  <span>{activePost.title}</span>
                </div>

                <header className={styles.articleHeader}>
                  <p className={styles.kicker}>{getSectionLabel(activePost.section)}</p>
                  <h1>{activePost.title}</h1>

                  <div className={styles.meta}>
                    Published{' '}
                    {new Date(activePost.createdAt).toLocaleDateString(
                      undefined,
                      {month: 'long', day: 'numeric', year: 'numeric'},
                    )}
                  </div>
                </header>

                <div className={styles.markdown}>
                  <ReactMarkdown
                    remarkPlugins={[remarkGfm]}
                    rehypePlugins={[
                      rehypeRaw,
                      rehypeSanitizeBlogHtml,
                      rehypeCompactCreditBrandSections,
                    ]}
                    components={{
                      h2: ({children}) => {
                        const text = String(children);
                        return <h2 id={slugify(text)}>{children}</h2>;
                      },

                      h3: ({children}) => {
                        const text = String(children);
                        return <h3 id={slugify(text)}>{children}</h3>;
                      },

                      pre: ({children}) => {
                        const codeElement = React.Children.toArray(children).find(
                          React.isValidElement,
                        );

                        if (!codeElement) {
                          return <pre>{children}</pre>;
                        }

                        const code = codeElement.props.children;
                        if (typeof code !== 'string') {
                          return <pre>{children}</pre>;
                        }

                        const languageClass = codeElement.props.className || '';
                        const language = languageClass.match(
                          /(?:^|\s)language-([\w-]+)/,
                        )?.[1];

                        if (language?.toLowerCase() === 'mermaid') {
                          return <Mermaid value={code} />;
                        }

                        return (
                          <CodeBlock language={language} showLineNumbers>
                            {code}
                          </CodeBlock>
                        );
                      },

                      img: ({src, alt}) => (
                        <img
                          src={src}
                          alt={alt || ''}
                          className={styles.postImage}
                        />
                      ),
                    }}>
                    {activePost.content}
                  </ReactMarkdown>
                </div>

                <button className={styles.backButton} onClick={goBack}>
                  ← Back to Blog
                </button>
              </article>
            ) : (
              <>
                <div className={styles.breadcrumbs}>
                  <button onClick={() => navigate('/blog')}>Blog</button>

                  {activeSection && (
                    <>
                      <span>/</span>
                      <span>
                        {SECTIONS.find(
                          (section) => section.key === activeSection,
                        )?.label || activeSection}
                      </span>
                    </>
                  )}
                </div>

                <header className={styles.listHeader}>
                  <p className={styles.kicker}>COMMUNITY BLOG</p>
                  <h1>
                    {activeSection
                      ? SECTIONS.find(
                          (section) => section.key === activeSection,
                        )?.label || activeSection
                      : 'Blog'}
                  </h1>

                  <p>
                    Learn, build, share, and meet with the GolangForAll
                    community.
                  </p>
                  <aside
                    className={styles.contributeCallout}
                    aria-labelledby="write-post-title">
                    <h2 id="write-post-title">Write a post on GitHub</h2>
                    <ol>
                      <li>
                        <a href="https://github.com/DhawalShankar/golang4all/issues/new?template=blog-post.yml">
                          Open a blog post issue
                        </a>{' '}
                        to pitch a topic or claim an idea.
                      </li>
                      <li>
                        Paste an outline or rough Markdown draft. Use the{' '}
                        <a href="https://github.com/DhawalShankar/golang4all/blob/main/.github/BLOG_POST_TEMPLATE.md">
                          copy-paste starter
                        </a>{' '}
                        if helpful.
                      </li>
                      <li>
                        Maintainers will help with formatting, metadata, and
                        images, then publish through the site. Rough drafts are
                        welcome; canonical URLs can be shared as optional
                        metadata for maintainers to handle.
                      </li>
                    </ol>
                  </aside>
                </header>

                {loadError ? (
                  <div role="alert">
                    <p>{loadError}</p>
                    <button type="button" onClick={loadPosts}>
                      Retry
                    </button>
                  </div>
                ) : filteredPosts.length === 0 ? (
                  <p>No posts yet.</p>
                ) : (
                  <div className={styles.postList}>
                    {filteredPosts.map((post) => (
                      <button
                        key={post.id}
                        className={styles.postCard}
                        onClick={() => openPost(post)}>
                        <div>
                          <div className={styles.postSection}>
                            {getSectionLabel(post.section)}
                          </div>

                          <h2>{post.title}</h2>
                          <p className={styles.excerpt}>
                            {getPostExcerpt(post.content)}
                          </p>

                          <p className={styles.postDate}>
                            {new Date(
                              post.createdAt,
                            ).toLocaleDateString(undefined, {
                              month: 'short',
                              day: 'numeric',
                              year: 'numeric',
                            })}
                          </p>
                        </div>

                        <span className={styles.arrow}>→</span>
                      </button>
                    ))}
                  </div>
                )}
              </>
            )}
          </div>
        </main>

        {/* RIGHT TOC */}
        {activePost && headings.length > 0 && (
          <aside className={styles.toc}>
            <div className={styles.tocInner}>
              <div className={styles.tocTitle}>On this page</div>

              <nav>
                {headings.map((heading) => (
                  <a
                    key={heading.id}
                    href={`#${heading.id}`}
                    className={clsx(
                      heading.level === 3 && styles.tocNested,
                    )}>
                    {heading.text}
                  </a>
                ))}
              </nav>
            </div>
          </aside>
        )}
      </div>
    </Layout>
  );
}