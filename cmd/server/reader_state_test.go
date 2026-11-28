package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/srmdn/hifzlink/internal/db"
)

func TestReaderStateAuthorizationAndImport(t *testing.T) {
	s := newTestServer(t)
	anon := httptest.NewRecorder()
	s.handleReaderState(anon, httptest.NewRequest(http.MethodGet, "/api/reader-state", nil))
	if anon.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous: %d", anon.Code)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/reader-state", strings.NewReader("action=position&page=4"))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	addTestSession(t, s, request)
	denied := httptest.NewRecorder()
	s.handleReaderState(denied, request)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF: %d", denied.Code)
	}
	post := func(values url.Values) int {
		values.Set("csrf_token", s.csrfTokenFor("test-session-id"))
		req := httptest.NewRequest(http.MethodPost, "/api/reader-state", strings.NewReader(values.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: cookieSession, Value: "test-session-id"})
		rr := httptest.NewRecorder()
		s.handleReaderState(rr, req)
		return rr.Code
	}
	values := url.Values{"action": {"import"}, "client_id": {"0123456789abcdef0123456789abcdef"}, "page": {"5"}, "bookmarks": {`[{"id":"11111111111111111111111111111111","page":5,"verse":"1:1"},{"id":"22222222222222222222222222222222","page":6,"verse":""}]`}}
	if code := post(values); code != http.StatusNoContent {
		t.Fatalf("import: %d", code)
	}
	if code := post(url.Values{"action": {"delete"}, "page": {"5"}, "verse": {"1:1"}}); code != http.StatusNoContent {
		t.Fatal(code)
	}
	if code := post(values); code != http.StatusNoContent {
		t.Fatal(code)
	}
	values.Set("bookmarks", `[{"id":"11111111111111111111111111111111","page":5,"verse":"1:1"},{"id":"22222222222222222222222222222222","page":6,"verse":""},{"id":"33333333333333333333333333333333","page":7,"verse":""}]`)
	if code := post(values); code != http.StatusNoContent {
		t.Fatal(code)
	}

	secondClient := url.Values{"action": {"import"}, "client_id": {"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}, "page": {"8"}, "bookmarks": {`[{"id":"44444444444444444444444444444444","page":8,"verse":""}]`}}
	if code := post(secondClient); code != http.StatusNoContent {
		t.Fatalf("second client import: %d", code)
	}
	if code := post(url.Values{"action": {"position"}, "page": {"9"}}); code != http.StatusNoContent {
		t.Fatalf("position: %d", code)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/reader-state", nil)
	req.AddCookie(&http.Cookie{Name: cookieSession, Value: "test-session-id"})
	rr := httptest.NewRecorder()
	s.handleReaderState(rr, req)
	var state db.ReaderState
	if err := json.Unmarshal(rr.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if len(state.Bookmarks) != 3 || state.Bookmarks[0].Page != 6 || state.Bookmarks[1].Page != 7 || state.Bookmarks[2].Page != 8 || state.Page != 9 {
		t.Fatalf("unexpected state: %+v", state)
	}
	other, err := s.db.ReaderState("another-user")
	if err != nil || len(other.Bookmarks) != 0 || other.Page != 0 {
		t.Fatalf("data leaked: %+v %v", other, err)
	}
	if code := post(url.Values{"action": {"add"}, "page": {"2"}, "verse": {"999:999"}}); code != http.StatusBadRequest {
		t.Fatalf("invalid verse: %d", code)
	}
}

func TestReaderImportAllowsPositionAfterEmptyImport(t *testing.T) {
	s := newTestServer(t)
	if err := s.db.ImportReaderState("user", "browser", nil, 0); err != nil {
		t.Fatal(err)
	}
	if err := s.db.ImportReaderState("user", "browser", nil, 42); err != nil {
		t.Fatal(err)
	}
	state, err := s.db.ReaderState("user")
	if err != nil || state.Page != 42 {
		t.Fatalf("position: %+v, %v", state, err)
	}
}
