package main

import "testing"

// Quran Foundation recitation IDs and the reciter each one plays. Keep this in
// sync with the provider's recitations resource when the reader uses a new ID.
var qfRecitationNames = map[int]string{
	1:  "AbdulBaset AbdulSamad (Mujawwad)",
	2:  "AbdulBaset AbdulSamad (Murattal)",
	3:  "Abdur-Rahman as-Sudais",
	4:  "Abu Bakr al-Shatri",
	5:  "Hani ar-Rifai",
	6:  "Mahmoud Khalil Al-Husary",
	7:  "Mishary Rashid Alafasy",
	8:  "Mohamed Siddiq al-Minshawi (Mujawwad)",
	9:  "Mohamed Siddiq al-Minshawi (Murattal)",
	10: "Sa`ud ash-Shuraym",
	11: "Mohamed al-Tablawi",
	12: "Mahmoud Khalil Al-Husary (Muallim)",
}

func TestReaderRecitationNameMatchesID(t *testing.T) {
	want, ok := qfRecitationNames[readerRecitationID]
	if !ok {
		t.Fatalf("reader recitation %d has no known reciter; add it before using it", readerRecitationID)
	}
	if readerRecitationName != want {
		t.Fatalf("reader labels recitation %d as %q, but it is %q", readerRecitationID, readerRecitationName, want)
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
