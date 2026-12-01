package main

import (
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	webassets "github.com/srmdn/hifzlink/web"
)

func TestQuranReaderPageValidation(t *testing.T) {
	s := newTestServer(t)
	s.tmpl = template.Must(template.New("").Funcs(template.FuncMap{"asset": func(s string) string { return "/static/" + s }}).ParseFS(webassets.Files, "templates/*.html"))
	for _, tc := range []struct {
		path string
		want int
	}{
		{"/quran", http.StatusOK}, {"/quran?page=1", http.StatusOK}, {"/quran?page=604", http.StatusOK},
		{"/quran?page=0", http.StatusNotFound}, {"/quran?page=605", http.StatusNotFound}, {"/quran?page=abc", http.StatusNotFound},
	} {
		t.Run(tc.path, func(t *testing.T) {
			rr := httptest.NewRecorder()
			s.handleQuranReader(rr, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if rr.Code != tc.want {
				t.Fatalf("status = %d, want %d; body %s", rr.Code, tc.want, rr.Body.String())
			}
			if tc.want == http.StatusOK && !strings.Contains(rr.Body.String(), "data-mushaf") {
				t.Fatal("reader shell missing")
			}
			if tc.want == http.StatusOK {
				for _, want := range []string{"data-page-translations", "data-toggle-translations", "data-translations-list"} {
					if !strings.Contains(rr.Body.String(), want) {
						t.Errorf("reader shell missing %q", want)
					}
				}
			}
		})
	}
	rr := httptest.NewRecorder()
	s.handleQuranReader(rr, httptest.NewRequest(http.MethodPost, "/quran", nil))
	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST status = %d", rr.Code)
	}
}

func TestQuranReaderTranslationCopyFollowsLanguage(t *testing.T) {
	s := newLearningTestServer(t)
	for _, tc := range []struct {
		lang string
		want []string
	}{
		{"en", []string{"Page translation", "Translation: Dr. Mustafa Khattab"}},
		{"id", []string{"Terjemahan halaman", "Terjemahan: Kemenag"}},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			rr := httptest.NewRecorder()
			s.handleQuranReader(rr, httptest.NewRequest(http.MethodGet, "/quran?page=1&lang="+tc.lang, nil))
			if rr.Code != http.StatusOK {
				t.Fatalf("status = %d", rr.Code)
			}
			for _, want := range tc.want {
				if !strings.Contains(rr.Body.String(), want) {
					t.Errorf("reader missing %q", want)
				}
			}
		})
	}
}

func TestQuranReaderShowsOnlyUsersCollections(t *testing.T) {
	s := newLearningTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/quran?page=12", nil)
	userID := addTestSession(t, s, req)
	if _, err := s.db.CreateCollection("My review", "", userID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.CreateCollection("Private to another user", "", "someone-else"); err != nil {
		t.Fatal(err)
	}
	rr := httptest.NewRecorder()
	s.handleQuranReader(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d", rr.Code)
	}
	body := rr.Body.String()
	for _, want := range []string{"My review", `name="csrf_token"`, `name="ayah1"`, "Save to collection"} {
		if !strings.Contains(body, want) {
			t.Errorf("reader missing %q", want)
		}
	}
	if strings.Contains(body, "Private to another user") {
		t.Fatal("reader exposed another user's collection")
	}
	if rr.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("signed-in reader must not be cached")
	}
}

func TestReaderSurahStartingPages(t *testing.T) {
	if len(mushafSurahStartPages) != 114 || mushafSurahStartPages[0] != 1 || mushafSurahStartPages[1] != 2 || mushafSurahStartPages[113] != 604 {
		t.Fatal("invalid starting page index")
	}
	for i, page := range mushafSurahStartPages {
		if page < 1 || page > 604 || (i > 0 && page < mushafSurahStartPages[i-1]) {
			t.Fatalf("invalid starting page for surah %d: %d", i+1, page)
		}
	}
}

func TestReaderVerseAudioEndpoint(t *testing.T) {
	s := newTestServer(t)
	for _, tc := range []struct {
		path string
		want int
	}{{"/api/ayah/1/1/audio", http.StatusOK}, {"/api/ayah/1/999/audio", http.StatusNotFound}} {
		rr := httptest.NewRecorder()
		s.handleAPIAyah(rr, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rr.Code != tc.want {
			t.Errorf("%s: got %d want %d", tc.path, rr.Code, tc.want)
		}
	}
	rr := httptest.NewRecorder()
	s.handleAPIAyah(rr, httptest.NewRequest(http.MethodGet, "/api/ayah/1/1/audio", nil))
	if body := rr.Body.String(); !strings.Contains(body, "Alafasy/mp3/001001.mp3") || !strings.Contains(body, "Mishary Rashid Alafasy") {
		t.Errorf("unexpected audio body: %s", body)
	}
	for _, tc := range []struct {
		url  string
		want bool
	}{
		{"https://verses.quran.com/example.mp3", true},
		{"http://verses.quran.com/example.mp3", false},
		{"https://example.com/example.mp3", false},
		{"https://verses.quran.com.evil.example/example.mp3", false},
		{"https://user@verses.quran.com/example.mp3", false},
	} {
		if got := isSafeReaderAudioURL(tc.url); got != tc.want {
			t.Errorf("%q: got %t want %t", tc.url, got, tc.want)
		}
	}
}
