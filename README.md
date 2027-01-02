# GolangForAll 🇮🇳

[![CI](https://github.com/DhawalShankar/golang4all/actions/workflows/ci.yml/badge.svg)](https://github.com/DhawalShankar/golang4all/actions/workflows/ci.yml)

> **Go without the gatekeeping.**

**GolangForAll** is an independent community for people who **learn, build,
teach, and contribute with Go**. This repository contains the community
learning and content platform; execution is provided by the separately
deployed [GoLab](https://golab.golangforall.in) service.

We bring developers together through technical writing, documentation, projects, meetups, discussions, and community-driven learning.

🌐 **[golangforall.in](https://golangforall.in)**

---

## What is GolangForAll?

Go is simple to start with.

The difficult part is understanding **why it was designed the way it was**, what to build with it, and where other developers are actually using it.

GolangForAll exists to bridge that gap.

The platform brings together:

* 📚 Go learning resources
* ✍️ Technical writing
* 🛠️ Build logs and real-world projects
* 🤝 Developer meetups
* 💬 Community discussions
* 📢 Community announcements
* 🧪 Interactive Go experimentation

The goal is not to create another collection of syntax tutorials.

The goal is to build a place where **Gophers learn from each other**.

---

## 🌐 Platform

The main website is built around a Docusaurus + React frontend with Go API
functions for community posts and image uploads.

### Core areas

| Area              | Purpose                                    |
| ----------------- | ------------------------------------------ |
| **Docs**          | Structured Go learning resources           |
| **Blog**          | Community technical writing                |
| **Build Logs**    | Real projects and engineering experiences  |
| **Meetups**       | Developer events and community activity    |
| **Now**           | What the community is currently working on |
| **Announcements** | Community updates                          |

### Site experience and search

The site shares its styling and community footer across the home, docs, blog,
about, and admin pages, and uses a GolangForAll favicon. The navbar includes
social links for GitHub, LinkedIn, Instagram, and X; the footer also links to
YouTube, WhatsApp, and the founder.

Navbar search combines the local docs and static-page index with published blog
posts fetched from `/api/posts`. It matches post titles, sections, and article
content, and selecting a blog result opens that article. If the posts API is
unavailable, docs and page search remain available.

### Screenshots

These screenshots were captured from the public site with Playwright at a
1440 × 1000 viewport.

<p align="center">
  <img src="static/img/screenshots/homepage.png" alt="GolangForAll homepage" width="100%">
</p>

<p align="center">
  <img src="static/img/screenshots/docs.png" alt="GolangForAll documentation" width="49%">
  <img src="static/img/screenshots/blog.png" alt="GolangForAll community blog" width="49%">
</p>

---

## 🧪 GoLab

One of the core projects in the GolangForAll ecosystem is **GoLab**.

👉 **[golab.golangforall.in](https://golab.golangforall.in)**

GoLab is a browser-based Go code execution environment with:

* Monaco Editor
* Dedicated stdin support
* Go HTTP execution engine
* Docker-based isolation
* AWS EC2 deployment
* Caddy reverse proxy
* systemd service management

Untrusted code is executed inside isolated containers with:

* Non-root execution
* Dropped Linux capabilities
* Disabled networking
* CPU limits
* Memory limits
* PID limits
* Per-request isolation

A persistent Go build cache is also used to make repeated compilation faster.

Today, GoLab is a single-snippet playground. Its longer-term direction is a
Go-first coding-practice platform with curated challenges, judged test cases,
learning paths, explanations, and timed contests. Java and JavaScript may be
considered later, after the Go experience and secure execution model are
mature; these capabilities are not available today. See the
[GoLab roadmap](https://github.com/DhawalShankar/golab/blob/main/ROADMAP.md).

---

## 🏗️ Architecture

```mermaid
flowchart LR
    Visitor[Community member]

    subgraph Platform["GolangForAll · Vercel"]
        Site[Docusaurus and React site]
        API[Go content API functions]
        Site -->|Posts and image uploads| API
    end

    API -->|Posts and metadata| DB[(Neon PostgreSQL)]
    API -->|Uploaded images| Media[Cloudinary]

    subgraph GoLab["GoLab · AWS EC2"]
        Playground[Browser code editor]
        Runner[Go execution API]
        Sandbox[Isolated Docker sandbox]
        Playground -->|Go source and stdin| Runner
        Runner -->|Compile and execute| Sandbox
    end

    Visitor --> Site
    Visitor --> Playground
```

The content platform and GoLab runner are separate services. Blog APIs manage
community content; GoLab handles untrusted code execution inside isolated
containers.

---

## ✍️ Content System

The platform includes a custom content-management console for creating, editing, and deleting community posts.

Posts are organized into sections such as:

```text
Fundamentals
Backend Engineering
Systems & Concurrency
Build Logs
Now
Meetups
Announcements
```

The public API exposes published posts, while administrative operations require an admin authentication token.

Images uploaded through the content console are sent to **Cloudinary** through a protected backend endpoint.
The Go handlers in `api/posts.go` and `api/upload.go` are deployed as Vercel
functions; the posts endpoint returns published content for the blog and navbar
search.

### Public posts caching

Successful public `GET /api/posts` responses, including search and pagination,
send `Cache-Control: public, max-age=0, s-maxage=30, stale-while-revalidate=60`.
Shared caches may reuse each URL for 30 seconds and serve stale content for up
to 60 additional seconds while revalidating. Browsers must revalidate on reuse.
Changes to posts may therefore take time to appear in cached responses.
Mutation and error responses do not receive this cache policy.

### Optional public post search and pagination

`GET /api/posts` without pagination keeps the existing JSON array response
(`null` when no posts match). `q` optionally searches title, content and section
for a case-insensitive literal substring (including `%` or `_`), with a maximum
of 200 UTF-8 bytes after trimming whitespace. Blank search is ignored.

Pass `limit` (1–100, default 20 when only `offset` is provided) or `offset`
(0–1,000,000, default 0) to opt into pagination. Malformed, out-of-range or
repeated parameter values return HTTP 400. For example:

```text
GET /api/posts?q=golang&limit=20&offset=0
```

```json
{
  "posts": [],
  "limit": 20,
  "offset": 0,
  "hasMore": false,
  "nextOffset": null
}
```

When more matches exist, `hasMore` is true and `nextOffset` is the offset for
the next request (or `null` at the supported offset ceiling). Preserve the
search and limit while changing the offset. Empty pages contain `posts: []`.
Paginated requests sort by creation time descending and then by ID descending;
newly published or deleted posts between requests may shift offset pages.
All public requests continue to return only published posts.

---

## 🔐 Security

Security is treated as part of the engineering rather than an afterthought.

The platform currently uses:

* Token-protected administrative APIs
* Protected content-management operations
* Server-side upload limits
* Cloudinary-backed media storage
* PostgreSQL persistence
* Docker isolation for GoLab
* Non-root container execution
* Dropped container capabilities
* Network-disabled execution environments
* CPU, memory, and PID limits

GoLab is specifically designed around the principle that **user-submitted code must be treated as untrusted input**.

---

## 🛠️ Tech Stack

### Frontend

* React
* Docusaurus
* JavaScript
* React Markdown
* Remark GFM
* Rehype Raw
* `@easyops-cn/docusaurus-search-local` for local docs and page search

### Backend

* Go
* Vercel Go HTTP functions
* PostgreSQL via Neon

### Infrastructure

* Docker
* AWS EC2
* Caddy
* systemd
* Linux

### Storage & Services

* PostgreSQL
* Cloudinary

### GoLab

* Go
* Docker
* Monaco Editor
* AWS EC2
* Caddy
* systemd

---

## 📁 Project Structure

A simplified view of the application:

```text
golangforall/
├── api/
│   ├── posts.go
│   └── upload.go
├── docs/
├── migrations/
│   ├── 001_create_posts.sql
│   └── 002_align_post_sections.sql
├── pkg/
│   └── db/
├── src/
│   ├── css/
│   ├── pages/
│   │   ├── index.js
│   │   ├── about.js
│   │   ├── admin.js
│   │   └── blog/
│   │       └── index.js
│   └── theme/
│       ├── NotFound/
│       └── SearchBar/
├── static/
│   └── img/
├── docusaurus.config.mjs
├── go.mod
├── package.json
├── sidebars.js
└── vercel.json
```

The exact structure may evolve as the platform grows.

---

## 🚀 Running Locally

The frontend requires Node.js 24 or later. Go 1.24 is required when working on
the API handlers.

Clone the repository:

```bash
git clone https://github.com/dhawalshankar/golang4all.git
cd golangforall
```

Install dependencies:

```bash
npm ci
```

Start the frontend development server:

```bash
npm run start
```

The site should then be available at:

```text
http://localhost:3000
```

Build and preview the production frontend with:

```bash
npm run build
npm run serve
```

### API environment

The Go API functions under `api/` are Vercel functions. The command
`npm run start` runs only the Docusaurus frontend and does not start these
API handlers.

#### Configure environment variables

Copy the example environment file to create a local environment file:

```bash
cp .env.example .env.local
```

On Windows PowerShell, use:

```powershell
Copy-Item .\.env.example .\.env.local
```

Add valid local values to `.env.local`:

```env
NEON_DATABASE_URL=
CLOUDINARY_CLOUD_NAME=
CLOUDINARY_API_KEY=
CLOUDINARY_API_SECRET=
ADMIN_AUTH_TOKEN=
SERPAPI_KEY=
```

`NEON_DATABASE_URL` is required to initialize the PostgreSQL connection.
Cloudinary variables are used for image uploads, and `ADMIN_AUTH_TOKEN`
protects administrative API operations. `SERPAPI_KEY` powers the cached
`/api/opportunities` endpoint for live Go jobs, hackathons, and conferences
across India; without it, `/opportunities` degrades gracefully and still shows
the curated open-source Go repositories.

The endpoint accepts optional `type` and `q` query parameters. `type` can be
`all`, `jobs`, `hackathons`, or `conferences` and defaults to `all` when empty.
`q` is trimmed, may be empty, and is limited to 100 UTF-8 bytes. Each parameter
may appear only once. Unknown parameters, malformed encoding, control characters
and query strings over 1024 bytes return HTTP 400. For example,
`/api/opportunities?type=jobs&q=backend`.

The variable names are also listed in `.env.example`.

Do **not** commit `.env.local`, credentials, tokens, or production secrets to
the repository.

#### Database migrations

For a fresh PostgreSQL database, apply `migrations/001_create_posts.sql` and
then `migrations/002_align_post_sections.sql` in that order. For an existing
database already initialized by `001`, apply only `002`. The second migration
replaces the original `posts_section_check` constraint in a transaction and
can be reapplied with the same result. Schedule the schema change appropriately
because PostgreSQL locks the table while replacing and validating the check.

The seven current admin/public section keys are `fundamentals`, `backend`,
`systems`, `projects`, `now`, `meetups`, and `announcements`. The database also
continues to accept the legacy keys `tutorials`, `india-tech`, `jobs`, and
`news` so existing posts retain their original data and remain editable at the
database level. They are not additional admin dropdown options; recategorizing
legacy posts into a current public section is a separate editorial decision,
not part of this migration.

To verify the migrations without accessing the application's database, use a
local Docker daemon with the PostgreSQL 16 Alpine image installed:

```bash
docker pull postgres:16-alpine
bash tests/verify_post_sections.sh
```

The test creates and removes its own PostgreSQL container without network
access, port mappings, or host directory mounts. It checks legacy row
preservation, inserts and updates with all current section keys, rejection of
unknown keys, and safely reapplying `002`. Do not run a migration test on your
live database.

#### Run the frontend and API together

Install the Vercel CLI globally if it is not already installed:

```bash
npm install -g vercel
```

After installing the project dependencies with `npm ci` and configuring
`.env.local`, start the Vercel development runtime from the repository root:

```bash
vercel dev --local
```

The local runtime serves the Docusaurus frontend and the Go functions under
`/api`. The frontend reaches these handlers using same-origin paths such as
`/api/posts` and `/api/upload`.

The `--local` option runs without linking the repository to a Vercel project.
Environment variables must therefore be provided locally in `.env.local`.

#### Test the public posts endpoint

With the Vercel development server running, make a read-only GET request:

```bash
curl -i http://localhost:3000/api/posts
```

On Windows PowerShell, use `curl.exe`:

```powershell
curl.exe -i http://localhost:3000/api/posts
```

A successful request returns HTTP 200 with a JSON array of published posts.

If the database connection is not configured or available, the endpoint may
return an HTTP 500 response with a database initialization error.

This smoke test only reads published posts. It does not create, update, or
delete data.

---

## 🤝 Contributing

GolangForAll is built around community contribution.

Start with the [contribution guide](CONTRIBUTING.md). Please also read the
[Code of Conduct](CODE_OF_CONDUCT.md); security concerns should follow
[SECURITY.md](SECURITY.md), not be posted publicly. For help finding the right
place to ask questions, see [SUPPORT.md](SUPPORT.md); project decision-making
is described in [GOVERNANCE.md](GOVERNANCE.md).

You can contribute by:

* Writing a technical article
* Sharing a Go project
* Improving documentation
* Hosting a meetup
* Giving a technical talk
* Fixing bugs
* Improving the platform
* Sharing useful Go resources

If you've built something interesting with Go, **we want to hear about it.**

---

## 🗺️ Roadmap

Some things we want to explore as the community grows:

* [ ] More Go learning paths
* [ ] More city-based meetups
* [ ] Community project showcases
* [ ] Contributor profiles
* [ ] Better content discovery
* [ ] GoLab challenge-based practice and contests
* [ ] Community-driven tutorials
* [ ] Open-source Go projects

---

## 🌍 Community

GolangForAll is more than the website.

It is a strong community of **100+ members**—with local chapters in **Delhi** and **Kanpur**—learning together, building together, and meeting each other.

**Learn. Build. Share. Meet.**

Join the community and help make Go accessible without the gatekeeping.

---

## 🚀 Production ecosystem

GolangForAll is deployed as a connected set of learning and execution
services. The documentation and community frontend is served through the
Docusaurus/React application, its Go content APIs use PostgreSQL/NeonDB and
Cloudinary, and GoLab is exposed at `https://golab.golangforall.in` with an
independent Go runner at `https://api.golangforall.in`.

GoLab runs on AWS EC2 behind Caddy and systemd, while the frontend is hosted on
Vercel. This separation gives the public learning platform a distinct
untrusted-code execution boundary: content APIs manage educational material,
whereas the Go runner owns compilation, Docker isolation, resource controls,
timeouts, output capture, and execution telemetry.

### Repository relationships

| Repository/service | Responsibility |
|---|---|
| GolangForAll | Community content, docs, articles, and announcements |
| GoLab | Go-first coding practice; currently a browser-based editor and isolated runner |

---

## ⚖️ Disclaimer

GolangForAll (`golangforall.in`) is an **independent, community-run initiative**.

It is not affiliated with, endorsed by, or connected to `golangforall.com` or any other similarly named platform, organization, or entity.

---

## 📜 License

Unless a file states otherwise, this repository is licensed under the MIT
License; see [LICENSE](LICENSE). Third-party dependencies and content remain
subject to their respective licenses.

---

<p align="center">
  <strong>GolangForAll 🇮🇳</strong><br>
  Go without the gatekeeping.
</p>