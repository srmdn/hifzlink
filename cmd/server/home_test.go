package main

import (
	"encoding/json"
	"html"
	"html/template"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/srmdn/hifzlink/internal/db"
	"github.com/srmdn/hifzlink/internal/search"
	webassets "github.com/srmdn/hifzlink/web"
)

func newLearningTestServer(t *testing.T) *server {
	t.Helper()
	s := newTestServer(t)
	root := filepath.Join("..", "..")
	var err error
	s.quran, err = search.Load(filepath.Join(root, "data", "quran.json"))
	if err != nil {
		t.Fatal(err)
	}
	s.trans, err = search.LoadTranslations(filepath.Join(root, "data", "translations"), "en", "id")
	if err != nil {
		t.Fatal(err)
	}
	staticFiles, err := embeddedStaticFiles()
	if err != nil {
		t.Fatal(err)
	}
	assets, err := newAssetVersions(staticFiles)
	if err != nil {
		t.Fatal(err)
	}
	templateFiles, err := fs.Sub(webassets.Files, "templates")
	if err != nil {
		t.Fatal(err)
	}
	s.tmpl, err = template.New("").Funcs(assetFuncs(assets)).ParseFS(templateFiles, "*.html")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestLearningPagesRenderCanonicalVerses(t *testing.T) {
	s := newLearningTestServer(t)
	for _, tc := range []struct {
		url         string
		surah, ayah int
		label       string
	}{
		{"/", 15, 1, "Let’s explore"},
		{"/practice?surah=2", 2, 59, "Reveal 2:59"},
		{"/practice?surah=12&lang=id", 12, 23, "Tampilkan 12:23"},
	} {
		t.Run(tc.url, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.url, nil)
			w := httptest.NewRecorder()
			if req.URL.Path == "/" {
				s.handleHome(w, req)
			} else {
				s.handlePractice(w, req)
			}
			if w.Code != http.StatusOK {
				t.Fatalf("status %d: %s", w.Code, w.Body.String())
			}
			body := w.Body.String()
			ayah, _ := s.quran.Get(tc.surah, tc.ayah)
			if !strings.Contains(body, ayah.TextAR) {
				t.Fatal("full canonical verse missing")
			}
			if !strings.Contains(body, tc.label) {
				t.Fatalf("missing label %q", tc.label)
			}
			if !strings.Contains(body, `<details class="practice-answer" data-practice-answer>`) {
				t.Fatal("answer should be closed by default")
			}
			if strings.Contains(body, "ZgotmplZ") {
				t.Fatal("unsafe or invalid template URL")
			}
		})
	}
}

func TestPracticeQuizLocalizedAndCanonical(t *testing.T) {
	s := newLearningTestServer(t)
	for _, row := range []db.Relation{
		{Ayah1Surah: 2, Ayah1Ayah: 58, Ayah2Surah: 7, Ayah2Ayah: 161},
		{Ayah1Surah: 2, Ayah1Ayah: 59, Ayah2Surah: 7, Ayah2Ayah: 162},
	} {
		if _, err := s.db.Add(row); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ lang, start, result string }{
		{"en", "Start practice", "PRACTICE COMPLETE"},
		{"id", "Mulai latihan", "LATIHAN SELESAI"},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			w := httptest.NewRecorder()
			s.handlePractice(w, httptest.NewRequest(http.MethodGet, "/practice?scope=surah-7&lang="+tc.lang, nil))
			body := w.Body.String()
			if w.Code != http.StatusOK {
				t.Fatalf("status %d", w.Code)
			}
			for _, want := range []string{tc.start, tc.result, `data-quiz`, `data-retry`, `data-bank=`} {
				if !strings.Contains(body, want) {
					t.Errorf("missing %q", want)
				}
			}
			for _, ref := range [][2]int{{2, 58}, {7, 161}, {2, 59}, {7, 162}} {
				ayah, ok := s.quran.Get(ref[0], ref[1])
				if !ok || strings.Contains(body, ayah.TextAR) {
					t.Errorf("verse %v should load on demand", ref)
				}
			}
			bank := strings.SplitN(body, `data-bank="`, 2)
			if len(bank) != 2 {
				t.Fatal("practice bank missing")
			}
			var refs [][2]string
			if err := json.Unmarshal([]byte(html.UnescapeString(strings.SplitN(bank[1], `"`, 2)[0])), &refs); err != nil {
				t.Fatal(err)
			}
			if len(refs) != 2 {
				t.Fatalf("expected 2 pairs, got %d", len(refs))
			}
			seen := map[[2]string]bool{}
			for _, ref := range refs {
				seen[ref] = true
			}
			if !seen[[2]string{"7:161", "2:58"}] || !seen[[2]string{"7:162", "2:59"}] {
				t.Fatalf("unexpected bank: %v", refs)
			}
		})
	}
}

