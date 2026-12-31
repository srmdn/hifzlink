package search

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

var surahNames = [...]string{
	"",
	"Al-Fatihah",
	"Al-Baqarah",
	"Ali 'Imran",
	"An-Nisa",
	"Al-Ma'idah",
	"Al-An'am",
	"Al-A'raf",
	"Al-Anfal",
	"At-Tawbah",
	"Yunus",
	"Hud",
	"Yusuf",
	"Ar-Ra'd",
	"Ibrahim",
	"Al-Hijr",
	"An-Nahl",
	"Al-Isra",
	"Al-Kahf",
	"Maryam",
	"Ta-Ha",
	"Al-Anbiya",
	"Al-Hajj",
	"Al-Mu'minun",
	"An-Nur",
	"Al-Furqan",
	"Ash-Shu'ara",
	"An-Naml",
	"Al-Qasas",
	"Al-'Ankabut",
	"Ar-Rum",
	"Luqman",
	"As-Sajdah",
	"Al-Ahzab",
	"Saba",
	"Fatir",
	"Ya-Sin",
	"As-Saffat",
	"Sad",
	"Az-Zumar",
	"Ghafir",
	"Fussilat",
	"Ash-Shura",
	"Az-Zukhruf",
	"Ad-Dukhan",
	"Al-Jathiyah",
	"Al-Ahqaf",
	"Muhammad",
	"Al-Fath",
	"Al-Hujurat",
	"Qaf",
	"Adh-Dhariyat",
	"At-Tur",
	"An-Najm",
	"Al-Qamar",
	"Ar-Rahman",
	"Al-Waqi'ah",
	"Al-Hadid",
	"Al-Mujadilah",
	"Al-Hashr",
	"Al-Mumtahanah",
	"As-Saff",
	"Al-Jumu'ah",
	"Al-Munafiqun",
	"At-Taghabun",
	"At-Talaq",
	"At-Tahrim",
	"Al-Mulk",
	"Al-Qalam",
	"Al-Haqqah",
	"Al-Ma'arij",
	"Nuh",
	"Al-Jinn",
	"Al-Muzzammil",
	"Al-Muddaththir",
	"Al-Qiyamah",
	"Al-Insan",
	"Al-Mursalat",
	"An-Naba",
	"An-Nazi'at",
	"'Abasa",
	"At-Takwir",
	"Al-Infitar",
	"Al-Mutaffifin",
	"Al-Inshiqaq",
	"Al-Buruj",
	"At-Tariq",
	"Al-A'la",
	"Al-Ghashiyah",
	"Al-Fajr",
	"Al-Balad",
	"Ash-Shams",
	"Al-Layl",
	"Ad-Duha",
	"Ash-Sharh",
	"At-Tin",
	"Al-'Alaq",
	"Al-Qadr",
	"Al-Bayyinah",
	"Az-Zalzalah",
	"Al-'Adiyat",
	"Al-Qari'ah",
	"At-Takathur",
	"Al-'Asr",
	"Al-Humazah",
	"Al-Fil",
	"Quraysh",
	"Al-Ma'un",
	"Al-Kawthar",
	"Al-Kafirun",
	"An-Nasr",
	"Al-Masad",
	"Al-Ikhlas",
	"Al-Falaq",
	"An-Nas",
}

// surahArabicNames holds the Arabic script name for each surah (index = surah number).
var surahArabicNames = [...]string{
	"",
	"الفاتحة", "البقرة", "آل عمران", "النساء", "المائدة",
	"الأنعام", "الأعراف", "الأنفال", "التوبة", "يونس",
	"هود", "يوسف", "الرعد", "إبراهيم", "الحجر",
	"النحل", "الإسراء", "الكهف", "مريم", "طه",
	"الأنبياء", "الحج", "المؤمنون", "النور", "الفرقان",
	"الشعراء", "النمل", "القصص", "العنكبوت", "الروم",
	"لقمان", "السجدة", "الأحزاب", "سبأ", "فاطر",
	"يس", "الصافات", "ص", "الزمر", "غافر",
	"فصلت", "الشورى", "الزخرف", "الدخان", "الجاثية",
	"الأحقاف", "محمد", "الفتح", "الحجرات", "ق",
	"الذاريات", "الطور", "النجم", "القمر", "الرحمن",
	"الواقعة", "الحديد", "المجادلة", "الحشر", "الممتحنة",
	"الصف", "الجمعة", "المنافقون", "التغابن", "الطلاق",
	"التحريم", "الملك", "القلم", "الحاقة", "المعارج",
	"نوح", "الجن", "المزمل", "المدثر", "القيامة",
	"الإنسان", "المرسلات", "النبأ", "النازعات", "عبس",
	"التكوير", "الانفطار", "المطففين", "الانشقاق", "البروج",
	"الطارق", "الأعلى", "الغاشية", "الفجر", "البلد",
	"الشمس", "الليل", "الضحى", "الشرح", "التين",
	"العلق", "القدر", "البينة", "الزلزلة", "العاديات",
	"القارعة", "التكاثر", "العصر", "الهمزة", "الفيل",
	"قريش", "الماعون", "الكوثر", "الكافرون", "النصر",
	"المسد", "الإخلاص", "الفلق", "الناس",
}

