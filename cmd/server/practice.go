package main

import (
	"encoding/json"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"unicode"

	"github.com/srmdn/hifzlink/internal/db"
	"github.com/srmdn/hifzlink/internal/relations"
	"github.com/srmdn/hifzlink/internal/search"
)

type quizScope struct{ surah, juz int }

func parseQuizScope(value string) (quizScope, bool) {
	if value == "" || value == "all" {
		return quizScope{}, true
	}
	kind, raw, _ := strings.Cut(value, "-")
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || strconv.Itoa(n) != raw {
		return quizScope{}, false
	}
	switch kind {
	case "surah":
		return quizScope{surah: n}, n <= 114
	case "juz":
		return quizScope{juz: n}, n <= 30
	}
	return quizScope{}, false
}

func (q quizScope) includes(a search.Ayah) bool {
	return (q.surah == 0 || a.Surah == q.surah) && (q.juz == 0 || a.Juz == q.juz)
}

// Compare letters only to reject choices differing solely in marks or spacing.
// Display always uses TextAR verbatim.
func quizLetters(text string) string {
	return strings.Map(func(r rune) rune {
		if r != 'ـ' && unicode.IsLetter(r) && unicode.Is(unicode.Arabic, r) {
			return r
		}
		return -1
	}, text)
}

// The first verse is the prompt for self-assessed recall.
func (s *server) practicePairs(rows []db.Relation, scope quizScope, lang string) []featuredPairView {
	var bank []featuredPairView
	seen := make(map[[2]string]bool)
	for _, row := range rows {
		a, okA := s.quran.Get(row.Ayah1Surah, row.Ayah1Ayah)
		b, okB := s.quran.Get(row.Ayah2Surah, row.Ayah2Ayah)
		if !okA || !okB || (!scope.includes(a) && !scope.includes(b)) {
			continue
		}
		if a.Surah > b.Surah || (a.Surah == b.Surah && a.Ayah > b.Ayah) {
			a, b = b, a
		}
		left, right := relations.FormatAyahRef(a.Surah, a.Ayah), relations.FormatAyahRef(b.Surah, b.Ayah)
		key := [2]string{left, right}
		if left == right || seen[key] {
			continue
		}
		seen[key] = true
		x, y := quizLetters(a.TextAR), quizLetters(b.TextAR)
		if x == "" || y == "" || x == y {
			continue
		}
		url := withLang("/compare?ayah1="+left+"&ayah2="+right, lang)
		if !scope.includes(a) || (scope.includes(b) && rand.IntN(2) == 1) {
			a, b = b, a
			left, right = right, left
		}
		bank = append(bank, featuredPairView{Ref1: left, Ref2: right, Ayah1: a, Ayah2: b, URL: url})
	}
	rand.Shuffle(len(bank), func(i, j int) { bank[i], bank[j] = bank[j], bank[i] })
	return bank
}

func (s *server) handlePracticeDifferences(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s1, a1, err1 := relations.ParseAyahRef(r.URL.Query().Get("ayah1"))
	s2, a2, err2 := relations.ParseAyahRef(r.URL.Query().Get("ayah2"))
	v1, ok1 := s.quran.Get(s1, a1)
	v2, ok2 := s.quran.Get(s2, a2)
	if err1 != nil || err2 != nil || !ok1 || !ok2 {
		http.Error(w, "invalid verse reference", http.StatusBadRequest)
		return
	}
	i1, i2 := suggestedHighlightIndices(v1.TextAR, v2.TextAR)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(HighlightData{Ayah1: i1, Ayah2: i2})
}
