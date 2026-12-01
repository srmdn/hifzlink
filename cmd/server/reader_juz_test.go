package main

import (
	"testing"

	"github.com/srmdn/hifzlink/internal/search"
)

func TestReaderJuzRanges(t *testing.T) {
	quran, err := search.Load("../../data/quran.json")
	if err != nil {
		t.Skipf("dataset unavailable: %v", err)
	}
	s := &server{quran: quran}
	ranges := s.readerJuzRanges()
	if len(ranges) != 30 {
		t.Fatalf("got %d juz ranges, want 30", len(ranges))
	}
	for i, want := range map[int][2]int{1: {1, 1}, 2: {2, 142}, 30: {78, 1}} {
		got := ranges[i-1]
		if got.Number != i || got.FirstSurah != want[0] || got.FirstAyah != want[1] {
			t.Errorf("juz %d starts at %d:%d, want %d:%d", i, got.FirstSurah, got.FirstAyah, want[0], want[1])
		}
	}
	last := ranges[29]
	if last.LastSurah != 114 || last.LastAyah != 6 {
		t.Errorf("juz 30 ends at %d:%d, want 114:6", last.LastSurah, last.LastAyah)
	}
	for i := 1; i < len(ranges); i++ {
		prev, cur := ranges[i-1], ranges[i]
		if cur.Number != prev.Number+1 {
			t.Fatalf("juz ranges are not consecutive at index %d", i)
		}
		sameSurah := cur.FirstSurah == prev.LastSurah && cur.FirstAyah == prev.LastAyah+1
		nextSurah := cur.FirstSurah == prev.LastSurah+1 && cur.FirstAyah == 1
		if !sameSurah && !nextSurah {
			t.Fatalf("juz %d starts at %d:%d but juz %d ends at %d:%d", cur.Number, cur.FirstSurah, cur.FirstAyah, prev.Number, prev.LastSurah, prev.LastAyah)
		}
	}
}
