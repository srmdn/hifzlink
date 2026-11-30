package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	neturl "net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/srmdn/hifzlink/internal/curation"
	"github.com/srmdn/hifzlink/internal/db"
	"github.com/srmdn/hifzlink/internal/qfclient"
	"github.com/srmdn/hifzlink/internal/relations"
	"github.com/srmdn/hifzlink/internal/search"
	webassets "github.com/srmdn/hifzlink/web"
)

type server struct {
	quran   *search.Store
	trans   *search.TranslationStore
	tafsir  *search.TranslationStore
	db      *db.Store
	rels    *relations.Service
	tmpl    *template.Template
	baseDir string

	adminUser          string
	adminPass          string
	adminToken         string // random key used to derive admin CSRF tokens
	adminSessionsMu    sync.Mutex
	adminSessions      map[string]time.Time // server-side admin session expiry by token
	adminLimiter       *adminRateLimiter
	adminGlobalLimiter *adminRateLimiter
	csrfSecret         []byte // HMAC key for CSRF token derivation

	umamiID string

	// Quran Foundation Content API credentials (audio only).
	qfClientID     string
	qfClientSecret string
	qfAuthEndpoint string
	qfAPIBase      string

	googleClientID     string
	googleClientSecret string
	googleRedirectURI  string

	// Quran Foundation Content API client (nil when QF is not configured)
	qf *qfclient.Client
}

// adminRateLimiter is a simple sliding-window rate limiter for admin endpoints.
type adminRateLimiter struct {
	mu          sync.Mutex
	entries     map[string][]time.Time
	maxAttempts int
	window      time.Duration
}

func newAdminRateLimiter(maxAttempts int, window time.Duration) *adminRateLimiter {
	return &adminRateLimiter{entries: make(map[string][]time.Time), maxAttempts: maxAttempts, window: window}
}

func (l *adminRateLimiter) allow(ip string) bool {
	now := time.Now()
	cutoff := now.Add(-l.window)
	l.mu.Lock()
	defer l.mu.Unlock()
	times := l.entries[ip]
	i := 0
	for _, t := range times {
		if t.After(cutoff) {
			times[i] = t
			i++
		}
	}
	times = times[:i]
	if len(times) >= l.maxAttempts {
		l.entries[ip] = times
		return false
	}
	l.entries[ip] = append(times, now)
	return true
}

// prune removes IPs that have no request history within the rate-limit window,
// preventing the entries map from growing without bound.
func (l *adminRateLimiter) prune() {
	cutoff := time.Now().Add(-l.window)
	l.mu.Lock()
	defer l.mu.Unlock()
	for ip, times := range l.entries {
		i := 0
		for _, t := range times {
			if t.After(cutoff) {
				times[i] = t
				i++
			}
		}
		if i == 0 {
			delete(l.entries, ip)
		} else {
			l.entries[ip] = times[:i]
		}
	}
}

// internalError logs the error server-side and returns a generic 500 to the client.
func internalError(w http.ResponseWriter, r *http.Request, err error) {
	log.Printf("internal error %s %s: %v", r.Method, r.URL.Path, err)
	http.Error(w, "internal server error", http.StatusInternalServerError)
}

// isSafeRedirect returns true if target is a safe relative URL (no open redirect).
func isSafeRedirect(target string) bool {
	return strings.HasPrefix(target, "/") && !strings.HasPrefix(target, "//")
}

// realIP extracts the real client IP, preferring X-Real-IP set by nginx.
func realIP(r *http.Request) string {
	if ip := r.Header.Get("X-Real-IP"); ip != "" {
		return ip
	}
	addr := r.RemoteAddr
	if i := strings.LastIndex(addr, ":"); i >= 0 {
		return addr[:i]
	}
	return addr
}

type adminCategoryOption struct {
	Key   string
	Label string
	Hint  string
}

type curationCandidateInput struct {
	Ayah1                        string  `json:"ayah1"`
	Ayah2                        string  `json:"ayah2"`
	SuggestedCategory            string  `json:"suggested_category"`
	CategorySuggestionConfidence string  `json:"category_suggestion_confidence"`
	CategorySuggestionBasis      string  `json:"category_suggestion_basis"`
	ReviewPriority               string  `json:"review_priority"`
	Type                         string  `json:"type"`
	PhraseLen                    int     `json:"phrase_len"`
	Jaccard                      float64 `json:"jaccard"`
}

// userView holds the safe, template-visible subset of a session.
type userView struct {
	Name  string
	Email string
}

// maxBodyBytes is the maximum POST body size accepted by mutation handlers.
const maxBodyBytes = 64 * 1024 // 64 KB

func main() {
	baseDir, err := resolveBaseDir()
	if err != nil {
		log.Fatalf("failed to locate project root: %v", err)
	}

	loadDotEnv(filepath.Join(baseDir, ".env"))

	quran, err := search.Load(filepath.Join(baseDir, "data", "quran.json"))
	if err != nil {
		log.Fatalf("failed to load quran dataset: %v", err)
	}

	translations, err := search.LoadTranslations(filepath.Join(baseDir, "data", "translations"), "en", "id")
	if err != nil {
		log.Fatalf("failed to load translations: %v", err)
	}

	tafsirDir := filepath.Join(baseDir, "data", "tafsir")
	tafsirStore, err := search.LoadTranslationFiles(map[string]string{
		"en": filepath.Join(tafsirDir, "en.ibn-kathir.json"),
		"id": filepath.Join(tafsirDir, "id.kemenag.json"),
	})
	if err != nil {
		log.Fatalf("failed to load tafsir: %v", err)
	}

	dbStore, err := db.Open(filepath.Join(baseDir, "data", "relations.db"))
	if err != nil {
		log.Fatalf("failed to open db: %v", err)
	}
	defer dbStore.Close()

	candidateCount, err := importCurationCandidates(dbStore, quran, filepath.Join(baseDir, "data", "curation_candidates.json"))
	if err != nil {
		log.Fatalf("failed to load curation candidates: %v", err)
	}
	if candidateCount > 0 {
		log.Printf("curation: imported %d new review candidates", candidateCount)
	}

	staticFiles, err := embeddedStaticFiles()
	if err != nil {
		log.Fatalf("failed to locate embedded static files: %v", err)
	}
	assets, err := newAssetVersions(staticFiles)
	if err != nil {
		log.Fatalf("failed to fingerprint embedded static files: %v", err)
	}

	tmpl, err := template.New("").Funcs(assetFuncs(assets)).ParseFS(webassets.Files, "templates/*.html")
	if err != nil {
		log.Fatalf("failed to parse templates: %v", err)
	}

	s := &server{
		quran:              quran,
		trans:              translations,
		tafsir:             tafsirStore,
		db:                 dbStore,
		rels:               relations.NewService(dbStore, quran),
		tmpl:               tmpl,
		baseDir:            baseDir,
		adminUser:          strings.TrimSpace(os.Getenv("HIFZLINK_ADMIN_USER")),
		adminPass:          strings.TrimSpace(os.Getenv("HIFZLINK_ADMIN_PASS")),
		adminLimiter:       newAdminRateLimiter(5, 15*time.Minute),
		adminGlobalLimiter: newAdminRateLimiter(30, 15*time.Minute),
		umamiID:            strings.TrimSpace(os.Getenv("HIFZLINK_UMAMI_ID")),

		qfClientID:     strings.TrimSpace(os.Getenv("QF_CLIENT_ID")),
		qfClientSecret: strings.TrimSpace(os.Getenv("QF_CLIENT_SECRET")),
		qfAuthEndpoint: strings.TrimSpace(os.Getenv("QF_AUTH_ENDPOINT")),
		qfAPIBase:      strings.TrimSpace(os.Getenv("QF_API_BASE")),

		googleClientID:     strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_ID")),
		googleClientSecret: strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_SECRET")),
		googleRedirectURI:  strings.TrimSpace(os.Getenv("GOOGLE_REDIRECT_URI")),
	}
	s.qf = qfclient.New(s.qfClientID, s.qfClientSecret, s.qfAuthEndpoint, s.qfAPIBase)
	if s.qf != nil {
		log.Printf("qfclient: content API enabled (%s)", s.qfAPIBase)
	}

	tok, err := generateRandomBytes(24)
	if err != nil {
		log.Fatalf("failed to generate admin token: %v", err)
	}
	s.adminToken = tok

	csrfStr, err := generateRandomBytes(32)
	if err != nil {
		log.Fatalf("failed to generate CSRF secret: %v", err)
	}
	s.csrfSecret = []byte(csrfStr)

	// Periodically prune the admin rate-limiter map to prevent unbounded growth.
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			s.adminLimiter.prune()
			s.adminGlobalLimiter.prune()
		}
	}()

	// Clean up expired sessions on startup.
	if err := dbStore.DeleteExpiredSessions(); err != nil {
		log.Printf("warn: delete expired sessions: %v", err)
	}

	mux := http.NewServeMux()
	mux.Handle("/static/", http.StripPrefix("/static/", staticHandler(staticFiles)))

	mux.HandleFunc("/", s.handleHome)
	mux.HandleFunc("/practice", s.handlePractice)
	mux.HandleFunc("/quran", s.handleQuranReader)
	mux.HandleFunc("/privacy", s.handlePrivacy)
	mux.HandleFunc("/terms", s.handleTerms)
	mux.HandleFunc("/methodology", s.handleMethodology)
	mux.HandleFunc("/auth/login", s.handleAuthLogin)
	mux.HandleFunc("/auth/callback", s.handleAuthCallback)
	mux.HandleFunc("/auth/logout", s.handleAuthLogout)
	mux.HandleFunc("/search", s.handleSearch)
	mux.HandleFunc("/ayah/", s.handleAyahPage)
	mux.HandleFunc("/compare", s.handleComparePage)
	mux.HandleFunc("/surah", s.handleSurahIndexPage)
	mux.HandleFunc("/surah/", s.handleSurahPage)
	mux.HandleFunc("/juz", s.handleJuzIndexPage)
	mux.HandleFunc("/juz/", s.handleJuzPage)
	mux.HandleFunc("/dashboard", s.handleDashboardPage)
	mux.HandleFunc("/collections", s.handleCollectionsPage)
	mux.HandleFunc("/collections/", s.handleCollectionDetailPage)
	mux.HandleFunc("/collections/items", s.handleCollectionItemsPost)
	mux.HandleFunc("/collections/items/delete", s.handleCollectionItemsDelete)
	mux.HandleFunc("/collections/items/mastered/", s.handleToggleMastered)
	mux.HandleFunc("/admin/login", s.handleAdminLogin)
	mux.HandleFunc("/admin", s.handleAdminIndex)
	mux.HandleFunc("/admin/users", s.handleAdminUsers)
	mux.HandleFunc("/admin/logout", s.handleAdminLogout)
	mux.HandleFunc("/admin/relations", s.handleAdminRelations)
	mux.HandleFunc("/admin/relations/", s.handleAdminRelationEdit)
	mux.HandleFunc("/admin/curation", s.handleAdminCuration)

	mux.HandleFunc("/robots.txt", s.handleRobotsTxt)
	mux.HandleFunc("/sitemap.xml", s.handleSitemap)
	mux.HandleFunc("/llms.txt", s.handleLLMsTxt)

	mux.HandleFunc("/api/ayah/", s.handleAPIAyah)
	mux.HandleFunc("/api/translations", s.handleAPITranslations)
	mux.HandleFunc("/api/relations", s.handleAPIRelations)
	mux.HandleFunc("/api/reader-state", s.handleReaderState)
	mux.HandleFunc("/api/words/", s.handleAPIWords)
	mux.HandleFunc("/api/surah/", s.handleAPISurah)
	mux.HandleFunc("/api/juz/", s.handleAPIJuz)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	addr := "127.0.0.1:" + port
	srv := &http.Server{
		Addr:           addr,
		Handler:        logRequests(mux),
		ReadTimeout:    15 * time.Second,
		WriteTimeout:   30 * time.Second,
		IdleTimeout:    60 * time.Second,
		MaxHeaderBytes: 1 << 20, // 1 MB
	}
	log.Printf("server listening on %s", addr)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}

