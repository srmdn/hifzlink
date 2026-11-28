# HifzLink (Quran Murojaah)

Simple Go web app to help memorizers review similar Quran verses (mutashabihat).

## Stack

- Go (`net/http`)
- SQLite (relations + user sessions)
- server-rendered HTML templates
- local JSON Quran dataset (`data/quran.json`)
- Google Sign-In for user accounts; Quran Foundation Content API for audio

## Run

```bash
go run ./cmd/server
```

Server listens on `http://localhost:8080`.

## Environment Variables

```bash
PORT=8080
HIFZLINK_ADMIN_USER=
HIFZLINK_ADMIN_PASS=
HIFZLINK_UMAMI_ID=           # optional Umami analytics site ID

# Google Sign-In (OAuth 2.0 Web client)
GOOGLE_CLIENT_ID=
GOOGLE_CLIENT_SECRET=
GOOGLE_REDIRECT_URI=http://localhost:8080/auth/callback

# Quran Foundation Content API (audio only)
QF_CLIENT_ID=
QF_CLIENT_SECRET=
QF_AUTH_ENDPOINT=https://oauth2.quran.foundation
QF_API_BASE=https://apis.quran.foundation
```

Copy `.env.example` and fill in the values.

## Authentication

Users sign in with Google OAuth. HifzLink stores the Google account identifier, verified email, display name, and a 30-day HifzLink session in SQLite; Google OAuth tokens are not retained. Set the OAuth callback URL in Google Cloud Console and `GOOGLE_REDIRECT_URI` to the same value. Admin access uses separate credentials and an in-memory session cookie.

The admin user overview shows account email/name, last sign-in, active session status, and collection/item totals. It does not show users' notes or saved verse content.

Admin access uses separate HTTP Basic Auth (env vars above). Admin routes are protected independently of user sessions.

## Features

- **Quran reader**: read Madinah Mushaf pages, select ayahs, and save a reading
  position locally in the browser, with a one- or two-page layout on desktop.
  Page images and verse regions are fetched
  from Quran.ws and require an internet connection. Bookmarks are device-local;
  they are not synchronized between accounts or devices. Verse recitation uses
  the optional Quran Foundation Content API when it is configured.

- **Mutashabihat connections**: browse and search similar verses, then compare any selected connections with word-level diff highlighting
- **Multi-verse compare**: keep one anchor ayah visible while reviewing several connected verses; translations stay collapsed until opened
- **Practice Mode**: on the compare page, blur one side and test your recall before revealing
- **Collections**: save ayahs and pairs into personal collections; mark items as mastered to track progress
- **Dashboard**: recent saved items, mastered badges, and personal collection activity
- **Audio**: play verse audio via the QF Content API on ayah pages
- **Tafsir**: collapsible Ibn Kathir (EN) and Kemenag RI (ID) tafsir on ayah pages
- **Surah/Juz metadata**: place of revelation, ayah count, and juz start verse shown on listing pages
- **Search**: by ayah ref, surah number, surah name, or category; filter pills; empty-state suggestions
- **Homepage**: try a verse continuation without an account, then explore editorial practice and featured pairs
- **Surah/Juz browsing**: filter all surahs or choose a juz, then browse curated similar verse pairs
- **Continuation practice**: `/practice` offers An-Naba and At-Takaathur sample passages, optional EN/ID translations, and self-rating

## Quran Dataset Workflow

Import full dataset from Tanzil into `data/quran.json`:

```bash
go run ./scripts/import
```

Validate dataset integrity:

```bash
go run ./scripts/validate
```

Validate translation key format and coverage:

```bash
go run ./scripts/validate_translations
go run ./scripts/validate_translations -report
```

Import English and Indonesian translations:

```bash
go run ./scripts/import_translations
```

This also generates Indonesian tafsir data at `data/tafsir/id.kemenag.json`.
It also generates English tafsir data at `data/tafsir/en.ibn-kathir.json`.

Seed starter relation pairs:

```bash
go run ./scripts/seed_relations
```

## API

- `GET /api/ayah/{surah}/{ayah}`
- `GET /api/ayah/{surah}/{ayah}/relations`
- `POST /api/relations`
- `GET /api/surah/{surah}/relations`
- `GET /api/juz/{juz}/relations`

