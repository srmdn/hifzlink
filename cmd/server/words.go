package main

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// handleAPIWords returns word-by-word translations for one verse. The content
// comes from the Quran Foundation Content API and is cached per verse and
// language for the lifetime of the process.
func (s *server) handleAPIWords(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/words/"), "/")
	if len(parts) != 2 {
		http.NotFound(w, r)
		return
	}
	surah, e1 := strconv.Atoi(parts[0])
	ayah, e2 := strconv.Atoi(parts[1])
	if e1 != nil || e2 != nil || surah < 1 || surah > 114 {
		http.NotFound(w, r)
		return
	}
	if _, ok := s.quran.Get(surah, ayah); !ok {
		http.NotFound(w, r)
		return
	}
	if s.qf == nil {
		http.Error(w, "word meanings unavailable", http.StatusServiceUnavailable)
		return
	}
	lang := pageLang(r)
	if lang == "ar" {
		lang = "en"
	}
	words, err := s.qf.FetchWords(fmt.Sprintf("%d:%d", surah, ayah), lang)
	if err != nil {
		internalError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=86400")
	writeJSON(w, http.StatusOK, map[string]any{"words": words, "language": lang})
}
