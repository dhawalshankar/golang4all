export const OPEN_SOURCE_FORGES = [
  'All',
  'GitHub',
  'GitLab',
  'Bitbucket',
  'Codeberg',
  'Gerrit',
];

export const GO_OPEN_SOURCE_PROJECTS = [
  {
    name: 'Go (Language & Standard Library)',
    forge: 'Gerrit',
    category: 'Compiler & Runtime',
    url: 'https://go.googlesource.com/go',
    contributeUrl: 'https://go.dev/doc/contribute',
    description:
      'The Go compiler, runtime, tooling, and standard library. Contributions run through Gerrit and the official Go issue tracker.',
  },
  {
    name: 'GitLab Runner',
    forge: 'GitLab',
    category: 'CI/CD & Infrastructure',
    url: 'https://gitlab.com/gitlab-org/gitlab-runner',
    contributeUrl: 'https://docs.gitlab.com/runner/development/',
    description:
      'Official open-source CI/CD execution agent that runs pipeline jobs across Docker, Kubernetes, and shell executors.',
  },
  {
    name: 'Gitaly',
    forge: 'GitLab',
    category: 'Distributed Systems',
    url: 'https://gitlab.com/gitlab-org/gitaly',
    contributeUrl: 'https://gitlab.com/gitlab-org/gitaly/-/blob/master/CONTRIBUTING.md',
    description:
      'High-performance gRPC service written in Go that manages Git repository reads, writes, and replication at GitLab scale.',
  },
  {
    name: 'GitLab Pages',
    forge: 'GitLab',
    category: 'Web & Networking',
    url: 'https://gitlab.com/gitlab-org/gitlab-pages',
    contributeUrl: 'https://gitlab.com/gitlab-org/gitlab-pages/-/blob/master/CONTRIBUTING.md',
    description:
      'Daemon serving static websites with custom domains, TLS termination, and high-concurrency routing.',
  },
  {
    name: 'GitLab Shell',
    forge: 'GitLab',
    category: 'Security & Networking',
    url: 'https://gitlab.com/gitlab-org/gitlab-shell',
    contributeUrl: 'https://gitlab.com/gitlab-org/gitlab-shell/-/blob/main/CONTRIBUTING.md',
    description:
      'Handles SSH Git operations, authentication, and authorization for GitLab instances.',
  },
  {
    name: 'Comentario',
    forge: 'GitLab',
    category: 'Web Apps',
    url: 'https://gitlab.com/comentario/comentario',
    contributeUrl: 'https://gitlab.com/comentario/comentario/-/blob/dev/README.md',
    description:
      'Fast, privacy-focused comment engine for websites with a Go backend server.',
  },
  {
    name: 'Forgejo',
    forge: 'Codeberg',
    category: 'Developer Tools',
    url: 'https://codeberg.org/forgejo/forgejo',
    contributeUrl: 'https://forgejo.org/docs/next/contributor/',
    description:
      'Community-driven, lightweight self-hosted Git forge supporting repositories, pull requests, issues, and CI/CD.',
  },
  {
    name: 'atlassian/go-asap',
    forge: 'Bitbucket',
    category: 'Security & Auth',
    url: 'https://bitbucket.org/atlassian/go-asap',
    contributeUrl: 'https://bitbucket.org/atlassian/go-asap',
    description:
      'Go implementation of Atlassian Service Access Protocol (ASAP) for JWT-based service-to-service authentication.',
  },
  {
    name: 'bitbucket-golang-base',
    forge: 'Bitbucket',
    category: 'SDK & Integrations',
    url: 'https://bitbucket.org/atlassianlabs/bitbucket-golang-base',
    contributeUrl: 'https://bitbucket.org/atlassianlabs/bitbucket-golang-base',
    description:
      'Starter framework for building Bitbucket Connect add-ons and integrations in Go.',
  },
  {
    name: 'Kubernetes',
    forge: 'GitHub',
    category: 'Cloud Native',
    url: 'https://github.com/kubernetes/kubernetes',
    contributeUrl: 'https://www.kubernetes.dev/docs/guide/',
    description:
      'Production-grade container orchestration platform with structured SIGs and active mentorship for first-time contributors.',
  },
  {
    name: 'Prometheus',
    forge: 'GitHub',
    category: 'Observability',
    url: 'https://github.com/prometheus/prometheus',
    contributeUrl: 'https://github.com/prometheus/prometheus/blob/main/CONTRIBUTING.md',
    description:
      'Time-series monitoring system and alerting toolkit—great for learning Go storage engines and TSDB internals.',
  },
  {
    name: 'Moby (Docker)',
    forge: 'GitHub',
    category: 'Containers & Runtime',
    url: 'https://github.com/moby/moby',
    contributeUrl: 'https://github.com/moby/moby/blob/master/CONTRIBUTING.md',
    description:
      'Open-source framework and engine behind Docker containers, networking, and image management.',
  },
  {
    name: 'Caddy',
    forge: 'GitHub',
    category: 'Web & Networking',
    url: 'https://github.com/caddyserver/caddy',
    contributeUrl: 'https://github.com/caddyserver/caddy/blob/master/.github/CONTRIBUTING.md',
    description:
      'Extensible web server and reverse proxy with automatic HTTPS and a clean Go plugin architecture.',
  },
  {
    name: 'Grafana',
    forge: 'GitHub',
    category: 'Observability',
    url: 'https://github.com/grafana/grafana',
    contributeUrl: 'https://github.com/grafana/grafana/blob/main/CONTRIBUTING.md',
    description:
      'Open-source observability and visualization platform powered by a large Go backend and plugin ecosystem.',
  },
  {
    name: 'OpenTofu',
    forge: 'GitHub',
    category: 'Infrastructure as Code',
    url: 'https://github.com/opentofu/opentofu',
    contributeUrl: 'https://github.com/opentofu/opentofu/blob/main/CONTRIBUTING.md',
    description:
      'Community-driven, open-source infrastructure-as-code tool under the Linux Foundation.',
  },
  {
    name: 'Hugo',
    forge: 'GitHub',
    category: 'CLI & Static Sites',
    url: 'https://github.com/gohugoio/hugo',
    contributeUrl: 'https://github.com/gohugoio/hugo/blob/master/CONTRIBUTING.md',
    description:
      'One of the fastest static site generators, written in Go and friendly for focused CLI and template contributions.',
  },
  {
    name: 'etcd',
    forge: 'GitHub',
    category: 'Distributed Systems',
    url: 'https://github.com/etcd-io/etcd',
    contributeUrl: 'https://github.com/etcd-io/etcd/blob/main/CONTRIBUTING.md',
    description:
      'Distributed, reliable key-value store backing Kubernetes—ideal for diving deep into Raft consensus in Go.',
  },
];
