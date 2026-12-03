# Changelog

All notable changes to this project will be documented in this file.

The format is inspired by Keep a Changelog.

## [Unreleased]

### Added

- Recorded four curated pairs accepted through the admin queue in the seed:
  2:49–14:6, 2:62–2:262, 2:62–2:277, and 2:63–7:171, keeping the production
  categories and blank notes.
- Added `scripts/validate_seed`, which checks every seed reference against the
  Quran dataset, enforces canonical pair order, and rejects duplicates. CI runs
  it with the other validators.

### Changed

- Homepage editorial examples now compare verses from different juz: 15:1/27:1
  in the hero, 12:22–23 against 28:14 in the continuation challenge, and
  2:58–59 against 7:161–162 in the featured pair. The practice setup offers the
  Al-Baqarah and Yusuf passages; the previous An-Naba and At-Takaathur links
  still resolve.

### Fixed

- Restored canonical pair order for five seed entries that stored the later
  verse first. The relations themselves are unchanged.

## [0.5.0] - 2026-12-02

### Added

- The reader can now offer to continue recitation from the last ayah after a
  reload. The played queue and position are stored in the browser, and the offer
  appears as a small bar above the page; it never starts playing on its own,
  only after the reader taps Continue. Finishing a queue or dismissing the offer
  clears the stored position.
- Recitation can now play a whole surah, a whole juz, or the entire Quran in
  order from the reader tools, using the same playback engine and bottom player.
  The reader builds those queues from the bundled dataset, including the juz
  boundaries, and asks for confirmation before streaming the whole Quran.
- Recitation now keeps playing after the verse popup closes. One persistent
  audio element chains ayah to ayah as each one ends, preloads the next URL
  while the current ayah plays, and exposes lock-screen controls and metadata
  through the Media Session API. A compact player bar shows the reciter and
  ayah with a Stop button. The imitation pause now plays a silent media gap
  instead of relying on a timer, so background playback keeps its timing.
- Added a share action to the reader verse popup. It opens the system share
  sheet where available and otherwise copies a link to the public verse page,
  which already carries the translation and similar-verse links.
- Added a full-screen reading mode for phones, on by default. The mushaf page
  fills the viewport, a persistent bottom bar keeps page navigation, page
  context, and the reader tools within reach, and tapping the paper shows the
  top controls for a few seconds. The reader menu gains a Full screen toggle,
  which is stored per browser, and a Home link. The Quran text, verse geometry,
  marks, bookmarks, and translations are unchanged.
- Added full-page translations below the Quran reader mushaf. The panel lists
  every verse on the visible page in the page language (English or Indonesian)
  with its bundled translation, and a Display toggle in the reader tools shows
  or hides it. The Arabic mushaf text is unchanged.
- Added word-by-word meanings in the Quran reader: one tap shows the meaning
  above a word, while a double tap or press-and-hold opens the word card with
  the meaning and its line colour choices. Meanings come from the Quran
  Foundation Content API and are shown when that integration is configured.
- Added marks to the Quran reader that follow the reference interaction: the
  verse popup marks the whole verse as an underline or a coloured highlight
  in one of three colours (pencil grey, deep red, or blue),
  holding a word opens its card with the same underline or highlight choice
  plus a colour, and tapping anything else still opens the verse popup. There is no separate pencil mode.
  Guest marks are saved in the browser, and signed-in marks are added to the
  account once per browser; marks are never removed by that import. Tiny
  per-account local caches keep unsent marks and retry them after a failed
  connection, and every mark keeps its style and colour.
- Added juz and page details to the reader verse popup, plus recitation
  controls for 3x, 5x, 10x, or endless repeats, an ayah range, an optional
  pause to imitate, and a highlight on the verse being played.
- Added a reader menu for page and verse bookmarks and the last reading position,
  with browser storage for guests and account synchronization after sign-in.
  Bookmarks and reading position that fail to reach the account stay on the
  device and are retried when the connection returns.

### Changed

- Removed optional Umami analytics integration and updated the privacy policy.
- Refreshed public documentation and simplified the README.
- Focused the Quran reader on a single toolbar with a Home link, removed its
  side columns, and kept similar verses in the verse actions. Removed the
  surah index, continue reading, and page bookmark controls from the toolbar.

- Refreshed the homepage and added the Quran reader to navigation, alongside
  a simplified HifzLink brand mark, and aligned public and account page styles.

