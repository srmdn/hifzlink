package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAPIWordsValidatesRequests(t *testing.T) {
	s := newTestServer(t)
	get := func(path string) int {
		rr := httptest.NewRecorder()
		s.handleAPIWords(rr, httptest.NewRequest(http.MethodGet, path, nil))
		return rr.Code
	}
	for _, path := range []string{"/api/words/2:9", "/api/words/abc/1", "/api/words/999/1", "/api/words/1/999"} {
		if code := get(path); code != http.StatusNotFound {
			t.Fatalf("%s: %d", path, code)
		}
	}
	// The test server has no Quran Foundation client configured.
	if code := get("/api/words/1/1?lang=id"); code != http.StatusServiceUnavailable {
		t.Fatalf("unavailable: %d", code)
	}
	rr := httptest.NewRecorder()
	s.handleAPIWords(rr, httptest.NewRequest(http.MethodPost, "/api/words/1/1", nil))
	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("post: %d", rr.Code)
	}
}
