---
title: Open Source Go Projects
---

import {GO_OPEN_SOURCE_PROJECTS} from '@site/src/data/goOpenSource';

# Open Source Go Projects

Want to contribute to real-world Go codebases? This directory highlights major open-source Go repositories across **GitHub**, **GitLab**, **Bitbucket**, **Codeberg**, and **Gerrit**—not just GitHub.

Looking for live Go jobs, hackathons, and conferences across India too? Visit the **[Opportunities](/opportunities)** page.

## Browse by platform

export const grouped = ['Gerrit', 'GitLab', 'Codeberg', 'Bitbucket', 'GitHub'].map((forge) => ({
  forge,
  items: GO_OPEN_SOURCE_PROJECTS.filter((project) => project.forge === forge),
}));

{grouped.map(({forge, items}) => (
  <section key={forge}>
    <h2>{forge}</h2>
    <table>
      <thead>
        <tr>
          <th>Project</th>
          <th>Area</th>
          <th>What it is</th>
          <th>Links</th>
        </tr>
      </thead>
      <tbody>
        {items.map((project) => (
          <tr key={project.url}>
            <td><strong>{project.name}</strong></td>
            <td>{project.category}</td>
            <td>{project.description}</td>
            <td>
              <a href={project.url} target="_blank" rel="noopener noreferrer">Repo</a>
              {' · '}
              <a href={project.contributeUrl} target="_blank" rel="noopener noreferrer">Contribute</a>
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  </section>
))}

## Getting started tips

- Start with issues labeled `good first issue`, `help wanted`, `documentation`, or `tests`.
- Read each project's `CONTRIBUTING.md`—especially for **Gerrit** (the Go project itself) and **GitLab** merge-request workflows.
- Want to suggest another major Go repository (on GitHub, GitLab, Bitbucket, Codeberg, or self-hosted Git)? Open a PR updating `src/data/goOpenSource.js`.