- Corrected sign-in labels to identify Google in the mobile menu and compare page.
- Added the curated 2:77 and 2:78 relation to the seed.

- Displayed the saved similarity label and a reader-facing explanation on the
  two-verse compare page, with clearer Indonesian and English reading guidance.
- Narrowed automatic Lafzi classification to complete-verse similarity and added
  shared-opening, shared-phrase, and shared-ending labels with bilingual guides.
  The admin queue shows the active saved category and whole-verse coverage.
- Unified automatic difference highlights across the admin and compare pages:
  stop signs are ignored while meaningful vocalization differences are retained.
  Curation refinement uses an explicit local plan and preserves human decisions.

- Added a live catalog pair count to the homepage and a bilingual methodology
  page describing the pair definition, labels, sources, review boundary, and
  catalog limitations.
- Redesigned the signed-in dashboard around a clear resume action, recent saved
  items, and compact collection management, with Indonesian and English copy.
- Routed all pages through one shared footer component while preserving the
  learning and account-page variants; page titles continue to come from each
  page's title data.
- Clarified the footer's free-to-use message and separated it from the source
  code link in Indonesian and English.
- Added page sharing to public browse pages and refreshed the social preview
  card and page metadata in Indonesian and English.
- Replaced the generic book favicon with an interlocking link mark in
  HifzLink's green and gold palette.

### Added

- Added a Madinah Mushaf reader with selectable verses, page navigation,
  swipe gestures, an optional two-page layout, a device-local reading bookmark,
  and a shortcut to save an
  ayah to an existing collection. Added surah navigation and optional
  Quran Foundation verse recitation.

- Added a manually assigned category for changes in verb form across adjacent verses.

- Separated published automatic curation from manually reviewed pairs in the
  admin dashboard. Review actions and edits update the private reviewer note
  and timestamp while retaining automatic provenance.
- Added a private admin queue for automatically detected verse-pair candidates.
  Candidates remain separate from the public catalog until an administrator
  accepts them; acceptance saves the reviewed category and note as a relation.
- Added provisional word-level highlight suggestions to the curation queue.
  Administrators can adjust or clear them before acceptance; saved indices
  reference the unchanged Arabic verse text.

### Fixed

- A blocked `play()` call now asks for a tap instead of silently stalling. When
  the browser refuses to start recitation without a gesture, the reader shows
  `Tap anywhere to keep listening` and starts the same ayah on the next pointer
  or key press. The player status is also announced to screen readers.
- Fixed recitation for ayahs the Content API did not return. The reader and the
  ayah page now build the published Alafasy file URL directly instead of asking
  the Content API for it, so playback no longer fails with "recitation is
  unavailable" for those verses and starts without a per-verse lookup. A failed
  audio file now reports an error instead of leaving the player waiting.
- Corrected the reader recitation label. The audio stream is Mishary Rashid
  Alafasy from Quran Foundation; the player no longer calls it Abdul Basit
  Murattal. That fix put the recitation ID and the displayed name in one
  server-side constant pair, with a test that fails when they diverge; the URL
  fix above later replaced the ID lookup with the published path and name.

## [0.4.0] - 2026-10-13

### Added

- Google Sign-In for user accounts and an admin overview of account activity
  and aggregate collection usage.

- Multi-verse comparison from an ayah's connected verses, with pair-specific
  wording highlights and collapsed translations on compare pages

- Account-free sample verse continuation practice with optional English/Indonesian
  translations and self-rating.

- GitHub Actions CI for tests, dataset validation, translation validation, and
  the server build on `staging` and `main` changes

### Changed

- Replaced the search-first homepage with an interactive continuation example,
  editorial weekly practice, and featured similar pairs.
- Restyled Search, Surah, and Juz browsing pages to share the homepage layout,
  colors, and navigation.
- Redesigned verse comparison with a recall mode, pair sharing, pair-specific
  canonical links, and refreshed social preview metadata.
- Restyled ayah details to match the learning pages, with localized verse
  sharing, reading metadata, translation, tafsir, audio, and related verses.
- Aligned the Privacy and Terms pages with the shared learning navigation,
  footer, and responsive dark green styling.
- Updated Privacy and Terms for Google sign-in, admin account visibility,
  collection retention, and data-deletion contact details.