func (s *server) handlePrivacy(w http.ResponseWriter, r *http.Request) {
	s.render(w, "privacy.html", s.learningData(r, map[string]any{
		"Title":       "Privacy Policy — hifzlink",
		"Description": "Privacy policy for hifzlink, the open-source Quran mutashabihat review tool.",
	}))
}

func (s *server) handleTerms(w http.ResponseWriter, r *http.Request) {
	s.render(w, "terms.html", s.learningData(r, map[string]any{
		"Title":       "Terms of Service — hifzlink",
		"Description": "Terms of service for hifzlink, the open-source Quran mutashabihat review tool.",
	}))
}

func (s *server) handleSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "invalid form", http.StatusBadRequest)
			return
		}
		raw := strings.TrimSpace(r.FormValue("ayah"))
		surah, ayah, err := relations.ParseAyahRef(raw)
		if err != nil {
			lang := sanitizeLang(r.FormValue("lang"))
			http.Redirect(w, r, fmt.Sprintf("/?error=invalid_ref&q=%s&lang=%s", neturl.QueryEscape(raw), lang), http.StatusSeeOther)
			return
		}
		lang := sanitizeLang(r.FormValue("lang"))
		http.Redirect(w, r, withLang(fmt.Sprintf("/ayah/%d/%d", surah, ayah), lang), http.StatusSeeOther)
		return
	}

	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	q := strings.TrimSpace(r.URL.Query().Get("q"))
	lang := pageLang(r)
	categoryFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("category")))

	type pairResult struct {
		Ayah1         string
		Ayah1Name     string
		Ayah1URL      string
		Ayah2         string
		Ayah2Name     string
		Ayah2URL      string
		Category      string
		CategoryLabel string
		Note          string
		CompareURL    string
	}

	categoryOptions := adminCategoryOptionsForLang(pageLang(r))
	categoryLabelMap := make(map[string]string, len(categoryOptions))
	for _, opt := range categoryOptions {
		categoryLabelMap[opt.Key] = opt.Label
	}

	type filterPill struct {
		Label  string
		URL    string
		Active bool
	}

	var results []pairResult
	var filterPills []filterPill
	var queryLabel string
	var errMsg string
	var anchorConnectionsURL string
	var anchorConnectionsRef string

	if q != "" {
		var dbRels []db.Relation
		var err error

		if surahNum, ayahNum, parseErr := relations.ParseAyahRef(q); parseErr == nil {
			anchorConnectionsRef = relations.FormatAyahRef(surahNum, ayahNum)
			anchorConnectionsURL = withLang(fmt.Sprintf("/ayah/%d/%d", surahNum, ayahNum), lang) + "#ayah-related"
			if lang == "id" {
				queryLabel = fmt.Sprintf("pasangan yang memuat ayat %s", relations.FormatAyahRef(surahNum, ayahNum))
			} else {
				queryLabel = fmt.Sprintf("pairs involving %s", relations.FormatAyahRef(surahNum, ayahNum))
			}
			dbRels, err = s.db.ByAyah(surahNum, ayahNum)
		} else if n, atoiErr := strconv.Atoi(q); atoiErr == nil && n >= 1 && n <= 114 {
			if lang == "id" {
				queryLabel = fmt.Sprintf("pasangan di Surah %d: %s", n, s.quran.SurahName(n))
			} else {
				queryLabel = fmt.Sprintf("pairs in Surah %d: %s", n, s.quran.SurahName(n))
			}
			dbRels, err = s.db.BySurah(n)
		} else if n := search.SurahByName(q); n > 0 {
			if lang == "id" {
				queryLabel = fmt.Sprintf("pasangan di Surah %d: %s", n, s.quran.SurahName(n))
			} else {
				queryLabel = fmt.Sprintf("pairs in Surah %d: %s", n, s.quran.SurahName(n))
			}
			dbRels, err = s.db.BySurah(n)
		} else {
			if lang == "id" {
				errMsg = fmt.Sprintf("Pencarian %q belum dikenali. Coba referensi ayat (60:8), nomor surah (60), atau nama surah (Al-Mumtahanah).", q)
			} else {
				errMsg = fmt.Sprintf("Could not interpret %q — try an ayah ref (60:8), surah number (60), or surah name (Al-Mumtahanah).", q)
			}
		}

		if err != nil {
			internalError(w, r, err)
			return
		}

		// Build all results without category filter first.
		var allResults []pairResult
		for _, rel := range dbRels {
			ref1 := relations.FormatAyahRef(rel.Ayah1Surah, rel.Ayah1Ayah)
			ref2 := relations.FormatAyahRef(rel.Ayah2Surah, rel.Ayah2Ayah)
			allResults = append(allResults, pairResult{
				Ayah1:         ref1,
				Ayah1Name:     s.quran.SurahName(rel.Ayah1Surah),
				Ayah1URL:      withLang(fmt.Sprintf("/ayah/%d/%d", rel.Ayah1Surah, rel.Ayah1Ayah), lang),
				Ayah2:         ref2,
				Ayah2Name:     s.quran.SurahName(rel.Ayah2Surah),
				Ayah2URL:      withLang(fmt.Sprintf("/ayah/%d/%d", rel.Ayah2Surah, rel.Ayah2Ayah), lang),
				Category:      rel.Category,
				CategoryLabel: categoryLabelMap[rel.Category],
				Note:          rel.Note,
				CompareURL:    withLang(fmt.Sprintf("/compare?ayah1=%s&ayah2=%s", ref1, ref2), lang),
			})
		}

		// Build filter pills from distinct categories present in results.
		seen := map[string]bool{}
		var presentCategories []string
		for _, r := range allResults {
			if r.Category != "" && !seen[r.Category] {
				seen[r.Category] = true
				presentCategories = append(presentCategories, r.Category)
			}
		}
		if len(presentCategories) >= 1 {
			baseURL := fmt.Sprintf("/search?q=%s&lang=%s", neturl.QueryEscape(q), lang)
			filterPills = append(filterPills, filterPill{Label: "All", URL: baseURL, Active: categoryFilter == ""})
			for _, opt := range categoryOptions {
				if seen[opt.Key] {
					filterPills = append(filterPills, filterPill{
						Label:  opt.Label,
						URL:    baseURL + "&category=" + opt.Key,
						Active: categoryFilter == opt.Key,
					})
				}
			}
		}

		// Apply category filter.
		if categoryFilter != "" {
			for _, r := range allResults {
				if strings.ToLower(r.Category) == categoryFilter {
					results = append(results, r)
				}
			}
		} else {
			results = allResults
		}
	}

	s.render(w, "search.html", s.learningData(r, map[string]any{
		"Title":                "Search pairs",
		"Description":          "Search for Quran verses and find their mutashabihat — similar verses that are easy to confuse. Try it yourself at hifz.click.",
		"Query":                q,
		"QueryLabel":           queryLabel,
		"Results":              results,
		"ErrMsg":               errMsg,
		"FilterPills":          filterPills,
		"CategoryFilter":       categoryFilter,
		"CategoryLabelMap":     categoryLabelMap,
		"AnchorConnectionsURL": anchorConnectionsURL,
		"AnchorConnectionsRef": anchorConnectionsRef,
	}))
}

