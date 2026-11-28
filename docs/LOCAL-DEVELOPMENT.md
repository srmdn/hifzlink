# Local development

Run from the repository root:

```bash
go run ./cmd/server
```

The server listens on `127.0.0.1:8080` by default. `PORT` changes the port.
It reads the bundled Quran, translation, and tafsir files and opens
`data/relations.db` for mutable data. Keep local databases and credentials out
of Git.

## Optional configuration

Copy `.env.example` to `.env` for local development and fill in only the
services you need. The application loads `.env` at startup.

- `HIFZLINK_ADMIN_USER` and `HIFZLINK_ADMIN_PASS`: separate admin login at
  `/admin/login`. Admin routes use an in-memory session and cookie.
- `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`, and `GOOGLE_REDIRECT_URI`:
  optional Google OAuth sign-in for personal collections. The redirect URI
  must match the callback registered with Google.
- `QF_CLIENT_ID`, `QF_CLIENT_SECRET`, `QF_AUTH_ENDPOINT`, and `QF_API_BASE`:
  optional Quran Foundation Content API access for verse audio. The example
  configuration contains pre-production endpoints.

Google OAuth tokens are used during sign-in and are not retained. Admin
sessions are separate from user sessions.

## Data and checks

```bash
go test ./...
go run ./scripts/validate
go run ./scripts/validate_translations
go build ./cmd/server
```

`go run ./scripts/validate_translations -report` reports translation coverage.
Import scripts and their source requirements are described in
[translations](TRANSLATIONS.md), [NOTICE](../NOTICE.md), and
[contributing](../CONTRIBUTING.md).

`go run ./scripts/seed_relations` **writes** seed relations into
`data/relations.db`, skipping existing pairs. Run it only when you intend to
change that local database. The seed is not a command to reconcile or delete
existing relations; see [curation](CURATION.md).

## API

Public reads:

- `GET /api/ayah/{surah}/{ayah}`
- `GET /api/ayah/{surah}/{ayah}/relations`
- `GET /api/surah/{surah}/relations`
- `GET /api/juz/{juz}/relations`

`POST /api/relations` requires a valid admin session. Sign in through the admin
login before sending a request with that session cookie. Admin curation and
relation management are described in [curation](CURATION.md).
