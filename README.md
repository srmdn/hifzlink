# HifzLink

HifzLink helps Quran memorizers review similar verses (*mutashabihat*) and
practice distinguishing their wording.

Browse or search related verses, compare their differences, try sample
continuation exercises, and save verses or pairs to personal collections.
The interface supports English and Indonesian, with Arabic text kept primary.

The Quran reader presents the Madinah Mushaf with page translations,
bookmarks, and verse marks. Opening a verse keeps its translation, recitation,
and similar verses within reach.

## Run locally

Requirements: Go and the datasets included in this repository.

```bash
go run ./cmd/server
```

Open [http://localhost:8080](http://localhost:8080). Google sign-in, verse
audio, and administrator access require optional configuration; see the
[local development guide](docs/LOCAL-DEVELOPMENT.md).

## Documentation

- [Local setup, configuration, and API](docs/LOCAL-DEVELOPMENT.md)
- [Contributing and checks](CONTRIBUTING.md)
- [Curation workflow](docs/CURATION.md)
- [Architecture](docs/ARCHITECTURE.md) · [Project scope](docs/PROJECT.md) · [Roadmap](docs/ROADMAP.md)
- [Git workflow](docs/GIT-WORKFLOW.md) · [Changelog](CHANGELOG.md)
- [Sources and attribution](NOTICE.md) · [License](LICENSE)

Quran text and curated relation data have separate provenance and validation
requirements. See [NOTICE](NOTICE.md) and [curation guidance](docs/CURATION.md)
before changing them.
