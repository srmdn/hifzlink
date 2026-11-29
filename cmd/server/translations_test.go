package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPITranslationsForReaderPage(t *testing.T) {
	s := newTestServer(t)
	rr := httptest.NewRecorder()
	s.handleAPITranslations(rr, httptest.NewRequest(http.MethodGet, "/api/translations?lang=id&refs=60:8,1:1", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body %s", rr.Code, http.StatusOK, rr.Body.String())
	}
	var body struct {
		Lang   string            `json:"lang"`
		Verses []pageTranslation `json:"verses"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Lang != "id" {
		t.Fatalf("lang = %q, want id", body.Lang)
	}
	want := []pageTranslation{
		{Verse: "60:8", Surah: 60, Ayah: 8, SurahName: "Al-Mumtahanah", Translation: "Allah tidak melarang kamu"},
		{Verse: "1:1", Surah: 1, Ayah: 1, SurahName: "Al-Fatihah", Translation: "Dengan nama Allah"},
	}
	if len(body.Verses) != len(want) {
		t.Fatalf("verses = %d, want %d: %+v", len(body.Verses), len(want), body.Verses)
	}
	for i := range want {
		if body.Verses[i] != want[i] {
			t.Errorf("verse %d = %+v, want %+v", i, body.Verses[i], want[i])
		}
	}
}

func TestAPITranslationsDefaultsToEnglishAndDeduplicates(t *testing.T) {
	s := newTestServer(t)
	rr := httptest.NewRecorder()
	s.handleAPITranslations(rr, httptest.NewRequest(http.MethodGet, "/api/translations?refs=1:1,1:1", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d; body %s", rr.Code, rr.Body.String())
	}
	var body struct {
		Lang   string            `json:"lang"`
		Verses []pageTranslation `json:"verses"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Lang != "en" || len(body.Verses) != 1 || body.Verses[0].Translation != "In the name of Allah" {
		t.Fatalf("unexpected response: %+v", body)
	}
}

func TestAPITranslationsArabicFallsBackToEnglish(t *testing.T) {
	s := newTestServer(t)
	rr := httptest.NewRecorder()
	s.handleAPITranslations(rr, httptest.NewRequest(http.MethodGet, "/api/translations?lang=ar&refs=1:1", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d; body %s", rr.Code, rr.Body.String())
	}
	var body struct {
		Lang   string            `json:"lang"`
		Verses []pageTranslation `json:"verses"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Lang != "en" || len(body.Verses) != 1 || body.Verses[0].Translation != "In the name of Allah" {
		t.Fatalf("unexpected response: %+v", body)
	}
}

func TestAPITranslationsRejectsInvalidRequests(t *testing.T) {
	s := newTestServer(t)
	tooMany := make([]string, maxTranslationRefs+1)
	for i := range tooMany {
		tooMany[i] = "1:1"
	}
	for _, tc := range []struct {
		name, method, url string
		want              int
	}{
		{"missing refs", http.MethodGet, "/api/translations", http.StatusBadRequest},
		{"invalid ref", http.MethodGet, "/api/translations?refs=1", http.StatusBadRequest},
		{"invalid surah", http.MethodGet, "/api/translations?refs=0:1", http.StatusBadRequest},
		{"unknown verse", http.MethodGet, "/api/translations?refs=1:999", http.StatusBadRequest},
		{"too many", http.MethodGet, "/api/translations?refs=" + strings.Join(tooMany, ","), http.StatusBadRequest},
		{"oversized", http.MethodGet, "/api/translations?refs=" + strings.Repeat("1:1,", 600), http.StatusBadRequest},
		{"wrong method", http.MethodPost, "/api/translations?refs=1:1", http.StatusMethodNotAllowed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rr := httptest.NewRecorder()
			s.handleAPITranslations(rr, httptest.NewRequest(tc.method, tc.url, nil))
			if rr.Code != tc.want {
				t.Fatalf("status = %d, want %d", rr.Code, tc.want)
			}
		})
	}
}