func (s *server) handleAyahPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	surah, ayah, err := parsePathInts(r.URL.Path, "/ayah/")
	if err != nil {
		s.renderNotFound(w, r, "Ayah not found", "That ayah reference is not valid. Use the format surah:ayah (e.g. 60:8).")
		return
	}

	a, ok := s.quran.Get(surah, ayah)
	if !ok {
		s.renderNotFound(w, r, fmt.Sprintf("Ayah %d:%d not found", surah, ayah), "This ayah does not exist in the dataset. Double-check the surah and ayah numbers.")
		return
	}

	related, err := s.rels.RelatedAyahs(surah, ayah)
	if err != nil {
		internalError(w, r, err)
		return
	}
	lang := pageLang(r)
	related = s.withTranslations(lang, related)
	ayahTranslation := s.translationFor(lang, surah, ayah)

	var collections []db.Collection
	if sess, ok := s.currentSession(r); ok {
		if cols, err := s.db.Collections(sess.UserID); err == nil {
			collections = cols
		}
	}

	tafsirContent := s.tafsirFor(lang, surah, ayah)

	// Fetch verse data from QF Content API (audio, Uthmani text).
	var qfAudioURL string
	if s.qf != nil {
		verseKey := fmt.Sprintf("%d:%d", surah, ayah)
		if vd, err := s.qf.FetchVerse(verseKey, 7); err != nil {
			log.Printf("qfclient: verse %s: %v", verseKey, err)
		} else {
			qfAudioURL = vd.AudioURL
		}
	}

	langCopy := ayahCopy(lang)
	ref := relations.FormatAyahRef(surah, ayah)
	sharePath := fmt.Sprintf("/ayah/%d/%d", surah, ayah)
	canonicalPath := withLang(sharePath, lang)
	pageTitle := fmt.Sprintf("Ayah %s · %s | hifzlink", ref, a.SurahName)
	description := fmt.Sprintf("Read Ayah %s from Surah %s, with its translation, tafsir, and related verses.", ref, a.SurahName)
	if lang == "id" {
		pageTitle = fmt.Sprintf("Ayat %s · %s | hifzlink", ref, a.SurahName)
		description = fmt.Sprintf("Baca Ayat %s dari Surah %s, beserta terjemahan, tafsir, dan ayat yang mirip.", ref, a.SurahName)
	}
	viewData := s.learningData(r, map[string]any{
		"Title":           pageTitle,
		"Description":     description,
		"AyahUI":          langCopy,
		"AyahRef":         relations.FormatAyahRef(surah, ayah),
		"Ayah":            a,
		"AyahTranslation": ayahTranslation,
		"AyahTafsir":      tafsirContent,
		"TafsirSource":    tafsirSourceLabel(lang),
		"Related":         related,
		"SurahName":       a.SurahName,
		"Collections":     collections,
		"SaveStatus":      ayahSaveStatus(r.URL.Query().Get("saved"), lang),
		"QFAudioURL":      qfAudioURL,
		"JSONLD": breadcrumbJSONLD("https://"+r.Host, []breadcrumbItem{
			{Name: "Home", Path: withLang("/", lang)},
			{Name: a.SurahName, Path: fmt.Sprintf("/surah/%d", surah)},
			{Name: ref, Path: canonicalPath},
		}),
	})
	viewData["SurahURL"] = withLang(fmt.Sprintf("/surah/%d", surah), lang)
	viewData["JuzURL"] = withLang(fmt.Sprintf("/juz/%d", a.Juz), lang)
	viewData["ShareURL"] = canonicalPath
	viewData["CanonicalURL"] = "https://" + r.Host + canonicalPath
	viewData["OGImageAlt"] = "HifzLink social card about reviewing similar Quran verses"
	s.render(w, "ayah.html", viewData)
}

func (s *server) handleComparePage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	a1 := r.URL.Query().Get("ayah1")
	if targets := r.URL.Query()["ayah2"]; len(targets) > 1 {
		s.handleMultiComparePage(w, r, a1, targets)
		return
	}
	a2 := r.URL.Query().Get("ayah2")
	s1, y1, err := relations.ParseAyahRef(a1)
	if err != nil {
		http.Error(w, "invalid ayah1", http.StatusBadRequest)
		return
	}
	s2, y2, err := relations.ParseAyahRef(a2)
	if err != nil {
		http.Error(w, "invalid ayah2", http.StatusBadRequest)
		return
	}

	ayah1, ok1 := s.quran.Get(s1, y1)
	ayah2, ok2 := s.quran.Get(s2, y2)
	if !ok1 || !ok2 {
		s.renderNotFound(w, r, "Ayah not found", "One or both ayah references in this comparison do not exist in the dataset.")
		return
	}

	var collections []db.Collection
	var savedItemID int64
	var savedItemMastered bool
	if sess, ok := s.currentSession(r); ok {
		if cols, err := s.db.Collections(sess.UserID); err == nil {
			collections = cols
		}
		if saved, found, _ := s.db.FindSavedRelation(sess.UserID, s1, y1, s2, y2); found {
			savedItemID = saved.ID
			savedItemMastered = saved.Mastered
		}
	}

	var diff1, diff2 template.HTML
	rel, relFound, _ := s.db.ByPair(s1, y1, s2, y2)
	if relFound && rel.Highlights != "" {
		h := parseHighlights(rel.Highlights)
		if rel.Ayah1Surah != s1 || rel.Ayah1Ayah != y1 {
			h.Ayah1, h.Ayah2 = h.Ayah2, h.Ayah1
		}
		diff1 = applyHighlights(ayah1.TextAR, h.Ayah1)
		diff2 = applyHighlights(ayah2.TextAR, h.Ayah2)
	} else {
		diff1, diff2 = diffHighlight(ayah1.TextAR, ayah2.TextAR)
	}

	type relatedPairView struct {
		Ref1       string
		Ref2       string
		CompareURL string
		Category   string
	}

	var relatedPairs []relatedPairView
	lang := pageLang(r)
	seen := map[string]bool{
		fmt.Sprintf("%d:%d-%d:%d", s1, y1, s2, y2): true,
		fmt.Sprintf("%d:%d-%d:%d", s2, y2, s1, y1): true,
	}
	addRelated := func(rels []db.Relation) {
		for _, rel := range rels {
			key := fmt.Sprintf("%d:%d-%d:%d", rel.Ayah1Surah, rel.Ayah1Ayah, rel.Ayah2Surah, rel.Ayah2Ayah)
			if seen[key] {
				continue
			}
			seen[key] = true
			ref1 := relations.FormatAyahRef(rel.Ayah1Surah, rel.Ayah1Ayah)
			ref2 := relations.FormatAyahRef(rel.Ayah2Surah, rel.Ayah2Ayah)
			relatedPairs = append(relatedPairs, relatedPairView{
				Ref1:       ref1,
				Ref2:       ref2,
				CompareURL: withLang(fmt.Sprintf("/compare?ayah1=%s&ayah2=%s", ref1, ref2), lang),
				Category:   categoryDisplayLabel(rel.Category, lang),
			})
		}
	}
	if rels1, err := s.db.ByAyah(s1, y1); err == nil {
		addRelated(rels1)
	}
	if rels2, err := s.db.ByAyah(s2, y2); err == nil {
		addRelated(rels2)
	}

	ref1str := relations.FormatAyahRef(s1, y1)
	ref2str := relations.FormatAyahRef(s2, y2)
	compareData := map[string]any{
		"Title":       fmt.Sprintf("Compare %s and %s | hifzlink", ref1str, ref2str),
		"Description": fmt.Sprintf("Compare %s %s and %s %s to see what is shared and what changes.", ayah1.SurahName, ref1str, ayah2.SurahName, ref2str),
		"JSONLD": breadcrumbJSONLD("https://"+r.Host, []breadcrumbItem{
			{Name: "Home", Path: "/"},
			{Name: fmt.Sprintf("%s vs %s", ref1str, ref2str), Path: fmt.Sprintf("/compare?ayah1=%s&ayah2=%s", ref1str, ref2str)},
		}),
		"Ayah1":             ayah1,
		"Ayah1Translation":  s.translationFor(pageLang(r), s1, y1),
		"Ayah2":             ayah2,
		"Ayah2Translation":  s.translationFor(pageLang(r), s2, y2),
		"Ref1":              ref1str,
		"Ref2":              ref2str,
		"DiffText1":         diff1,
		"DiffText2":         diff2,
		"Collections":       collections,
		"SaveStatus":        collectionStatusMessage(r.URL.Query().Get("saved")),
		"RelatedPairs":      relatedPairs,
		"SavedItemID":       savedItemID,
		"SavedItemMastered": savedItemMastered,
	}
	if lang == "id" {
		compareData["Title"] = fmt.Sprintf("Bandingkan ayat %s dan %s | hifzlink", ref1str, ref2str)
		compareData["Description"] = fmt.Sprintf("Bandingkan %s %s dan %s %s. Temukan lafaz yang sama dan bagian yang berubah.", ayah1.SurahName, ref1str, ayah2.SurahName, ref2str)
	}
	if relFound {
		compareData["RelationCategoryLabel"] = categoryDisplayLabel(rel.Category, lang)
		compareData["RelationCategoryDescription"] = categoryDescription(rel.Category, lang)
		compareData["AdminEditURL"] = fmt.Sprintf("/admin/relations/%d/edit", rel.ID)
		compareData["RelationUpdatedAt"] = formatUpdatedAt(rel.UpdatedAt)
		compareData["RelationNote"] = rel.Note
	}
	viewData := s.learningData(r, compareData)
	sharePath := fmt.Sprintf("/compare?ayah1=%s&ayah2=%s", neturl.QueryEscape(ref1str), neturl.QueryEscape(ref2str))
	viewData["ShareURL"] = withLang(sharePath, lang)
	viewData["CanonicalURL"] = "https://" + r.Host + withLang(sharePath, lang)
	viewData["OGImageAlt"] = "HifzLink social card about reviewing similar Quran verses"
	s.render(w, "compare.html", viewData)
}

type dashboardItemView struct {
	ItemType     string
	CollectionID int64
	Collection   string
	Ref1         string
	Ref2         string
	PrimaryURL   string
	SecondaryURL string
	CreatedAt    string
	Mastered     bool
	Note         string
}

func (s *server) handleDashboardPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	sess, loggedIn := s.currentSession(r)
	if !loggedIn {
		http.Redirect(w, r, "/auth/login", http.StatusSeeOther)
		return
	}

	collections, err := s.db.RecentCollections(6, sess.UserID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	recentItems, err := s.db.RecentCollectionItems(6, sess.UserID)
	if err != nil {
		internalError(w, r, err)
		return
	}

	lang := pageLang(r)

	items := make([]dashboardItemView, 0, len(recentItems))
	var resumeItem dashboardItemView

	for _, item := range recentItems {
		ref1 := relations.FormatAyahRef(item.Ayah1Surah, item.Ayah1Ayah)
		view := dashboardItemView{
			ItemType:     item.ItemType,
			CollectionID: item.Collection,
			Collection:   item.CollectionName,
			Ref1:         ref1,
			CreatedAt:    formatTimestamp(item.CreatedAt),
			Note:         item.Note,
			PrimaryURL:   withLang(fmt.Sprintf("/ayah/%d/%d", item.Ayah1Surah, item.Ayah1Ayah), lang),
			Mastered:     item.Mastered,
		}
		if item.ItemType == "relation" {
			ref2 := relations.FormatAyahRef(item.Ayah2Surah, item.Ayah2Ayah)
			view.Ref2 = ref2
			view.SecondaryURL = withLang(fmt.Sprintf("/compare?ayah1=%s&ayah2=%s", ref1, ref2), lang)
		}
		items = append(items, view)
	}
	hasSavedItems := len(items) > 0
	if hasSavedItems {
		resumeItem = items[0]
		items = items[1:]
	}

	allCollections, err := s.db.Collections(sess.UserID)
	if err != nil {
		internalError(w, r, err)
		return
	}

	savedPairsCount, err := s.db.CountSavedPairs(sess.UserID)
	if err != nil {
		internalError(w, r, err)
		return
	}

	s.render(w, "dashboard.html", s.learningData(r, map[string]any{
		"Title":             "Dashboard",
		"Description":       "Resume your Quran review and organize similar ayat.",
		"NoIndex":           true,
		"DashboardPage":     true,
		"RecentCollections": toCollectionViews(collections),
		"CollectionsCount":  len(allCollections),
		"RecentItems":       items,
		"ResumeItem":        resumeItem,
		"HasSavedItems":     hasSavedItems,
		"SavedPairsCount":   savedPairsCount,
		"StatusNotice":      collectionStatusMessage(r.URL.Query().Get("status")),
	}))
}

