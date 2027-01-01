# Contributing to GolangForAll

Thanks for your interest in helping make Go more accessible. Contributions of
all sizes are welcome, including documentation fixes, community articles,
frontend improvements, bug reports, and Go API changes.

For general help, use [SUPPORT.md](SUPPORT.md). For how project proposals and
maintainer decisions work, see [GOVERNANCE.md](GOVERNANCE.md).

## Find a place to help

- Browse the existing GitHub issues before starting work so efforts do not
  overlap.
- For a new bug, use the bug report template and include steps to reproduce,
  expected and actual behavior, and relevant environment details.
- For a larger feature or a change to public API behavior, open an issue first
  to discuss the approach.
- Documentation and accessibility improvements are valuable contributions too.

## Set up the project

The frontend requires Node.js 24 or later. Go 1.24 is required for API changes.

Verify your installed versions:

```bash
node --version
npm --version
go version
```

```bash
git clone https://github.com/DhawalShankar/golang4all.git
cd golang4all
npm ci
npm run start
```

The Docusaurus site is available at `http://localhost:3000`.

### Windows setup notes

The commands above and the check commands below (`npm ci`, `npm run start`,
`npm run build`, `npm run test:smoke`, and `go test ./...`) work in PowerShell,
Command Prompt (`cmd.exe`), and Git Bash.

- **PowerShell execution policy**: If PowerShell blocks `npm` or `npx` with a
  message about `npm.ps1` or running scripts being disabled, use `npm.cmd` and
  `npx.cmd` instead (or run the commands in Command Prompt or Git Bash). You
  can also allow local scripts for your user profile with:

  ```powershell
  Set-ExecutionPolicy -Scope CurrentUser RemoteSigned
  ```

- **Paths**: Forward slashes (for example `api/posts.go`) work in Git, Go,
  Node.js, and PowerShell. In Command Prompt, use backslashes for local file
  paths (for example `api\posts.go`).
- **Bash-only scripts**: `tests/verify_post_sections.sh` requires Bash and
  Docker; on Windows, run it from Git Bash or WSL.
- **Testing API endpoints in PowerShell**: Use `curl.exe` instead of `curl`
  (see the README for the local `/api/posts` smoke check).
- **Restart your terminal** after installing Node.js or Go so `node`, `npm`,
  and `go` are available on `PATH`.

The Go handlers in `api/` are Vercel functions; `npm run start` does not run
them. Blog data, navbar blog search results, and image uploads need a
Vercel-compatible runtime or a deployed API. The live opportunities feed also
uses a Go API handler.

### API environment variables

Use the names in [`.env.example`](.env.example) to configure `.env.local` for a
local Vercel-compatible runtime, or the server-side environment in Vercel for
an API deployment. None of these variables is needed for the static frontend
build or the mocked browser smoke tests.

Copy the template file to `.env.local`:

- **macOS / Linux / Git Bash**:

  ```bash
  cp .env.example .env.local
  ```

- **Windows PowerShell**:

  ```powershell
  Copy-Item .\.env.example .\.env.local
  ```

- **Windows Command Prompt**:

  ```cmd
  copy .env.example .env.local
  ```

| Variable | Required for | Purpose and behavior if missing |
| --- | --- | --- |
| `NEON_DATABASE_URL` | Reading or writing blog posts | PostgreSQL connection string for the shared Neon connection pool; `/api/posts` returns HTTP 500 if database initialization fails. |
| `ADMIN_AUTH_TOKEN` | Creating, editing or deleting posts, and uploading images | Server-side admin token; enter the matching token in the admin page when working against your configured API. Admin requests use the `X-Admin-Auth` header. With the token unset, authorization cannot succeed. |
| `CLOUDINARY_CLOUD_NAME` | Image uploads only | Identifies the Cloudinary cloud to which images are uploaded. |
| `CLOUDINARY_API_KEY` | Image uploads only | Identifies the Cloudinary API credentials. |
| `CLOUDINARY_API_SECRET` | Image uploads only | Authenticates the upload to Cloudinary. |
| `SERPAPI_KEY` | Live opportunities feed only | Enables the cached jobs, hackathons and conferences feed at `/api/opportunities`. Without it, that API returns HTTP 503 with `configured: false`; the curated open-source repository list remains available. |

All three Cloudinary settings must be present for uploads to work; an otherwise
valid authorized upload returns HTTP 503 if any is missing. They are not needed
for normal blog reads/writes. The database and admin token do not enable the
opportunities feed; its key is separate.

Keep runtime values on the server: do not embed them in frontend source,
commit `.env.local`, share credentials or tokens, or use production data in
contribution tests. For the admin token, use the admin page's password field
rather than adding it to source code.

## Run checks

Run the frontend production build for frontend or documentation changes:

```bash
npm run build
```

After the production build, run the browser smoke checks with mocked API endpoints:

```bash
npx playwright install chromium
npm run test:smoke
```

The suite starts the locally built site and checks the home, about, blog, and admin
routes, and covers creating, editing and deleting posts in the admin console. It
mocks post and image-upload API responses; no Vercel, database, Cloudinary,
or real admin credentials are required. CI installs the browser dependencies and
runs this suite after the existing frontend build. The Go handler tests remain
separate.

Run Go checks for API or database changes:

```bash
go test ./...
```

Packages without test files (such as `pkg/db`) may report `[no test files]`;
the command still checks that they compile. All check commands above work on
macOS/Linux as well as Windows PowerShell, Command Prompt, and Git Bash. If a
change affects both parts, run both checks.

## Make a change

1. Create a focused branch, for example `fix/navbar-search` or
   `docs/contribution-guide`.
2. Keep the change scoped to one problem and follow the existing patterns and
   formatting.
3. Add or update documentation when behavior or setup changes.
4. For UI changes, check keyboard access, responsive layouts, and both light and
   dark themes where applicable.
5. Do not include generated output, unrelated formatting changes, secrets, or
   personal data.

For articles, images, and other content, contribute work you created or have
permission to share. Credit external material and follow its license.

By submitting a contribution, you agree that it may be distributed under this
repository's [MIT License](LICENSE). Identify any part of your contribution
that is not yours to license.

## Open a pull request

- Use the pull request template and explain the problem and the solution.
- Link the related issue when there is one.
- List the checks you ran and their results. If a check could not be run, say
  why.
- Include screenshots or a short recording for visible UI changes.
- Keep the pull request focused and be open to review feedback.

## Social Winter of Code (SWoC)

If you are contributing under Social Winter of Code (SWoC), please:

- Pick an issue labeled `SWoC27` and comment on it before starting work.
- **Explicitly mention that you are contributing under SWoC** in your issue and
  pull request comments (for example, `Contributing under SWoC27`), so
  maintainers can apply the `SWoC27` label and track your contribution properly.
- Follow the same setup, testing, and pull request guidelines as all other
  contributions.

## Community expectations

Please follow the [Code of Conduct](CODE_OF_CONDUCT.md). Report potential
security vulnerabilities through [SECURITY.md](SECURITY.md), not a public issue.