func TestHomepageIncludesLocalizedOriginStory(t *testing.T) {
	s := newLearningTestServer(t)
	for _, tc := range []struct{ url, label string }{
		{"/?lang=en", "Why I built this"},
		{"/?lang=id", "Kenapa gue membuat ini"},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.url, nil)
		w := httptest.NewRecorder()
		s.handleHome(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: status %d", tc.url, w.Code)
		}
		if !strings.Contains(w.Body.String(), tc.label) || !strings.Contains(w.Body.String(), `class="home-story"`) {
			t.Errorf("%s: localized origin story missing", tc.url)
		}
	}
}

func TestHomepageEditorialExamples(t *testing.T) {
	s := newLearningTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	s.handleHome(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
	body := w.Body.String()
	for _, want := range []string{"15:1", "27:1", "2:58", "7:161", "2:59", "7:162", "12:22", "Juz 1 &amp; 9"} {
		if !strings.Contains(body, want) {
			t.Errorf("homepage missing editorial example %q", want)
		}
	}
	if strings.Contains(body, "78:4") {
		t.Error("homepage still shows the previous examples")
	}
}

func TestPracticeSetupAndInvalidRequests(t *testing.T) {
	s := newLearningTestServer(t)
	for _, tc := range []struct {
		url, method string
		status      int
	}{
		{"/practice", http.MethodGet, 200}, {"/practice?surah=1", http.MethodGet, 400},
		{"/practice?surah=oops", http.MethodGet, 400}, {"/practice", http.MethodPost, 405},
		{"/not-a-page", http.MethodGet, 404},
	} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(tc.method, tc.url, nil)
		if req.URL.Path == "/not-a-page" {
			s.handleHome(w, req)
		} else {
			s.handlePractice(w, req)
		}
		if w.Code != tc.status {
			t.Errorf("%s %s: got %d, want %d", tc.method, tc.url, w.Code, tc.status)
		}
		if tc.url == "/practice" && tc.method == http.MethodGet && !strings.Contains(w.Body.String(), `name="surah"`) {
			t.Error("practice setup missing")
		}
		if tc.url == "/practice" && tc.method == http.MethodGet {
			for _, want := range []string{`value="2"`, `value="12"`} {
				if !strings.Contains(w.Body.String(), want) {
					t.Errorf("practice setup missing passage %s", want)
				}
			}
		}
	}
}

func TestAyahPageUsesLearningLayoutAndLocalizedShareMetadata(t *testing.T) {
	s := newLearningTestServer(t)
	for _, tc := range []struct {
		url, lang, expectedTranslation, expectedShare string
	}{
		{"/ayah/60/8?lang=en", "en", "Allah does not forbid you", "Share ayah"},
		{"/ayah/60/8?lang=id", "id", "Allah tidak melarang kamu", "Bagikan ayat"},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.url, nil)
			w := httptest.NewRecorder()
			s.handleAyahPage(w, req)
			if w.Code != http.StatusOK {
				t.Fatalf("status %d: %s", w.Code, w.Body.String())
			}
			body := w.Body.String()
			ayah, _ := s.quran.Get(60, 8)
			for _, want := range []string{
				ayah.TextAR, tc.expectedTranslation, tc.expectedShare,
				`class="learning-page catalog-page ayah-page"`,
				`property="og:url" content="https://example.com/ayah/60/8?lang=` + tc.lang + `"`,
				`data-share-url="/ayah/60/8?lang=` + tc.lang + `"`,
				`/static/ayah.css?v=`,
			} {
				if !strings.Contains(body, want) {
					t.Errorf("rendered page missing %q", want)
				}
			}
			if strings.Contains(body, "ZgotmplZ") {
				t.Fatal("unsafe or invalid template URL")
			}
		})
	}
}

func TestLegalPagesUseSharedLearningNavigationAndFooter(t *testing.T) {
	s := newLearningTestServer(t)
	for _, tc := range []struct {
		path, heading, privacyLabel, browseLabel, content string
	}{
		{"/privacy?lang=en", "Privacy Policy", "Privacy", "Browse Quran", "Google OAuth tokens"},
		{"/terms?lang=id", "Terms of Service", "Privasi", "Baca per surah", "MIT License governs reuse"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			w := httptest.NewRecorder()
			if req.URL.Path == "/privacy" {
				s.handlePrivacy(w, req)
			} else {
				s.handleTerms(w, req)
			}
			if w.Code != http.StatusOK {
				t.Fatalf("status %d: %s", w.Code, w.Body.String())
			}
			body := w.Body.String()
			for _, want := range []string{
				tc.heading, `class="learning-page legal-page"`, `class="learning-footer"`,
				`class="mobile-drawer"`, tc.browseLabel, tc.privacyLabel, `/static/legal.css?v=`,
				"mail@srmdn.com", tc.content,
			} {
				if !strings.Contains(body, want) {
					t.Errorf("rendered page missing %q", want)
				}
			}
			if strings.Contains(body, `class="footer"`) || strings.Contains(body, `class="lang-switch"`) {
				t.Error("legal page retained the legacy footer or navigation")
			}
		})
	}
}
