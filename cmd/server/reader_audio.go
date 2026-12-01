package main

// The reader streams one Quran Foundation recitation. The ID and the name are
// a single source of truth: the ID selects the recording and the name is shown
// while it plays, so changing one without the other mislabels the reciter.
// Quran Foundation recitation 7 is Mishary Rashid Alafasy.
const (
	readerRecitationID   = 7
	readerRecitationName = "Mishary Rashid Alafasy"
)

// readerAudioResponse builds the audio payload the reader plays and labels.
func readerAudioResponse(audioURL string) map[string]string {
	return map[string]string{"audio_url": audioURL, "reciter": readerRecitationName}
}