func (s *server) handleCollectionsPage(w http.ResponseWriter, r *http.Request) {
	sess, loggedIn := s.currentSession(r)
	if !loggedIn {
		http.Redirect(w, r, "/auth/login", http.StatusSeeOther)
		return
	}

	switch r.Method {
	case http.MethodGet:
		collections, err := s.db.Collections(sess.UserID)
		if err != nil {
			internalError(w, r, err)
			return
		}
		s.render(w, "collections.html", s.learningData(r, map[string]any{
			"Title":        "Collections",
			"NoIndex":      true,
			"Collections":  toCollectionViews(collections),
			"StatusNotice": collectionStatusMessage(r.URL.Query().Get("status")),
		}))
		return
	case http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "invalid form", http.StatusBadRequest)
			return
		}
		if !s.validateCSRFToken(r, s.csrfTokenFor(sess.ID)) {
			http.Error(w, "invalid CSRF token", http.StatusForbidden)
			return
		}
		name := strings.TrimSpace(r.FormValue("name"))
		description := strings.TrimSpace(r.FormValue("description"))
		lang := sanitizeLang(r.FormValue("lang"))
		if name == "" {
			collections, _ := s.db.Collections(sess.UserID)
			s.render(w, "collections.html", s.learningData(r, map[string]any{
				"Title":           "Collections",
				"NoIndex":         true,
				"Collections":     toCollectionViews(collections),
				"StatusNotice":    "",
				"CollectionError": "Collection name is required.",
				"FormName":        name,
				"FormDescription": description,
			}))
			return
		}

		_, err := s.db.CreateCollection(name, description, sess.UserID)
		if err != nil {
			collections, _ := s.db.Collections(sess.UserID)
			s.render(w, "collections.html", s.learningData(r, map[string]any{
				"Title":           "Collections",
				"NoIndex":         true,
				"Collections":     toCollectionViews(collections),
				"CollectionError": "Collection name already exists or is invalid.",
				"FormName":        name,
				"FormDescription": description,
			}))
			return
		}
		http.Redirect(w, r, withLang("/dashboard?status=created", lang), http.StatusSeeOther)
		return
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

type collectionItemView struct {
	ID            int64
	ItemType      string
	ItemTypeLabel string
	Surah1        int
	Ayah1         int
	Surah2        int
	Ayah2         int
	Ref1          string
	Ref2          string
	Surah1Name    string
	Surah2Name    string
	Arabic1       string
	Arabic2       string
	Translation1  string
	Translation2  string
	CompareURL    string
	Note          string
	CreatedAt     string
}

func (s *server) handleCollectionDetailPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	sess, loggedIn := s.currentSession(r)
	if !loggedIn {
		http.Redirect(w, r, "/auth/login", http.StatusSeeOther)
		return
	}

	idPath := strings.Trim(strings.TrimPrefix(r.URL.Path, "/collections/"), "/")
	if idPath == "" {
		http.NotFound(w, r)
		return
	}
	id, err := strconv.ParseInt(idPath, 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	collection, err := s.db.CollectionByID(id, sess.UserID)
	if err != nil {
		s.renderNotFound(w, r, "Collection not found", "This collection does not exist.")
		return
	}
	items, err := s.db.CollectionItems(id)
	if err != nil {
		internalError(w, r, err)
		return
	}

	lang := pageLang(r)
	viewItems := make([]collectionItemView, 0, len(items))
	for _, item := range items {
		if item.ItemType == "ayah" {
			a1, ok := s.quran.Get(item.Ayah1Surah, item.Ayah1Ayah)
			if !ok {
				continue
			}
			viewItems = append(viewItems, collectionItemView{
				ID:            item.ID,
				ItemType:      item.ItemType,
				ItemTypeLabel: collectionItemTypeLabel(item.ItemType),
				Surah1:        item.Ayah1Surah,
				Ayah1:         item.Ayah1Ayah,
				Ref1:          relations.FormatAyahRef(item.Ayah1Surah, item.Ayah1Ayah),
				Surah1Name:    a1.SurahName,
				Arabic1:       a1.TextAR,
				Translation1:  s.translationFor(lang, item.Ayah1Surah, item.Ayah1Ayah),
				Note:          item.Note,
				CreatedAt:     formatTimestamp(item.CreatedAt),
			})
			continue
		}
		a1, ok1 := s.quran.Get(item.Ayah1Surah, item.Ayah1Ayah)
		a2, ok2 := s.quran.Get(item.Ayah2Surah, item.Ayah2Ayah)
		if !ok1 || !ok2 {
			continue
		}
		ref1 := relations.FormatAyahRef(item.Ayah1Surah, item.Ayah1Ayah)
		ref2 := relations.FormatAyahRef(item.Ayah2Surah, item.Ayah2Ayah)
		viewItems = append(viewItems, collectionItemView{
			ID:            item.ID,
			ItemType:      item.ItemType,
			ItemTypeLabel: collectionItemTypeLabel(item.ItemType),
			Surah1:        item.Ayah1Surah,
			Ayah1:         item.Ayah1Ayah,
			Surah2:        item.Ayah2Surah,
			Ayah2:         item.Ayah2Ayah,
			Ref1:          ref1,
			Ref2:          ref2,
			Surah1Name:    a1.SurahName,
			Surah2Name:    a2.SurahName,
			Arabic1:       a1.TextAR,
			Arabic2:       a2.TextAR,
			Translation1:  s.translationFor(lang, item.Ayah1Surah, item.Ayah1Ayah),
			Translation2:  s.translationFor(lang, item.Ayah2Surah, item.Ayah2Ayah),
			CompareURL:    withLang(fmt.Sprintf("/compare?ayah1=%s&ayah2=%s", ref1, ref2), lang),
			Note:          item.Note,
			CreatedAt:     formatTimestamp(item.CreatedAt),
		})
	}

	s.render(w, "collection-detail.html", s.learningData(r, map[string]any{
		"Title":        collection.Name,
		"NoIndex":      true,
		"Collection":   toCollectionView(collection),
		"Items":        viewItems,
		"StatusNotice": collectionStatusMessage(r.URL.Query().Get("status")),
	}))
}

func (s *server) handleCollectionItemsPost(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	sess, loggedIn := s.currentSession(r)
	if !loggedIn {
		http.Error(w, "login required", http.StatusUnauthorized)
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

	collectionID, err := strconv.ParseInt(strings.TrimSpace(r.FormValue("collection_id")), 10, 64)
	if err != nil || collectionID <= 0 {
		http.Error(w, "invalid collection", http.StatusBadRequest)
		return
	}

	// Verify the collection belongs to the current user.
	if _, err := s.db.CollectionByID(collectionID, sess.UserID); err != nil {
		http.Error(w, "collection not found", http.StatusNotFound)
		return
	}
	itemType := strings.ToLower(strings.TrimSpace(r.FormValue("item_type")))
	note := strings.TrimSpace(r.FormValue("note"))
	lang := sanitizeLang(r.FormValue("lang"))

	ayah1S, ayah1A, err := relations.ParseAyahRef(strings.TrimSpace(r.FormValue("ayah1")))
	if err != nil {
		http.Error(w, "invalid ayah1", http.StatusBadRequest)
		return
	}
	if _, ok := s.quran.Get(ayah1S, ayah1A); !ok {
		http.Error(w, "ayah1 not found", http.StatusBadRequest)
		return
	}

	item := db.CollectionItem{
		Collection: collectionID,
		ItemType:   itemType,
		Ayah1Surah: ayah1S,
		Ayah1Ayah:  ayah1A,
		Note:       note,
	}
	if itemType == "relation" {
		ayah2S, ayah2A, err := relations.ParseAyahRef(strings.TrimSpace(r.FormValue("ayah2")))
		if err != nil {
			http.Error(w, "invalid ayah2", http.StatusBadRequest)
			return
		}
		if _, ok := s.quran.Get(ayah2S, ayah2A); !ok {
			http.Error(w, "ayah2 not found", http.StatusBadRequest)
			return
		}
		if ayahComesAfter(ayah1S, ayah1A, ayah2S, ayah2A) {
			ayah1S, ayah2S = ayah2S, ayah1S
			ayah1A, ayah2A = ayah2A, ayah1A
		}
		item.Ayah1Surah = ayah1S
		item.Ayah1Ayah = ayah1A
		item.Ayah2Surah = ayah2S
		item.Ayah2Ayah = ayah2A
	} else if itemType != "ayah" {
		http.Error(w, "invalid item type", http.StatusBadRequest)
		return
	}

	inserted, err := s.db.AddCollectionItem(item)
	if err != nil {
		internalError(w, r, err)
		return
	}

	returnTo := strings.TrimSpace(r.FormValue("return_to"))
	if returnTo == "" || !isSafeRedirect(returnTo) {
		returnTo = fmt.Sprintf("/collections/%d", collectionID)
	}
	statusCode := "saved"
	if !inserted {
		statusCode = "duplicate"
	}
	redirectWithSaved := addQueryParam(returnTo, "saved", statusCode)
	http.Redirect(w, r, withLang(redirectWithSaved, lang), http.StatusSeeOther)
}

func (s *server) handleCollectionItemsDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	sess, loggedIn := s.currentSession(r)
	if !loggedIn {
		http.Error(w, "login required", http.StatusUnauthorized)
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

	itemID, err := strconv.ParseInt(strings.TrimSpace(r.FormValue("item_id")), 10, 64)
	if err != nil || itemID <= 0 {
		http.Error(w, "invalid item", http.StatusBadRequest)
		return
	}
	collectionID, err := strconv.ParseInt(strings.TrimSpace(r.FormValue("collection_id")), 10, 64)
	if err != nil || collectionID <= 0 {
		http.Error(w, "invalid collection", http.StatusBadRequest)
		return
	}
	lang := sanitizeLang(r.FormValue("lang"))
	if err := s.db.DeleteCollectionItemForUser(itemID, sess.UserID); err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	http.Redirect(w, r, withLang(fmt.Sprintf("/collections/%d?status=removed", collectionID), lang), http.StatusSeeOther)
}

type surahIndexItem struct {
	Number        int
	Name          string
	RelationCount int
}

type juzIndexItem struct {
	Number        int
	RelationCount int
}

func (s *server) handleSurahIndexPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	counts, err := s.db.RelationCountBySurah()
	if err != nil {
		internalError(w, r, err)
		return
	}

	items := make([]surahIndexItem, 114)
	for i := 1; i <= 114; i++ {
		items[i-1] = surahIndexItem{
			Number:        i,
			Name:          s.quran.SurahName(i),
			RelationCount: counts[i],
		}
	}

	s.render(w, "surah-index.html", s.learningData(r, map[string]any{
		"Title":       "Browse by Surah",
		"Description": "Browse all 114 surahs and their mutashabihat relations. Try it yourself at hifz.click.",
		"Surahs":      items,
		"JSONLD":      breadcrumbJSONLD("https://"+r.Host, []breadcrumbItem{{Name: "Home", Path: "/"}, {Name: "Surah", Path: "/surah"}}),
	}))
}

