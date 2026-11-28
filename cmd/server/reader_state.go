package main

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/srmdn/hifzlink/internal/db"
)

var readerClientID = regexp.MustCompile(`^[a-f0-9]{32}$`)

func (s *server) validReaderBookmark(b db.ReaderBookmark) bool {
	if b.Page < 1 || b.Page > 604 {
		return false
	}
	if b.Verse == "" {
		return true
	}
	parts := strings.Split(b.Verse, ":")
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
