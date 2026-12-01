package main

import (
	"encoding/json"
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

type readerJuz struct {
	Number     int `json:"n"`
	FirstSurah int `json:"s"`
	FirstAyah  int `json:"a"`
	LastSurah  int `json:"ls"`
	LastAyah   int `json:"la"`
}

// readerJuzRanges returns the first and last ayah of each juz from the bundled
// dataset, in reading order. The reader builds playback queues from this so the
// client does not need its own copy of the juz boundaries.
func (s *server) readerJuzRanges() []readerJuz {
	ranges := make([]readerJuz, 0, 30)
	for surah := 1; surah <= 114; surah++ {
		for ayah := 1; ayah <= s.quran.AyahCount(surah); ayah++ {
			a, ok := s.quran.Get(surah, ayah)
			if !ok || a.Juz < 1 || a.Juz > 30 {
				continue
			}
			if len(ranges) == 0 || ranges[len(ranges)-1].Number != a.Juz {
				for len(ranges) < a.Juz {
					ranges = append(ranges, readerJuz{Number: len(ranges) + 1, FirstSurah: surah, FirstAyah: ayah, LastSurah: surah, LastAyah: ayah})
				}
			}
			last := &ranges[len(ranges)-1]
			last.LastSurah, last.LastAyah = surah, ayah
		}
	}
	return ranges
}

// juzJSON serialises the juz ranges for the reader template.
func juzJSON(s *server) string {
	data, err := json.Marshal(s.readerJuzRanges())
	if err != nil {
		return "[]"
	}
	return string(data)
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
	data := s.learningData(r, map[string]any{"ReaderSurahs": surahs, "ReaderJuzJSON": juzJSON(s), "Title": "Quran reader | hifzlink", "Description": "Read the Quran and explore similar verses.", "ReaderPage": page, "Collections": collections, "SavedStatus": r.URL.Query().Get("saved")})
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
