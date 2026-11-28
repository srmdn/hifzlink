package main

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/srmdn/hifzlink/internal/db"
)

// handleQuranReader serves the reader shell; verse text remains in the local dataset.
func (s *server) handleQuranReader(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/quran" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	page := 1
	if raw := r.URL.Query().Get("page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 604 {
			http.NotFound(w, r)
			return
		}
		page = n
	}
	var collections []db.Collection
	if sess, ok := s.currentSession(r); ok {
		var err error
		collections, err = s.db.Collections(sess.UserID)
		if err != nil {
			internalError(w, r, err)
			return
		}
	}
	data := s.learningData(r, map[string]any{"Title": "Quran reader | hifzlink", "Description": "Read the Quran and explore similar verses.", "ReaderPage": page, "Collections": collections, "SavedStatus": r.URL.Query().Get("saved")})
	data["LearningSection"] = "quran"
	data["CanonicalURL"] = fmt.Sprintf("https://%s/quran?page=%d", r.Host, page)
	s.render(w, "reader.html", data)
}