- Removed Quran Foundation user OAuth and bookmark synchronization; Quran
  Foundation remains an optional audio/content provider.
- Clear legacy Quran Foundation OAuth tokens during the session migration.
- Restored the homepage's first-person “Why I built this” section in English and
  Indonesian.
- Improved keyboard and screen-reader behavior in the mobile menu and recall
  mode, and added a branded, localized 404 page.
- Unified shared UI colors around a dark green palette.

- Defined the pull-request `feature -> staging -> main` workflow and archived
  the legacy `production` source after the VPS migration
- Recorded the verified production VPS migration from `production` to `main`.
- Enabled GitHub branch protection for `main` and `staging` and moved the local
  release worktree to `main`.

## [0.2.3] - 2026-04-18 — QF integration, practice tools, surah index redesign

### Added

- QF OAuth2 login flow with sessions; login/logout UI in topbar and dashboard
- QF Content API: verse audio playback on compare page
- QF User Bookmarks API: saved pairs from Quran.com shown on dashboard with richer display
- Practice Mode on compare page: hide one verse and reveal on demand
- Dashboard review prompt for saved pairs
- Surah/juz metadata display on index and detail pages
- SVG empty state icons on all no-content pages
- Mark as mastered on saved pairs
- Stats strip on homepage: total pair count, 114 surahs, 6236 ayahs
- Surah index badge: relation count shown per surah row
- Admin state indicator in topbar and mobile nav
- Proper admin login page
- Dedicated edit page for relations with live diff preview
- Search filter on admin relations list
- `updated_at` timestamp on compare page
- robots.txt, sitemap.xml, llms.txt; improved meta tags for SEO

### Changed

- Surah index: removed sidebar, filter moved above list, full-width single-column layout
- Surah index: filter input is now full-width with stats shown below
- Surah CSS extracted into dedicated `surah-index.css` and `surah-detail.css` files
- Surah detail: prev/next surah navigation
- Landing page redesigned with pair count, SVG icons, scroll cue, and browse CTA
- Mobile drawer restructured; account section pinned to bottom
- Hamburger moved to right side of topbar; mobile padding added
- QF bookmark items redesigned to distinguish two link destinations (Quran.com vs internal)
- Tafsir section auto-expands on load
- Collections scoped per user

### Fixed

- Surah index filter: rows were not hiding due to CSS specificity (`display: grid` overriding `[hidden]`); fixed via `style.display`
- Mobile menu account section cut off on short viewports
- Sticky footer and juz 8-column grid layout
- Footer links and Tanzil attribution removed
- QF OAuth2: nonce param, user scope, error logging
- QF bookmark API: correct scope, mushafId, and pagination params
- Timestamps displayed in WIB (UTC+7) with offset label
- Dark floating dropdown; topbar auth links hidden at tablet/mobile breakpoints
- Admin session cookie path set to `/` so topbar reflects admin state on all pages
- Login button hidden when admin session is active
- Logout uses POST; token exchange uses Basic Auth
- Cache-Control header added to robots.txt

### Security

- Session expiry added
- CSRF tokens on all state-changing forms
- Request body size limits
- Rate limiter memory pruning
- Force re-authentication on every login (`prompt=login`)

### Data

- Seed expanded to 150+ curated pairs covering Juz 28-30, Al-Rahman, Al-Mursalat

## [0.2.2] - 2026-03-24 — Tafsir display

### Added

- collapsible tafsir section on ayah pages — shown for `lang=en` (Ibn Kathir) and `lang=id` (Kemenag RI)
- `LoadTranslationFiles` in `internal/search` for loading stores from arbitrary lang→filepath mappings
- `tafsirFor` server helper: en tafsir rendered as trusted HTML, id tafsir converted from plain text to paragraph HTML

### Fixed

- `handlers_test.go`: missing `adminLimiter` in test server helper (caused nil panic on admin endpoint tests)
- `handlers_test.go`: stale redirect assertion for collection create (now goes to `/dashboard`)

## [0.2.1] - 2026-03-24 — Milestone 3 + open source maturity

### Added

- `docs/CURATION.md`: contributor workflow for adding and verifying mutashabihat pairs, including format reference, category guide, verification checklist, and common mistakes
- expanded `data/relations.seed.json` from 9 to 67 curated mutashabihat pairs covering surahs 2 through 114 across all confusion-pattern categories
- GitHub issue templates: bug report, feature request, data report (`.github/ISSUE_TEMPLATE/`)
- homepage screenshot in `docs/screenshots/homepage.webp`, referenced in README
- Mermaid architecture diagram and request flow sequence diagram in `docs/ARCHITECTURE.md`