// surahRevelationPlaces holds where each surah was revealed ("Mecca" or "Medina").
var surahRevelationPlaces = [...]string{
	"",
	"Mecca", "Medina", "Medina", "Medina", "Medina",
	"Mecca", "Mecca", "Medina", "Medina", "Mecca",
	"Mecca", "Mecca", "Medina", "Mecca", "Mecca",
	"Mecca", "Mecca", "Mecca", "Mecca", "Mecca",
	"Mecca", "Medina", "Mecca", "Medina", "Mecca",
	"Mecca", "Mecca", "Mecca", "Mecca", "Mecca",
	"Mecca", "Mecca", "Medina", "Mecca", "Mecca",
	"Mecca", "Mecca", "Mecca", "Mecca", "Mecca",
	"Mecca", "Mecca", "Mecca", "Mecca", "Mecca",
	"Mecca", "Medina", "Medina", "Medina", "Mecca",
	"Mecca", "Mecca", "Mecca", "Mecca", "Mecca",
	"Mecca", "Medina", "Medina", "Medina", "Medina",
	"Medina", "Medina", "Medina", "Medina", "Medina",
	"Medina", "Mecca", "Mecca", "Mecca", "Mecca",
	"Mecca", "Mecca", "Mecca", "Mecca", "Mecca",
	"Medina", "Mecca", "Mecca", "Mecca", "Mecca",
	"Mecca", "Mecca", "Mecca", "Mecca", "Mecca",
	"Mecca", "Mecca", "Mecca", "Mecca", "Mecca",
	"Mecca", "Mecca", "Mecca", "Medina", "Medina",
	"Mecca", "Mecca", "Mecca", "Mecca", "Mecca",
	"Mecca", "Mecca", "Mecca", "Mecca", "Medina",
	"Mecca", "Mecca", "Mecca", "Mecca",
}

func lookupSurahArabicName(surah int) string {
	if surah > 0 && surah < len(surahArabicNames) {
		return surahArabicNames[surah]
	}
	return ""
}

func lookupRevelationPlace(surah int) string {
	if surah > 0 && surah < len(surahRevelationPlaces) {
		return surahRevelationPlaces[surah]
	}
	return ""
}

func lookupSurahName(surah int) string {
	if surah > 0 && surah < len(surahNames) {
		return surahNames[surah]
	}
	return ""
}

// SurahByName resolves an unambiguous transliterated name or prefix. It ignores
// punctuation and repeated letters and accepts a single typo in longer names.
// Ambiguous input is not silently assigned to a different surah.
func SurahByName(name string) int {
	// Numeric references are handled separately; never reinterpret them as typos.
	for _, r := range name {
		if unicode.IsDigit(r) {
			return 0
		}
	}
	name = normalizeSurahQuery(name)
	if name == "" {
		return 0
	}
	maxLen := 0
	for _, canonical := range surahNames[1:] {
		for _, alias := range surahNameAliases(canonical) {
			maxLen = max(maxLen, utf8.RuneCountInString(alias))
		}
	}
	nameLen := utf8.RuneCountInString(name)
	if nameLen > maxLen+1 {
		return 0
	}
	for _, mode := range []int{0, 1, 2} { // exact, prefix, one typo
		match := 0
		for i := 1; i < len(surahNames); i++ {
			for _, alias := range surahNameAliases(surahNames[i]) {
				ok := mode == 0 && alias == name || mode == 1 && strings.HasPrefix(alias, name) ||
					mode == 2 && nameLen >= 6 && oneEditApart(alias, name)
				if !ok {
					continue
				}
				if match != 0 && match != i {
					return 0
				}
				match = i
				break
			}
		}
		if match != 0 {
			return match
		}
	}
	return 0
}

func normalizeSurahQuery(input string) string {
	var out strings.Builder
	var previous rune
	for _, r := range strings.ToLower(input) {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			continue
		}
		if r != previous {
			out.WriteRune(r)
		}
		previous = r
	}
	return out.String()
}

func surahNameAliases(name string) []string {
	aliases := []string{normalizeSurahQuery(name)}
	if prefix, rest, ok := strings.Cut(name, "-"); ok {
		switch strings.ToLower(prefix) {
		case "al", "an", "ar", "as", "at", "az", "ad", "ash", "adh":
			aliases = append(aliases, normalizeSurahQuery(rest))
		}
	}
	return aliases
}

func oneEditApart(a, b string) bool {
	x, y := []rune(a), []rune(b)
	if len(x) > len(y) {
		x, y = y, x
	}
	if len(y)-len(x) > 1 {
		return false
	}
	i, j, edits := 0, 0, 0
	for i < len(x) && j < len(y) {
		if x[i] == y[j] {
			i++
			j++
			continue
		}
		edits++
		if edits > 1 {
			return false
		}
		if len(x) == len(y) {
			i++
		}
		j++
	}
	return edits+len(y)-j <= 1
}
