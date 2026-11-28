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
		})
	}
	rr := httptest.NewRecorder()
	s.handleQuranReader(rr, httptest.NewRequest(http.MethodPost, "/quran", nil))
	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST status = %d", rr.Code)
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
