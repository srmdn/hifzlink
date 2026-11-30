package main

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/srmdn/hifzlink/internal/db"
)

type readerSurah struct {
	Number int
	Name   string
	Page   int
	Ayahs  int
}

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
	sess, signedIn := s.currentSession(r)
	if signedIn {
		var err error
		collections, err = s.db.Collections(sess.UserID)
		if err != nil {
			internalError(w, r, err)
			return
		}
	}
	surahs := make([]readerSurah, 0, len(mushafSurahStartPages))
	for i, startPage := range mushafSurahStartPages {
		surahs = append(surahs, readerSurah{Number: i + 1, Name: s.quran.SurahName(i + 1), Page: startPage, Ayahs: s.quran.AyahCount(i + 1)})
	}
	data := s.learningData(r, map[string]any{"ReaderSurahs": surahs, "Title": "Quran reader | hifzlink", "Description": "Read the Quran and explore similar verses.", "ReaderPage": page, "Collections": collections, "SavedStatus": r.URL.Query().Get("saved")})
	if signedIn {
		data["ReaderAccountScope"] = readerAccountScope(sess.UserID)
	}
	data["LearningSection"] = "quran"
	data["CanonicalURL"] = fmt.Sprintf("https://%s/quran?page=%d", r.Host, page)
	s.render(w, "reader.html", data)
}

// isSafeReaderAudioURL limits browser playback to the Quran Foundation verse CDN.
func isSafeReaderAudioURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host == "verses.quran.com" && u.User == nil
}
