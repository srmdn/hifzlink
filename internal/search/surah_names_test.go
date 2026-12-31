package search

import "testing"

func TestSurahByNameFlexible(t *testing.T) {
	for _, tc := range []struct {
		query string
		want  int
	}{
		{"Al muzzammil", 73},
		{"Al muzzamil", 73},
		{"muzzammil", 73},
		{"AL-MUZZAMMIL", 73},
		{"Al-Mumtahanah", 60},
		{"mumtahanah", 60},
		{"al muzzammi", 73},
		{"muzammel", 73},
		{"al", 0},
		{"al mu", 0},
		{"muzzammil 1", 0},
		{"Al-Muzzammil:11", 0},
		{"", 0},
		{"bukan surat", 0},
	} {
		if got := SurahByName(tc.query); got != tc.want {
			t.Errorf("SurahByName(%q) = %d, want %d", tc.query, got, tc.want)
		}
	}
}

func TestSurahByNameAllCanonicalNames(t *testing.T) {
	for i := 1; i < len(surahNames); i++ {
		if got := SurahByName(surahNames[i]); got != i {
			t.Errorf("%q resolved to %d, want %d", surahNames[i], got, i)
		}
	}
}
