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

func TestReaderPencilAccountSync(t *testing.T) {
	s := newTestServer(t)
	post := func(values url.Values) int {
		values.Set("csrf_token", s.csrfTokenFor("test-session-id"))
		req := httptest.NewRequest(http.MethodPost, "/api/reader-state", strings.NewReader(values.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: cookieSession, Value: "test-session-id"})
		rr := httptest.NewRecorder()
		s.handleReaderState(rr, req)
		return rr.Code
	}
	read := func() db.ReaderState {
		req := httptest.NewRequest(http.MethodGet, "/api/reader-state", nil)
		req.AddCookie(&http.Cookie{Name: cookieSession, Value: "test-session-id"})
		rr := httptest.NewRecorder()
		s.handleReaderState(rr, req)
		var state db.ReaderState
		if err := json.Unmarshal(rr.Body.Bytes(), &state); err != nil {
			t.Fatal(err)
		}
		return state
	}
	addTestSession(t, s, httptest.NewRequest(http.MethodGet, "/api/reader-state", nil))

	// An account mark saved before any browser import survives that import.
	if code := post(url.Values{"action": {"pencil_set"}, "kind": {"verse"}, "value": {"60:9"}, "marked": {"1"}, "style": {"highlight"}, "color": {"red"}}); code != http.StatusNoContent {
		t.Fatalf("account verse mark: %d", code)
	}
	guest := url.Values{
		"action":    {"pencil_import"},
		"client_id": {"0123456789abcdef0123456789abcdef"},
		"verses":    {`[{"verse":"1:1","style":"underline","color":"blue"}]`},
		"words":     {`[{"key":"1:1:2","marked":true,"style":"highlight","color":"red"}]`},
	}
	if code := post(guest); code != http.StatusNoContent {
		t.Fatalf("pencil import: %d", code)
	}
	if code := post(guest); code != http.StatusNoContent {
		t.Fatalf("repeated pencil import: %d", code)
	}
	state := read()
	if len(state.Pencil.Verses) != 2 || state.Pencil.Verses[0] != (db.PencilVerse{Verse: "1:1", Style: "underline", Color: "blue"}) ||
		state.Pencil.Verses[1] != (db.PencilVerse{Verse: "60:9", Style: "highlight", Color: "red"}) {
		t.Fatalf("imported verses: %+v", state.Pencil.Verses)
	}
	if len(state.Pencil.Words) != 1 || state.Pencil.Words[0] != (db.PencilWord{Key: "1:1:2", Marked: true, Style: "highlight", Color: "red"}) {
		t.Fatalf("imported words: %+v", state.Pencil.Words)
	}

	// Clearing one word is explicit, and a repeated import does not revive it.
	if code := post(url.Values{"action": {"pencil_set"}, "kind": {"word"}, "value": {"1:1:2"}, "marked": {"0"}}); code != http.StatusNoContent {
		t.Fatalf("clear word: %d", code)
	}
	if code := post(guest); code != http.StatusNoContent {
		t.Fatalf("import after clear: %d", code)
	}
	if words := read().Pencil.Words; len(words) != 1 || words[0].Marked || words[0].Key != "1:1:2" {
		t.Fatalf("cleared word revived: %+v", words)
	}

	// Removing a verse mark is account-scoped and stays removed after reload.
	if code := post(url.Values{"action": {"pencil_set"}, "kind": {"verse"}, "value": {"60:9"}, "marked": {"0"}}); code != http.StatusNoContent {
		t.Fatalf("clear verse: %d", code)
	}
	if verses := read().Pencil.Verses; len(verses) != 1 || verses[0].Verse != "1:1" {
		t.Fatalf("verse not cleared: %+v", verses)
	}

	// Invalid marks, unknown verses, non-canonical keys, and unknown styles are rejected.
	for _, values := range []url.Values{
		{"action": {"pencil_set"}, "kind": {"verse"}, "value": {"999:999"}, "marked": {"1"}},
		{"action": {"pencil_set"}, "kind": {"word"}, "value": {"1:1"}, "marked": {"1"}},
		{"action": {"pencil_set"}, "kind": {"word"}, "value": {"999:1:1"}, "marked": {"1"}},
		{"action": {"pencil_set"}, "kind": {"verse"}, "value": {"1:1"}, "marked": {"2"}},
		{"action": {"pencil_set"}, "kind": {"verse"}, "value": {"1:1"}, "marked": {"1"}, "style": {"scribble"}},
		{"action": {"pencil_set"}, "kind": {"verse"}, "value": {"1:1"}, "marked": {"1"}, "color": {"gold"}},
		{"action": {"pencil_set"}, "kind": {"verse"}, "value": {"1:1"}, "marked": {"1"}, "color": {"yellow"}},
		{"action": {"pencil_import"}, "client_id": {"0123456789abcdef0123456789abcdef"}, "verses": {`[{"verse":"0:1"}]`}, "words": {`[]`}},
		{"action": {"pencil_import"}, "client_id": {"0123456789abcdef0123456789abcdef"}, "verses": {`[]`}, "words": {`[{"key":"1:1:1","marked":false}]`}},
		{"action": {"pencil_import"}, "client_id": {"not-a-client"}, "verses": {`[]`}, "words": {`[]`}},
	} {
		if code := post(values); code != http.StatusBadRequest {
			t.Fatalf("expected bad request for %v, got %d", values, code)
		}
	}

	// Pencil marks never leak between accounts.
	other, err := s.db.ReaderState("another-user")
	if err != nil || len(other.Pencil.Verses) != 0 || len(other.Pencil.Words) != 0 {
		t.Fatalf("pencil data leaked: %+v %v", other.Pencil, err)
	}
}

func TestReaderPencilImportSeparatesBrowsers(t *testing.T) {
	s := newTestServer(t)
	browser := func(client string, verses []db.PencilVerse) error {
		return s.db.ImportReaderPencil("user", client, verses, nil)
	}
	plain := func(verse string) db.PencilVerse {
		return db.PencilVerse{Verse: verse, Style: "underline", Color: "ink"}
	}
	if err := browser("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", []db.PencilVerse{plain("1:1")}); err != nil {
		t.Fatal(err)
	}
	if err := browser("bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", []db.PencilVerse{plain("1:1"), plain("60:8")}); err != nil {
		t.Fatal(err)
	}
	state, err := s.db.ReaderState("user")
	if err != nil || len(state.Pencil.Verses) != 2 {
		t.Fatalf("two browsers: %+v %v", state.Pencil, err)
	}
	for _, verse := range []string{"1:1", "60:8"} {
		if err := s.db.SetPencilVerse("user", verse, "underline", "ink", false); err != nil {
			t.Fatal(err)
		}
	}
	// Re-importing an already-recorded browser mark does not restore it.
	if err := browser("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", []db.PencilVerse{plain("1:1")}); err != nil {
		t.Fatal(err)
	}
	if state, _ = s.db.ReaderState("user"); len(state.Pencil.Verses) != 0 {
		t.Fatalf("removed mark restored: %+v", state.Pencil.Verses)
	}
}