func (s *server) handleJuzIndexPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Compute juz relation counts from all relations via quran store.
	allRels, err := s.db.All()
	if err != nil {
		internalError(w, r, err)
		return
	}

	counts := make(map[int]int)
	seen := make(map[string]bool)
	for _, rel := range allRels {
		a1, ok1 := s.quran.Get(rel.Ayah1Surah, rel.Ayah1Ayah)
		a2, ok2 := s.quran.Get(rel.Ayah2Surah, rel.Ayah2Ayah)
		if !ok1 || !ok2 {
			continue
		}
		key1 := fmt.Sprintf("%d:%d", rel.ID, a1.Juz)
		if !seen[key1] {
			counts[a1.Juz]++
			seen[key1] = true
		}
		key2 := fmt.Sprintf("%d:%d", rel.ID, a2.Juz)
		if !seen[key2] {
			counts[a2.Juz]++
			seen[key2] = true
		}
	}

	items := make([]juzIndexItem, 30)
	for i := 1; i <= 30; i++ {
		items[i-1] = juzIndexItem{Number: i, RelationCount: counts[i]}
	}

	s.render(w, "juz-index.html", s.learningData(r, map[string]any{
		"Title":       "Browse by Juz",
		"Description": "Browse mutashabihat relations across all 30 juz of the Quran. Try it yourself at hifz.click.",
		"Juzs":        items,
		"JSONLD":      breadcrumbJSONLD("https://"+r.Host, []breadcrumbItem{{Name: "Home", Path: "/"}, {Name: "Juz", Path: "/juz"}}),
	}))
}

func (s *server) handleSurahPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	surah, err := parseSingleIntPath(r.URL.Path, "/surah/", "")
	if err != nil || surah < 1 || surah > 114 {
		http.NotFound(w, r)
		return
	}

	pairs, err := s.rels.PairsBySurah(surah)
	if err != nil {
		internalError(w, r, err)
		return
	}

	data := map[string]any{
		"Title":           fmt.Sprintf("Surah %d (%s) Relations", surah, s.quran.SurahName(surah)),
		"Description":     fmt.Sprintf("Browse mutashabihat relations in Surah %d: %s. Try it yourself at hifz.click.", surah, s.quran.SurahName(surah)),
		"Surah":           surah,
		"SurahName":       s.quran.SurahName(surah),
		"SurahArabicName": s.quran.ArabicName(surah),
		"AyahCount":       s.quran.AyahCount(surah),
		"RevelationPlace": s.quran.RevelationPlace(surah),
		"Pairs":           pairs,
		"PairCount":       len(pairs),
		"JSONLD": breadcrumbJSONLD("https://"+r.Host, []breadcrumbItem{
			{Name: "Home", Path: "/"},
			{Name: "Surah", Path: "/surah"},
			{Name: s.quran.SurahName(surah), Path: fmt.Sprintf("/surah/%d", surah)},
		}),
	}
	if surah > 1 {
		data["PrevSurah"] = surah - 1
		data["PrevSurahName"] = s.quran.SurahName(surah - 1)
	}
	if surah < 114 {
		data["NextSurah"] = surah + 1
		data["NextSurahName"] = s.quran.SurahName(surah + 1)
	}
	s.render(w, "surah-detail.html", s.learningData(r, data))
}

func (s *server) handleJuzPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	juz, err := parseSingleIntPath(r.URL.Path, "/juz/", "")
	if err != nil || juz < 1 || juz > 30 {
		http.NotFound(w, r)
		return
	}

	pairs, err := s.rels.PairsByJuz(juz)
	if err != nil {
		internalError(w, r, err)
		return
	}

	juzStartSurah, juzStartAyah := s.quran.JuzFirstAyah(juz)
	juzStartName := s.quran.SurahName(juzStartSurah)

	s.render(w, "juz.html", s.learningData(r, map[string]any{
		"Title":         fmt.Sprintf("Juz %d Relations", juz),
		"Description":   fmt.Sprintf("Browse mutashabihat relations in Juz %d. Try it yourself at hifz.click.", juz),
		"Juz":           juz,
		"JuzStartSurah": juzStartSurah,
		"JuzStartAyah":  juzStartAyah,
		"JuzStartName":  juzStartName,
		"Pairs":         pairs,
		"JSONLD": breadcrumbJSONLD("https://"+r.Host, []breadcrumbItem{
			{Name: "Home", Path: "/"},
			{Name: "Juz", Path: "/juz"},
			{Name: fmt.Sprintf("Juz %d", juz), Path: fmt.Sprintf("/juz/%d", juz)},
		}),
	}))
}