## [0.2.0] - 2026-03-24 — Milestone 2 complete

### Added

- server-rendered admin relation management page at `/admin/relations` with add/list/edit/delete flow and word picker for diff highlights
- server-rendered collections (`/collections`, `/collections/{id}`) with create/save/remove flows
- dashboard (`/dashboard`) with quick resume links, recent collections, and recent saved items
- search page at `/search` supporting ayah ref, surah number, surah name, and category filter
- `SurahByName` lookup in `internal/search` for case-insensitive prefix match on surah names
- hero section: full viewport height (`min-height: 100dvh`) with flex vertical centering; buttons centered, equal-width, column-stacked on all breakpoints
- admin auth: server now auto-loads `.env` from project root at startup so `HIFZLINK_ADMIN_USER`/`HIFZLINK_ADMIN_PASS` work without shell export

### Changed

- compare page: related pairs section replaces sequential prev/next navigation
- relation category taxonomy revised to confusion-pattern only (`lafzi`, `addition_omission`, `word_swap`, `ending_variation`, `order_change`, `pronoun_shift`, `other`); old thematic values migrated to `other` on first startup
- `style.css` split into `base.css`, `topbar.css`, `components.css`, `admin.css`, `pages.css`
- landing page redesigned as SaaS-style public page with hero, story section, diff example (60:8 ↔ 60:9), features grid, how-it-works steps, and browse CTA
- topbar: removed Dashboard link until auth is implemented; Search links to `/search` page
- responsive button system (`.btn`, `.btn-sm`, `.btn-outline`, `.btn-danger`) replacing ad-hoc classes; all templates updated
- full mobile layout pass: hero centering, search row stacking, diff example collapse, consistent top spacing across all pages
- landing page styling audit: section labels/titles centered, story body centered, blockquote constrained, diff caption spaced
- `main { padding-top }` fix: `.container { padding: 0 1rem }` shorthand was overriding vertical spacing via class specificity; switched to explicit `padding-left`/`padding-right`
- em dashes removed from all visitor-facing templates; replaced with natural sentence structure (periods, commas, conjunctions, colons)

## [0.1.1] - 2026-03-22 — Milestone 1 complete

### Added

- unit tests for `internal/search` (Store, TranslationStore) and `internal/relations` (ParseAyahRef, Service)
- handler tests for all API endpoints (`/api/ayah/`, `/api/relations`, `/api/surah/`, `/api/juz/`) covering `lang` modes, error paths, and duplicate handling
- `docs/` folder; moved `PROJECT.md`, `ARCHITECTURE.md`, `STATUS.md`, `ROADMAP.md`, `DESIGN.md`, `TRANSLATIONS.md`, `VERSIONING.md` into it
- open source governance docs (`CONTRIBUTING.md`, `VERSIONING.md`, `NOTICE.md`, `LICENSE`)
- full dataset pipeline scripts: `scripts/import`, `scripts/validate`, `scripts/seed_relations`
- `scripts/validate_translations` command for translation key-format validation and optional coverage reporting (`-report`)
- friendly not-found page for invalid or missing ayah references
- footer on all pages with Tanzil attribution
- tafsir-ready import output at `data/tafsir/id.kemenag.json` and `data/tafsir/en.ibn-kathir.json`

### Changed

- shared `head`, `topbar`, and `footer` extracted into `_partials.html`; eliminates duplication across all page templates
- `scripts/import_translations` now imports Indonesian from `rioastamal/quran-json` and English from Quran.com default verse-route translation
- frontend responsive refinement: mobile topbar uses compact branding, `AR/EN/ID` language toggle, collapsible menu drawer
- add `lang="ar"` attribute to Arabic text elements for screen reader accuracy
- invalid search input redirects back with an inline error message and pre-filled input
- surah and juz pair lists: Compare button added per pair for direct navigation
- compare page: back link points to ayah1 instead of generic Home
- updated all internal cross-references and `README.md` links to reflect new `docs/` paths

## [0.1.0] - 2026-03-15

### Added

- initial MVP server with ayah lookup, relations API, and server-rendered pages
- surah name support in dataset, API, and UI
