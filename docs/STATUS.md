# Project status

Last reviewed: November 28, 2026

The `main` source supports browsing and searching similar verses, comparing
one or several connections, sample continuation practice, Google sign-in,
personal collections, and administrator curation. Quran text, translations,
and tafsir are loaded from local datasets; Quran Foundation is an optional
verse-audio provider.

The application seed contains curated mutashabihat pairs. The separate
`quran-mutashabihat` repository also tracks pending and dropped entries. Only
curated pairs belong in the application seed. See the
[curation workflow](CURATION.md) for current categories and review rules.

Quran reader development and continued curation are active directions; see the
[roadmap](ROADMAP.md). Work on feature branches is not necessarily in `main`.
Deployed revisions and runtime configuration are managed separately from this
source; this document does not assert the state of a running deployment.

Feature branches target `staging`; verified changes are promoted to `main`
through pull requests. See the [Git workflow](GIT-WORKFLOW.md).

For local setup and verification, see [local development](LOCAL-DEVELOPMENT.md)
and [contributing](../CONTRIBUTING.md). Dataset sources and attribution are
listed in [NOTICE](../NOTICE.md).
