package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/srmdn/hifzlink/internal/db"
)

var readerClientID = regexp.MustCompile(`^[a-f0-9]{32}$`)
var readerPencilWord = regexp.MustCompile(`^[1-9]\d{0,2}:[1-9]\d{0,2}:[1-9]\d{0,2}$`)

var readerPencilStyles = map[string]bool{db.PencilStyleUnderline: true, db.PencilStyleHighlight: true}
var readerPencilColors = map[string]bool{
	db.PencilColorInk: true, "yellow": true, "green": true, "blue": true, "pink": true, "purple": true,
}

// readerPencilStyle returns a validated style and colour, falling back to the
// plain pencil when the fields are omitted.
func readerPencilStyle(style, color string) (string, string, bool) {
	if style == "" {
		style = db.PencilStyleUnderline
	}
	if color == "" {
		color = db.PencilColorInk
	}
	return style, color, readerPencilStyles[style] && readerPencilColors[color]
}

// validVerseReference accepts only canonical "surah:ayah" references present in
// the local Quran dataset.
func (s *server) validVerseReference(ref string) bool {
	parts := strings.Split(ref, ":")
	if len(parts) != 2 {
		return false
	}
	surah, e1 := strconv.Atoi(parts[0])
	ayah, e2 := strconv.Atoi(parts[1])
	if e1 != nil || e2 != nil || strconv.Itoa(surah) != parts[0] || strconv.Itoa(ayah) != parts[1] {
		return false
	}
	_, ok := s.quran.Get(surah, ayah)
	return ok
}

// validPencilWordReference accepts only "surah:ayah:word" keys whose verse is
// part of the local Quran dataset.
func (s *server) validPencilWordReference(key string) bool {
	if !readerPencilWord.MatchString(key) {
		return false
	}
	return s.validVerseReference(key[:strings.LastIndex(key, ":")])
}

// readerAccountScope namespaces browser reader state per account without
// exposing the account identifier to page scripts.
func readerAccountScope(user string) string {
	sum := sha256.Sum256([]byte("hifzlink-reader-state:" + user))
	return hex.EncodeToString(sum[:8])
}

func (s *server) validReaderBookmark(b db.ReaderBookmark) bool {
	if b.Page < 1 || b.Page > 604 {
		return false
	}
	if b.Verse == "" {
		return true
	}
	return s.validVerseReference(b.Verse)
}
func (s *server) handleReaderState(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.currentSession(r)
	if !ok {
		http.Error(w, "sign in required", http.StatusUnauthorized)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodGet {
		state, err := s.db.ReaderState(sess.UserID)
		if err != nil {
			internalError(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(state)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	if !s.validateCSRFToken(r, s.csrfTokenFor(sess.ID)) {
		http.Error(w, "invalid CSRF token", http.StatusForbidden)
		return
	}
	action := r.FormValue("action")
	var err error
	switch action {
	case "import":
		var bookmarks []db.ReaderBookmark
		client := r.FormValue("client_id")
		page, e := strconv.Atoi(r.FormValue("page"))
		if !readerClientID.MatchString(client) || e != nil || page < 0 || page > 604 || json.Unmarshal([]byte(r.FormValue("bookmarks")), &bookmarks) != nil || len(bookmarks) > 1000 {
			http.Error(w, "invalid import", http.StatusBadRequest)
			return
		}
		for _, b := range bookmarks {
			if !readerClientID.MatchString(b.ID) || !s.validReaderBookmark(b) {
				http.Error(w, "invalid bookmark", http.StatusBadRequest)
				return
			}
		}
		err = s.db.ImportReaderState(sess.UserID, client, bookmarks, page)
	case "pencil_import":
		var verses []db.PencilVerse
		var words []db.PencilWord
		client := r.FormValue("client_id")
		if !readerClientID.MatchString(client) ||
			json.Unmarshal([]byte(r.FormValue("verses")), &verses) != nil ||
			json.Unmarshal([]byte(r.FormValue("words")), &words) != nil ||
			len(verses) > 2000 || len(words) > 5000 {
			http.Error(w, "invalid pencil import", http.StatusBadRequest)
			return
		}
		for i, verse := range verses {
			style, color, ok := readerPencilStyle(verse.Style, verse.Color)
			if !ok || !s.validVerseReference(verse.Verse) {
				http.Error(w, "invalid pencil verse", http.StatusBadRequest)
				return
			}
			verses[i].Style, verses[i].Color = style, color
		}
		for i, word := range words {
			style, color, ok := readerPencilStyle(word.Style, word.Color)
			if !ok || !word.Marked || !s.validPencilWordReference(word.Key) {
				http.Error(w, "invalid pencil word", http.StatusBadRequest)
				return
			}
			words[i].Style, words[i].Color = style, color
		}
		err = s.db.ImportReaderPencil(sess.UserID, client, verses, words)
	case "pencil_set":
		kind, value, marked := r.FormValue("kind"), r.FormValue("value"), r.FormValue("marked")
		style, color, styleOK := readerPencilStyle(r.FormValue("style"), r.FormValue("color"))
		if marked != "0" && marked != "1" {
			http.Error(w, "invalid pencil state", http.StatusBadRequest)
			return
		}
		switch {
		case kind == "verse" && styleOK && s.validVerseReference(value):
			err = s.db.SetPencilVerse(sess.UserID, value, style, color, marked == "1")
		case kind == "word" && styleOK && s.validPencilWordReference(value):
			err = s.db.SetPencilWord(sess.UserID, value, style, color, marked == "1")
		default:
			http.Error(w, "invalid pencil mark", http.StatusBadRequest)
			return
		}
	case "add", "delete":
		page, e := strconv.Atoi(r.FormValue("page"))
		b := db.ReaderBookmark{Page: page, Verse: r.FormValue("verse")}
		if e != nil || !s.validReaderBookmark(b) {
			http.Error(w, "invalid bookmark", http.StatusBadRequest)
			return
		}
		if action == "add" {
			err = s.db.AddReaderBookmark(sess.UserID, b)
		} else {
			err = s.db.DeleteReaderBookmark(sess.UserID, b)
		}
	case "position":
		page, e := strconv.Atoi(r.FormValue("page"))
		if e != nil || page < 1 || page > 604 {
			http.Error(w, "invalid page", http.StatusBadRequest)
			return
		}
		err = s.db.SetReaderPosition(sess.UserID, page)
	default:
		http.Error(w, "invalid action", http.StatusBadRequest)
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
