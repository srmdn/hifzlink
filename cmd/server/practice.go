package main

import (
	"math/rand/v2"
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

// The first verse is the prompt. The browser shuffles answer positions independently.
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
	var session []featuredPairView
	for _, pair := range bank {
		if assignPrompt(&session, pair, scope, map[string]bool{}) && len(session) == 5 {
			break
		}
	}
	return session
}

// If a reference is taken, try moving its question to the opposite side.
// This keeps small banks usable even when several pairs share a verse.
func assignPrompt(session *[]featuredPairView, pair featuredPairView, scope quizScope, tried map[string]bool) bool {
	for range 2 {
		if scope.includes(pair.Ayah1) && !tried[pair.Ref1] {
			tried[pair.Ref1] = true
			occupied := -1
			for i, p := range *session {
				if p.Ref1 == pair.Ref1 {
					occupied = i
					break
				}
			}
			if occupied < 0 {
				*session = append(*session, pair)
				return true
			}
			if assignPrompt(session, (*session)[occupied], scope, tried) {
				(*session)[occupied] = pair
				return true
			}
		}
		pair.Ref1, pair.Ref2 = pair.Ref2, pair.Ref1
		pair.Ayah1, pair.Ayah2 = pair.Ayah2, pair.Ayah1
	}
	return false
}
