package main

import "testing"

func TestReaderRecitationMatchesPublishedLayout(t *testing.T) {
	if readerRecitationPath != "Alafasy" || readerRecitationName != "Mishary Rashid Alafasy" {
		t.Fatalf("reader recitation is %q (%q); update the URL layout and label together", readerRecitationPath, readerRecitationName)
	}
}

func TestReaderAudioURL(t *testing.T) {
	for _, tc := range []struct {
		surah, ayah int
		want        string
	}{
		{1, 1, "https://verses.quran.com/Alafasy/mp3/001001.mp3"},
		{2, 255, "https://verses.quran.com/Alafasy/mp3/002255.mp3"},
		{114, 6, "https://verses.quran.com/Alafasy/mp3/114006.mp3"},
	} {
		if got := readerAudioURL(tc.surah, tc.ayah); got != tc.want {
			t.Errorf("readerAudioURL(%d, %d) = %q, want %q", tc.surah, tc.ayah, got, tc.want)
		}
	}
}

func TestReaderAudioResponseLabelsReciter(t *testing.T) {
	payload := readerAudioResponse("https://verses.quran.com/example.mp3")
	if payload["audio_url"] != "https://verses.quran.com/example.mp3" {
		t.Fatalf("unexpected audio url %q", payload["audio_url"])
	}
	if payload["reciter"] != readerRecitationName {
		t.Fatalf("audio payload labels reciter %q, want %q", payload["reciter"], readerRecitationName)
	}
}