## Admin UI

- `GET /admin/users` account activity and aggregate collection/item counts
- `GET /admin/relations` relation management page (add/list/edit/delete)
- `GET /admin/curation` private queue for automatic verse-pair suggestions
- relation categories (confusion-pattern taxonomy): `lafzi`, `addition_omission`, `word_swap`, `ending_variation`, `order_change`, `pronoun_shift`, `structural`, `other`
- category labels and usage hints are shown directly on the admin page
- invalid category values are normalized to `other`
- admin routes and `POST /api/relations` require the separate admin session
- set credentials via env:
  - `HIFZLINK_ADMIN_USER`
  - `HIFZLINK_ADMIN_PASS`

`data/curation_candidates.json` initializes a separate SQLite review queue.
Automatic category suggestions are provisional. Rejecting a candidate leaves
the public catalog unchanged; accepting it adds the selected category and note
as a reviewed relation. Word-level highlight suggestions are also provisional
and editable before acceptance; they point to words in the original Arabic text.
Candidate review decisions persist across restarts.

Published candidates are separated into **Auto-curated · needs review** and
**Manually reviewed** in the admin curation page. Both groups remain public.
Marking a pair as reviewed preserves its category, public note, and highlights;
the expandable editor can save corrections and mark it reviewed together.
Either action updates the admin-only internal note with the reviewer and UTC
timestamp while preserving the Codex origin. Relation edits and review toggles
also update this internal record in the same transaction. Public notes remain
separate from internal notes.

## Collections

- `GET /collections` list and create personal collections
- `GET /collections/{id}` view saved items in a collection
- save ayah from Ayah page and save pair from Compare page into a selected collection
- duplicate saves show a clear status message (`Already saved in this collection`)
- collection list/detail shows saved metadata (item type and timestamp)
- mark saved pairs as mastered from the Compare page; mastered items show a badge on the dashboard

Add relation example:

```bash
curl -X POST http://localhost:8080/api/relations \
  -H 'Content-Type: application/json' \
  -d '{"ayah1":"60:8","ayah2":"60:9","note":"mutashabihat"}'
```

## Open Source Docs

- [CONTRIBUTING.md](./CONTRIBUTING.md)
- [Git workflow](./docs/GIT-WORKFLOW.md)
- [CHANGELOG.md](./CHANGELOG.md)
- [LICENSE](./LICENSE)
- [NOTICE.md](./NOTICE.md)
- [docs/VERSIONING.md](./docs/VERSIONING.md)
- [docs/DESIGN.md](./docs/DESIGN.md)
- [docs/TRANSLATIONS.md](./docs/TRANSLATIONS.md)
- [docs/MUTASHABIHAT_STRATEGY.md](./docs/MUTASHABIHAT_STRATEGY.md)
- [docs/STATUS.md](./docs/STATUS.md)
- [docs/ROADMAP.md](./docs/ROADMAP.md)
- [docs/TRANSLATION_MIGRATION_2026-03-22.md](./docs/TRANSLATION_MIGRATION_2026-03-22.md)
- [docs/PROJECT.md](./docs/PROJECT.md)
- [docs/ARCHITECTURE.md](./docs/ARCHITECTURE.md)

## Project Structure

- `cmd/server/main.go` HTTP server, routes, and request handlers
- `internal/search` Quran dataset loader and ayah lookup
- `internal/db` SQLite storage for relations, users, sessions, and collections
- `internal/relations` relation service and ayah parser
- `web/templates` server-rendered pages
- `web/static` CSS
- `data/quran.json` local Quran dataset
- `data/relations.seed.json` 283 unique curated mutashabihat pairs across all juz
- `scripts/import` imports full Quran text + metadata from Tanzil
- `scripts/import_translations` imports `en` from Quran.com verse-route data (Clear Quran text shown on site), `id` from `rioastamal/quran-json`, and prepares Indonesian + English tafsir data
- `scripts/validate` validates dataset contract
- `scripts/validate_translations` validates translation key format and coverage against `data/quran.json`
- `scripts/seed_relations` seeds initial mutashabihat relation examples
