import React, {useCallback, useEffect, useMemo, useState} from 'react';
import Layout from '@theme/Layout';
import Link from '@docusaurus/Link';
import clsx from 'clsx';
import {
  GO_OPEN_SOURCE_PROJECTS,
  OPEN_SOURCE_FORGES,
} from '../../data/goOpenSource';
import styles from './styles.module.css';

const TABS = [
  {key: 'all', label: 'All'},
  {key: 'jobs', label: 'Jobs'},
  {key: 'hackathons', label: 'Hackathons'},
  {key: 'conferences', label: 'Conferences'},
  {key: 'opensource', label: 'Open Source'},
];

function formatFetchedAt(value) {
  if (!value) {
    return null;
  }
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return null;
  }
  return date.toLocaleString('en-IN', {
    day: 'numeric',
    month: 'short',
    hour: '2-digit',
    minute: '2-digit',
  });
}

function isSafeExternalUrl(raw) {
  if (typeof raw !== 'string') {
    return false;
  }
  try {
    const parsed = new URL(raw);
    return parsed.protocol === 'https:' || parsed.protocol === 'http:';
  } catch {
    return false;
  }
}

export default function Opportunities() {
  const [activeTab, setActiveTab] = useState('all');
  const [forgeFilter, setForgeFilter] = useState('All');
  const [searchInput, setSearchInput] = useState('');
  const [appliedQuery, setAppliedQuery] = useState('');

  const [data, setData] = useState({
    configured: true,
    jobs: [],
    hackathons: [],
    conferences: [],
    warnings: [],
    fetchedAt: null,
    cached: false,
  });
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(null);
  const [unconfigured, setUnconfigured] = useState(false);

  const loadOpportunities = useCallback(async (query) => {
    setLoading(true);
    setError(null);
    setUnconfigured(false);

    const params = new URLSearchParams({type: 'all'});
    if (query) {
      params.set('q', query);
    }

    try {
      const response = await fetch(`/api/opportunities?${params.toString()}`);
      const payload = await response.json().catch(() => null);

      if (response.status === 503 && payload?.configured === false) {
        setUnconfigured(true);
        setData({
          configured: false,
          jobs: [],
          hackathons: [],
          conferences: [],
          warnings: [],
          fetchedAt: null,
          cached: false,
        });
        return;
      }

      if (!response.ok || !payload) {
        throw new Error(payload?.error || 'Could not load live opportunities.');
      }

      setData({
        configured: payload.configured !== false,
        jobs: Array.isArray(payload.jobs) ? payload.jobs : [],
        hackathons: Array.isArray(payload.hackathons) ? payload.hackathons : [],
        conferences: Array.isArray(payload.conferences) ? payload.conferences : [],
        warnings: Array.isArray(payload.warnings) ? payload.warnings : [],
        fetchedAt: payload.fetchedAt || null,
        cached: Boolean(payload.cached),
      });
    } catch (err) {
      setError(
        typeof err?.message === 'string' && err.message
          ? err.message
          : 'Unable to load live opportunities right now.',
      );
      setData((prev) => ({
        ...prev,
        jobs: [],
        hackathons: [],
        conferences: [],
        warnings: [],
      }));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadOpportunities(appliedQuery);
  }, [appliedQuery, loadOpportunities]);

  const filteredProjects = useMemo(() => {
    const q = searchInput.trim().toLowerCase();
    return GO_OPEN_SOURCE_PROJECTS.filter((project) => {
      if (forgeFilter !== 'All' && project.forge !== forgeFilter) {
        return false;
      }
      if (!q) {
        return true;
      }
      return (
        project.name.toLowerCase().includes(q) ||
        project.forge.toLowerCase().includes(q) ||
        project.category.toLowerCase().includes(q) ||
        project.description.toLowerCase().includes(q)
      );
    });
  }, [forgeFilter, searchInput]);

  function handleSearchSubmit(event) {
    event.preventDefault();
    setAppliedQuery(searchInput.trim());
  }

  function handleClearSearch() {
    setSearchInput('');
    setAppliedQuery('');
  }

  const showLiveSections = activeTab !== 'opensource';
  const showJobs = activeTab === 'all' || activeTab === 'jobs';
  const showHackathons = activeTab === 'all' || activeTab === 'hackathons';
  const showConferences = activeTab === 'all' || activeTab === 'conferences';
  const showOpenSource = activeTab === 'all' || activeTab === 'opensource';
  const lastUpdated = formatFetchedAt(data.fetchedAt);

  return (
    <Layout
      title="Opportunities"
      description="Go jobs, hackathons, conferences across India, and major open-source Go repositories to contribute to."
    >
      <main className={styles.page}>
        <section className={styles.hero}>
          <div className={styles.container}>
            <p className={styles.eyebrow}>
              <span className={styles.statusDot} aria-hidden="true" />
              India Go Ecosystem
            </p>
            <h1>Go opportunities across India.</h1>
            <p className={styles.lead}>
              Live Go jobs, hackathons, and conferences across India—plus major
              open-source Go repositories across GitHub, GitLab, Bitbucket,
              Codeberg, and Gerrit where you can contribute.
            </p>

            <form className={styles.searchBar} onSubmit={handleSearchSubmit}>
              <label htmlFor="opportunities-search" className={styles.srOnly}>
                Filter by city or keyword
              </label>
              <input
                id="opportunities-search"
                type="search"
                value={searchInput}
                onChange={(e) => setSearchInput(e.target.value)}
                placeholder="Search city or keyword (e.g. Bengaluru, Delhi, Kanpur, remote)..."
                maxLength={100}
              />
              <button type="submit" className={styles.primaryBtn}>
                Search
              </button>
              {(searchInput || appliedQuery) && (
                <button
                  type="button"
                  className={styles.secondaryBtn}
                  onClick={handleClearSearch}
                >
                  Clear
                </button>
              )}
            </form>

            <div className={styles.metaRow}>
              <div className={styles.tabs} role="tablist" aria-label="Opportunity categories">
                {TABS.map((tab) => (
                  <button
                    key={tab.key}
                    type="button"
                    role="tab"
                    aria-selected={activeTab === tab.key}
                    className={clsx(
                      styles.tab,
                      activeTab === tab.key && styles.tabActive,
                    )}
                    onClick={() => setActiveTab(tab.key)}
                  >
                    {tab.label}
                  </button>
                ))}
              </div>
              {lastUpdated && !loading && !unconfigured && (
                <span className={styles.freshness}>
                  Updated {lastUpdated}
                  {data.cached ? ' · cached' : ''}
                </span>
              )}
            </div>
          </div>
        </section>

        <div className={clsx(styles.container, styles.content)}>
          {showLiveSections && loading && (
            <div className={styles.notice} role="status">
              Loading live Go jobs, hackathons, and conferences across India...
            </div>
          )}

          {showLiveSections && !loading && unconfigured && (
            <div className={styles.notice} role="status">
              <strong>Live feed is not configured yet.</strong>
              <p>
                Set <code>SERPAPI_KEY</code> in the server environment (for
                example, Vercel project settings or <code>.env.local</code> with{' '}
                <code>vercel dev --local</code>) to populate live Go jobs,
                hackathons, and conferences. Curated open-source Go projects
                below are always available.
              </p>
            </div>
          )}

          {showLiveSections && !loading && error && (
            <div className={clsx(styles.notice, styles.errorNotice)} role="alert">
              <p>{error}</p>
              <button
                type="button"
                className={styles.secondaryBtn}
                onClick={() => loadOpportunities(appliedQuery)}
              >
                Retry
              </button>
            </div>
          )}

          {showLiveSections &&
            !loading &&
            !error &&
            !unconfigured &&
            data.warnings.length > 0 && (
              <div className={styles.warningBanner} role="status">
                {data.warnings.join(' ')}
              </div>
            )}

          {showJobs && !loading && !unconfigured && !error && (
            <section className={styles.section} aria-labelledby="jobs-heading">
              <div className={styles.sectionHeader}>
                <div>
                  <p className={styles.sectionKicker}>Careers</p>
                  <h2 id="jobs-heading">Go Jobs in India</h2>
                </div>
                <span className={styles.countBadge}>{data.jobs.length}</span>
              </div>

              {data.jobs.length === 0 ? (
                <p className={styles.emptyState}>
                  No matching Go jobs found right now. Try clearing the filter
                  or searching another city.
                </p>
              ) : (
                <div className={styles.cardGrid}>
                  {data.jobs.map((job, idx) => (
                    <article className={styles.card} key={`${job.url}-${idx}`}>
                      <div className={styles.cardTop}>
                        <span className={styles.badge}>Job</span>
                        {job.postedAt && (
                          <span className={styles.metaText}>{job.postedAt}</span>
                        )}
                      </div>
                      <h3>{job.title}</h3>
                      <p className={styles.company}>
                        {job.company || 'Company listed on source'}
                      </p>
                      <p className={styles.metaText}>
                        {job.location || 'India'}
                        {job.source ? ` · ${job.source}` : ''}
                      </p>
                      {isSafeExternalUrl(job.url) && (
                        <a
                          href={job.url}
                          target="_blank"
                          rel="noopener noreferrer"
                          className={styles.cardLink}
                        >
                          View &amp; apply <span aria-hidden="true">↗</span>
                        </a>
                      )}
                    </article>
                  ))}
                </div>
              )}
            </section>
          )}

          {showHackathons && !loading && !unconfigured && !error && (
            <section className={styles.section} aria-labelledby="hackathons-heading">
              <div className={styles.sectionHeader}>
                <div>
                  <p className={styles.sectionKicker}>Build &amp; Compete</p>
                  <h2 id="hackathons-heading">Hackathons</h2>
                </div>
                <span className={styles.countBadge}>{data.hackathons.length}</span>
              </div>

              {data.hackathons.length === 0 ? (
                <p className={styles.emptyState}>
                  No upcoming Go hackathons matched this search right now.
                </p>
              ) : (
                <div className={styles.cardGrid}>
                  {data.hackathons.map((event, idx) => (
                    <article className={styles.card} key={`${event.url}-${idx}`}>
                      <div className={styles.cardTop}>
                        <span className={clsx(styles.badge, styles.badgeAlt)}>
                          Hackathon
                        </span>
                        {event.date && (
                          <span className={styles.metaText}>{event.date}</span>
                        )}
                      </div>
                      <h3>{event.title}</h3>
                      <p className={styles.metaText}>
                        {event.location || 'India'}
                      </p>
                      {event.description && (
                        <p className={styles.description}>{event.description}</p>
                      )}
                      {isSafeExternalUrl(event.url) && (
                        <a
                          href={event.url}
                          target="_blank"
                          rel="noopener noreferrer"
                          className={styles.cardLink}
                        >
                          Event details <span aria-hidden="true">↗</span>
                        </a>
                      )}
                    </article>
                  ))}
                </div>
              )}
            </section>
          )}

          {showConferences && !loading && !unconfigured && !error && (
            <section className={styles.section} aria-labelledby="conferences-heading">
              <div className={styles.sectionHeader}>
                <div>
                  <p className={styles.sectionKicker}>Talks &amp; Community</p>
                  <h2 id="conferences-heading">Conferences</h2>
                </div>
                <span className={styles.countBadge}>{data.conferences.length}</span>
              </div>

              {data.conferences.length === 0 ? (
                <p className={styles.emptyState}>
                  No upcoming Go conferences matched this search right now.
                </p>
              ) : (
                <div className={styles.cardGrid}>
                  {data.conferences.map((event, idx) => (
                    <article className={styles.card} key={`${event.url}-${idx}`}>
                      <div className={styles.cardTop}>
                        <span className={clsx(styles.badge, styles.badgeConf)}>
                          Conference
                        </span>
                        {event.date && (
                          <span className={styles.metaText}>{event.date}</span>
                        )}
                      </div>
                      <h3>{event.title}</h3>
                      <p className={styles.metaText}>
                        {event.location || 'India'}
                      </p>
                      {event.description && (
                        <p className={styles.description}>{event.description}</p>
                      )}
                      {isSafeExternalUrl(event.url) && (
                        <a
                          href={event.url}
                          target="_blank"
                          rel="noopener noreferrer"
                          className={styles.cardLink}
                        >
                          Event details <span aria-hidden="true">↗</span>
                        </a>
                      )}
                    </article>
                  ))}
                </div>
              )}
            </section>
          )}

          {showOpenSource && (
            <section className={styles.section} aria-labelledby="oss-heading">
              <div className={styles.sectionHeader}>
                <div>
                  <p className={styles.sectionKicker}>Contribute</p>
                  <h2 id="oss-heading">Major Open-Source Go Projects</h2>
                  <p className={styles.sectionSub}>
                    Real-world Go codebases across GitHub, GitLab, Bitbucket,
                    Codeberg, and Gerrit. Also available in the{' '}
                    <Link to="/docs/open-source">Open Source docs guide</Link>.
                  </p>
                </div>
                <span className={styles.countBadge}>{filteredProjects.length}</span>
              </div>

              <div className={styles.forgeFilters} aria-label="Filter by hosting platform">
                {OPEN_SOURCE_FORGES.map((forge) => (
                  <button
                    key={forge}
                    type="button"
                    className={clsx(
                      styles.forgeChip,
                      forgeFilter === forge && styles.forgeChipActive,
                    )}
                    onClick={() => setForgeFilter(forge)}
                  >
                    {forge}
                  </button>
                ))}
              </div>

              {filteredProjects.length === 0 ? (
                <p className={styles.emptyState}>
                  No open-source projects match that filter.
                </p>
              ) : (
                <div className={styles.cardGrid}>
                  {filteredProjects.map((project) => (
                    <article className={styles.card} key={project.url}>
                      <div className={styles.cardTop}>
                        <span className={clsx(styles.badge, styles.badgeForge)}>
                          {project.forge}
                        </span>
                        <span className={styles.metaText}>{project.category}</span>
                      </div>
                      <h3>{project.name}</h3>
                      <p className={styles.description}>{project.description}</p>
                      <div className={styles.cardActions}>
                        <a
                          href={project.url}
                          target="_blank"
                          rel="noopener noreferrer"
                          className={styles.cardLink}
                        >
                          Repository <span aria-hidden="true">↗</span>
                        </a>
                        <a
                          href={project.contributeUrl}
                          target="_blank"
                          rel="noopener noreferrer"
                          className={styles.cardLinkSecondary}
                        >
                          Contributing guide <span aria-hidden="true">↗</span>
                        </a>
                      </div>
                    </article>
                  ))}
                </div>
              )}
            </section>
          )}
        </div>
      </main>
    </Layout>
  );
}
