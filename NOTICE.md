# Notice

## Quran Text Attribution And Terms

This project uses Quran text data from the Tanzil Project.

Source:

- Tanzil Quran Text: https://tanzil.net/
- Text license page: https://tanzil.net/docs/Text_License
- Updates feed reference: https://tanzil.net/updates/

Attribution details (as published by Tanzil):

- Copyright holder: Tanzil Project
- License family: Creative Commons Attribution 3.0
- Distribution rule: verbatim copying/distribution is allowed
- Integrity rule: changing Quran text content is not allowed
- Usage rule: applications must clearly indicate Tanzil as source and link to `tanzil.net`
- Notice rule: this attribution notice must be preserved in copies/derived files containing substantial Quran text

Repository policy derived from the above:

- `data/quran.json` must preserve source Quran text without content edits
- contributors must retain this notice when updating or redistributing dataset files
- dataset update PRs should confirm source and date/version used

## Mushaf pages and verse regions

The Quran reader loads the Hafs Madinah Mushaf page artwork and corresponding
verse hit regions from Quran.ws, version 1.1.1. The page artwork is derived from
the King Fahd Glorious Quran Printing Complex edition. The source project
separately documents the publisher's artwork terms and the license for its
verse-region metadata:

- https://github.com/quran-ws/quran-svg/blob/main/NOTICE.md
- https://quran.ws/docs/reference/quran-svg/

The reader's trial pencil mode also loads word and verse-marker geometry from
Quran SVG Elements v2.0.0. Quran.ws licenses its decomposition and indexes
under CC BY 4.0, with a waiver for use inside a product; the KFGQPC artwork
retains its own terms. See the versioned source and its license:

- https://github.com/quran-ws/quran-svg-elements/tree/v2.0.0
- https://github.com/quran-ws/quran-svg-elements/blob/v2.0.0/LICENSE

The surah-to-start-page index is derived from `quran-ws/quran-svg` revision
`b91d39e`, `mushafs/hafs/kfqc/json/surah.json`; the reader uses it only for
navigation within the same Hafs Madinah edition.

## Translation Attribution And Terms

This project also bundles translations downloaded from:

- English (`en`): Quran.com verse-route Next data payload (default English translation currently shown as Dr. Mustafa Khattab, The Clear Quran)
- Quran.com website: https://quran.com
- Quran Foundation API docs: https://api-docs.quran.com

Indonesian translation and tafsir data is imported from:

- Repository: https://github.com/rioastamal/quran-json
- Source basis noted by repository author: https://quran.kemenag.go.id
- License (repository): MIT

Word-by-word translations shown in the reader word card come from the Quran
Foundation Content API at request time (English and Indonesian word fields):

- endpoint pattern: `/content/api/v4/verses/by_key/{key}?words=true&word_fields=text_uthmani&language={en|id}`
- source: Quran Foundation / Quran.com, used with attribution in the word card
- word meanings are cached in process memory; they are not bundled as a dataset

English tafsir data is imported from Quran Foundation API endpoint:

- endpoint pattern: `https://api.quran.com/api/v4/tafsirs/{id}/by_chapter/{chapter}`
- current resource id: `169` (Ibn Kathir (Abridged))

## Project Code License

Project source code is licensed under the MIT License (see `LICENSE`).
