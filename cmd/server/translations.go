package main

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// maxTranslationRefs bounds one page-translation request. A Madinah spread has
// far fewer verses than this, so the limit only protects the handler.
const maxTranslationRefs = 100

var translationRefPattern = regexp.MustCompile(`^[1-9]\d{0,2}:[1-9]\d{0,2}$`)

type pageTranslation struct {
	Verse       string `json:"verse"`
	Surah       int    `json:"surah"`
	Ayah        int    `json:"ayah"`
	SurahName   string `json:"surah_name"`
	Translation string `json:"translation"`
}

// handleAPITranslations returns bundled translations for the verses on a
// reader page. The reader already knows the page verses from the mushaf
// geometry, so it sends those references instead of a page number.
func (s *server) handleAPITranslations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	raw := strings.TrimSpace(r.URL.Query().Get("refs"))
	if raw == "" {
		http.Error(w, "refs required", http.StatusBadRequest)
		return
	}
	refs := strings.Split(raw, ",")
	if len(refs) > maxTranslationRefs {
		http.Error(w, "too many refs", http.StatusBadRequest)
		return
	}

	lang := pageLang(r)
	seen := make(map[string]bool, len(refs))
	verses := make([]pageTranslation, 0, len(refs))
	for _, rawRef := range refs {
		ref := strings.TrimSpace(rawRef)
		if !translationRefPattern.MatchString(ref) {
			http.Error(w, "invalid ref", http.StatusBadRequest)
			return
		}
		if seen[ref] {
			continue
		}
		seen[ref] = true

		parts := strings.SplitN(ref, ":", 2)
		surah, _ := strconv.Atoi(parts[0])
		ayah, _ := strconv.Atoi(parts[1])
		a, ok := s.quran.Get(surah, ayah)
		if !ok {
			http.Error(w, "invalid ref", http.StatusBadRequest)
			return
		}
		verses = append(verses, pageTranslation{
			Verse:       ref,
			Surah:       a.Surah,
			Ayah:        a.Ayah,
			SurahName:   a.SurahName,
			Translation: s.translationFor(lang, surah, ayah),
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{"lang": lang, "verses": verses})
}