// handleToggleMastered handles POST /collections/items/mastered/{id}.
func (s *server) handleToggleMastered(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	sess, ok := s.currentSession(r)
	if !ok {
		http.Redirect(w, r, "/auth/login", http.StatusSeeOther)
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

	trimmed := strings.TrimPrefix(r.URL.Path, "/collections/items/mastered/")
	itemID, err := strconv.ParseInt(strings.TrimSpace(trimmed), 10, 64)
	if err != nil || itemID <= 0 {
		http.NotFound(w, r)
		return
	}

	if err := s.db.ToggleMastered(itemID, sess.UserID); err != nil {
		internalError(w, r, err)
		return
	}

	returnTo := r.FormValue("return_to")
	if !isSafeRedirect(returnTo) {
		returnTo = "/dashboard"
	}
	http.Redirect(w, r, returnTo, http.StatusSeeOther)
}

func (s *server) handleAdminRelations(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	switch r.Method {
	case http.MethodGet:
		s.renderAdminRelationsPage(w, r, nil)
		return
	case http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "invalid form", http.StatusBadRequest)
			return
		}
		if !s.validateCSRFToken(r, s.csrfTokenFor(s.adminToken)) {
			http.Error(w, "invalid CSRF token", http.StatusForbidden)
			return
		}

		lang := sanitizeLang(r.FormValue("lang"))
		action := strings.ToLower(strings.TrimSpace(r.FormValue("action")))

		switch action {
		case "add":
			ayah1 := strings.TrimSpace(r.FormValue("ayah1"))
			ayah2 := strings.TrimSpace(r.FormValue("ayah2"))
			note := strings.TrimSpace(r.FormValue("note"))
			category := strings.TrimSpace(r.FormValue("category"))
			if err := s.rels.AddWithCategory(ayah1, ayah2, note, category, "manual"); err != nil {
				s.renderAdminRelationsPage(w, r, map[string]any{
					"AdminError":   adminErrorMessage(err),
					"FormAyah1":    ayah1,
					"FormAyah2":    ayah2,
					"FormNote":     note,
					"FormCategory": category,
				})
				return
			}
			http.Redirect(w, r, withLang("/admin/relations?status=added", lang), http.StatusSeeOther)
			return
		case "edit":
			idValue := strings.TrimSpace(r.FormValue("id"))
			id, err := strconv.ParseInt(idValue, 10, 64)
			if err != nil {
				s.renderAdminRelationsPage(w, r, map[string]any{
					"AdminError": "invalid relation id",
				})
				return
			}
			ayah1 := strings.TrimSpace(r.FormValue("ayah1"))
			ayah2 := strings.TrimSpace(r.FormValue("ayah2"))
			note := strings.TrimSpace(r.FormValue("note"))
			category := strings.TrimSpace(r.FormValue("category"))
			// Only update highlights if the user interacted with the word picker.
			// highlights_current carries the existing value as a fallback.
			highlights := r.FormValue("highlights_current")
			if r.FormValue("highlights_modified") == "1" {
				highlights = buildHighlightsJSON(r.FormValue("highlights_ayah1"), r.FormValue("highlights_ayah2"))
			}
			if err := s.rels.UpdateByID(id, ayah1, ayah2, note, category, highlights, s.adminUser); err != nil {
				s.renderAdminRelationsPage(w, r, map[string]any{
					"AdminError": adminErrorMessage(err),
				})
				return
			}
			http.Redirect(w, r, withLang("/admin/relations?status=edited", lang), http.StatusSeeOther)
			return
		case "set_reviewed":
			idValue := strings.TrimSpace(r.FormValue("id"))
			id, err := strconv.ParseInt(idValue, 10, 64)
			if err != nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				fmt.Fprint(w, `{"error":"invalid id"}`)
				return
			}
			reviewed := r.FormValue("reviewed") == "1"
			if err := s.rels.SetReviewed(id, reviewed, s.adminUser); err != nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusInternalServerError)
				fmt.Fprint(w, `{"error":"update failed"}`)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"ok":true,"reviewed":%v}`, reviewed)
			return
		case "delete":
			idValue := strings.TrimSpace(r.FormValue("id"))
			id, err := strconv.ParseInt(idValue, 10, 64)
			if err != nil {
				s.renderAdminRelationsPage(w, r, map[string]any{
					"AdminError": "invalid relation id",
				})
				return
			}
			if err := s.rels.DeleteByID(id); err != nil {
				s.renderAdminRelationsPage(w, r, map[string]any{
					"AdminError": adminErrorMessage(err),
				})
				return
			}
			http.Redirect(w, r, withLang("/admin/relations?status=deleted", lang), http.StatusSeeOther)
			return
		default:
			s.renderAdminRelationsPage(w, r, map[string]any{
				"AdminError": "invalid action",
			})
			return
		}
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleAdminRelationEdit handles GET /admin/relations/{id}/edit and POST /admin/relations/{id}/edit.
func (s *server) handleAdminRelationEdit(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	// Parse id from /admin/relations/{id}/edit
	trimmed := strings.TrimPrefix(r.URL.Path, "/admin/relations/")
	trimmed = strings.TrimSuffix(trimmed, "/edit")
	id, err := strconv.ParseInt(strings.TrimSpace(trimmed), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}

	returnCategory := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("return_category")))
	lang := pageLang(r)

	backURL := withLang("/admin/relations", lang)
	if returnCategory != "" {
		backURL = withLang("/admin/relations?category="+returnCategory, lang)
	}

	switch r.Method {
	case http.MethodGet:
		rel, ok, err := s.rels.RelationByID(id)
		if err != nil {
			internalError(w, r, err)
			return
		}
		if !ok {
			s.renderNotFound(w, r, "Relation not found", "This relation does not exist.")
			return
		}

		var w1, w2 []string
		var diff1, diff2 template.HTML
		s1, y1, err1 := relations.ParseAyahRef(rel.Ayah1)
		s2, y2, err2 := relations.ParseAyahRef(rel.Ayah2)
		if err1 == nil && err2 == nil {
			a1, ok1 := s.quran.Get(s1, y1)
			a2, ok2 := s.quran.Get(s2, y2)
			if ok1 {
				w1 = strings.Fields(a1.TextAR)
			}
			if ok2 {
				w2 = strings.Fields(a2.TextAR)
			}
			if ok1 && ok2 {
				if rel.Highlights != "" {
					h := parseHighlights(rel.Highlights)
					diff1 = applyHighlights(a1.TextAR, h.Ayah1)
					diff2 = applyHighlights(a2.TextAR, h.Ayah2)
				} else {
					diff1, diff2 = diffHighlight(a1.TextAR, a2.TextAR)
				}
			}
		}

		categoryOptions := adminCategoryOptionsForLang(pageLang(r))
		s.render(w, "admin-edit.html", s.learningData(r, map[string]any{
			"Title":             "Edit Relation",
			"NoIndex":           true,
			"Relation":          rel,
			"RelationUpdatedAt": formatUpdatedAt(rel.UpdatedAt),
			"DiffText1":         diff1,
			"DiffText2":         diff2,
			"Ayah1Words":        w1,
			"Ayah2Words":        w2,
			"CategoryOptions":   categoryOptions,
			"BackURL":           backURL,
			"ReturnCategory":    returnCategory,
			"AdminError":        "",
		}))

	case http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "invalid form", http.StatusBadRequest)
			return
		}
		if !s.validateCSRFToken(r, s.csrfTokenFor(s.adminToken)) {
			http.Error(w, "invalid CSRF token", http.StatusForbidden)
			return
		}

		returnCat := strings.ToLower(strings.TrimSpace(r.FormValue("return_category")))
		postLang := sanitizeLang(r.FormValue("lang"))

		ayah1 := strings.TrimSpace(r.FormValue("ayah1"))
		ayah2 := strings.TrimSpace(r.FormValue("ayah2"))
		note := strings.TrimSpace(r.FormValue("note"))
		category := strings.TrimSpace(r.FormValue("category"))
		highlights := r.FormValue("highlights_current")
		if r.FormValue("highlights_modified") == "1" {
			highlights = buildHighlightsJSON(r.FormValue("highlights_ayah1"), r.FormValue("highlights_ayah2"))
		}

		if err := s.rels.UpdateByID(id, ayah1, ayah2, note, category, highlights, s.adminUser); err != nil {
			rel, _, _ := s.rels.RelationByID(id)
			var w1, w2 []string
			s1, y1, err1 := relations.ParseAyahRef(ayah1)
			s2, y2, err2 := relations.ParseAyahRef(ayah2)
			if err1 == nil && err2 == nil {
				if a1, ok1 := s.quran.Get(s1, y1); ok1 {
					w1 = strings.Fields(a1.TextAR)
				}
				if a2, ok2 := s.quran.Get(s2, y2); ok2 {
					w2 = strings.Fields(a2.TextAR)
				}
			}
			categoryOptions := adminCategoryOptionsForLang(pageLang(r))
			backURL := withLang("/admin/relations", postLang)
			if returnCat != "" {
				backURL = withLang("/admin/relations?category="+returnCat, postLang)
			}
			s.render(w, "admin-edit.html", s.learningData(r, map[string]any{
				"Title":           "Edit Relation",
				"NoIndex":         true,
				"Relation":        rel,
				"Ayah1Words":      w1,
				"Ayah2Words":      w2,
				"CategoryOptions": categoryOptions,
				"BackURL":         backURL,
				"ReturnCategory":  returnCat,
				"AdminError":      adminErrorMessage(err),
			}))
			return
		}

		redirectURL := withLang("/admin/relations?status=edited", postLang)
		if returnCat != "" {
			redirectURL = withLang("/admin/relations?category="+returnCat+"&status=edited", postLang)
		}
		http.Redirect(w, r, redirectURL, http.StatusSeeOther)

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *server) handleAPIAyah(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	trimmed := strings.TrimPrefix(r.URL.Path, "/api/ayah/")
	parts := strings.Split(strings.Trim(trimmed, "/"), "/")
	if len(parts) < 2 {
		http.NotFound(w, r)
		return
	}

	surah, err := strconv.Atoi(parts[0])
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ayah, err := strconv.Atoi(parts[1])
	if err != nil {
		http.NotFound(w, r)
		return
	}

	if len(parts) == 2 {
		a, ok := s.quran.Get(surah, ayah)
		if !ok {
			http.NotFound(w, r)
			return
		}
		resp := map[string]any{
			"surah":      a.Surah,
			"surah_name": a.SurahName,
			"ayah":       a.Ayah,
			"text":       a.TextAR,
			"juz":        a.Juz,
		}
		lang := pageLang(r)
		if tr := s.translationFor(lang, surah, ayah); tr != "" {
			resp["translation_lang"] = lang
			resp["translation_text"] = tr
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}

	if len(parts) == 3 && parts[2] == "audio" {
		if _, ok := s.quran.Get(surah, ayah); !ok {
			http.NotFound(w, r)
			return
		}
		if s.qf == nil {
			http.Error(w, "recitation unavailable", http.StatusServiceUnavailable)
			return
		}
		verse, err := s.qf.FetchVerse(fmt.Sprintf("%d:%d", surah, ayah), 7)
		if err != nil || verse == nil || verse.AudioURL == "" {
			http.Error(w, "recitation unavailable", http.StatusBadGateway)
			return
		}
		if !isSafeReaderAudioURL(verse.AudioURL) {
			http.Error(w, "recitation unavailable", http.StatusBadGateway)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"audio_url": verse.AudioURL, "reciter": "Abdul Basit Murattal"})
		return
	}

	if len(parts) == 3 && parts[2] == "relations" {
		related, err := s.rels.RelatedAyahs(surah, ayah)
		if err != nil {
			internalError(w, r, err)
			return
		}
		lang := pageLang(r)
		writeJSON(w, http.StatusOK, map[string]any{
			"ayah":    relations.FormatAyahRef(surah, ayah),
			"related": s.withTranslations(lang, related),
		})
		return
	}

	http.NotFound(w, r)
}

func (s *server) handleAPIRelations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.requireAdmin(w, r) {
		return
	}

	var body struct {
		Ayah1 string `json:"ayah1"`
		Ayah2 string `json:"ayah2"`
		Note  string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}

	if err := s.rels.Add(body.Ayah1, body.Ayah2, body.Note); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]string{"status": "ok"})
}

func (s *server) handleAPISurah(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	value, err := parseSingleIntPath(r.URL.Path, "/api/surah/", "/relations")
	if err != nil || value < 1 || value > 114 {
		http.NotFound(w, r)
		return
	}

	pairs, err := s.rels.PairsBySurah(value)
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"surah":      value,
		"surah_name": s.quran.SurahName(value),
		"relations":  pairs,
	})
}

func (s *server) handleAPIJuz(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	value, err := parseSingleIntPath(r.URL.Path, "/api/juz/", "/relations")
	if err != nil || value < 1 || value > 30 {
		http.NotFound(w, r)
		return
	}

	pairs, err := s.rels.PairsByJuz(value)
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"juz":       value,
		"relations": pairs,
	})
}

func (s *server) render(w http.ResponseWriter, name string, data map[string]any) {
	if _, ok := data["CurrentUser"]; ok {
		w.Header().Set("Cache-Control", "no-store")
	}
	if isAdmin, _ := data["IsAdmin"].(bool); isAdmin {
		w.Header().Set("Cache-Control", "no-store")
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tmpl.ExecuteTemplate(w, name, data); err != nil {
		log.Printf("render error template=%s: %v", name, err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func parsePathInts(path, prefix string) (int, int, error) {
	trimmed := strings.TrimPrefix(path, prefix)
	parts := strings.Split(strings.Trim(trimmed, "/"), "/")
	if len(parts) != 2 {
		return 0, 0, errors.New("invalid path")
	}
	a, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, err
	}
	b, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, err
	}
	return a, b, nil
}

func parseSingleIntPath(path, prefix, suffix string) (int, error) {
	if !strings.HasPrefix(path, prefix) || !strings.HasSuffix(path, suffix) {
		return 0, errors.New("invalid path")
	}
	inner := strings.TrimSuffix(strings.TrimPrefix(path, prefix), suffix)
	inner = strings.Trim(inner, "/")
	value, err := strconv.Atoi(inner)
	if err != nil {
		return 0, err
	}
	return value, nil
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Printf("%s %s", r.Method, r.URL.Path)
		next.ServeHTTP(w, r)
	})
}

func (s *server) withCommonViewData(r *http.Request, data map[string]any) map[string]any {
	lang := pageLang(r)
	data["Lang"] = lang
	data["HomeURL"] = withLang("/", lang)
	data["LangARURL"] = switchLang(r, "ar")
	data["LangENURL"] = switchLang(r, "en")
	data["LangIDURL"] = switchLang(r, "id")
	data["DashboardURL"] = withLang("/dashboard", lang)
	data["CollectionsURL"] = withLang("/collections", lang)
	data["SurahIndexURL"] = withLang("/surah", lang)
	data["JuzIndexURL"] = withLang("/juz", lang)
	data["SearchURL"] = withLang("/search", lang)

	base := "https://" + r.Host
	data["CanonicalURL"] = base + r.URL.Path
	data["OGImageURL"] = base + "/static/og-image-v3.png?v=1"
	data["OGImageAlt"] = "HifzLink social card about reviewing similar Quran verses"
	if _, ok := data["Description"]; !ok {
		data["Description"] = "Master Quran mutashabihat: review similar verses and strengthen your memorization."
	}
	if s.umamiID != "" {
		data["UmamiID"] = s.umamiID
	}

	// Auth state for templates.
	data["AuthEnabled"] = s.googleConfigured()
	data["LoginURL"] = "/auth/login"
	data["LogoutURL"] = "/auth/logout"
	data["AdminURL"] = "/admin/users"
	data["AdminLogoutURL"] = "/admin/logout"
	if sess, ok := s.currentSession(r); ok {
		data["CurrentUser"] = userView{Name: sess.Name, Email: sess.Email}
		data["CSRFToken"] = s.csrfTokenFor(sess.ID)
	}
	if c, err := r.Cookie(cookieAdminSession); err == nil && s.validAdminSession(c.Value) {
		data["IsAdmin"] = true
		data["AdminCSRFToken"] = s.csrfTokenFor(s.adminToken)
	}

	return data
}

func pageLang(r *http.Request) string {
	return sanitizeLang(r.URL.Query().Get("lang"))
}

func sanitizeLang(v string) string {
	lang := strings.ToLower(strings.TrimSpace(v))
	switch lang {
	case "ar", "en", "id":
		return lang
	default:
		return "en"
	}
}

func withLang(path, lang string) string {
	lang = sanitizeLang(lang)
	if strings.Contains(path, "?") {
		return path + "&lang=" + lang
	}
	return path + "?lang=" + lang
}

func switchLang(r *http.Request, lang string) string {
	query := r.URL.Query()
	query.Set("lang", sanitizeLang(lang))
	return r.URL.Path + "?" + query.Encode()
}

func (s *server) translationFor(lang string, surah, ayah int) string {
	if s.trans == nil {
		return ""
	}
	text, _ := s.trans.Get(lang, surah, ayah)
	return stripHTMLTags(text)
}

// stripHTMLTags removes HTML tags from s, returning plain text.
// For tags like <sup>, the tag AND its inner content are removed entirely.
// For all other tags, only the tag markers are removed (content is kept).
func stripHTMLTags(s string) string {
	if !strings.ContainsRune(s, '<') {
		return s
	}
	// Tags whose content should also be removed (not just the tag markers).
	contentDropTags := map[string]bool{"sup": true}
	var buf strings.Builder
	for len(s) > 0 {
		start := strings.IndexByte(s, '<')
		if start < 0 {
			buf.WriteString(s)
			break
		}
		buf.WriteString(s[:start])
		s = s[start:]
		end := strings.IndexByte(s, '>')
		if end < 0 {
			break
		}
		inner := strings.ToLower(strings.TrimSpace(s[1:end]))
		s = s[end+1:]
		if strings.HasPrefix(inner, "/") {
			continue // closing tag, already past it
		}
		tagName := strings.FieldsFunc(inner, func(r rune) bool { return r == ' ' || r == '\t' || r == '\n' })
		if len(tagName) > 0 && contentDropTags[tagName[0]] {
			// Skip everything until the matching closing tag.
			closeTag := "</" + tagName[0] + ">"
			if idx := strings.Index(strings.ToLower(s), closeTag); idx >= 0 {
				s = s[idx+len(closeTag):]
			}
		}
	}
	return buf.String()
}

func (s *server) tafsirFor(lang string, surah, ayah int) template.HTML {
	if s.tafsir == nil || lang == "ar" {
		return ""
	}
	text, ok := s.tafsir.Get(lang, surah, ayah)
	if !ok {
		return ""
	}
	if lang == "en" {
		// en.ibn-kathir is already HTML from a trusted local file.
		return template.HTML(text) //nolint:gosec
	}
	// id.kemenag is plain text with \n\n paragraph breaks.
	return idTafsirToHTML(text)
}

func idTafsirToHTML(text string) template.HTML {
	paragraphs := strings.Split(text, "\n\n")
	var buf strings.Builder
	for _, p := range paragraphs {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		p = template.HTMLEscapeString(p)
		p = strings.ReplaceAll(p, "\n", "<br>")
		buf.WriteString("<p>")
		buf.WriteString(p)
		buf.WriteString("</p>\n")
	}
	return template.HTML(buf.String()) //nolint:gosec
}

func tafsirSourceLabel(lang string) string {
	switch lang {
	case "en":
		return "Ibn Kathir"
	case "id":
		return "Kemenag RI"
	default:
		return ""
	}
}

func (s *server) withTranslations(lang string, related []relations.AyahView) []relations.AyahView {
	if len(related) == 0 {
		return related
	}
	out := make([]relations.AyahView, len(related))
	copy(out, related)
	for i := range out {
		out[i].Translation = s.translationFor(lang, out[i].Surah, out[i].Ayah)
	}
	return out
}

func (s *server) renderNotFound(w http.ResponseWriter, r *http.Request, heading, message string) {
	w.WriteHeader(http.StatusNotFound)
	if pageLang(r) == "id" {
		switch {
		case strings.Contains(heading, "Ayah"):
			heading = "Ayat tidak ditemukan"
			if strings.Contains(message, "format") {
				message = "Referensi ayat tidak valid. Gunakan format surah:ayat, misalnya 60:8."
			} else {
				message = "Ayat ini tidak ada dalam data Quran. Periksa kembali nomor surah dan ayatnya."
			}
		case strings.Contains(heading, "Collection"):
			heading, message = "Koleksi tidak ditemukan", "Koleksi ini tidak tersedia."
		case strings.Contains(heading, "Relation"):
			heading, message = "Pasangan tidak ditemukan", "Pasangan ayat ini tidak tersedia."
		}
	}
	title := "Page not found"
	if pageLang(r) == "id" {
		title = "Halaman tidak ditemukan"
	}
	s.render(w, "not-found.html", s.learningData(r, map[string]any{
		"Title":   title,
		"Heading": heading,
		"Message": message,
	}))
}

func (s *server) handleRobotsTxt(w http.ResponseWriter, r *http.Request) {
	base := "https://" + r.Host
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	fmt.Fprintf(w, "User-agent: *\nAllow: /\n\nSitemap: %s/sitemap.xml\n", base)
}

func (s *server) handleSitemap(w http.ResponseWriter, r *http.Request) {
	base := "https://" + r.Host
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	fmt.Fprint(w, `<?xml version="1.0" encoding="UTF-8"?>`)
	fmt.Fprint(w, "\n<urlset xmlns=\"http://www.sitemaps.org/schemas/sitemap/0.9\">\n")

	static := []string{"/", "/surah", "/juz", "/search", "/privacy", "/terms", "/methodology"}
	for _, path := range static {
		fmt.Fprintf(w, "  <url><loc>%s%s</loc></url>\n", base, path)
	}
	for i := 1; i <= 114; i++ {
		fmt.Fprintf(w, "  <url><loc>%s/surah/%d</loc></url>\n", base, i)
	}
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(w, "  <url><loc>%s/juz/%d</loc></url>\n", base, i)
	}

	fmt.Fprint(w, "</urlset>\n")
}

func (s *server) handleLLMsTxt(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprint(w, `# HifzLink
> Open source tool for Quran memorization: find and compare mutashabihat (similar verses that confuse reciters during recitation).

