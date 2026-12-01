package main

import "fmt"

// The reader streams one Quran Foundation recitation through its published file
// layout instead of resolving every ayah through the Content API. The path and
// the displayed name are one source of truth: the path selects the recording
// and the name is shown while it plays.
// Recitation 7 is Mishary Rashid Alafasy; Quran Foundation publishes it as
// verses.quran.com/Alafasy/mp3/SSSAAA.mp3.
const (
	readerRecitationPath = "Alafasy"
	readerRecitationName = "Mishary Rashid Alafasy"
)

// readerAudioURL returns the published MP3 for one ayah.
func readerAudioURL(surah, ayah int) string {
	return fmt.Sprintf("https://verses.quran.com/%s/mp3/%03d%03d.mp3", readerRecitationPath, surah, ayah)
}

// readerAudioResponse builds the audio payload the reader plays and labels.
func readerAudioResponse(audioURL string) map[string]string {
	return map[string]string{"audio_url": audioURL, "reciter": readerRecitationName}
}
