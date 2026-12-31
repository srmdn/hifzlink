package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/srmdn/hifzlink/internal/db"
)

func TestPracticeBank(t *testing.T) {
	s := newLearningTestServer(t)
	row := func(a, b, c, d int) db.Relation {
		return db.Relation{Ayah1Surah: a, Ayah1Ayah: b, Ayah2Surah: c, Ayah2Ayah: d}
	}
	bank := []db.Relation{
		row(2, 58, 7, 161), row(7, 161, 2, 58), row(2, 58, 7, 161),
		row(2, 59, 7, 162), row(2, 58, 2, 59),
		row(55, 13, 55, 16), // identical refrain
		row(2, 58, 2, 58), row(2, 58, 999, 1),
	}
	for _, tc := range []struct {
		value string
		count int
	}{
		{"all", 3}, {"surah-7", 2}, {"surah-2", 3}, {"juz-1", 3}, {"juz-9", 2}, {"surah-1", 0},
	} {
		scope, ok := parseQuizScope(tc.value)
		if !ok {
			t.Fatal(tc.value)
		}
		for range 10 {
			pairs := s.practicePairs(bank, scope, "en")
			if len(pairs) != tc.count {
				t.Fatalf("%s: got %d, want %d", tc.value, len(pairs), tc.count)
			}
			urls := map[string]bool{}
			for _, pair := range pairs {
				if !scope.includes(pair.Ayah1) || urls[pair.URL] || pair.Ayah1.TextAR == pair.Ayah2.TextAR {
					t.Fatalf("%s: invalid question %s, %s", tc.value, pair.Ref1, pair.URL)
				}
				urls[pair.URL] = true
			}
		}
	}
	bank = append(bank, row(12, 22, 28, 14), row(15, 1, 27, 1), row(78, 5, 102, 4), row(60, 8, 60, 9))
	if got := len(s.practicePairs(bank, quizScope{}, "id")); got != 7 {
		t.Errorf("session size %d", got)
	}
}

func TestPracticeScopeRequests(t *testing.T) {
	s := newLearningTestServer(t)
	for _, scope := range []string{"surah-0", "surah-115", "juz-31", "juz--1", "surah-02", "unknown"} {
		w := httptest.NewRecorder()
		s.handlePractice(w, httptest.NewRequest(http.MethodGet, "/practice?scope="+scope, nil))
		if w.Code != 400 {
			t.Errorf("%s: status %d", scope, w.Code)
		}
	}
	for lang, msg := range map[string]string{"en": "No questions available", "id": "Belum ada soal"} {
		w := httptest.NewRecorder()
		s.handlePractice(w, httptest.NewRequest(http.MethodGet, "/practice?scope=juz-30&lang="+lang, nil))
		body := w.Body.String()
		if got := w.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s: cache control = %q", lang, got)
		}
		if w.Code != 200 || !strings.Contains(body, msg) || !strings.Contains(body, `value="juz-30" selected`) || strings.Contains(body, "data-pair") {
			t.Errorf("%s: expected localized empty state", lang)
		}
	}
}

func TestPracticeDifferences(t *testing.T) {
	s := newLearningTestServer(t)
	w := httptest.NewRecorder()
	s.handlePracticeDifferences(w, httptest.NewRequest(http.MethodGet, "/api/practice/differences?ayah1=2:58&ayah2=7:161", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"ayah1"`) || !strings.Contains(w.Body.String(), `"ayah2"`) {
		t.Fatalf("differences response: %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	s.handlePracticeDifferences(w, httptest.NewRequest(http.MethodGet, "/api/practice/differences?ayah1=invalid&ayah2=7:161", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid reference status: %d", w.Code)
	}
}