Author: Said Ramadhan
Language: en
Topics: Quran, mutashabihat, Quran memorization, hifz, Islamic tools, verse comparison
Content-Type: interactive tool, verse database
Update-Cadence: irregular

## Key Pages
- /: Home - overview and entry point
- /methodology: Pair definitions, categories, sources, and review process
- /surah: Browse mutashabihat pairs organized by surah
- /juz: Browse mutashabihat pairs organized by juz
- /search: Search by ayah reference (60:8), surah number, or surah name
- /compare: Side-by-side verse comparison with word-level highlights

## About
HifzLink helps memorizers review similar Quran verses (mutashabihat). It indexes all 6,236 ayahs and curates pairs where reciters commonly slip from one verse to another. Free to use and open source, with no account required for browsing. Sign in with Google to save pairs to personal collections.

## Contact
https://hifz.click
`)
}

// wib is the Asia/Jakarta timezone (UTC+7).
var wib = time.FixedZone("WIB", 7*60*60)

// formatTimestamp parses a SQLite CURRENT_TIMESTAMP string ("2006-01-02 15:04:05" UTC)
// and returns a human-readable WIB string like "Apr 8, 2026, 21:30 WIB".
func formatTimestamp(raw string) string {
	if raw == "" {
		return ""
	}
	t, err := time.Parse("2006-01-02 15:04:05", raw)
	if err != nil {
		return raw
	}
	return t.In(wib).Format("Jan 2, 2006, 15:04 WIB (UTC+7)")
}

// formatUpdatedAt parses a SQLite CURRENT_TIMESTAMP string ("2006-01-02 15:04:05")
// and returns a human-readable WIB date string like "Apr 8, 2026".
func formatUpdatedAt(raw string) string {
	if raw == "" {
		return ""
	}
	t, err := time.Parse("2006-01-02 15:04:05", raw)
	if err != nil {
		return ""
	}
	return t.In(wib).Format("Jan 2, 2006")
}

// collectionView is a display-ready version of db.Collection with formatted timestamps.
type collectionView struct {
	ID          int64
	Name        string
	Description string
	CreatedAt   string
	ItemCount   int
}

func toCollectionView(c db.Collection) collectionView {
	return collectionView{
		ID:          c.ID,
		Name:        c.Name,
		Description: c.Description,
		CreatedAt:   formatTimestamp(c.CreatedAt),
		ItemCount:   c.ItemCount,
	}
}

func toCollectionViews(cs []db.Collection) []collectionView {
	out := make([]collectionView, 0, len(cs))
	for _, c := range cs {
		out = append(out, toCollectionView(c))
	}
	return out
}

func adminStatusMessage(code string) string {
	switch code {
	case "added":
		return "Relation added."
	case "edited":
		return "Relation updated."
	case "deleted":
		return "Relation deleted."
	default:
		return ""
	}
}

func (s *server) renderAdminRelationsPage(w http.ResponseWriter, r *http.Request, overrides map[string]any) {
	rows, err := s.rels.AllRelations()
	if err != nil {
		internalError(w, r, err)
		return
	}

	categoryOptions := adminCategoryOptionsForLang(pageLang(r))
	categoryLabelMap := make(map[string]string, len(categoryOptions))
	for _, option := range categoryOptions {
		categoryLabelMap[option.Key] = option.Label
	}

	data := map[string]any{
		"Title":            "Admin Relations",
		"NoIndex":          true,
		"Relations":        rows,
		"StatusNotice":     adminStatusMessage(r.URL.Query().Get("status")),
		"FormAyah1":        "",
		"FormAyah2":        "",
		"FormNote":         "",
		"FormCategory":     "",
		"CategoryOptions":  categoryOptions,
		"CategoryLabelMap": categoryLabelMap,
		"AdminError":       "",
	}
	for k, v := range overrides {
		data[k] = v
	}

	s.render(w, "admin-relations.html", s.learningData(r, data))
}

type breadcrumbItem struct {
	Name string
	Path string
}

func websiteJSONLD(base string) template.JS {
	type ld struct {
		Context     string `json:"@context"`
		Type        string `json:"@type"`
		ID          string `json:"@id"`
		Name        string `json:"name"`
		Description string `json:"description"`
		URL         string `json:"url"`
	}
	b, _ := json.Marshal(ld{
		Context:     "https://schema.org",
		Type:        "WebSite",
		ID:          base + "/#website",
		Name:        "hifzlink",
		Description: "Open source Quran mutashabihat review tool for huffaz",
		URL:         base,
	})
	return template.JS(b)
}

func breadcrumbJSONLD(base string, crumbs []breadcrumbItem) template.JS {
	type listItem struct {
		Type     string `json:"@type"`
		Position int    `json:"position"`
		Name     string `json:"name"`
		Item     string `json:"item"`
	}
	type ld struct {
		Context  string     `json:"@context"`
		Type     string     `json:"@type"`
		ItemList []listItem `json:"itemListElement"`
	}
	items := make([]listItem, len(crumbs))
	for i, c := range crumbs {
		items[i] = listItem{Type: "ListItem", Position: i + 1, Name: c.Name, Item: base + c.Path}
	}
	b, _ := json.Marshal(ld{Context: "https://schema.org", Type: "BreadcrumbList", ItemList: items})
	return template.JS(b)
}

// importCurationCandidates validates versioned suggestions before adding new pairs
// to the private review queue. Existing decisions remain untouched.
func importCurationCandidates(store *db.Store, quran *search.Store, path string) (int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, fmt.Errorf("read %s: %w", path, err)
	}
	var inputs []curationCandidateInput
	if err := json.Unmarshal(data, &inputs); err != nil {
		return 0, fmt.Errorf("decode %s: %w", path, err)
	}

	allowedCategories := map[string]bool{
		"lafzi": true, "addition_omission": true, "word_swap": true,
		"ending_variation": true, "order_change": true, "pronoun_shift": true,
		"structural": true, "other": true,
		"shared_opening": true, "shared_phrase": true, "shared_ending": true,
	}
	candidates := make([]db.CurationCandidate, 0, len(inputs))
	seen := make(map[[4]int]struct{}, len(inputs))
	for i, input := range inputs {
		s1, a1, err := relations.ParseAyahRef(input.Ayah1)
		if err != nil {
			return 0, fmt.Errorf("candidate %d ayah1: %w", i+1, err)
		}
		s2, a2, err := relations.ParseAyahRef(input.Ayah2)
		if err != nil {
			return 0, fmt.Errorf("candidate %d ayah2: %w", i+1, err)
		}
		if _, ok := quran.Get(s1, a1); !ok {
			return 0, fmt.Errorf("candidate %d references unknown ayah %s", i+1, input.Ayah1)
		}
		if _, ok := quran.Get(s2, a2); !ok {
			return 0, fmt.Errorf("candidate %d references unknown ayah %s", i+1, input.Ayah2)
		}
		if s1 > s2 || (s1 == s2 && a1 >= a2) {
			return 0, fmt.Errorf("candidate %d is not in canonical ayah order", i+1)
		}
		if !allowedCategories[input.SuggestedCategory] {
			return 0, fmt.Errorf("candidate %d has unsupported category suggestion %q", i+1, input.SuggestedCategory)
		}
		if input.ReviewPriority != "high" && input.ReviewPriority != "medium" && input.ReviewPriority != "exploratory" {
			return 0, fmt.Errorf("candidate %d has invalid review priority %q", i+1, input.ReviewPriority)
		}
		key := [4]int{s1, a1, s2, a2}
		if _, exists := seen[key]; exists {
			return 0, fmt.Errorf("candidate %d duplicates an earlier canonical pair", i+1)
		}
		seen[key] = struct{}{}
		analysis := curation.Analyze(quranText(quran, s1, a1), quranText(quran, s2, a2))
		candidates = append(candidates, db.CurationCandidate{
			Ayah1Surah: s1, Ayah1Ayah: a1, Ayah2Surah: s2, Ayah2Ayah: a2,
			SuggestedCategory:  analysis.Category,
			CategoryConfidence: analysis.Confidence,
			CategoryBasis:      analysis.Version + ": " + analysis.Basis,
			ReviewPriority:     input.ReviewPriority, MatchType: input.Type,
			PhraseLen: analysis.PhraseLen, Jaccard: input.Jaccard,
		})
	}
	return store.ImportCurationCandidates(candidates)
}

// loadDotEnv reads key=value pairs from path and sets them via os.Setenv,
// skipping any key that is already set in the environment.
func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return // .env is optional
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if k != "" && os.Getenv(k) == "" {
			os.Setenv(k, v)
		}
	}
}

func resolveBaseDir() (string, error) {
	candidates := []string{".", "..", "../.."}
	for _, candidate := range candidates {
		base, err := filepath.Abs(candidate)
		if err != nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(base, "data", "quran.json")); err == nil {
			return base, nil
		}
	}

	wd, _ := os.Getwd()
	return "", fmt.Errorf("could not find data/quran.json from working directory %q", wd)
}

// requireAdmin checks for a valid admin session cookie.
// Admin access remains separate from Google user accounts.
func (s *server) requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	if s == nil || strings.TrimSpace(s.adminUser) == "" || strings.TrimSpace(s.adminPass) == "" {
		http.Error(w, "admin auth not configured (set HIFZLINK_ADMIN_USER and HIFZLINK_ADMIN_PASS)", http.StatusServiceUnavailable)
		return false
	}
	c, err := r.Cookie(cookieAdminSession)
	if err == nil && s.validAdminSession(c.Value) {
		return true
	}
	http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
	return false
}

func collectionStatusMessage(code string) string {
	switch code {
	case "created":
		return "Collection created."
	case "saved":
		return "Saved to collection."
	case "duplicate":
		return "Already saved in this collection."
	case "removed":
		return "Item removed from collection."
	default:
		return ""
	}
}

func collectionItemTypeLabel(itemType string) string {
	switch itemType {
	case "ayah":
		return "Ayah"
	case "relation":
		return "Relation Pair"
	default:
		return "Item"
	}
}

func ayahComesAfter(s1, a1, s2, a2 int) bool {
	if s1 != s2 {
		return s1 > s2
	}
	return a1 > a2
}

func addQueryParam(path, key, value string) string {
	u, err := neturl.Parse(path)
	if err != nil {
		return path
	}
	q := u.Query()
	q.Set(key, value)
	u.RawQuery = q.Encode()
	return u.String()
}

func quranText(quran *search.Store, surah, ayah int) string {
	verse, _ := quran.Get(surah, ayah)
	return verse.TextAR
}

func adminCategoryOptions() []adminCategoryOption {
	return []adminCategoryOption{
		{Key: "lafzi", Label: "Lafzi · whole verse", Hint: "The complete wording is identical or at least 90% of both verses aligns. A shared phrase alone is insufficient."},
		{Key: "addition_omission", Label: "Addition / omission", Hint: "One full sequence is retained with extra words; the shorter verse covers at least 80% of the longer."},
		{Key: "word_swap", Label: "Word substitution", Hint: "Otherwise matching verses contain a few substituted words. Automatic suggestions require equal lengths and at least 80% identical positions."},
		{Key: "ending_variation", Label: "Different ending", Hint: "The same opening covers at least 80% of both verses; only the final phrase changes. This does not mean a shared ending."},
		{Key: "order_change", Label: "Changed word order", Hint: "The same complete set of words appears in a different order."},
		{Key: "adjacent_form_shift", Label: "Form shift across adjacent verses", Hint: "Consecutive verses use related verb forms with a change in person, number, gender, or aspect. Confirm the wording and memorization risk manually."},
		{Key: "pronoun_shift", Label: "Changed pronoun", Hint: "A change in pronoun is the main distinction. Assign manually after reading the Arabic."},
		{Key: "shared_opening", Label: "Shared opening phrase", Hint: "A shared phrase starts both verses, but substantial wording differs elsewhere."},
		{Key: "shared_phrase", Label: "Shared phrase · middle or mixed position", Hint: "A phrase is shared within the verses or at different positions; the complete verses are not near-identical."},
		{Key: "shared_ending", Label: "Shared ending phrase", Hint: "Both verses end with the same phrase, while substantial wording differs earlier. Example: 2:114 ↔ 5:41."},
		{Key: "structural", Label: "Similar sentence structure", Hint: "Similar grammatical pattern with different wording. Requires human judgment; word overlap alone is insufficient."},
		{Key: "other", Label: "Other · needs assessment", Hint: "No clear wording pattern. Review usefulness for memorization; this label does not establish a meaningful connection."},
	}
}

func adminErrorMessage(err error) string {
	if err == nil {
		return ""
	}
	message := strings.ToLower(strings.TrimSpace(err.Error()))
	switch {
	case strings.Contains(message, "ayah1: ayah must be in surah:ayah format"):
		return "Ayah 1 must use surah:ayah format (example: 60:8)."
	case strings.Contains(message, "ayah2: ayah must be in surah:ayah format"):
		return "Ayah 2 must use surah:ayah format (example: 60:9)."
	case strings.Contains(message, "ayah1 not found in dataset"):
		return "Ayah 1 was not found in the local Quran dataset."
	case strings.Contains(message, "ayah2 not found in dataset"):
		return "Ayah 2 was not found in the local Quran dataset."
	case strings.Contains(message, "relation already exists"):
		return "That relation already exists."
	case strings.Contains(message, "invalid relation id"):
		return "Invalid relation ID."
	case strings.Contains(message, "relation not found"):
		return "Relation not found."
	default:
		return err.Error()
	}
}
